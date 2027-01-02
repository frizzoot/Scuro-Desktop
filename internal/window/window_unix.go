//go:build unix

package window

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

// Restore does nothing here. Prepare sets the size, and the desktop
// environment chooses the position. On Wayland, a program cannot know it.
func Restore(preferences.Window) {}

// Current reads the size. A maximized window does not report the one that it
// returns to, so that stays as it was saved.
func Current(ctx context.Context, saved *preferences.Window) (preferences.Window, bool) {
	if runtime.WindowIsMaximised(ctx) {
		return maximized(saved), true
	}
	width, height := runtime.WindowGetSize(ctx)
	return preferences.Window{Width: width, Height: height}, width > 0 && height > 0
}

// maximized keeps the saved size. A size with a DPI is in the pixels of Windows.
func maximized(saved *preferences.Window) preferences.Window {
	w := preferences.Window{Width: Width, Height: Height, Maximized: true}
	if saved != nil && saved.DPI == 0 {
		w.Width, w.Height = saved.Width, saved.Height
	}
	return w
}
