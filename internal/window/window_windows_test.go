package window

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

const (
	hidden   = 0
	normal   = 1
	popup    = 0x80000000 | 0x00040000 | 0x00010000 | 0x00020000 // with a border, and both buttons
	byTheApp = 0
)

// show opens a real window of the class, as Wails does. The test has no
// message loop, so a call from another thread would wait forever. A subtest
// has a goroutine of its own, so each one must keep its thread.
func show(t *testing.T, state uintptr, r rect) uintptr {
	t.Helper()
	runtime.LockOSThread()
	class, _ := windows.UTF16PtrFromString(Class)
	h, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, popup,
		uintptr(r.Left), uintptr(r.Top), uintptr(r.width()), uintptr(r.height()), 0, 0, 0, byTheApp)
	if h == 0 {
		t.Fatal("no window", err)
	}
	t.Cleanup(func() {
		user32.NewProc("DestroyWindow").Call(h)
		runtime.UnlockOSThread()
	})
	user32.NewProc("ShowWindow").Call(h, state)
	return h
}

func TestRestore(t *testing.T) {
	name, _ := windows.UTF16PtrFromString(Class)
	class := struct {
		Size, Style                        uint32
		Proc                               uintptr
		ClassExtra, WindowExtra            int32
		Instance, Icon, Cursor, Background uintptr
		Menu, Name                         *uint16
		SmallIcon                          uintptr
	}{Proc: user32.NewProc("DefWindowProcW").Addr(), Name: name}
	class.Size = uint32(unsafe.Sizeof(class))
	if atom, _, err := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		t.Fatal("no class", err)
	}
	if _, ok := Current(nil, nil); ok {
		t.Fatal("there is no window yet")
	}

	screen, ok := monitorOf(rect{0, 0, 1, 1})
	if !ok || screen.Work.width() < 850 || screen.Work.height() < 600 {
		t.Skip("no desktop to test on", screen)
	}
	first := rect{screen.Work.Left + 30, screen.Work.Top + 20, screen.Work.Left + 830, screen.Work.Top + 570}
	for _, state := range []struct {
		name      string
		show      []uintptr
		maximized bool
	}{
		{"normal", []uintptr{normal}, false},
		{"maximized", []uintptr{normal, showMaximized}, true},
		{"minimized", []uintptr{normal, showMinimized}, false},
		{"minimized from maximized", []uintptr{normal, showMaximized, showMinimized}, true},
	} {
		t.Run(state.name, func(t *testing.T) {
			h := show(t, hidden, first)
			for _, s := range state.show {
				user32.NewProc("ShowWindow").Call(h, s)
			}
			saved, ok := Current(nil, nil)
			want := preferences.Window{X: int(first.Left), Y: int(first.Top), Width: 800, Height: 550, DPI: dpiOf(h), Maximized: state.maximized}
			if !ok || saved != want {
				t.Fatalf("saved %+v, want %+v", saved, want)
			}
			user32.NewProc("DestroyWindow").Call(h)

			// The next window opens in the middle and is hidden until its page is ready.
			next := show(t, hidden, rect{100, 100, 400, 300})
			Restore(saved)
			if visible, _, _ := user32.NewProc("IsWindowVisible").Call(next); visible != 0 {
				t.Error("Restore showed the window")
			}
			if again, _ := Current(nil, nil); again.X != saved.X || again.Y != saved.Y || again.Width != 800 || again.Height != 550 {
				t.Errorf("restored %+v, want %+v", again, saved)
			}
		})
	}

	t.Run("another scale, and a monitor that is gone", func(t *testing.T) {
		h := show(t, hidden, first)
		Restore(preferences.Window{X: 90000, Y: 90000, Width: 400, Height: 275, DPI: dpiOf(h) / 2})
		got, _ := Current(nil, nil)
		if got.Width != 800 || got.Height != 550 || got.X != int(screen.Work.Right)-800 || got.Y != int(screen.Work.Bottom)-550 {
			t.Errorf("%+v on %+v", got, screen.Work)
		}
	})
}
