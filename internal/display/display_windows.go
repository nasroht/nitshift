//go:build windows

package display

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	qdcOnlyActivePaths = 2

	deviceInfoGetAdvancedColorInfo  = 9
	deviceInfoSetAdvancedColorState = 10
	deviceInfoGetSDRWhiteLevel      = 11
)

var (
	user32DLL                      = syscall.NewLazyDLL("user32.dll")
	procGetDisplayConfigBufferSize = user32DLL.NewProc("GetDisplayConfigBufferSizes")
	procQueryDisplayConfig         = user32DLL.NewProc("QueryDisplayConfig")
	procDisplayConfigGetDeviceInfo = user32DLL.NewProc("DisplayConfigGetDeviceInfo")
	procDisplayConfigSetDeviceInfo = user32DLL.NewProc("DisplayConfigSetDeviceInfo")
)

type luid struct {
	LowPart  uint32
	HighPart int32
}

type displayConfigDeviceInfoHeader struct {
	Type      int32
	Size      uint32
	AdapterID luid
	ID        uint32
}

type displayConfigRational struct {
	Numerator   uint32
	Denominator uint32
}

type displayConfigPathSourceInfo struct {
	AdapterID   luid
	ID          uint32
	ModeInfoIdx uint32
	StatusFlags uint32
}

type displayConfigPathTargetInfo struct {
	AdapterID        luid
	ID               uint32
	ModeInfoIdx      uint32
	OutputTechnology uint32
	Rotation         uint32
	Scaling          uint32
	RefreshRate      displayConfigRational
	ScanLineOrdering uint32
	TargetAvailable  int32 // Win32 BOOL (4 bytes)
	StatusFlags      uint32
}

type displayConfigPathInfo struct {
	SourceInfo displayConfigPathSourceInfo
	TargetInfo displayConfigPathTargetInfo
	Flags      uint32
}

type displayConfigModeInfo struct {
	InfoType  uint32
	ID        uint32
	AdapterID luid
	Data      [48]byte
}

type displayConfigGetAdvancedColorInfo struct {
	Header             displayConfigDeviceInfoHeader
	Value              uint32
	ColorEncoding      uint32
	BitsPerColorDevice uint32
}

type displayConfigSetAdvancedColorState struct {
	Header displayConfigDeviceInfoHeader
	Value  uint32
}

type displayConfigSDRWhiteLevel struct {
	Header        displayConfigDeviceInfoHeader
	SDRWhiteLevel uint32
}

// WindowsController queries and controls Windows DisplayConfig HDR state.
type WindowsController struct{}

// NewController returns a Windows DisplayConfig controller.
func NewController() *WindowsController {
	return &WindowsController{}
}

func queryActivePaths() ([]displayConfigPathInfo, error) {
	var pathCount, modeCount uint32
	r1, _, _ := procGetDisplayConfigBufferSize.Call(
		uintptr(qdcOnlyActivePaths),
		uintptr(unsafe.Pointer(&pathCount)),
		uintptr(unsafe.Pointer(&modeCount)),
	)
	if r1 != 0 {
		return nil, fmt.Errorf("GetDisplayConfigBufferSizes failed with Win32 status %d", r1)
	}
	if pathCount == 0 {
		return nil, nil
	}

	paths := make([]displayConfigPathInfo, pathCount)
	modes := make([]displayConfigModeInfo, modeCount)
	r1, _, _ = procQueryDisplayConfig.Call(
		uintptr(qdcOnlyActivePaths),
		uintptr(unsafe.Pointer(&pathCount)),
		uintptr(unsafe.Pointer(&paths[0])),
		uintptr(unsafe.Pointer(&modeCount)),
		uintptr(unsafe.Pointer(&modes[0])),
		0,
	)
	if r1 != 0 {
		return nil, fmt.Errorf("QueryDisplayConfig failed with Win32 status %d", r1)
	}
	return paths[:pathCount], nil
}

// Query returns HDR state for every active display path.
func (*WindowsController) Query() ([]Info, error) {
	paths, err := queryActivePaths()
	if err != nil {
		return nil, err
	}

	infos := make([]Info, 0, len(paths))
	for _, p := range paths {
		aci := displayConfigGetAdvancedColorInfo{
			Header: displayConfigDeviceInfoHeader{
				Type:      deviceInfoGetAdvancedColorInfo,
				Size:      uint32(unsafe.Sizeof(displayConfigGetAdvancedColorInfo{})),
				AdapterID: p.TargetInfo.AdapterID,
				ID:        p.TargetInfo.ID,
			},
		}
		r1, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&aci)))
		if r1 != 0 {
			return nil, fmt.Errorf("DisplayConfigGetDeviceInfo(AdvancedColorInfo target=%d) failed with status %d", p.TargetInfo.ID, r1)
		}

		sdr := displayConfigSDRWhiteLevel{
			Header: displayConfigDeviceInfoHeader{
				Type:      deviceInfoGetSDRWhiteLevel,
				Size:      uint32(unsafe.Sizeof(displayConfigSDRWhiteLevel{})),
				AdapterID: p.TargetInfo.AdapterID,
				ID:        p.TargetInfo.ID,
			},
		}
		var sdrNits float64
		if rSdr, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&sdr))); rSdr == 0 && sdr.SDRWhiteLevel > 0 {
			sdrNits = (float64(sdr.SDRWhiteLevel) / 1000.0) * 80.0
		}

		adapterLUID := uint64(uint32(p.TargetInfo.AdapterID.HighPart))<<32 | uint64(p.TargetInfo.AdapterID.LowPart)
		infos = append(infos, Info{
			TargetID:          p.TargetInfo.ID,
			AdapterLUID:       adapterLUID,
			HDRSupported:      (aci.Value & 0x1) != 0,
			HDREnabled:        (aci.Value & 0x2) != 0,
			WideColorEnforced: (aci.Value & 0x4) != 0,
			ForceDisabled:     (aci.Value & 0x8) != 0,
			BitsPerChannel:    aci.BitsPerColorDevice,
			SDRWhiteNits:      sdrNits,
		})
	}
	return infos, nil
}

// SetHDR sets hardware HDR (Advanced Color) on every HDR-supported display whose
// current state differs from enabled, returning the number of displays modified.
func (c *WindowsController) SetHDR(enabled bool) (int, error) {
	paths, err := queryActivePaths()
	if err != nil {
		return 0, err
	}
	infos, err := c.Query()
	if err != nil {
		return 0, err
	}
	if len(paths) != len(infos) {
		// Re-query consistently if topology changed between calls.
		return 0, fmt.Errorf("display path count changed mid-operation (%d vs %d)", len(paths), len(infos))
	}

	var val uint32
	if enabled {
		val = 1
	}

	changed := 0
	for i, d := range infos {
		if !d.HDRSupported || d.ForceDisabled || d.HDREnabled == enabled {
			continue
		}
		req := displayConfigSetAdvancedColorState{
			Header: displayConfigDeviceInfoHeader{
				Type:      deviceInfoSetAdvancedColorState,
				Size:      uint32(unsafe.Sizeof(displayConfigSetAdvancedColorState{})),
				AdapterID: paths[i].TargetInfo.AdapterID,
				ID:        paths[i].TargetInfo.ID,
			},
			Value: val,
		}
		r1, _, _ := procDisplayConfigSetDeviceInfo.Call(uintptr(unsafe.Pointer(&req)))
		if r1 != 0 {
			return changed, fmt.Errorf("DisplayConfigSetDeviceInfo(target=%d, enabled=%v) failed with status %d", d.TargetID, enabled, r1)
		}
		changed++
	}
	return changed, nil
}
