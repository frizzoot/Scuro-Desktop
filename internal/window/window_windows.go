package window

import (
	"context"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

var (
	user32          = windows.NewLazySystemDLL("user32.dll")
	findWindow      = user32.NewProc("FindWindowExW")
	getPlacement    = user32.NewProc("GetWindowPlacement")
	setWindowPos    = user32.NewProc("SetWindowPos")
	monitorFromRect = user32.NewProc("MonitorFromRect")
	getMonitorInfo  = user32.NewProc("GetMonitorInfoW")
	getDPI          = user32.NewProc("GetDpiForWindow")
)

const (
	showMinimized     = 2
	showMaximized     = 3
	restoreMaximized  = 2 // the minimized window returns to maximized
	nearestMonitor    = 2
	keepOrderAndFocus = 0x4 | 0x10
)

// placement is WINDOWPLACEMENT.
type placement struct {
	Length, Flags, Show uint32
	Min, Max            struct{ X, Y int32 }
	Normal              rect
}

// monitor is MONITORINFO. Work is the area without the taskbar.
type monitor struct {
	Size      uint32
	All, Work rect
	Flags     uint32
}

// own finds the window of this process. Wails does not give its handle.
func own() uintptr {
	class, err := windows.UTF16PtrFromString(Class)
	if err != nil {
		return 0
	}
	for h := uintptr(0); ; {
		h, _, _ = findWindow.Call(0, h, uintptr(unsafe.Pointer(class)), 0)
		if h == 0 {
			return 0
		}
		var pid uint32
		if _, err := windows.GetWindowThreadProcessId(windows.HWND(h), &pid); err == nil && pid == windows.GetCurrentProcessId() {
			return h
		}
	}
}

func monitorOf(r rect) (m monitor, ok bool) {
	h, _, _ := monitorFromRect.Call(uintptr(unsafe.Pointer(&r)), nearestMonitor)
	m.Size = uint32(unsafe.Sizeof(m))
	done, _, _ := getMonitorInfo.Call(h, uintptr(unsafe.Pointer(&m)))
	return m, done != 0
}

func dpiOf(h uintptr) int {
	dpi, _, _ := getDPI.Call(h)
	return int(dpi)
}

// Restore moves the window before Wails shows it. A window that Prepare
// maximizes returns to this place later.
func Restore(w preferences.Window) {
	h := own()
	if h == 0 || w.DPI == 0 {
		return
	}
	// The scale of the window can change when it reaches its monitor. The second
	// round then gives it the size for that scale.
	for range 2 {
		width, height := w.Width, w.Height
		if dpi := dpiOf(h); dpi != 0 {
			width, height = size(w, dpi)
		}
		r := rect{int32(w.X), int32(w.Y), int32(w.X + width), int32(w.Y + height)}
		m, ok := monitorOf(r)
		if !ok {
			return
		}
		r = fit(r, m.Work)
		setWindowPos.Call(h, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.width()), uintptr(r.height()), keepOrderAndFocus)
	}
}

// Current reads the place from Windows, which also knows it for a window that
// is maximized or minimized now.
func Current(context.Context, *preferences.Window) (preferences.Window, bool) {
	h := own()
	if h == 0 {
		return preferences.Window{}, false
	}
	var p placement
	p.Length = uint32(unsafe.Sizeof(p))
	if done, _, _ := getPlacement.Call(h, uintptr(unsafe.Pointer(&p))); done == 0 {
		return preferences.Window{}, false
	}
	r := p.Normal
	// These coordinates start at the free area of the monitor.
	if m, ok := monitorOf(r); ok {
		dx, dy := m.Work.Left-m.All.Left, m.Work.Top-m.All.Top
		r = rect{r.Left + dx, r.Top + dy, r.Right + dx, r.Bottom + dy}
	}
	w := preferences.Window{X: int(r.Left), Y: int(r.Top), Width: int(r.width()), Height: int(r.height()), DPI: dpiOf(h)}
	w.Maximized = p.Show == showMaximized || p.Show == showMinimized && p.Flags&restoreMaximized != 0
	return w, w.Width > 0 && w.Height > 0 && w.DPI > 0
}
