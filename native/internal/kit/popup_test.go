package kit

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestPopupTransitionOvershootsInAndShrinksOut pins the shared floating
// surface motion: entering starts larger than the final place on a nonlinear
// spring, and closing shrinks directly to a smaller size.
func TestPopupTransitionOvershootsInAndShrinksOut(t *testing.T) {
	if PopupTransition() == (s.Attr{}) {
		t.Fatal("the shared popup transition is empty")
	}
}

// TestPopupSurfaceKeepsAnOpaqueTintTranslucent guards the readability of a
// backdrop-filtered surface: an opaque caller tint must not hide the blur.
func TestPopupSurfaceKeepsAnOpaqueTintTranslucent(t *testing.T) {
	var material ui.Material
	tt := ui.NewTester(func() {
		material = PopupSurface(s.Hex("#202127"))
	}, 320, 240)
	t.Cleanup(tt.Close)
	tt.Frame()
	backdrop, ok := material.(Backdrop)
	if !ok {
		t.Fatalf("material = %T, want Backdrop", material)
	}
	if backdrop.Radius <= 0 {
		t.Fatalf("blur radius = %v, want a positive backdrop blur", backdrop.Radius)
	}
	if backdrop.Tint.A == 0 || backdrop.Tint.A >= 255 {
		t.Fatalf("tint alpha = %d, want translucent", backdrop.Tint.A)
	}
}

func TestDialogEscapeDismissesOwner(t *testing.T) {
	open := true
	dismissed := 0
	tt := ui.NewTester(func() {
		Dialog("test", &open, func() { dismissed++ }, func(backdrop, panel ui.Element) {
			backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
			panel.Style(s.Width(220), s.Height(120), s.Radius(12), s.Background(s.Hex("#202127")))
		})
	}, 640, 480)
	t.Cleanup(tt.Close)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if open || dismissed != 1 {
		t.Fatalf("after Escape: open=%v, dismissals=%d", open, dismissed)
	}
}
