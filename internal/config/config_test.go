package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultDenylistAndAllowlistPrecedence(t *testing.T) {
	cfg := Default()

	if !cfg.MatchesDenylist("wow.exe") {
		t.Fatal("expected wow.exe (lowercase) to match default SDR denylist")
	}
	if !cfg.MatchesDenylist(`D:\World of Warcraft\_retail_\WoW.exe`) {
		t.Fatal("expected full Windows path to WoW.exe to match default SDR denylist")
	}
	if cfg.MatchesDenylist("DOOMEternalx64vk.exe") {
		t.Fatal("did not expect DOOMEternalx64vk.exe to match SDR denylist")
	}
	if cfg.MatchesDenylist("notepad.exe") {
		t.Fatal("did not expect notepad.exe to match SDR denylist")
	}

	// Verify hdr_allowlist overrides sdr_denylist when present in both.
	custom := Config{
		SDRDenylist:  []string{"WoW.exe", "DOOMEternalx64vk.exe"},
		HDRAllowlist: []string{"doometernalx64vk.exe"},
	}
	custom.Normalize()
	if custom.MatchesDenylist("DOOMEternalx64vk.exe") {
		t.Fatal("expected hdr_allowlist to take precedence over sdr_denylist")
	}
	if !custom.MatchesDenylist("WoW.exe") {
		t.Fatal("expected WoW.exe to remain denylisted")
	}
}

func TestLoadExplicitAndMissing(t *testing.T) {
	tmp := t.TempDir()
	missing := filepath.Join(tmp, "missing.json")
	if _, _, err := Load(missing); err == nil {
		t.Fatal("expected error when explicit config path does not exist")
	}

	valid := filepath.Join(tmp, "config.json")
	if err := WriteDefault(valid, false); err != nil {
		t.Fatalf("WriteDefault failed: %v", err)
	}
	if err := WriteDefault(valid, false); err == nil {
		t.Fatal("expected WriteDefault without --force to refuse overwrite")
	}
	if err := WriteDefault(valid, true); err != nil {
		t.Fatalf("WriteDefault with force failed: %v", err)
	}

	loaded, gotPath, err := Load(valid)
	if err != nil {
		t.Fatalf("Load valid config failed: %v", err)
	}
	if gotPath != valid {
		t.Fatalf("got path %q, want %q", gotPath, valid)
	}
	if len(loaded.SDRDenylist) == 0 || len(loaded.HDRAllowlist) == 0 {
		t.Fatal("expected loaded denylist and allowlist to be populated")
	}

	// Ensure BOM-prefixed JSON loads cleanly.
	bomData := append([]byte("\uFEFF"), []byte(`{"poll_interval_ms":2000,"sdr_denylist":["Game.exe"],"hdr_allowlist":[]}`)...)
	bomPath := filepath.Join(tmp, "bom.json")
	if err := os.WriteFile(bomPath, bomData, 0o644); err != nil {
		t.Fatalf("write bom file: %v", err)
	}
	bomCfg, _, err := Load(bomPath)
	if err != nil {
		t.Fatalf("Load BOM config failed: %v", err)
	}
	if bomCfg.PollIntervalMS != 2000 || !bomCfg.MatchesDenylist("game.exe") {
		t.Fatalf("unexpected BOM config values: %+v", bomCfg)
	}
}
