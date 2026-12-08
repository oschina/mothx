package experts

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// 主角团页面的精巧交互常量：作用范围指示块的弹簧滑动，以及切换时目录块的
// 交叉淡入。运动只服务呈现，不影响任何 Scope/目录语义。
var (
	expertScopeSlide = ui.Animation{
		Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0, Precision: 0.5},
	}
	expertScopeFade = ui.Animation{
		Duration: 160 * time.Millisecond,
		Ease:     ui.EaseInOut,
	}
	expertScopeTransition = s.Of(
		s.Enter(s.Opacity(0)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{Animation: expertScopeFade, Opacity: true}),
	)
)

// View renders the Native expert-team manager inside the
// Settings View. Every fact comes from the ACP experts projection: bundles are
// resolved and persisted by the Runtime, builtins are read-only, and the
// project layer is bound to the selected workspace.
func (p *Panel) View(h Host, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(pal, "主角团", "当前运行时未公开团队管理能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageExperts；当前版本不会显示或调用占位表单。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}

	p.header(h, pal)
	p.overviewCards(h, pal)
	p.scopeCard(h, pal)

	if p.Loading && !p.Loaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取团队目录…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
		})
		return
	}
	if p.Err != "" {
		p.errCard(h, pal, p.Err)
		if !p.Loaded {
			return
		}
	}
	if p.Status != "" {
		p.statusBanner(pal)
	}
	if p.Loading && p.Loaded {
		ui.Text(i18n.T("正在刷新团队目录…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	if p.Draft != nil {
		p.editorCard(h, pal)
	}
	// 以作用范围为键交叉淡入：切换全局/项目时旧目录淡出、新目录淡入，
	// 让"级别 tab"的点击有一个可感知的层级过渡。
	ui.Column().Key("experts-catalog:" + p.Scope).Style(expertScopeTransition).Children(func() {
		p.catalogCard(h, pal)
	})
}

func (p *Panel) header(h Host, pal kit.Palette) {
	busy := p.Saving || p.LoadingBundle || p.Deleting
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Icon(icons.IconUsers).Style(s.FontSize(18), s.TextColor(pal.T.Accent))
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(i18n.T("主角团")).Style(s.FontSize(13), s.FontWeight(650), s.TextColor(pal.T.Text))
			ui.Text(i18n.T("创建、编辑或删除全局/项目级主角团；内置团队只读。")).
				Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
		})
		// 头部主 CTA 用更大的墨色胶囊（34 高、带 + 图标），与行内 26 高小胶囊
		// 形成尺寸层级——"按钮不一样的烟火"，重点操作更大更醒目。
		add := expertsPrimaryButton(pal, "experts-add", "新建主角团")
		add.Tooltip(i18n.T("在当前作用范围创建团队包"))
		add.Disabled(busy)
		add.OnClick(func() {
			if !busy {
				p.StartNew(h)

			}

			kit.Repaint()
		})
	})
}

// expertsPrimaryButton 是头部主操作：大号墨色胶囊 + 图标，悬停上浮投影。
func expertsPrimaryButton(pal kit.Palette, key, label string) ui.Element {
	b := ui.ButtonBase().Key(key).Style(s.Height(34), s.Padding(0, 16), s.Radius(9), s.Gap(6), s.Background(pal.T.Text), s.Align(s.Center), s.Justify(s.Center))
	b.Style(s.Hover(s.Background(pal.T.Text.Alpha(0.85))))
	b.Children(func() {
		ui.Icon(icons.IconPlus).Style(s.FontSize(13), s.TextColor(pal.T.Background))
		ui.Text(i18n.T(label)).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Background))
	})
	return b.Label(i18n.T(label))
}

// expertsSmallButton 是行内小胶囊（26 高）：与头部主 CTA、分段控件形成
// 三级尺寸节奏；危险操作染红。
func expertsSmallButton(pal kit.Palette, key, label string, danger bool) ui.Element {
	border := pal.T.Border
	text := pal.T.Text
	if danger {
		border = pal.T.Danger
		text = pal.T.Danger
	}
	b := ui.ButtonBase().Key(key).Style(s.Height(26), s.Padding(0, 10), s.Radius(7), s.BorderWidth(1), s.BorderColor(border), s.Align(s.Center), s.Justify(s.Center))
	if danger {
		b.Style(s.Background(pal.ErrorBg))
	} else {
		b.Style(s.Hover(s.Background(pal.Hover)))
	}
	b.Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.TextColor(text))
	})
	return b.Label(i18n.T(label))
}

