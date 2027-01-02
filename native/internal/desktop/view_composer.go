package desktop

import (
	"github.com/oschina/mothx/native/internal/kit"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) composer(p palette) {
	ui.Column().Style(s.Padding(0, 24, 16, 24)).Children(func() {
		ui.Column().Style(s.MaxWidth(820), s.Width(s.Percent(100)), s.Margin(0, s.AutoMargin), s.Gap(7)).Children(func() {
			if len(a.attachments) > 0 {
				ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
					for i, f := range a.attachments {
						i, f := i, f
						ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(4, 8), s.Radius(7), s.Background(p.Chip), s.BorderWidth(1), s.BorderColor(p.T.Border)).Children(func() {
							if f.Preview != nil {
								ui.Image(func() ui.ImageSource { return f.Preview }).Fit(ui.Cover).Style(s.Width(30), s.Height(30), s.Radius(5))
							} else {
								ui.Icon(iconPaperclip).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
							}
							ui.Column().Style(s.Gap(1)).Children(func() {
								label := f.Name
								if f.Embedded {
									label += T("（内嵌）")
								}
								ui.Text(label).Style(s.FontSize(10.5), s.TextColor(p.T.Text), s.SingleLine(true), s.MaxWidth(180)).
									TooltipTruncated().TooltipAtPointer()
								details := attachmentDetailLabel(f)
								if details != "" {
									ui.Text(details).Style(s.FontSize(8.5), s.TextColor(p.T.TextMuted), s.SingleLine(true))
								}
							})
							iconButton(p, iconX, "移除附件", 10, func() { a.removeAttachment(i) })
						})
					}
				})
			}
			box := ui.Column().Style(s.Padding(10, 10, 8, 10), s.Radius(15), s.Background(p.Composer), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(2))
			if !a.dark {
				box.Style(s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 22, Spread: 0, Color: s.RGBA(20, 24, 40, 0.06)}))
			}
			// Keep drag feedback local so the draft and drop target stay mounted.
			fileHover := ui.NewSignal(false)
			box.OnFileDragHover(fileHover.Set).Style(s.When(fileHover, s.BorderColor(p.T.Accent)))
			box.Children(func() {
				box.OnFileDrop(func(files []string) {
					if len(files) > 0 {
						a.addAttachmentPaths(files)
						a.repaint()
					}
				})
				draftReady := ui.NewSignal(strings.TrimSpace(a.draft) != "")
				in := kit.StringArea(&a.draft)
				in.OnChange(func() { draftReady.Set(strings.TrimSpace(a.draft) != "") })
				in.Placeholder(T("描述你想要构建的内容，/ 调用指令，@ 文件或对话"))
				in.Lines(1, 8)
				in.Style(s.Font(a.fonts.chatFamily()), s.FontSize(a.fonts.chatSize()))
				in.OnPaste(func(text string) bool {
					if strings.TrimSpace(text) != "" {
						return false
					}
					return a.attachClipboardImage()
				})
				in.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyTab && k.Mods == 0 && a.featureEnabled("sessionEndless") && strings.HasPrefix(k.Text(), "/e") && strings.HasPrefix("/endless", k.Text()) {
						a.draft = "/endless "
						k.SetText(a.draft)
						return true
					}
					if k.Key == ui.KeyEnter && k.Mods == 0 {
						text := strings.TrimSpace(k.Text())
						if text == "" && len(a.attachments) == 0 {
							return true
						}
						if a.running {
							return true
						}
						a.draft = k.Text()
						a.send()
						if a.draft == "" {
							k.SetText("")
						}
						a.repaint()
						return true
					}
					return false
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Padding(2, 0, 0, 0)).Children(func() {
					a.attachmentMenu(p)
					a.capabilitiesMenu(p)
					a.modeMenu(p)
					if a.featureEnabled("sessionEndless") {
						label := T("开启主 Agent 无限轮数")
						button := ui.Button("∞").Key("endless").Style(composerButtonStyle(p)...)
						if a.endlessEnabled() {
							label = T("关闭主 Agent 无限轮数")
							button.Style(s.Background(p.T.Accent), s.TextColor(p.T.Background))
						}
						button.Label(label).Tooltip(label + " · /endless").Disabled(a.running || a.creatingSession || a.endlessPending)
						button.OnClick(func() {
							a.setConfigOption("endless", strconv.FormatBool(!a.endlessEnabled()))
							a.repaint()
						})
					}
					// The workspace picker projects the shell's recent-directory
					// history (Desktop's desktop-store convenience) plus the native
					// picker. Selection semantics stay in applyWorkspaceChoice.
					workspaceBtn := ui.PopoverMenuButton(a.workspaceLabel(), func(m *ui.Menu) {
						m.Item(T("选择目录") + "…").ID("workspace:choose").OnClick(func() {
							a.chooseWorkspace()

							a.repaint()
						})
						if len(a.recentWorkspaces) > 0 {
							m.Separator()
							for _, entry := range a.recentWorkspaces {
								entry := entry
								m.Item(entry).ID("workspace:recent:" + entry).OnClick(func() {
									a.applyWorkspaceChoice(entry)

									a.repaint()
								})
							}
						}
					}, composerMenuOptions()...).Key("workspace-picker").
						Style(composerButtonStyle(p)...).Disabled(a.creatingSession)
					workspaceBtn.Tooltip(T("已打开会话时修改会话工作目录；否则选择下一个新会话目录"))
					ui.Spacer()
					a.expertMenu(p)
					a.modelMenu(p)
					ui.DynamicOn(draftReady.Get, func(ready bool) { a.sendButton(p, ready) })
				})
				ui.Show(fileHover, func() {
					ui.Row().IgnoreInput(true).Style(
						s.Position(s.Absolute), s.Insets(1), s.Radius(14), s.Background(p.Composer.Alpha(0.95)),
						s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
					).Children(func() {
						ui.Icon(iconPaperclip).Style(s.FontSize(15), s.TextColor(p.T.Accent))
						ui.Text(T("松开以添加附件")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.T.Text))
					})
				})
			})
			cacheLabel, cacheDetail := a.usageCacheSummary()
			hasTokens := a.usageUsed > 0
			speed := ui.NewSignal(a.usageSpeedLabel())
			a.streamSpeed = speed
			ui.OnCleanup(func() {
				if a.streamSpeed == speed {
					a.streamSpeed = nil
				}
			})
			// The footer keeps the hint and the usage summary on one line: run
			// status wins, a fresh empty new session shows the send hint, and the
			// right side carries tokens, prompt cache, and current output speed.
			ui.Row().Style(s.Align(s.Center), s.Padding(0, 3)).Children(func() {
				if hint := a.composerStatusHint(); hint != "" {
					ui.Text(T(hint)).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.SingleLine(true), s.Grow(1))
				} else {
					ui.Spacer()
				}
				if hasTokens {
					tokens := ui.Textf("%s tokens", humanCount(a.usageUsed)).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted))
					// The header used to spell out the context limit and price; they now
					// live on the compact usage text instead of taking permanent room.
					if detail := a.usageLabel(); detail != "" {
						tokens.Tooltip(detail)
					}
				}
				if cacheLabel != "" {
					if hasTokens {
						ui.Text("·").Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.Margin(0, 4, 0, 4))
					}
					cache := ui.Text(cacheLabel).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted))
					if cacheDetail != "" {
						cache.Tooltip(cacheDetail)
					}
				}
				ui.DynamicOn(speed.Get, func(speedLabel string) {
					if speedLabel == "" {
						return
					}
					if hasTokens || cacheLabel != "" {
						ui.Text("·").Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.Margin(0, 4, 0, 4))
					}
					ui.Text(speedLabel).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted))
				})
			})
		})
	})
}

