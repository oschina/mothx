package desktop

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// chatAvatar 是对话头像的扁平版本：纯色圆角方牌 + 细边框，无渐变、无投影。
// 用户为强调色底"我"标，AI 为画布底品牌蛾标牌。
func chatAvatar(p palette, role string) {
	avatar := ui.Box().Style(s.Width(30), s.Height(30), s.Radius(10), s.Justify(s.Center), s.Align(s.Center), s.Padding(3))
	if role == "user" {
		avatar.Style(s.Background(p.T.Accent))
		avatar.Children(func() {
			ui.Text(T("我")).Style(s.FontSize(11), s.FontWeight(800), s.TextColor(p.T.AccentText))
		})
		return
	}
	plateBg := p.Composer
	if p.Dark {
		plateBg = p.T.Surface
	}
	avatar.Style(s.Background(plateBg))
	avatar.Style(s.BorderWidth(1), s.BorderColor(p.T.Border))
	avatar.Children(func() {
		mothxLogoView(14)
	})
}

func (a *nativeApp) messageRow(p palette, m *chatMessage) {
	switch m.Kind {
	case messageUser:
		// 双方消息收进居中的对话走廊（左右留边界），并按侧分隔：我的消息靠
		// 右（气泡在右、头像在最右），AI 消息在左侧（头像在左）。
		ui.Column().Key(m.ID).Style(s.Width(s.Percent(100)), s.MaxWidth(760), s.Margin(0, s.AutoMargin)).Children(func() {
			ui.Row().Style(s.Justify(s.End), s.Align(s.Start), s.Gap(8)).Children(func() {
				ui.Column().Style(s.MaxWidth(560), s.Padding(9, 13), s.Radius(13), s.Background(p.Bubble)).Children(func() {
					ui.Text(m.Text).Style(s.Font(a.fonts.chatFamily()), s.FontSize(a.fonts.chatSize()), s.LineHeight(1.5)).Selectable()
					a.renderChatImages(p, m.Images, a.userImageMaxWidth())
				})
				chatAvatar(p, "user")
			})
		})
	case messageAssistant:
		ui.Column().Key(m.ID).Style(s.Width(s.Percent(100)), s.MaxWidth(760), s.Margin(0, s.AutoMargin), s.Gap(4)).Children(func() {
			// 助手消息同样居中：头像 + AI 芯片 + 当前模型名，与用户头像位对齐。
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				chatAvatar(p, "assistant")
				ui.Box().Style(s.Padding(1, 6), s.Radius(5), s.Background(p.OkBg)).Children(func() {
					ui.Text("AI").Style(s.FontSize(8.5), s.FontWeight(700), s.TextColor(p.T.Success))
				})
				if a.modelLabel != "" {
					ui.Text(a.modelLabel).Style(s.FontSize(9), s.TextColor(p.T.TextMuted), s.SingleLine(true))
				}
			})
			if m.Text != "" {
				var reply *markdown.ViewElement
				if m.Done {
					reply = markdown.View(m.Text, &a.md)
				} else {
					reply = markdown.Stream(m.liveText(), m.Done, &a.md)
				}
				if a.appBackgroundActive() {
					reply.Style(overImageText(p))
				}
			} else if len(m.Images) == 0 && !m.Done {
				ui.Text(T("正在生成…")).Style(s.FontSize(12), s.TextColor(p.T.TextMuted))
			}
			// Assistant content can carry inline image blocks too; project them
			// below the text instead of leaving the decoded content invisible.
			a.renderChatImages(p, m.Images, a.assistantImageMaxWidth(520, 0))
			if m.Done && m.Text != "" {
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					copyButton(p, m.Text)
					if m.PlanVersion != "" && a.featureEnabled("planningActions") && len(a.messages) > 0 && a.messages[len(a.messages)-1] == m && !a.running {
						for _, action := range []struct{ label, command string }{
							{T("执行计划"), "/plan execute " + m.PlanVersion},
							{T("继续讨论"), "/plan continue"},
							{T("结束规划"), "/plan end"},
						} {
							ui.Button(action.label).Key(m.ID + action.command).Disabled(a.draft != "" || len(a.attachments) != 0).OnClick(func() {
								if a.running || a.draft != "" || len(a.attachments) != 0 || a.conn != connReady {
									return
								}
								a.draft = action.command
								a.send()
							})
						}
					}
				})
			}
		})
	case messageThought:
		ui.Column().Key(m.ID).Style(s.Width(s.Percent(100)), s.MaxWidth(780), s.Margin(0, s.AutoMargin), s.Gap(3)).Children(func() {
			b := ui.ButtonBase().Key("thought:"+m.ID).Style(s.Padding(1, 0), s.Radius(6), s.Align(s.Center), s.Justify(s.Start), s.Gap(5), s.HitSlopY(2)).KeepFocus()
			b.Children(func() {
				if m.Collapsed {
					ui.Icon(iconChevronRight).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
				} else {
					ui.Icon(iconChevronDown).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
				}
				label := T("已思考")
				if !m.Done {
					label = T("思考中…")
				} else if m.ThoughtDuration > 0 {
					label = fmt.Sprintf("%s · %s", label, formatThoughtDuration(m.ThoughtDuration))
				}
				ui.Text(label).Style(s.FontSize(11.5), s.TextColor(p.T.TextMuted))
			})
			b.Label(T("已思考"))
			b.OnClick(func() {
				m.Collapsed = !m.Collapsed

				a.repaint()
			})
			// Desktop previews the tail of the thought that is still streaming
			// even while collapsed, so reasoning progress stays visible without
			// expanding the full block. Completed thoughts stay compact.
			if m.Collapsed && !m.Done && m.Text != "" {
				ui.Text(m.livePreview).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.SingleLine(true), s.LineHeight(1.3))
			}
			if !m.Collapsed {
				ui.Column().Style(s.Padding(9, 12), s.Radius(10), s.Background(p.Thought), s.BorderWidth(1), s.BorderColor(p.T.Border)).Children(func() {
					a.activityThoughtBody(p, m)
				})
			}
		})
	case messageTool:
		a.toolCard(p, m)
	case messagePlan:
		a.planCard(p, m)
	case messageArtifact:
		b := ui.ButtonBase().Key("artifact:"+m.ID).Style(s.Width(s.Percent(100)), s.Align(s.Center), s.Gap(8), s.Padding(9, 12), s.Radius(10), s.Background(p.Thought), s.BorderWidth(1), s.BorderColor(p.T.Border))
		b.Children(func() {
			icon := iconFile
			if m.ArtifactKind == "image" {
				icon = iconImage
			}
			ui.Icon(icon).Style(s.FontSize(16), s.TextColor(p.T.Accent))
			ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
				label := T("制品")
				if m.ArtifactFromToolCall {
					label = T("制品（来自 publish_artifact 工具调用）")
				}
				ui.Text(label).Style(s.FontSize(10), s.TextColor(p.T.TextMuted))
				ui.Text(m.Filename).Style(s.FontSize(12), s.FontWeight(550), s.SingleLine(true)).
					TooltipTruncated().TooltipAtPointer()
				meta := []string{}
				if m.ArtifactKind != "" {
					meta = append(meta, m.ArtifactKind)
				}
				if m.MediaType != "" {
					meta = append(meta, m.MediaType)
				}
				if m.ArtifactSize > 0 {
					meta = append(meta, humanBytes(int64(m.ArtifactSize)))
				}
				if len(meta) > 0 {
					ui.Text(strings.Join(meta, " · ")).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.SingleLine(true))
				}
			})
			ui.Icon(iconChevronRight).Style(s.FontSize(12), s.TextColor(p.T.TextMuted))
		})
		b.Label(T("打开制品 " + m.Filename))
		b.OnClick(func() {
			a.openArtifactMessage(m)

			a.repaint()
		})
	case messageDecision:
		if d := m.Decision; d != nil {
			if d.viewVersion == nil {
				d.viewVersion = ui.NewSignal(0)
			}
			ui.DynamicOn(d.viewKey, func(int) { a.decisionCard(p, m) })
		}
	case messageSubagent:
		a.subagentCard(p, m)
	case messageStatus:
		ui.Row().Key(m.ID).Style(s.Align(s.Center), s.Gap(6), s.Margin(0, s.AutoMargin)).Children(func() {
			color := p.T.TextMuted
			if !m.Done {
				color = p.T.Accent
			}
			ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(color))
			ui.Text(T(m.Text)).Style(s.FontSize(10.5), s.TextColor(color), s.SingleLine(true))
		})
	case messageError:
		ui.Column().Key(m.ID).Style(s.Width(s.Percent(100)), s.MaxWidth(780), s.Margin(0, s.AutoMargin), s.Radius(10), s.Background(p.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.30)), s.Padding(10, 12), s.Gap(7)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Icon(iconAlert).Style(s.FontSize(14), s.TextColor(p.T.Danger))
				ui.Text(T("运行失败")).Style(s.FontSize(11.5), s.FontWeight(650), s.TextColor(p.T.Danger), s.Grow(1))
				if m.ErrorCode != "" {
					badge(p, m.ErrorCode)
				}
				if m.ErrorRetryable {
					badge(p, "可重试")
				}
			})
			ui.Text(T(m.Text)).Style(s.FontSize(10.5), s.LineHeight(1.4), s.TextColor(p.T.Text)).Selectable()
		})
	default:
		color := p.T.TextMuted
		if strings.HasPrefix(m.Text, "发送失败") || strings.HasPrefix(m.Text, "载入会话失败") {
			color = p.T.Danger
		}
		// messageSystem rows have no dedicated branch; their authored text is
		// translated here so locale switches also apply to history already stored
		// in a.messages (for example the disconnected notice and the run-finished
		// stop-reason line).
		ui.Text(T(m.Text)).Key(m.ID).Style(s.FontSize(11), s.TextColor(color), s.Margin(0, s.AutoMargin)).Selectable()
	}
}