// overviewCards 在目录载入后展示一行概览：生效团队（主卡，Accent 淡染）
// 与本范围/内置只读/可编辑三张副卡，让"全局 vs 项目"的范围效果一眼可读。
func (p *Panel) overviewCards(h Host, pal kit.Palette) {
	if p.List == nil {
		return
	}
	items := ListItems(p.List)
	builtinCount, editableCount := 0, 0
	for _, item := range items {
		if strings.TrimSpace(item.Source) == SourceBuiltin {
			builtinCount++
		}
		if CanEdit(item, p.Scope) {
			editableCount++
		}
	}
	scopeLayer := len(p.List.Experts)
	ui.Row().Style(s.Gap(10)).Children(func() {
		expertsOverviewCard(pal, i18n.T("生效团队"), fmt.Sprintf("%d", len(items)),
			i18n.T("当前作用范围可见（含内置）"), pal.Active, pal.T.Accent, 1.35)
		expertsOverviewCard(pal, i18n.T("本范围团队"), fmt.Sprintf("%d", scopeLayer),
			i18n.T("仅此范围自有/可管条目"), expertsCardBg(pal), pal.T.Text, 1)
		expertsOverviewCard(pal, i18n.T("内置只读"), fmt.Sprintf("%d", builtinCount),
			i18n.T("随应用内置，始终只读"), expertsCardBg(pal), pal.T.TextMuted, 1)
		expertsOverviewCard(pal, i18n.T("可编辑团队"), fmt.Sprintf("%d", editableCount),
			i18n.T("当前范围可编辑或删除"), expertsCardBg(pal), pal.T.Success, 1)
	})
}

func expertsCardBg(pal kit.Palette) s.Color {
	return pal.T.Surface
}

func expertsOverviewCard(pal kit.Palette, label, value, hint string, bg, accent s.Color, grow float32) {
	card := ui.Column().Style(s.Grow(grow), s.Padding(12, 14), s.Radius(12), s.Background(bg), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(2))
	card.Children(func() {
		ui.Text(value).Style(s.FontSize(20), s.FontWeight(750), s.TextColor(accent), s.SingleLine(true))
		ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(650), s.TextColor(pal.T.Text), s.SingleLine(true))
		ui.Text(hint).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
	})
}

func (p *Panel) errCard(h Host, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("团队管理不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.Capable(h) {
			retry := kit.PillButtonE(pal, "experts-retry", i18n.T("重试"))
			retry.Label(i18n.T("重试加载团队目录"))
			retry.OnClick(func() {
				p.Loaded = false
				p.StartLoad(h)

				kit.Repaint()
			})
		}
	})
}

