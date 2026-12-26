// Package window returns the window to the size and place that it had when it
// closed.
package window

import (
	"github.com/wailsapp/wails/v2/pkg/options"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

// Class is the name of the window class on Windows.
const Class = "ScuroDesktop"

// Width and Height are the size of the first window.
const Width, Height = 1120, 760

// MinWidth and MinHeight are the smallest size that the page fits in.
const MinWidth, MinHeight = 740, 520

// Prepare sets what the window has before it is on screen.
func Prepare(app *options.App, saved *preferences.Window) {
	if app.Windows != nil {
		app.Windows.WindowClassName = Class
	}
	if saved == nil {
		return
	}
	if saved.Maximized {
		app.WindowStartState = options.Maximised
	}
	if saved.DPI == 0 {
		app.Width, app.Height = max(saved.Width, app.MinWidth), max(saved.Height, app.MinHeight)
	}
}

// size is the saved size in pixels at another scale. Windows makes a window at
// least as large as the minimum, so fit has to know that size.
func size(w preferences.Window, dpi int) (width, height int) {
	return max(w.Width*dpi/w.DPI, MinWidth*dpi/96), max(w.Height*dpi/w.DPI, MinHeight*dpi/96)
}

type rect struct{ Left, Top, Right, Bottom int32 }

func (r rect) width() int32  { return r.Right - r.Left }
func (r rect) height() int32 { return r.Bottom - r.Top }

// fit moves a window into the free area of a monitor, and makes it smaller
// only if it does not fit there. The monitor that the window was on can be gone.
func fit(r, area rect) rect {
	w, h := min(r.width(), area.width()), min(r.height(), area.height())
	x := min(max(r.Left, area.Left), area.Right-w)
	y := min(max(r.Top, area.Top), area.Bottom-h)
	return rect{x, y, x + w, y + h}
}