func (a *nativeApp) toolCard(p palette, m *chatMessage) {
	status := m.ToolStatus
	if status == "" {
		status = "pending"
	}
	ui.Column().Key(m.ID).Style(s.Width(s.Percent(100)), s.MaxWidth(780), s.Margin(0, s.AutoMargin), s.Radius(10), s.Background(p.Thought), s.BorderWidth(1), s.BorderColor(p.T.Border)).Children(func() {
		b := ui.ButtonBase().Key("tool:"+m.ToolID).Style(s.Padding(8, 10), s.Gap(8), s.Align(s.Center))
		b.Children(func() {
			icon := iconWrench
			if m.ToolKind == "execute" {
				icon = iconTerminal
			}
			ui.Icon(icon).Style(s.FontSize(14), s.TextColor(p.T.TextMuted))
			ui.Text(m.ToolTitle).Style(s.FontSize(11.5), s.TextColor(p.T.Text), s.SingleLine(true), s.Grow(1)).
				TooltipTruncated().TooltipAtPointer()
			statusPill(p, status)
			if m.ToolText != "" {
				if m.ToolExpanded {
					ui.Icon(iconChevronDown).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
				} else {
					ui.Icon(iconChevronRight).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
				}
			}
		})
		b.Label(m.ToolTitle)
		b.OnClick(func() {
			if m.ToolText != "" {
				m.ToolExpanded = !m.ToolExpanded

			}

			a.repaint()
		})
		if m.ToolExpanded {
			if description := commandDescription(m.ToolInput); m.ToolKind == "execute" && description != "" {
				ui.Text(description).Style(s.FontSize(11.5), s.TextColor(p.T.Text), s.Padding(4, 10, 8, 10)).Selectable()
			}
			if input := prettyToolInput(m.ToolInput); input != "" {
				ui.Box().Style(s.Height(1), s.Background(p.T.Border))
				ui.Text(T("输入")).Style(s.FontSize(9.5), s.FontWeight(600), s.TextColor(p.T.TextMuted), s.Padding(8, 10, 0, 10))
				ui.Text(input).Style(s.Font("monospace"), s.FontSize(10), s.LineHeight(1.4), s.TextColor(p.T.TextMuted), s.Padding(4, 10, 8, 10)).Selectable()
			}
			if m.ToolText != "" {
				ui.Box().Style(s.Height(1), s.Background(p.T.Border))
				if len(m.ToolText) > 1600 {
					ui.ScrollView().Style(s.Height(240), s.Padding(9, 10)).Children(func() {
						ui.Text(truncate(m.ToolText, 20000)).Style(s.Font("monospace"), s.FontSize(10), s.LineHeight(1.4), s.TextColor(p.T.TextMuted)).Selectable()
					})
				} else {
					ui.Text(truncate(m.ToolText, 12000)).Style(s.Font("monospace"), s.FontSize(10), s.LineHeight(1.4), s.TextColor(p.T.TextMuted), s.Padding(9, 10)).Selectable()
				}
			}
			for _, diff := range m.ToolDiffs {
				ui.Box().Style(s.Height(1), s.Background(p.T.Border))
				ui.Text(toolDiffText(diff)).Style(s.Font("monospace"), s.FontSize(10), s.LineHeight(1.4), s.TextColor(p.T.TextMuted), s.Padding(9, 10)).Selectable()
			}
			if len(m.ToolLocations) > 0 {
				ui.Box().Style(s.Height(1), s.Background(p.T.Border))
				ui.Text(strings.Join(m.ToolLocations, "\n")).Style(s.Font("monospace"), s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.Padding(6, 10)).Selectable()
			}
			if len(m.ToolImages) > 0 {
				ui.Box().Style(s.Height(1), s.Background(p.T.Border))
				ui.Column().Style(s.Padding(8, 10)).Children(func() {
					a.renderChatImages(p, m.ToolImages, a.assistantImageMaxWidth(520, 20))
				})
			}
		}
	})
}