func (p *Panel) statusBanner(pal kit.Palette) {
	color := pal.T.TextMuted
	bg := pal.Thought
	if p.StatusIsError {
		color = pal.T.Danger
		bg = pal.ErrorBg
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(7, 10), s.Radius(8), s.Background(bg), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Children(func() {
		if p.StatusIsError {
			ui.Icon(icons.IconAlert).Style(s.FontSize(13), s.TextColor(color))
		} else if p.Saving || p.LoadingBundle || p.Deleting {
			kit.StatusPill(pal, "running")
		}
		ui.Text(i18n.T(p.Status)).Style(s.FontSize(11), s.TextColor(color), s.Grow(1))
	})
}

func (p *Panel) scopeCard(h Host, pal kit.Palette) {
	desc := "全局配置对所有项目生效；项目配置只影响当前工作区。"
	kit.GroupCard(pal, "作用范围", desc, func() {
		ui.Column().Style(s.Padding(12, 14), s.Gap(10)).Children(func() {
			seg := ui.Row().Key("experts-scope-seg").Style(s.Height(36), s.Padding(3), s.Radius(10), s.Background(pal.Chip))
			seg.Children(func() {
				// 指示块以 LeftPercent 弹簧滑动到所属范围；透明按钮叠在其上，
				// 切换同时得到"滑块位移 + 文字/勾选变色"的双重反馈。
				target := float32(0)
				if p.Scope == ScopeProject {
					target = 50
				}
				indicator := ui.Box().Style(s.Position(s.Absolute), s.Top(3), s.Bottom(3), s.Width(s.Percent(50)), s.Radius(8), s.Background(pal.Active), s.BorderWidth(1), s.BorderColor(pal.T.Accent), s.ZIndex(-1))
				indicator.Style(s.Left(s.Percent(target)))
				for _, option := range []struct{ scope, label string }{
					{ScopeGlobal, "全局"},
					{ScopeProject, "项目"},
				} {
					option := option
					b := ui.ButtonBase().Key("experts-scope:"+option.scope).Style(s.Grow(1), s.Height(30), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Gap(4))
					active := p.Scope == option.scope
					b.Children(func() {
						color := pal.T.TextMuted
						if active {
							color = pal.T.Accent
						}
						ui.Text(i18n.T(option.label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(color))
						if active {
							ui.Icon(icons.IconCheck).Style(s.FontSize(10), s.TextColor(pal.T.Accent))
						}
					})
					b.Label(i18n.T(option.label)).Tooltip(i18n.T("团队作用范围：") + i18n.T(option.label))
					b.OnClick(func() {
						p.SetScope(h, option.scope)

						kit.Repaint()
					})
				}
			})
			// 范围联动提示：全局跨项目生效；项目范围显示工作目录，未选择时警示。
			if p.Scope == ScopeProject {
				cwd := p.Cwd
				if cwd == "" {
					cwd = h.ExpertsWorkspace()
				}
				if cwd == "" {
					ui.Text(i18n.T("项目范围需要已选择工作目录。")).
						Style(s.FontSize(10.5), s.TextColor(pal.T.Warning), s.LineHeight(1.4))
				} else {
					ui.Text(i18n.T("仅对当前工作区生效：")+cwd).
						Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.SingleLine(true)).Selectable()
				}
			} else {
				ui.Text(i18n.T("全局配置对所有项目生效；新建团队写入全局目录。")).
					Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
			}
		})
	})
}

func (p *Panel) catalogCard(h Host, pal kit.Palette) {
	desc := "当前作用范围可使用的团队，包括内置只读条目；只有当前作用范围内的非内置团队可以编辑或删除。"
	if p.Scope == ScopeProject && p.Cwd != "" {
		desc = i18n.T("项目工作目录：") + p.Cwd + " · " + i18n.T(desc)
	}
	kit.GroupCard(pal, "团队目录", desc, func() {
		if p.List == nil {
			ui.Column().Style(s.Padding(12, 14)).Children(func() {
				ui.Text(i18n.T("尚未载入团队目录。")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
			})
			return
		}
		items := ListItems(p.List)
		if len(items) == 0 {
			ui.Column().Style(s.Padding(14), s.Gap(4)).Children(func() {
				ui.Text(i18n.T("还没有团队")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text))
				ui.Text(i18n.T("点击“新建主角团”在当前作用范围创建第一个团队包。")).
					Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
			})
			return
		}
		ui.Column().Children(func() {
			for index := range items {
				index := index
				if index > 0 {
					kit.Rule(pal)
				}
				p.catalogRow(h, pal, index, items[index])
			}
		})
	})
}

func (p *Panel) catalogRow(h Host, pal kit.Palette, index int, item Summary) {
	builtin := strings.TrimSpace(item.Source) == SourceBuiltin
	canEdit := CanEdit(item, p.Scope)
	busy := p.Saving || p.LoadingBundle || p.Deleting
	icon := icons.IconUsers
	accent := pal.T.Accent
	chip := pal.Chip
	if builtin {
		icon = icons.IconBook
		accent = pal.T.TextMuted
		chip = pal.Thought
	}
	// 目录行采用参考语言的行列表（不再是逐条嵌套小卡片）：图标芯片、
	// 名称+来源徽章、描述，行尾是 26 高的小胶囊操作。
	row := ui.Row().Key("expert-row:"+item.Name).Style(s.Padding(11, 14), s.Gap(10), s.Align(s.Center))
	row.Style(s.Hover(s.Background(pal.Hover.Alpha(0.55))))
	row.Children(func() {
		ui.Box().Style(s.Width(30), s.Height(30), s.Radius(8), s.Background(chip), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(14), s.TextColor(accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Text(DisplayName(item)).Style(s.FontSize(12.5), s.FontWeight(650), s.TextColor(pal.T.Text), s.SingleLine(true))
				kit.Badge(pal, SourceLabel(item.Source))
				if builtin {
					kit.Badge(pal, "只读")
				}
				if item.Invalid {
					kit.Badge(pal, "无效")
				}
			})
			description := SummaryDescription(item)
			if description == "" {
				description = "无描述"
			}
			ui.Text(description).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
		})
		if builtin {
			return
		}
		ui.Row().Style(s.Gap(6)).Children(func() {
			edit := expertsSmallButton(pal, fmt.Sprintf("expert-edit:%d", index), "编辑", false)
			edit.Label(i18n.T("编辑团队 ") + item.Name)
			edit.Tooltip(ScopeHint(item, p.Scope))
			edit.Disabled(!canEdit || busy)
			edit.OnClick(func() {
				if canEdit && !busy {
					p.OpenEditor(h, item.Name)

				}

				kit.Repaint()
			})
			remove := expertsSmallButton(pal, fmt.Sprintf("expert-delete:%d", index), "删除", true)
			remove.Label(i18n.T("删除团队 ") + item.Name)
			remove.Tooltip(ScopeHint(item, p.Scope))
			remove.Disabled(!canEdit || busy)
			remove.OnClick(func() {
				if canEdit && !busy {
					p.RequestDelete(item.Name)

				}

				kit.Repaint()
			})
		})
	})
}