// composerStatusHint is the hint on the footer line under the input box. A
// live run status always wins, and a fresh new-session draft that is still
// empty and has not started executing shows the send hint instead. Any other
// idle shell keeps the hint absent so the footer stays quiet beside the usage
// summary.
func (a *nativeApp) composerStatusHint() string {
	if a.status != "" {
		return a.status
	}
	if line := a.esmSummaryLine(); line != "" {
		return line
	}
	if a.currentSession != "" || a.running || a.creatingSession || len(a.messages) > 0 {
		return ""
	}
	if strings.TrimSpace(a.draft) != "" || len(a.attachments) > 0 {
		return ""
	}
	return "Enter 发送 · Shift + Enter 换行"
}

func (a *nativeApp) sendButton(p palette, ready bool) {
	if a.running {
		b := ui.ButtonBase().Key("stop").Style(s.Width(30), s.Height(30), s.Radius(999), s.Justify(s.Center), s.Align(s.Center), s.Background(p.T.Text))
		b.Style(s.Hover(s.Background(p.T.TextMuted)))
		b.Children(func() {
			ui.Icon(iconStop).Style(s.FontSize(13), s.TextColor(p.T.Background))
		})
		b.Label(T("停止")).Tooltip(T("停止生成"))
		b.OnClick(func() {
			a.stop()

			a.repaint()
		})
		return
	}
	empty := (!ready && len(a.attachments) == 0) || a.conn != connReady || a.endlessPending
	b := ui.ButtonBase().Key("send").Style(s.Width(30), s.Height(30), s.Radius(999), s.Justify(s.Center), s.Align(s.Center), s.Background(p.T.Accent)).Disabled(empty)
	b.Style(s.Hover(s.Background(p.T.AccentHover)))
	b.Children(func() {
		ui.Icon(iconArrowUp).Style(s.FontSize(15), s.TextColor(p.T.AccentText))
	})
	b.Label(T("发送")).Tooltip(T("发送消息"))
	b.OnClick(func() {
		if !empty {
			a.send()

		}

		a.repaint()
	})
}
