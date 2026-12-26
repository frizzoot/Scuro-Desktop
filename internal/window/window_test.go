package window

import (
	"testing"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

func TestFit(t *testing.T) {
	work := rect{0, 0, 1920, 1040}
	left := rect{-1280, 100, 0, 1100} // a second monitor
	for _, x := range []struct {
		name       string
		r, on, out rect
	}{
		{"stays", rect{100, 50, 1220, 810}, work, rect{100, 50, 1220, 810}},
		{"stays on the second monitor", rect{-1200, 150, -200, 800}, left, rect{-1200, 150, -200, 800}},
		{"the monitor is gone", rect{-1200, 150, -200, 800}, work, rect{0, 150, 1000, 800}},
		{"past the lower right corner", rect{1800, 900, 2920, 1660}, work, rect{800, 280, 1920, 1040}},
		{"the title bar is above the screen", rect{10, -300, 1130, 460}, work, rect{10, 0, 1130, 760}},
		{"larger than the monitor", rect{-50, -50, 2510, 1390}, work, work},
	} {
		if got := fit(x.r, x.on); got != x.out {
			t.Errorf("%s: %v, want %v", x.name, got, x.out)
		}
	}
}

func TestSize(t *testing.T) {
	for _, x := range []struct {
		saved     preferences.Window
		dpi, w, h int
	}{
		{preferences.Window{Width: 900, Height: 600, DPI: 96}, 96, 900, 600},
		{preferences.Window{Width: 900, Height: 600, DPI: 96}, 144, 1350, 900},
		{preferences.Window{Width: 5, Height: 5, DPI: 96}, 96, 740, 520},
		{preferences.Window{Width: 5, Height: 5, DPI: 960}, 192, 1480, 1040},
	} {
		if w, h := size(x.saved, x.dpi); w != x.w || h != x.h {
			t.Errorf("%+v at %d: %d×%d", x.saved, x.dpi, w, h)
		}
	}
}

func TestPrepare(t *testing.T) {
	open := func(saved *preferences.Window) *options.App {
		app := &options.App{Width: Width, Height: Height, MinWidth: 740, MinHeight: 520, Windows: &windows.Options{}}
		Prepare(app, saved)
		if app.Windows.WindowClassName != Class {
			t.Error("Restore cannot find a window of the class", app.Windows.WindowClassName)
		}
		return app
	}
	if app := open(nil); app.Width != Width || app.Height != Height || app.WindowStartState != options.Normal {
		t.Error("the first window", app.Width, app.Height, app.WindowStartState)
	}
	if app := open(&preferences.Window{Width: 900, Height: 100, Maximized: true}); app.Width != 900 || app.Height != 520 || app.WindowStartState != options.Maximised {
		t.Error("a saved size", app.Width, app.Height, app.WindowStartState)
	}
	// Restore uses the numbers from Windows. They are not in the units of Wails.
	if app := open(&preferences.Window{Width: 1800, Height: 1200, DPI: 144}); app.Width != Width || app.Height != Height {
		t.Error("a size in pixels", app.Width, app.Height)
	}
}
