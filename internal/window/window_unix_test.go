//go:build unix

package window

import (
	"testing"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

func TestMaximized(t *testing.T) {
	first := preferences.Window{Width: Width, Height: Height, Maximized: true}
	for _, c := range []struct {
		saved *preferences.Window
		want  preferences.Window
	}{
		{nil, first},
		{&preferences.Window{Width: 900, Height: 600}, preferences.Window{Width: 900, Height: 600, Maximized: true}},
		{&preferences.Window{X: 40, Y: 40, Width: 1800, Height: 1200, DPI: 144}, first},
	} {
		if got := maximized(c.saved); got != c.want {
			t.Errorf("%+v: %+v", c.saved, got)
		}
	}
}
