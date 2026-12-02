//go:build !windows

package display

// WindowsController is a stub on non-Windows hosts.
type WindowsController struct{}

// NewController returns a stub controller on non-Windows hosts.
func NewController() *WindowsController {
	return &WindowsController{}
}

// Query returns ErrUnsupported on non-Windows hosts.
func (*WindowsController) Query() ([]Info, error) {
	return nil, ErrUnsupported
}

// SetHDR returns ErrUnsupported on non-Windows hosts.
func (*WindowsController) SetHDR(bool) (int, error) {
	return 0, ErrUnsupported
}