// planStepMarker mirrors Desktop's plan step indicator: a filled check for a
// completed step, an accent ring with a dot while running, a danger ring for a
// failed step, and a neutral empty ring otherwise.
func (a *nativeApp) planCard(p palette, m *chatMessage) {
	ui.Column().Key(m.ID).Style(s.Width(s.Percent(100)), s.MaxWidth(780), s.Margin(0, s.AutoMargin), s.Radius(10), s.Background(p.Thought), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Padding(10, 12), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(iconSpark).Style(s.FontSize(13), s.TextColor(p.T.Accent))
			label := m.PlanTitle
			if label == "" {
				label = Tf("执行计划 · %d 步", len(m.Plan))
			}
			ui.Text(label).Style(s.FontSize(11), s.FontWeight(650), s.TextColor(p.T.TextMuted))
		})
		if m.PlanNote != "" {
			ui.Text(m.PlanNote).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.LineHeight(1.35))
		}
		for _, entry := range m.Plan {
			entry := entry
			ui.Row().Style(s.Align(s.Start), s.Gap(7)).Children(func() {
				planStepMarker(p, entry.Status)
				t := ui.Text(entry.Content).Style(s.FontSize(11.5), s.TextColor(p.T.Text), s.Grow(1))
				if entry.Status == "completed" {
					t.Style(s.Strikethrough(true)).Style(s.TextColor(p.T.TextMuted))
				}
			})
		}
	})
}

