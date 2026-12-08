package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// settingsLivePreview is a miniature app chrome rendered from the live palette,
	// so theme choices repaint it on the next frame without any save round-trip.
)

func (a *nativeApp) settingsLivePreview(p palette) {
	ui.Column().Style(s.Width(150), s.Gap(6)).Children(func() {
		ui.Column().Style(s.Radius(10), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Background(p.T.Background), s.Overflow(s.ClipY)).Children(func() {
			ui.Row().Style(s.Height(16), s.Padding(0, 6), s.Align(s.Center), s.Gap(3), s.Background(p.Sidebar)).Children(func() {
				for i := 0; i < 3; i++ {
					ui.Box().Style(s.Width(4), s.Height(4), s.Radius(2), s.Background(p.T.TextMuted.Alpha(0.5)))
				}
			})
			ui.Row().Style(s.Height(96)).Children(func() {
				ui.Column().Style(s.Width(34), s.Height(s.Fill), s.Background(p.Sidebar), s.Padding(6, 5), s.Gap(4)).Children(func() {
					for i := 0; i < 3; i++ {
						bg := p.Chip
						if i == 0 {
							bg = p.Active
						}
						ui.Box().Style(s.Height(5), s.Radius(2), s.Background(bg))
					}
				})
				ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Padding(6), s.Gap(5)).Children(func() {
					ui.Box().Style(s.Height(14), s.Radius(6), s.Background(p.Bubble))
					ui.Box().Style(s.Height(20), s.Radius(6), s.Background(p.Active))
					ui.Box().Style(s.Height(12), s.Radius(6), s.Background(p.Composer), s.BorderWidth(1), s.BorderColor(p.T.Border))
				})
			})
		})
	})
}