func ScopeHint(item Summary, scope string) string {
	source := strings.TrimSpace(item.Source)
	if source == SourceBuiltin {
		return i18n.T("内置团队只读")
	}
	if source != scope {
		return i18n.Tf("只在%s作用范围可编辑", i18n.T(ScopeLabel(source)))
	}
	return ""
}

func (p *Panel) editorCard(h Host, pal kit.Palette) {
	draft := p.Draft
	if draft == nil {
		return
	}
	title := strings.TrimSpace(draft.OriginalName)
	if draft.IsNew || title == "" {
		title = "新团队"
	}
	desc := "修改显示名、类型与主角源文件；保存后立即生效。"
	if draft.IsNew {
		desc = "填写名称、显示名与主角配置后保存。"
	}
	busy := p.Saving || p.LoadingBundle || p.Deleting
	kit.SettingsCard(pal, title, desc, func() {
		if p.LoadingBundle {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				kit.StatusPill(pal, "running")
				ui.Text(i18n.T("正在读取团队包…")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
			})
			return
		}
		key := "expert-draft"
		if draft.OriginalName != "" {
			key = "expert:" + draft.OriginalName
		}
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(i18n.T("团队类型")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted), s.Width(90))
				kit.StringSelect(&draft.Kind, Types).Key(FieldKey(key, "type")).
					Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T("团队类型"))
				ui.Text(TypeLabel(draft.Kind)).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
			})
			ui.Column().Style(s.Gap(3)).Children(func() {
				ui.Text(i18n.T("名称")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
				input := kit.StringInput(&draft.Name).
					Placeholder(i18n.T("例如 my-expert")).Key(FieldKey(key, "name")).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T("团队标识（Name）"))
				input.Disabled(!draft.IsNew)
				if !draft.IsNew {
					ui.Text(i18n.T("已创建的团队标识不可修改。")).
						Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted))
				}
			})
			p.labeledInput(pal, FieldKey(key, "display-zh"), "显示名称（中文）", "可选", &draft.DisplayZh)
			p.labeledInput(pal, FieldKey(key, "display-en"), "显示名称（English）", "可选", &draft.DisplayEn)
			p.labeledInput(pal, FieldKey(key, "agent-name"), "主 Agent 标识",
				"agent 类型必填；留空时使用 lead 成员", &draft.AgentName)
			p.labeledInput(pal, FieldKey(key, "category"), "分类 ID", "可选", &draft.Category)
		})
		p.membersEditor(pal, key, draft, busy)
		p.agentsEditor(pal, key, draft, busy)
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(7)).Children(func() {
			label := i18n.T("保存团队")
			hint := i18n.T("保存团队 ") + draft.Name
			if draft.IsNew {
				label = i18n.T("创建团队")
				hint = i18n.T("创建团队 ") + draft.Name
			}
			save := kit.DarkButtonE(pal, FieldKey(key, "save"), label)
			save.Label(hint).Tooltip(i18n.T("通过 mothx/manage/experts 写入"))
			save.Disabled(busy)
			save.OnClick(func() {
				if !busy {
					p.Save(h)

				}

				kit.Repaint()
			})
			cancel := kit.PillButtonE(pal, FieldKey(key, "cancel"), i18n.T("取消"))
			cancel.Label(i18n.T("取消编辑团队"))
			cancel.Disabled(busy)
			cancel.OnClick(func() {
				if !busy {
					p.CancelEditor()

				}

				kit.Repaint()
			})
			if !draft.IsNew {
				remove := kit.PillButtonE(pal, FieldKey(key, "delete"), i18n.T("删除"))
				remove.Label(i18n.T("删除团队 ") + draft.Name)
				remove.Style(s.Background(pal.ErrorBg)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Danger))
				remove.Disabled(busy)
				remove.OnClick(func() {
					if !busy {
						p.RequestDelete(draft.OriginalName)

					}

					kit.Repaint()
				})
			}
		})
	})
}

