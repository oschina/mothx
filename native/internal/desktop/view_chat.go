package desktop

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// nativeChatHeaderHeight is the chat header's fixed height. The floating plan
// panel anchors just below it.
const nativeChatHeaderHeight float32 = 46

func (a *nativeApp) mainView(p palette) {
	// The home-scope background covers the whole home body — the empty state
	// and the composer — not just the prompt area, so the input box sits on
	// the image exactly like it does over the app-wide background. The layers
	// stay in the tree whenever an image is configured (invisible while
	// inactive) so the header/composer keep their structural identity.
	homeBG := a.homeBackgroundActive() && len(a.messages) == 0
	body := p
	if homeBG {
		body = p.Veiled()
	}
	ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
		if a.home.backgroundImage != nil {
			a.backgroundLayer(homeBG, nativeChatHeaderHeight)
		}
		a.header(p)
		if len(a.messages) == 0 {
			a.emptyState(body)
		} else {
			a.transcript(p)
		}
		a.composer(body)
	})
	a.planFloatingPanel(p)
	a.digestFloatingPanel(p)
}

func (a *nativeApp) header(p palette) {
	ui.Row().Style(s.Height(nativeChatHeaderHeight), s.Padding(0, 16, 0, 16), s.Align(s.Center), s.Gap(10), s.BorderColor(p.T.Border), s.Background(p.T.Background), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		if label := a.currentSessionStatusLabel(); label != "" {
			statusPill(p, label)
		}
		ui.Column().Style(s.Gap(1)).Children(func() {
			ui.Text(a.sessionTitle()).Style(s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true), s.MaxWidth(520))
			if a.currentSession != "" {
				ui.Text(a.workspaceName()).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.SingleLine(true))
			}
		})
		ui.Spacer()
		if plan := a.activePlanMessage(); plan != nil {
			a.planSummaryButton(p, plan)
		}
		if a.worktreeCapable() && a.worktreeBaseDir() != "" {
			iconButton(p, iconBranch, "隔离工作树", 15, a.openWorktreePanel)
		}
		if a.subagentCapable() && a.currentSession != "" && a.loadingSession == "" {
			a.subagentSummaryButton(p)
		}
		if a.mcpCapable() && a.currentSession != "" && a.loadingSession == "" {
			iconButton(p, iconServer, "项目 MCP", 15, a.openProjectMCPPanel)
		}
		if a.currentSession != "" {
			if session, ok := a.sessionByID(a.currentSession); ok {
				a.sessionMenu(p, session, "header")
			}
		}
	})
}

func (a *nativeApp) emptyState(p palette) {
	overImage := a.appBackgroundActive() || a.homeBackgroundActive()
	ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
			if a.conn == connFailed {
				a.connectionError(p)
				return
			}
			if a.home.logoVisible {
				if a.home.logoImage != nil {
					ui.Image(func() ui.ImageSource { return a.home.logoImage }).Fit(ui.Contain).Style(s.Width(58), s.Height(58), s.Radius(14))
				} else {
					mothxLogoView(58)
				}
			}
			title := ui.Row().Style(s.Align(s.Center), s.Gap(9), s.Margin(10, 0, 0, 0))
			if overImage {
				title.Style(overImageText(p))
			}
			title.Children(func() {
				ui.Text("MothX").Style(s.FontSize(26), s.FontWeight(650))
				ui.Text(T(" : Make OSCHINA Tokens Harness eXecution")).Style(s.FontSize(14), s.FontWeight(500), s.TextColor(p.T.TextMuted))
			})
			slogan := ui.Text(T(nativeChineseSlogan)).Style(s.FontSize(12.5), s.LetterSpacing(0.2), s.TextColor(p.T.TextMuted), s.Margin(4, 0, 0, 0))
			if overImage {
				slogan.Style(overImageText(p))
			}
			if slogan := a.homeConnectionSlogan(); slogan != "" {
				hint := ui.Text(slogan).Style(s.FontSize(11.5), s.TextColor(p.T.TextMuted), s.Margin(2, 0, 0, 0))
				if overImage {
					hint.Style(overImageText(p))
				}
			}
			a.homePresetTabs(p)
			preset := homePresetByID(a.home.preset)
			locale := CurrentLocale()
			sub := ui.Text(T(preset.sub(locale))).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.T.Text), s.Margin(10, 0, 0, 0))
			if overImage {
				sub.Style(overImageText(p))
			}
			desc := ui.Text(T(preset.desc(locale))).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.MaxWidth(620), s.LineHeight(1.4), s.Margin(2, 0, 0, 0))
			if overImage {
				desc.Style(overImageText(p))
			}
			a.homePresetPrompts(p, preset)
			if a.workspaceName() != "" {
				ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Margin(12, 0, 0, 0)).Children(func() {
					ui.Icon(iconFolder).Style(s.FontSize(12), s.TextColor(p.T.TextMuted))
					name := ui.Text(a.workspaceName()).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted))
					if overImage {
						name.Style(overImageText(p))
					}
				})
			}
		})
	})
}