// chatImageMaxHeight bounds an inline image's thumbnail so a tall portrait
// cannot dominate the transcript.
const chatImageMaxHeight = 260

// boundedImageSize scales w×h into maxW×maxH while preserving its aspect
// ratio. It never upscales: a 16×16 icon stays 16×16 instead of becoming a
// blurry 260×260 block.
func boundedImageSize(w, h, maxW, maxH float32) (displayW, displayH float32) {
	if w <= 0 || h <= 0 {
		return maxW, maxH
	}
	scale := float32(1)
	if maxW > 0 && w > maxW {
		scale = maxW / w
	}
	if maxH > 0 && h*scale > maxH {
		scale = maxH / h
	}
	return w * scale, h * scale
}

// renderChatImages projects bounded inline images carried by canonical content.
// No path scanning or artifact inference happens here.
func (a *nativeApp) renderChatImages(p palette, images []chatImage, maxWidth float32) {
	if len(images) == 0 {
		return
	}
	ui.Row().Style(s.Wrap(true), s.Gap(6), s.Margin(6, 0, 0, 0)).Children(func() {
		for _, image := range images {
			if image.Image == nil {
				continue
			}
			w, h := ui.ImageSize(image.Image)
			if w <= 0 || h <= 0 {
				ui.Image(func() ui.ImageSource { return image.Image }).Fit(ui.Cover).Style(s.Width(maxWidth), s.Height(220), s.Radius(8), s.BorderWidth(1), s.BorderColor(p.T.Border))
				continue
			}
			displayW, displayH := boundedImageSize(w, h, maxWidth, chatImageMaxHeight)
			ui.Image(func() ui.ImageSource { return image.Image }).Fit(ui.Contain).Style(s.Width(displayW), s.Height(displayH), s.Radius(8), s.BorderWidth(1), s.BorderColor(p.T.Border)).Label(T("图片"))
		}
	})
}

