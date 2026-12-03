package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) composer(c *ui.Context, p palette) {
	ui.Column(c).Padding(0, 24, 16, 24).Children(func() {
		ui.Column(c).MaxWidth(820).WidthPercent(100).Margin(0, ui.Auto).Gap(7).Children(func() {
			if len(a.attachments) > 0 {
				ui.Row(c).Wrap().Gap(6).Children(func() {
					for i, f := range a.attachments {
						i, f := i, f
						ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(4, 8).Radius(7).
							Background(p.Chip).Border(1, p.T.Border).Children(func() {
							if f.Preview != nil {
								ui.Image(c, f.Preview).Size(30, 30).Fit(ui.Cover).Radius(5)
							} else {
								ui.Icon(c, iconPaperclip).FontSize(11).TextColor(p.T.TextMuted)
							}
							ui.Column(c).Gap(1).Children(func() {
								label := f.Name
								if f.Embedded {
									label += T("（内嵌）")
								}
								ui.Text(c, label).FontSize(10.5).TextColor(p.T.Text).SingleLine().MaxWidth(180)
								details := attachmentDetailLabel(f)
								if details != "" {
									ui.Text(c, details).FontSize(8.5).TextColor(p.T.TextMuted).SingleLine()
								}
							})
							iconButton(c, p, iconX, "移除附件", 10, func() { a.removeAttachment(i) })
						})
					}
				})
			}
			box := ui.Column(c).Padding(10, 10, 8, 10).Radius(15).Background(p.Composer).
				Border(1, p.T.Border).Gap(2)
			if !a.dark {
				box.Shadow(0, 6, 22, 0, ui.RGBA(20, 24, 40, 0.06))
			}
			// The composer is the primary drop target for files dragged from
			// another application. Highlighting it while the pointer is over it
			// keeps the intake discoverable; files dropped elsewhere in the
			// window are taken by the window's OnFileDrop listener.
			dropHover := box.FileDragOver()
			if dropHover {
				box.Border(1, p.T.Accent).Background(p.Active)
			}
			box.Children(func() {
				if files := box.DroppedFiles(); len(files) > 0 {
					a.addAttachmentPaths(files)
				}
				in := ui.TextAreaBase(c.Key("composer"), &a.draft).Placeholder(T("描述你想要构建的内容，/ 调用指令，@ 文件或对话")).
					FontSize(12.8).LineHeight(1.45).Lines(1, 8).Padding(2, 4)
				in.OnPaste(func(text string) bool {
					if strings.TrimSpace(text) != "" {
						return false
					}
					return a.attachClipboardImage()
				})
				in.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEnter && k.Mods == 0 {
						text := strings.TrimSpace(k.Text())
						if text == "" && len(a.attachments) == 0 {
							return true
						}
						if a.running {
							return true
						}
						k.SetText("")
						a.draft = text
						a.send()
						return true
					}
					return false
				})
				ui.Row(c).AlignItems(ui.Center).Gap(4).Padding(2, 0, 0, 0).Children(func() {
					a.attachmentMenu(c, p)
					a.capabilitiesMenu(c, p)
					a.modeMenu(c, p)
					// The workspace picker projects the shell's recent-directory
					// history (Desktop's desktop-store convenience) plus the native
					// picker. Selection semantics stay in applyWorkspaceChoice.
					workspaceBtn := ui.PopoverMenuButton(c.Key("workspace-picker"), a.workspaceLabel(), func(m *ui.Menu) {
						if m.Item(T("选择目录") + "…").ID("workspace:choose").Chosen() {
							a.chooseWorkspace()
						}
						if len(a.recentWorkspaces) > 0 {
							m.Separator()
							for _, entry := range a.recentWorkspaces {
								entry := entry
								if m.Item(entry).ID("workspace:recent:" + entry).Chosen() {
									a.applyWorkspaceChoice(entry)
								}
							}
						}
					}, composerMenuOptions(c)...).FontSize(10.5).TextColor(p.T.TextMuted).Padding(4, 6).Radius(7).Disabled(a.creatingSession)
					workspaceBtn.Tooltip(T("已打开会话时修改会话工作目录；否则选择下一个新会话目录"))
					ui.Spacer(c)
					a.expertMenu(c, p)
					a.modelMenu(c, p)
					a.sendButton(c, p)
				})
			})
			cacheLabel, cacheDetail := a.usageCacheSummary()
			hasTokens := a.usageUsed > 0
			speedLabel := a.usageSpeedLabel()
			// The footer keeps the hint and the usage summary on one line: run
			// status wins, a fresh empty new session shows the send hint, and the
			// right side carries tokens, prompt cache, and current output speed.
			ui.Row(c).AlignItems(ui.Center).Padding(0, 3).Children(func() {
				if dropHover {
					ui.Text(c, T("松开以添加附件")).FontSize(9.8).TextColor(p.T.Accent).SingleLine().Grow(1)
				} else if hint := a.composerStatusHint(); hint != "" {
					ui.Text(c, T(hint)).FontSize(9.5).TextColor(p.T.TextMuted).SingleLine().Grow(1)
				} else {
					ui.Spacer(c)
				}
				if hasTokens {
					tokens := ui.Textf(c, "%s tokens", humanCount(a.usageUsed)).FontSize(9.5).TextColor(p.T.TextMuted)
					// The header used to spell out the context limit and price; they now
					// live on the compact usage text instead of taking permanent room.
					if detail := a.usageLabel(); detail != "" {
						tokens.Tooltip(detail)
					}
				}
				if cacheLabel != "" {
					if hasTokens {
						ui.Text(c, "·").FontSize(9.5).TextColor(p.T.TextMuted).Margin(0, 4, 0, 4)
					}
					cache := ui.Text(c, cacheLabel).FontSize(9.5).TextColor(p.T.TextMuted)
					if cacheDetail != "" {
						cache.Tooltip(cacheDetail)
					}
				}
				if speedLabel != "" {
					if hasTokens || cacheLabel != "" {
						ui.Text(c, "·").FontSize(9.5).TextColor(p.T.TextMuted).Margin(0, 4, 0, 4)
					}
					ui.Text(c, speedLabel).FontSize(9.5).TextColor(p.T.TextMuted)
				}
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
	if a.currentSession != "" || a.running || a.creatingSession || len(a.messages) > 0 {
		return ""
	}
	if strings.TrimSpace(a.draft) != "" || len(a.attachments) > 0 {
		return ""
	}
	return "Enter 发送 · Shift + Enter 换行"
}

func (a *nativeApp) sendButton(c *ui.Context, p palette) {
	if a.running {
		b := ui.ButtonBase(c.Key("stop")).Size(30, 30).Radius(999).Justify(ui.Center).AlignItems(ui.Center).
			Background(p.T.Text)
		if b.Hovered() {
			b.Background(p.T.TextMuted)
		}
		b.Children(func() {
			ui.Icon(c, iconStop).FontSize(13).TextColor(p.T.Background)
		})
		b.Label(T("停止")).Tooltip(T("停止生成"))
		if b.Clicked() {
			a.stop()
		}
		return
	}
	empty := (strings.TrimSpace(a.draft) == "" && len(a.attachments) == 0) || a.conn != connReady
	b := ui.ButtonBase(c.Key("send")).Size(30, 30).Radius(999).Justify(ui.Center).AlignItems(ui.Center).
		Background(p.T.Accent).Disabled(empty)
	if b.Hovered() && !empty {
		b.Background(p.T.AccentHover)
	}
	b.Children(func() {
		ui.Icon(c, iconArrowUp).FontSize(15).TextColor(p.T.AccentText)
	})
	b.Label(T("发送")).Tooltip(T("发送消息"))
	if b.Clicked() && !empty {
		a.send()
	}
}
