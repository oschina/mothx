package channels

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// RuntimeCard renders the live shared channel runtime projection. It is only
// shown when manageChannelRuntime is advertised; status reads never start the
// service, and start/stop/apply are explicit buttons.
func (p *Panel) RuntimeCard(h Host, pal kit.Palette) {
	if !p.RuntimeCapable(h) {
		return
	}
	kit.SettingsCard(pal, "消息通道服务", "管理消息通道连接，关闭应用后服务停止。", func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			busy := p.RuntimeLoading || p.RuntimeAction != ""
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(i18n.T("运行状态")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
				if p.RuntimeStatus.Running {
					kit.StatusPill(pal, "running")
				} else {
					kit.Badge(pal, "未运行")
				}
				if p.RuntimeAction != "" {
					kit.StatusPill(pal, "running")
					ui.Text(RuntimeActionLabel(p.RuntimeAction)).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
				} else if p.RuntimeLoading {
					kit.StatusPill(pal, "running")
					ui.Text(i18n.T("正在读取消息通道运行状态…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
				}
				ui.Text("").Style(s.Grow(1))
				refreshLabel := i18n.T("刷新状态")
				refresh := kit.PillButtonE(pal, "channels-runtime-refresh", refreshLabel)
				refresh.Label(refreshLabel)
				refresh.Disabled(busy)
				refresh.OnClick(func() {
					if !busy {
						p.StartRuntimeLoad(h)

					}
					kit.Repaint()
				})
			})

			if p.RuntimeErr != "" {
				ui.Text(i18n.T(p.RuntimeErr)).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger)).Selectable()
			}
			if p.RuntimeNotice != "" {
				ui.Text(i18n.T(p.RuntimeNotice)).Style(s.FontSize(10.5), s.TextColor(pal.T.Success)).Selectable()
			}

			if p.RuntimeLoaded {
				if len(p.RuntimeStatus.Channels) == 0 {
					ui.Text(i18n.T("运行时未返回通道状态。")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.Padding(6, 2))
				}
				for _, channel := range p.RuntimeStatus.Channels {
					p.runtimeChannelRow(pal, channel)
				}
			}

			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				startLabel := i18n.T("启动服务")
				start := kit.DarkButtonE(pal, "channels-runtime-start", startLabel)
				start.Label(startLabel)
				start.Disabled(busy)
				start.OnClick(func() {
					if !busy {
						p.StartRuntime(h)

					}
					kit.Repaint()
				})

				stopLabel := i18n.T("停止服务")
				stop := kit.PillButtonE(pal, "channels-runtime-stop", stopLabel)
				stop.Label(stopLabel)
				stop.Disabled(busy)
				stop.OnClick(func() {
					if !busy {
						p.StopRuntime(h)

					}
					kit.Repaint()
				})

				applyLabel := i18n.T("应用已保存配置")
				apply := kit.PillButtonE(pal, "channels-runtime-apply", applyLabel)
				apply.Label(applyLabel)
				apply.Disabled(busy)
				apply.OnClick(func() {
					if !busy {
						p.ApplyRuntime(h)

					}
					kit.Repaint()
				})
			})
		})
	})
}

func (p *Panel) runtimeChannelRow(pal kit.Palette, channel RuntimeChannel) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(6, 8), s.Radius(8), s.Background(kit.FieldTint(pal))).Children(func() {
		ui.Text(RuntimeChannelLabel(channel.Name)).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(pal.T.Text), s.Grow(1), s.SingleLine(true))
		if channel.Enabled {
			kit.Badge(pal, "已启用")
		} else {
			kit.Badge(pal, "未启用")
		}
		if channel.Connected {
			kit.Badge(pal, "已连接")
		} else {
			kit.Badge(pal, "未连接")
		}
	})
}

// loginControls renders the QR login session for WeChat or QQ inside that
// channel's config card. Refreshing the scan result is an explicit button, not
// an implicit client timer.
func (p *Panel) loginControls(h Host, pal kit.Palette, platform string) {
	if !p.RuntimeCapable(h) {
		return
	}
	state := p.loginState(platform)
	if state == nil {
		return
	}
	busy := state.Action != ""
	ui.Column().Style(s.Gap(6), s.Padding(8, 10), s.Radius(9), s.Background(kit.FieldTint(pal)), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(i18n.T("扫码登录")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
			if state.State != "" {
				kit.Badge(pal, LoginStateLabel(state.State))
			}
			if state.Action != "" {
				kit.StatusPill(pal, "running")
				if label := LoginActionLabel(state.Action); label != "" {
					ui.Text(label).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
				}
			}
			ui.Text("").Style(s.Grow(1))
		})

		if state.State == "pending" && state.QRImage == nil {
			ui.Text(i18n.T("等待二维码…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
		}
		if state.QRImage != nil {
			image := state.QRImage
			ui.Row().Style(s.Justify(s.Center)).Children(func() {
				ui.Image(func() ui.ImageSource { return image }).Fit(ui.Contain).
					Style(s.Width(180), s.Height(180), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).
					Label(i18n.T("登录二维码"))
			})
		}
		if state.Message != "" {
			ui.Text(i18n.T(state.Message)).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4)).Selectable()
		}
		if state.Err != "" {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Icon(icons.IconAlert).Style(s.FontSize(12), s.TextColor(pal.T.Danger))
				ui.Text(i18n.T(state.Err)).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger), s.Grow(1), s.LineHeight(1.4)).Selectable()
			})
		}

		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			startLabel := i18n.T("扫码连接")
			start := kit.PillButtonE(pal, "channels-"+platform+"-login-start", startLabel)
			start.Label(startLabel)
			start.Disabled(busy)
			start.OnClick(func() {
				if !busy {
					p.StartLogin(h, platform)

				}
				kit.Repaint()
			})

			refreshLabel := i18n.T("刷新扫码状态")
			refresh := kit.PillButtonE(pal, "channels-"+platform+"-login-refresh", refreshLabel)
			refresh.Label(refreshLabel)
			refresh.Disabled(busy)
			refresh.OnClick(func() {
				if !busy {
					p.RefreshLogin(h, platform)

				}
				kit.Repaint()
			})

			cancelLabel := i18n.T("取消扫码")
			cancel := kit.PillButtonE(pal, "channels-"+platform+"-login-cancel", cancelLabel)
			cancel.Label(cancelLabel)
			cancel.Disabled(busy)
			cancel.OnClick(func() {
				if !busy {
					p.CancelLogin(h, platform)

				}
				kit.Repaint()
			})
		})
	})
}

func LoginActionLabel(action string) string {
	switch action {
	case LoginActionStart:
		return i18n.T("正在请求二维码…")
	case LoginActionStatus:
		return i18n.T("正在刷新扫码状态…")
	case LoginActionCancel:
		return i18n.T("正在取消扫码…")
	default:
		return ""
	}
}