// transcriptContentWidth estimates the usable transcript row width from the
// window and the shell's fixed chrome. The plan panel floats above the
// transcript instead of reserving a column, so it never narrows rows. Inline
// images get an explicit size from this estimate instead of a percentage width:
// a virtualized List measures a row before its siblings settle, and a
// percentage width plus AspectRatio can cache a squashed image height from that
// probe pass.
func (a *nativeApp) transcriptContentWidth() float32 {
	c := ui.Current()
	width := c.Size().Peek().Width
	if a.sidebar {
		width -= nativeSidebarWidth
	} else {
		width -= nativeSidebarRailWidth
	}
	// Transcript list horizontal padding and scrollbar/rounding headroom.
	width -= 48 + 12
	if width < 160 {
		width = 160
	}
	return width
}

func (a *nativeApp) userImageMaxWidth() float32 {
	// The user bubble is at most 78% of the row (and 560 DIP), with 13 DIP
	// padding on either side.
	width := min(a.transcriptContentWidth()*0.78, 560) - 26
	return clampWidth(width, 80, 360)
}

func (a *nativeApp) assistantImageMaxWidth(requested, inset float32) float32 {
	avail := min(a.transcriptContentWidth(), 780) - inset
	return clampWidth(min(avail, requested), 80, 0)
}

// clampWidth clamps value into [lower, upper], where a non-positive upper means
// no upper bound.
func clampWidth(value, lower, upper float32) float32 {
	if value < lower {
		value = lower
	}
	if upper > 0 && value > upper {
		value = upper
	}
	return value
}

// formatThoughtDuration renders reasoning time compactly: 0.4s, 12s, or
// 1m 05s. It stays language neutral so the header needs no extra translation.
// thoughtPreview projects the compact tail of a still-streaming thought for
// the collapsed live row, mirroring Desktop's 600-character preview window.
func attachmentDetailLabel(f attachment) string {
	parts := make([]string, 0, 2)
	if f.MimeType != "" {
		parts = append(parts, f.MimeType)
	}
	if f.Size > 0 {
		parts = append(parts, humanBytes(f.Size))
	}
	return strings.Join(parts, " · ")
}

// Keep markdown imported here: the view owns the Markdown options shared by
// every message row.
var _ markdown.Options
