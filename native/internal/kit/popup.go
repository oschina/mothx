package kit

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// This file owns the shared presentation of Native's floating surfaces:
// dialogs, floating panels, and drawn context/popover menus. They enter on a
// non-linear spring from slightly larger than their place and leave by
// shrinking directly, and their fill is a backdrop filter rather than an
// opaque color, so what is behind them reads through blurred. Motion and
// surface look are presentation only; they never decide navigation, session,
// or run state.

const (
	// popupEnterScale is how much larger than its place a floating surface
	// starts. The spring settles it down into place, so the opening reads as
	// a non-linear big-to-small motion rather than a linear zoom.
	popupEnterScale float32 = 1.055
	// popupExitScale is where a closing surface shrinks to: directly down,
	// without the spring's overshoot.
	popupExitScale float32 = 0.92
	// popupCloseDuration is how long the direct shrink takes.
	popupCloseDuration = 120 * time.Millisecond
	// popupBackdropBlur is the standard deviation, in DIPs, of the blur of
	// what is painted under a floating surface.
	popupBackdropBlur float32 = 18
	// popupSurfaceAlpha keeps an opaque surface tint translucent enough for
	// the backdrop to read through while text stays legible.
	popupSurfaceAlpha float32 = 0.85
	// dialogVeilAlpha is how dark the static scrim under a modal is. The scrim
	// is painted by its own full-window layer so it can fade while the dialog
	// panel scales, instead of scaling the dimming with the panel.
	dialogVeilAlpha float32 = 0.55
)

var (
	// popupOpenAnimation springs a surface from its Enter pose into place.
	// A small bounce and a fine precision let the scale and opacity travel
	// together; a coarse precision would snap the alpha and read as a cut.
	popupOpenAnimation = ui.Animation{
		Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.16, Precision: 0.01},
	}
)

// PopupTransition is the shared motion of a floating surface: a non-linear
// spring that settles it down from larger than its place, and a short direct
// shrink as it closes. Callers may adjust the returned Enter/Exit poses (for
// example to add a small offset) before passing it to Transition.
func PopupTransition() s.Attr {
	return s.Of(
		s.Enter(s.Opacity(0), s.Scale(popupEnterScale)),
		s.Exit(s.Opacity(0), s.Scale(popupExitScale)),
		ui.Animate(&ui.Transition{
			Animation:    popupOpenAnimation,
			Opacity:      true,
			Position:     true,
			Size:         true,
			Colors:       true,
			Shadow:       true,
			ExitDuration: popupCloseDuration,
			ExitEase:     ui.EaseIn,
		}),
	)
}

// Backdrop is a ui.Material that blurs what is painted under an element and
// lays a translucent tint over the blur, as CSS's backdrop-filter with a
// blur() function does. It is the fill of every floating surface.
type Backdrop struct {
	// Radius is how much what shows through blurs, in DIPs.
	Radius float32
	// Tint colors the blurred surface. Its alpha keeps the text legible
	// over whatever is behind it.
	Tint s.Color
}

// PaintMaterial paints the backdrop filter over box, rounded by radii.
func (b Backdrop) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	glass.Blur{Radius: b.Radius}.PaintMaterial(p, box, radii)
	if b.Tint.A > 0 {
		p.FillRadii(box, radii, b.Tint)
	}
}

// String describes the material, as the inspector shows it.
func (b Backdrop) String() string {
	return fmt.Sprintf("backdrop-filter(blur(%g))", b.Radius)
}

// PopupSurface is the backdrop-filter fill of a floating surface. An opaque
// tint is made translucent by popupSurfaceAlpha; an already translucent tint
// is kept, and no tint falls back to the theme background.
func PopupSurface(tint s.Color) ui.Material {
	if tint.A == 0 {
		tint = s.Palette.Background
	}
	if tint.A >= 255 {
		tint = tint.Alpha(popupSurfaceAlpha)
	}
	return Backdrop{Radius: popupBackdropBlur, Tint: tint}
}

// MenuPanel styles a drawn popover menu (PopoverMenuButtonOptions.Panel) as a
// floating surface: a backdrop filter, the shared popup motion, and an origin
// on the anchor it unfolded from. Every menu panel and submenu panel goes
// through it.
func MenuPanelAttr() s.Attr { return PopupTransition() }

func MenuPanel() func(panel ui.Element) {
	return func(panel ui.Element) {
		panel.Material(PopupSurface(s.Color{}))
		panel.Style(PopupTransition())
	}
}

// Dialog applies the shared surface style and forwards Escape and backdrop
// dismissal to the owner so it can clear its dialog state.
func Dialog(key string, open *bool, onDismiss func(), fn func(backdrop, panel ui.Element)) {
	sig := ui.NewSignal(*open)
	ui.Watch(sig.Get, func(value, previous bool) {
		if previous && !value {
			*open = false
			onDismiss()
			Repaint()
		}
	})
	ui.DialogBase(sig, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Origin(0.5, 0.5), PopupTransition())
		panel.Key(key)
		fn(backdrop, panel)
		backdrop.Style(s.Background(s.Color{}))
		panel.Material(PopupSurface(s.Color{}))
	})
}
