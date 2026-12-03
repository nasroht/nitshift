// Package config loads, validates, and matches nitshift SDR/HDR rules.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultPollIntervalMS = 1500
	defaultRestoreDelayMS = 2500
	defaultOSDMessageID   = 32772 // 0x8004
)

// OSDHookConfig configures optional Win32 WM notification to an AutoHotkey v2 script.
type OSDHookConfig struct {
	Enabled          bool   `json:"enabled"`
	AHKTitleContains string `json:"ahk_title_contains"`
	MessageID        uint32 `json:"message_id"`
}

// Config defines nitshift polling timings, game executable lists, and OSD hooks.
type Config struct {
	PollIntervalMS int           `json:"poll_interval_ms"`
	RestoreDelayMS int           `json:"restore_delay_ms"`
	SDRDenylist    []string      `json:"sdr_denylist"`
	HDRAllowlist   []string      `json:"hdr_allowlist"`
	OSDHook        OSDHookConfig `json:"osd_hook"`

	denySet  map[string]struct{}
	allowSet map[string]struct{}
}

// Default returns the built-in default configuration matching config.example.json.
func Default() Config {
	cfg := Config{
		PollIntervalMS: defaultPollIntervalMS,
		RestoreDelayMS: defaultRestoreDelayMS,
		SDRDenylist: []string{
			"WoW.exe",
			"WowClassic.exe",
			"WowB.exe",
			"Warcraft III.exe",
			"exefile.exe",
			"X4.exe",
			"DSPGAME.exe",
			"shapez 2.exe",
			"Against the Storm.exe",
			"TheCrust-Win64-Shipping.exe",
			"CivilizationVI.exe",
			"CivilizationVI_DX12.exe",
			"Frostpunk.exe",
			"AvenColony.exe",
			"AvenColony-Win64-Shipping.exe",
			"BloonsTD6.exe",
			"Rayman Legends.exe",
			"PEAK.exe",
		},
		HDRAllowlist: []string{
			"Cyberpunk2077.exe",
			"DOOMEternalx64vk.exe",
			"DeathStranding.exe",
			"gotg.exe",
			"GWT.exe",
			"NMS.exe",
			"RDR2.exe",
			"ES2-Win64-Shipping.exe",
		},
		OSDHook: OSDHookConfig{
			Enabled:          false,
			AHKTitleContains: "komorebi.ahk",
			MessageID:        defaultOSDMessageID,
		},
	}
	cfg.Normalize()
	return cfg
}

// DefaultPath returns the standard per-user configuration file path.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "nitshift", "config.json"), nil
}

// Load reads configuration from explicitPath if non-empty, or DefaultPath().
// When explicitPath is empty and the default config file does not exist, Default() is returned.
func Load(explicitPath string) (Config, string, error) {
	if explicitPath != "" {
		cfg, err := loadFile(explicitPath)
		return cfg, explicitPath, err
	}

	defPath, err := DefaultPath()
	if err != nil {
		return Config{}, "", err
	}
	cfg, err := loadFile(defPath)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), defPath, nil
	}
	return cfg, defPath, err
}

func loadFile(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	// Strip optional UTF-8 BOM written by Windows tools.
	raw = []byte(strings.TrimPrefix(string(raw), "\uFEFF"))

	cfg := Config{
		PollIntervalMS: defaultPollIntervalMS,
		RestoreDelayMS: defaultRestoreDelayMS,
		OSDHook: OSDHookConfig{
			AHKTitleContains: "komorebi.ahk",
			MessageID:        defaultOSDMessageID,
		},
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	cfg.Normalize()
	return cfg, nil
}

// WriteDefault writes the default configuration JSON to path (creating parent directories).
func WriteDefault(path string, force bool) error {
	if !force {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("config already exists at %s (pass --force to overwrite)", path)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := json.MarshalIndent(Default(), "", "  ")
	if err != nil {
		return fmt.Errorf("marshal default config: %w", err)
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// Normalize clamps timing bounds and builds lookup sets for denylist/allowlist matching.
func (c *Config) Normalize() {
	if c.PollIntervalMS < 250 {
		c.PollIntervalMS = defaultPollIntervalMS
	}
	if c.RestoreDelayMS < 0 {
		c.RestoreDelayMS = defaultRestoreDelayMS
	}
	if c.OSDHook.MessageID == 0 {
		c.OSDHook.MessageID = defaultOSDMessageID
	}
	c.denySet = buildExeSet(c.SDRDenylist)
	c.allowSet = buildExeSet(c.HDRAllowlist)
}

func buildExeSet(entries []string) map[string]struct{} {
	set := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		clean := normalizeExeName(entry)
		if clean != "" {
			set[clean] = struct{}{}
		}
	}
	return set
}

func normalizeExeName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	// Normalize both Windows and POSIX separators regardless of host OS.
	trimmed = strings.ReplaceAll(trimmed, `\`, "/")
	base := filepath.Base(trimmed)
	return strings.ToLower(base)
}

// MatchesDenylist reports whether exe should run in hardware SDR mode.
// hdr_allowlist takes precedence over sdr_denylist if an executable appears in both.
func (c Config) MatchesDenylist(exe string) bool {
	key := normalizeExeName(exe)
	if key == "" {
		return false
	}
	if _, allowed := c.allowSet[key]; allowed {
		return false
	}
	_, denied := c.denySet[key]
	return denied
}