func (p *Panel) labeledInput(pal kit.Palette, key, label, placeholder string, value *string) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		input := kit.StringInput(value)
		if placeholder != "" {
			input.Placeholder(i18n.T(placeholder))
		}
		input.Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T(label))
	})
}

func (p *Panel) membersEditor(pal kit.Palette, key string, draft *Draft, busy bool) {
	ui.Column().Style(s.Padding(10), s.Radius(10), s.Background(kit.FieldTint(pal)), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(8)).Children(func() {
		ui.Text(i18n.T("成员")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Text))
		ui.Text(i18n.T("编辑团队成员、角色与显示名；team 类型会据此生成 teamInfo。")).
			Style(s.FontSize(10), s.TextColor(pal.T.TextMuted), s.LineHeight(1.35))
		for index := range draft.Members {
			index := index
			member := &draft.Members[index]
			ui.Column().Style(s.Padding(9), s.Radius(9), s.Background(pal.T.Surface), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(7)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(i18n.Tf("成员 %d", index+1)).Style(s.FontSize(10.5), s.FontWeight(650), s.TextColor(pal.T.TextMuted), s.Grow(1))
					remove := kit.PillButtonE(pal, fmt.Sprintf("expert-member-remove:%s:%d", key, index), i18n.T("移除成员"))
					remove.Label(i18n.T("移除成员 ") + member.ID)
					remove.Disabled(busy)
					remove.OnClick(func() {
						if !busy {
							p.RemoveMember(index)

						}

						kit.Repaint()
					})
				})
				ui.Row().Style(s.Align(s.End), s.Gap(8)).Children(func() {
					ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
						ui.Text(i18n.T("成员 ID")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
						kit.StringInput(&member.ID).Key(fmt.Sprintf("expert-member-id:%s:%d", key, index)).
							Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Disabled(true)
					})
					ui.Column().Style(s.Gap(3), s.Width(130)).Children(func() {
						ui.Text(i18n.T("角色")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
						kit.StringSelect(&member.Role, Roles).Key(fmt.Sprintf("expert-member-role:%s:%d", key, index)).
							Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T("成员角色"))
					})
				})
				p.labeledInput(pal, fmt.Sprintf("expert-member-name-zh:%s:%d", key, index), "成员名（中文）", "", &member.NameZh)
				p.labeledInput(pal, fmt.Sprintf("expert-member-name-en:%s:%d", key, index), "成员名（English）", "", &member.NameEn)
			})
		}
		ui.Row().Style(s.Align(s.End), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
				ui.Text(i18n.T("成员 ID")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
				kit.StringInput(&draft.NewMemberID).
					Placeholder(i18n.T("例如 reviewer")).Key(FieldKey(key, "new-member")).
					Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border))
			})
			add := kit.PillButtonE(pal, FieldKey(key, "add-member"), i18n.T("添加成员"))
			add.Label(i18n.T("添加成员到团队"))
			add.Disabled(busy)
			add.OnClick(func() {
				if !busy {
					p.AddMember()

				}

				kit.Repaint()
			})
		})
	})
}

