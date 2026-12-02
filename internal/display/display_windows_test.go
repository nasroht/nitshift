//go:build windows

package display

import (
	"testing"
	"unsafe"
)

func TestDisplayConfigStructSizes(t *testing.T) {
	tests := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"displayConfigDeviceInfoHeader", unsafe.Sizeof(displayConfigDeviceInfoHeader{}), 20},
		{"displayConfigGetAdvancedColorInfo", unsafe.Sizeof(displayConfigGetAdvancedColorInfo{}), 32},
		{"displayConfigSetAdvancedColorState", unsafe.Sizeof(displayConfigSetAdvancedColorState{}), 24},
		{"displayConfigSDRWhiteLevel", unsafe.Sizeof(displayConfigSDRWhiteLevel{}), 24},
		{"displayConfigPathInfo", unsafe.Sizeof(displayConfigPathInfo{}), 72},
		{"displayConfigModeInfo", unsafe.Sizeof(displayConfigModeInfo{}), 64},
	}
	for _, tc := range tests {
		if tc.got != tc.want {
			t.Errorf("%s size = %d bytes, want %d bytes", tc.name, tc.got, tc.want)
		}
	}
}
