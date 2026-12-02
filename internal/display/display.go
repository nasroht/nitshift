// Package display queries and toggles Windows HDR (Advanced Color) per active monitor.
package display

import "errors"

// ErrUnsupported is returned on non-Windows platforms.
var ErrUnsupported = errors.New("nitshift display control is only supported on Windows")

// Info describes HDR capabilities and state for an active monitor path.
type Info struct {
	TargetID          uint32  `json:"target_id"`
	AdapterLUID       uint64  `json:"adapter_luid"`
	HDRSupported      bool    `json:"hdr_supported"`
	HDREnabled        bool    `json:"hdr_enabled"`
	WideColorEnforced bool    `json:"wide_color_enforced"`
	ForceDisabled     bool    `json:"force_disabled"`
	BitsPerChannel    uint32  `json:"bits_per_channel"`
	SDRWhiteNits      float64 `json:"sdr_white_nits"`
}

// Controller queries display HDR state and applies hardware HDR/SDR transitions.
type Controller interface {
	Query() ([]Info, error)
	SetHDR(enabled bool) (changed int, err error)
}

// NeedsToggle reports whether any HDR-capable display needs to transition to enabled.
func NeedsToggle(displays []Info, enabled bool) bool {
	for _, d := range displays {
		if d.HDRSupported && !d.ForceDisabled && d.HDREnabled != enabled {
			return true
		}
	}
	return false
}