func (p *Panel) agentsEditor(pal kit.Palette, key string, draft *Draft, busy bool) {
	ui.Column().Style(s.Padding(10), s.Radius(10), s.Background(kit.FieldTint(pal)), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(8)).Children(func() {
		ui.Text(i18n.T("Agent 源文件")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Text))
		ui.Text(i18n.T("每个 Agent 对应 agents/<id>.md 完整源文件（含 frontmatter）；保存时由 Runtime 校验。")).
			Style(s.FontSize(10), s.TextColor(pal.T.TextMuted), s.LineHeight(1.35))
		for index := range draft.Agents {
			index := index
			agent := &draft.Agents[index]
			ui.Column().Style(s.Padding(9), s.Radius(9), s.Background(pal.T.Surface), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(7)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text("Agent "+agent.ID).Style(s.FontSize(10.5), s.FontWeight(650), s.TextColor(pal.T.TextMuted), s.Grow(1))
					remove := kit.PillButtonE(pal, fmt.Sprintf("expert-agent-remove:%s:%d", key, index), i18n.T("移除 Agent"))
					remove.Label(i18n.T("移除 Agent ") + agent.ID)
					remove.Disabled(busy)
					remove.OnClick(func() {
						if !busy {
							p.RemoveAgent(index)

						}

						kit.Repaint()
					})
				})
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text(i18n.T("Agent 源文件")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
					kit.StringArea(&agent.Source).
						Lines(6, 18).Key(fmt.Sprintf("expert-agent-source:%s:%d", key, index)).
						Style(s.FontSize(11.5), s.Padding(6, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border))
				})
			})
		}
		ui.Row().Style(s.Align(s.End), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
				ui.Text("Agent ID").Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
				kit.StringInput(&draft.NewAgentID).
					Placeholder(i18n.T("例如 reviewer")).Key(FieldKey(key, "new-agent")).
					Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border))
			})
			add := kit.PillButtonE(pal, FieldKey(key, "add-agent"), i18n.T("添加 Agent"))
			add.Label(i18n.T("添加 Agent 源文件"))
			add.Disabled(busy)
			add.OnClick(func() {
				if !busy {
					p.AddAgent()

				}

				kit.Repaint()
			})
		})
	})
}

func FieldKey(draftKey, field string) string {
	return "expert:" + draftKey + ":" + field
}

// dialogs renders the Native delete confirmation above the
// settings page.
func (p *Panel) Dialogs(h Host, pal kit.Palette) {
	if !h.SettingsOpen() {
		return
	}
	if p.PendingDeleteOpen {
		p.deleteDialog(h, pal)
	}
}

func (p *Panel) deleteDialog(h Host, pal kit.Palette) {
	kit.Dialog("expert-delete", &p.PendingDeleteOpen, p.CancelDelete, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(440)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconAlert).Style(s.FontSize(16), s.TextColor(pal.T.Danger))
				ui.Text(i18n.T("删除团队？")).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
			})
			ui.Text(i18n.Tf("删除团队「%s」？此操作不可恢复。", p.PendingDeleteName)).
				Style(s.FontSize(11.5), s.TextColor(pal.T.Text), s.LineHeight(1.4))
			ui.Text(i18n.T("内置团队只读；此操作不会删除其它作用范围中的同名团队。")).
				Style(s.FontSize(11.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				cancel := kit.PillButtonE(pal, "experts-delete-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消删除团队"))
				cancel.OnClick(func() {
					p.CancelDelete()

					kit.Repaint()
				})
				confirm := kit.PillButtonE(pal, "experts-delete-confirm", i18n.T("确认删除"))
				confirm.Label(i18n.T("确认删除团队"))
				confirm.Style(s.Background(pal.ErrorBg)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Danger))
				confirm.Disabled(p.Deleting)
				confirm.OnClick(func() {
					if !p.Deleting {
						p.ConfirmDelete(h)

					}

					kit.Repaint()
				})
			})
		})
	})
}