func (a *nativeApp) homePresetTabs(p palette) {
	ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Margin(12, 0, 0, 0)).Children(func() {
		for _, preset := range []struct{ ID, Label string }{
			{"working", "办公"},
			{"coding", "代码"},
			{"design", "创作"},
		} {
			preset := preset
			active := a.home.preset == preset.ID
			b := ui.ButtonBase().Key("home-preset:"+preset.ID).Style(s.Height(32), s.Padding(0, 18), s.Radius(15), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Background(p.Chip))
			if active {
				b.Style(s.Background(p.Active)).Style(s.BorderWidth(1), s.BorderColor(p.T.Accent))
			} else {
				b.Style(s.Hover(s.Background(p.Hover)))
			}
			b.Children(func() {
				color := p.T.Text
				if active {
					color = p.T.Accent
				}
				ui.Text(T(preset.Label)).Style(s.FontSize(12), s.FontWeight(550), s.TextColor(color))
			})
			b.Label(T(preset.Label))
			b.OnClick(func() {
				a.home.preset = preset.ID
				a.saveNativePreferences()

				a.repaint()
			})
		}
	})
}

func (a *nativeApp) homePresetPrompts(p palette, preset homePreset) {
	locale := CurrentLocale()
	labels := preset.quick(locale)
	tags := preset.tags(locale)
	prompts := preset.prompts(locale)
	protocol := executionProtocol(locale)
	ui.Row().Style(s.Wrap(true), s.Gap(8), s.MaxWidth(640), s.Justify(s.Center), s.Margin(14, 0, 0, 0)).Children(func() {
		for i, label := range labels {
			i, label := i, label
			tag := ""
			if i < len(tags) {
				tag = tags[i]
			}
			prompt := label
			if i < len(prompts) {
				prompt = prompts[i] + protocol
			}
			b := ui.ButtonBase().Key("home-prompt:"+preset.ID+":"+label).Style(s.Width(206), s.Padding(8, 11), s.Radius(10), s.Justify(s.Start), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Background(p.Chip))
			b.Style(s.Hover(s.Background(p.Hover)), s.BorderWidth(1), s.BorderColor(p.T.Accent))
			b.Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text(strings.ToUpper(tag)).Style(s.FontSize(8.5), s.FontWeight(650), s.LetterSpacing(0.5), s.TextColor(p.T.TextMuted))
					ui.Text(T(label)).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(p.T.Text), s.SingleLine(true))
				})
			})
			b.Label(label)
			b.OnClick(func() {
				a.insertComposerText(prompt)

				a.repaint()
			})
		}
	})
}

func (a *nativeApp) homeConnectionSlogan() string {
	switch a.conn {
	case connReady:
		version := strings.TrimSpace(a.runtimeVersion)
		if version == "" {
			version = a.version()
		}
		if version != "" && version != "unknown" {
			return Tf("已连接 · mothx %s · ACP v1", version)
		}
		return T("已连接 · ACP v1")
	case connStarting:
		return T("正在连接 ACP…")
	case connFailed:
		return a.connErr
	default:
		return T("未连接")
	}
}

func connectionErrorDiagnostics(lines []string) []string {
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if _, ok := parseNativeStartupErrorLine(line); ok {
			continue
		}
		kept = append(kept, line)
	}
	return kept
}

func (a *nativeApp) connectionError(p palette) {
	ui.Column().Style(s.Width(460), s.Padding(18), s.Radius(14), s.Background(p.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(iconAlert).Style(s.FontSize(18), s.TextColor(p.T.Danger))
			ui.Text(T("未连接到 MothX ACP")).Style(s.FontSize(14), s.FontWeight(650))
		})
		if a.connErr != "" {
			ui.Text(T(a.connErr)).Style(s.FontSize(11.5), s.TextColor(p.T.TextMuted)).Selectable()
		}
		if a.connFix != "" {
			ui.Text(T("修复：")+a.connFix).Style(s.FontSize(11), s.TextColor(p.T.Accent), s.LineHeight(1.4)).Selectable()
		}
		if diagnostics := connectionErrorDiagnostics(a.stderr); len(diagnostics) > 0 {
			ui.Text(strings.Join(diagnostics, "\n")).Style(s.Font("monospace"), s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.MaxLines(5)).Selectable()
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			retry := ui.PrimaryButton(T("重试连接")).Key("retry-connection")
			retry.OnClick(func() {
				go a.connect()

				a.repaint()
			})
			openSettings := ui.Button(T("打开设置")).Key("connection-open-settings")
			openSettings.Label(T("打开设置"))
			openSettings.OnClick(func() {
				a.openSettings()

				a.repaint()
			})
		})
	})
}
