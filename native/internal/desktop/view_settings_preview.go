package desktop

import "github.com/egoist/mygo/ui"

// settingsLivePreview is a miniature app chrome rendered from the live palette,
// so theme choices repaint it on the next frame without any save round-trip.
func (a *nativeApp) settingsLivePreview(c *ui.Context, p palette) {
	ui.Column(c).Width(150).Gap(6).Children(func() {
		ui.Column(c).Radius(10).Border(1, p.T.Border).Background(p.T.Background).ClipY().Children(func() {
			ui.Row(c).Height(16).Padding(0, 6).AlignItems(ui.Center).Gap(3).Background(p.Sidebar).Children(func() {
				for i := 0; i < 3; i++ {
					ui.Box(c).Width(4).Height(4).Radius(2).Background(p.T.TextMuted.Alpha(0.5))
				}
			})
			ui.Row(c).Height(96).Children(func() {
				ui.Column(c).Width(34).FillHeight().Background(p.Sidebar).Padding(6, 5).Gap(4).Children(func() {
					for i := 0; i < 3; i++ {
						bg := p.Chip
						if i == 0 {
							bg = p.Active
						}
						ui.Box(c).Height(5).Radius(2).Background(bg)
					}
				})
				ui.Column(c).Grow(1).FillHeight().Padding(6).Gap(5).Children(func() {
					ui.Box(c).Height(14).Radius(6).Background(p.Bubble)
					ui.Box(c).Height(20).Radius(6).Background(p.Active)
					ui.Box(c).Height(12).Radius(6).Background(p.Composer).Border(1, p.T.Border)
				})
			})
		})
	})
}
