package preferences

import "errors"

// Window is the place of the window when it closed. A maximized window keeps
// the size and the position that it returns to.
type Window struct {
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized"`

	// Only Windows reports a position. The numbers are pixels at this DPI.
	X   int `json:"x,omitempty"`
	Y   int `json:"y,omitempty"`
	DPI int `json:"dpi,omitempty"` // 96 is a scale of 100%
}

// WindowFile is the path of the file with the place of the window.
type WindowFile string

// DefaultWindow is the file in the configuration directory of the current user.
func DefaultWindow() (WindowFile, error) {
	path, err := inConfig("window.json")
	return WindowFile(path), err
}

// Load reads the place. It returns nil without an error when there is none.
// The caller must fit it to the monitors that are there now.
func (f WindowFile) Load() (*Window, error) {
	var doc struct {
		Version int `json:"version"`
		Window
	}
	if found, err := read(string(f), &doc); err != nil || !found {
		return nil, err
	}
	const most = 1 << 15 // the coordinates of a desktop have 16 bits
	size := func(n int) bool { return 0 < n && n < most }
	place := func(n int) bool { return -most <= n && n < most }
	if doc.Version != version || !size(doc.Width) || !size(doc.Height) || !place(doc.X) || !place(doc.Y) || doc.DPI != 0 && (doc.DPI < 96 || doc.DPI > 960) {
		return nil, errors.New("unsupported window")
	}
	return &doc.Window, nil
}

// Save replaces the file in one step.
func (f WindowFile) Save(w Window) error {
	return write(string(f), struct {
		Version int `json:"version"`
		Window
	}{version, w})
}
