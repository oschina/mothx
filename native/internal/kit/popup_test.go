package kit

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPopupTransitionOvershootsInAndShrinksOut pins the shared floating
// surface motion: entering starts larger than the final place on a nonlinear
// spring, and closing shrinks directly to a smaller size.
func TestPopupTransitionOvershootsInAndShrinksOut(t *testing.T) {
	tr := PopupTransition()
	if tr.Animation == nil || tr.Animation.Duration != 0 || tr.Animation.Spring.Duration == 0 {
		t.Fatal("the opening must use a non-linear spring, not a linear duration")
	}
	if tr.Enter == nil || tr.Enter.Scale <= 1 {
		t.Fatalf("enter scale = %v, want larger than 1", motionScale(tr.Enter))
	}
	if tr.Exit == nil || tr.Exit.Scale >= 1 {
		t.Fatalf("exit scale = %v, want smaller than 1", motionScale(tr.Exit))
	}
	if tr.ExitDuration <= 0 || tr.ExitEase == nil {
		t.Fatal("the closing shrink must have its own duration and easing")
	}
}

func motionScale(m *ui.Motion) float32 {
	if m == nil {
		return 0
	}
	return m.Scale
}

// TestPopupSurfaceKeepsAnOpaqueTintTranslucent guards the readability of a
// backdrop-filtered surface: an opaque caller tint must not hide the blur.
func TestPopupSurfaceKeepsAnOpaqueTintTranslucent(t *testing.T) {
	var material ui.Material
	tt := ui.NewTester(func(c *ui.Context) {
		material = PopupSurface(c, ui.Hex("#202127"))
	}, 320, 240)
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

// TestDialogSpringsInAndShrinksAway proves the dialog helper actually links
// the shared transition: opening asks for animation frames, it settles, and
// closing asks for more before the panel is gone.
func TestDialogSpringsInAndShrinksAway(t *testing.T) {
	open := false
	tt := ui.NewTester(func(c *ui.Context) {
		Dialog(c, "test", &open, func(backdrop, panel ui.Element) {
			backdrop.Background(ui.RGBA(0, 0, 0, 0.55))
			panel.Width(220).Height(120).Radius(12).Background(ui.Hex("#202127"))
		})
	}, 640, 480)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("a closed dialog animated")
	}

	open = true
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("opening the dialog asked for no animation frame")
	}
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("the dialog kept asking for frames after it settled")
	}

	open = false
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("closing the dialog asked for no shrink animation")
	}
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Fatal("the closing dialog kept asking for frames")
	}
}
