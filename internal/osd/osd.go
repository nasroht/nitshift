// Package osd sends optional transition notifications to an AutoHotkey OSD listener.
package osd

import (
	"github.com/nasroht/nitshift/internal/config"
	"github.com/nasroht/nitshift/internal/engine"
)

// HookNotifier maps engine events to Win32 window messages.
type HookNotifier struct {
	cfg config.OSDHookConfig
}

// NewHookNotifier returns an OSD HookNotifier configured from cfg.
func NewHookNotifier(cfg config.OSDHookConfig) *HookNotifier {
	return &HookNotifier{cfg: cfg}
}

// UpdateConfig refreshes the hook settings.
func (h *HookNotifier) UpdateConfig(cfg config.OSDHookConfig) {
	h.cfg = cfg
}

// Notify forwards event to AutoHotkey when enabled.
func (h *HookNotifier) Notify(event engine.Event, _ string) {
	if !h.cfg.Enabled || h.cfg.MessageID == 0 || h.cfg.AHKTitleContains == "" {
		return
	}
	postAHKMessage(h.cfg.AHKTitleContains, h.cfg.MessageID, uint32(event))
}
