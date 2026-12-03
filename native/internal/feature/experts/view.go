package experts

import (
	"fmt"
	"strings"
	"time"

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
	expertScopeTransition = ui.ElementTransition{
		Animation: &expertScopeFade,
		Enter:     &ui.Motion{Opacity: 0},
		Exit:      &ui.Motion{Opacity: 0},
	}
)

// View renders the Native expert-team manager inside the
// Settings View. Every fact comes from the ACP experts projection: bundles are
// resolved and persisted by the Runtime, builtins are read-only, and the
// project layer is bound to the selected workspace.
func (p *Panel) View(h Host, c *ui.Context, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(c, pal, "主角团", "当前运行时未公开团队管理能力。", func() {
			ui.Text(c, i18n.T("需要 ACP 能力 manageExperts；当前版本不会显示或调用占位表单。")).
				FontSize(11).TextColor(pal.T.TextMuted).LineHeight(1.45)
		})
		return
	}

	p.header(h, c, pal)
	p.overviewCards(h, c, pal)
	p.scopeCard(h, c, pal)

	if p.Loading && !p.Loaded {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, icons.IconRefresh).FontSize(13).TextColor(pal.T.TextMuted)
			ui.Text(c, i18n.T("正在读取团队目录…")).FontSize(12).TextColor(pal.T.TextMuted)
		})
		return
	}
	if p.Err != "" {
		p.errCard(h, c, pal, p.Err)
		if !p.Loaded {
			return
		}
	}
	if p.Status != "" {
		p.statusBanner(c, pal)
	}
	if p.Loading && p.Loaded {
		ui.Text(c, i18n.T("正在刷新团队目录…")).FontSize(10.5).TextColor(pal.T.TextMuted)
	}

	if p.Draft != nil {
		p.editorCard(h, c, pal)
	}
	// 以作用范围为键交叉淡入：切换全局/项目时旧目录淡出、新目录淡入，
	// 让"级别 tab"的点击有一个可感知的层级过渡。
	ui.Column(c).Key("experts-catalog:"+p.Scope).Transition(expertScopeTransition).Children(func() {
		p.catalogCard(h, c, pal)
	})
}

func (p *Panel) header(h Host, c *ui.Context, pal kit.Palette) {
	busy := p.Saving || p.LoadingBundle || p.Deleting
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Icon(c, icons.IconUsers).FontSize(18).TextColor(pal.T.Accent)
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, i18n.T("主角团")).FontSize(13).FontWeight(650).TextColor(pal.T.Text)
			ui.Text(c, i18n.T("创建、编辑或删除全局/项目级主角团；内置团队只读。")).
				FontSize(10.5).TextColor(pal.T.TextMuted).LineHeight(1.4)
		})
		// 头部主 CTA 用更大的墨色胶囊（34 高、带 + 图标），与行内 26 高小胶囊
		// 形成尺寸层级——"按钮不一样的烟火"，重点操作更大更醒目。
		add := expertsPrimaryButton(c, pal, "experts-add", "新建主角团")
		add.Tooltip(i18n.T("在当前作用范围创建团队包"))
		add.Disabled(busy)
		if add.Clicked() && !busy {
			p.StartNew(h)
		}
	})
}

// expertsPrimaryButton 是头部主操作：大号墨色胶囊 + 图标，悬停上浮投影。
func expertsPrimaryButton(c *ui.Context, pal kit.Palette, key, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(34).Padding(0, 16).Radius(9).Gap(6).
		Background(pal.T.Text).AlignItems(ui.Center).Justify(ui.Center)
	if b.Hovered() {
		b.Background(pal.T.Text.Alpha(0.85))
		b.Translate(0, -1)
		b.Shadow(0, 8, 18, 0, ui.RGBA(0, 0, 0, 0.18))
	}
	b.Children(func() {
		ui.Icon(c, icons.IconPlus).FontSize(13).TextColor(pal.T.Background)
		ui.Text(c, i18n.T(label)).FontSize(12).FontWeight(600).TextColor(pal.T.Background)
	})
	return b.Label(i18n.T(label))
}

// expertsSmallButton 是行内小胶囊（26 高）：与头部主 CTA、分段控件形成
// 三级尺寸节奏；危险操作染红。
func expertsSmallButton(c *ui.Context, pal kit.Palette, key, label string, danger bool) ui.Element {
	bg := pal.Composer
	if pal.Dark {
		bg = pal.T.Surface
	}
	border := pal.T.Border
	text := pal.T.Text
	if danger {
		bg = pal.ErrorBg
		border = pal.T.Danger
		text = pal.T.Danger
	}
	b := ui.ButtonBase(c.Key(key)).Height(26).Padding(0, 10).Radius(7).
		Background(bg).Border(1, border).AlignItems(ui.Center).Justify(ui.Center)
	if b.Hovered() {
		if danger {
			b.Background(pal.ErrorBg)
		} else {
			b.Background(pal.Hover)
			b.Border(1, pal.T.Accent.Alpha(0.45))
		}
		b.Shadow(0, 2, 6, 0, ui.RGBA(24, 34, 46, 0.10))
	}
	b.Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(10.5).TextColor(text)
	})
	return b.Label(i18n.T(label))
}

// overviewCards 在目录载入后展示一行概览：生效团队（主卡，Accent 淡染）
// 与本范围/内置只读/可编辑三张副卡，让"全局 vs 项目"的范围效果一眼可读。
func (p *Panel) overviewCards(h Host, c *ui.Context, pal kit.Palette) {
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
	ui.Row(c).Gap(10).Children(func() {
		expertsOverviewCard(c, pal, i18n.T("生效团队"), fmt.Sprintf("%d", len(items)),
			i18n.T("当前作用范围可见（含内置）"), pal.Active, pal.T.Accent, 1.35)
		expertsOverviewCard(c, pal, i18n.T("本范围团队"), fmt.Sprintf("%d", scopeLayer),
			i18n.T("仅此范围自有/可管条目"), expertsCardBg(pal), pal.T.Text, 1)
		expertsOverviewCard(c, pal, i18n.T("内置只读"), fmt.Sprintf("%d", builtinCount),
			i18n.T("随应用内置，始终只读"), expertsCardBg(pal), pal.T.TextMuted, 1)
		expertsOverviewCard(c, pal, i18n.T("可编辑团队"), fmt.Sprintf("%d", editableCount),
			i18n.T("当前范围可编辑或删除"), expertsCardBg(pal), pal.T.Success, 1)
	})
}

func expertsCardBg(pal kit.Palette) ui.Color {
	if pal.Dark {
		return pal.T.Surface
	}
	return pal.Composer
}

func expertsOverviewCard(c *ui.Context, pal kit.Palette, label, value, hint string, bg, accent ui.Color, grow float32) {
	card := ui.Column(c).Grow(grow).Padding(12, 14).Radius(12).Background(bg).Border(1, pal.T.Border).Gap(2)
	if pal.Dark {
		card.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.35))
	} else {
		card.Shadow(0, 1, 3, 0, ui.RGBA(24, 34, 46, 0.05))
	}
	if card.Hovered() {
		card.Shadow(0, 8, 24, 0, ui.RGBA(24, 34, 46, 0.12))
	}
	card.Children(func() {
		ui.Text(c, value).FontSize(20).FontWeight(750).TextColor(accent).SingleLine()
		ui.Text(c, label).FontSize(10.5).FontWeight(650).TextColor(pal.T.Text).SingleLine()
		ui.Text(c, hint).FontSize(9.5).TextColor(pal.T.TextMuted).SingleLine()
	})
}

func (p *Panel) errCard(h Host, c *ui.Context, pal kit.Palette, message string) {
	ui.Column(c).Padding(12).Radius(10).Background(pal.ErrorBg).
		Border(1, ui.RGBA(255, 107, 107, 0.28)).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, icons.IconAlert).FontSize(15).TextColor(pal.T.Danger)
			ui.Text(c, i18n.T("团队管理不可用")).FontSize(12).FontWeight(650).TextColor(pal.T.Danger)
		})
		ui.Text(c, i18n.T(message)).FontSize(11).TextColor(pal.T.TextMuted).Selectable()
		if p.Capable(h) {
			retry := kit.PillButtonE(c, pal, "experts-retry", i18n.T("重试"))
			retry.Label(i18n.T("重试加载团队目录"))
			if retry.Clicked() {
				p.Loaded = false
				p.StartLoad(h)
			}
		}
	})
}

func (p *Panel) statusBanner(c *ui.Context, pal kit.Palette) {
	color := pal.T.TextMuted
	bg := pal.Thought
	if p.StatusIsError {
		color = pal.T.Danger
		bg = pal.ErrorBg
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(7, 10).Radius(8).Background(bg).
		Border(1, pal.T.Border).Children(func() {
		if p.StatusIsError {
			ui.Icon(c, icons.IconAlert).FontSize(13).TextColor(color)
		} else if p.Saving || p.LoadingBundle || p.Deleting {
			kit.StatusPill(c, pal, "running")
		}
		ui.Text(c, i18n.T(p.Status)).FontSize(11).TextColor(color).Grow(1)
	})
}

func (p *Panel) scopeCard(h Host, c *ui.Context, pal kit.Palette) {
	desc := "全局配置对所有项目生效；项目配置只影响当前工作区。"
	kit.GroupCard(c, pal, "作用范围", desc, func() {
		ui.Column(c).Padding(12, 14).Gap(10).Children(func() {
			seg := ui.Row(c).Key("experts-scope-seg").Height(36).Padding(3).Radius(10).Background(pal.Chip)
			seg.Children(func() {
				// 指示块以 LeftPercent 弹簧滑动到所属范围；透明按钮叠在其上，
				// 切换同时得到"滑块位移 + 文字/勾选变色"的双重反馈。
				target := float32(0)
				if p.Scope == ScopeProject {
					target = 50
				}
				indicator := ui.Box(c).Absolute().Top(3).Bottom(3).WidthPercent(50).Radius(8).
					Background(expertsCardBg(pal)).Border(1, pal.T.Accent.Alpha(0.45)).
					Shadow(0, 2, 8, 0, ui.RGBA(24, 34, 46, 0.10)).
					ZIndex(-1)
				indicator.LeftPercent(indicator.AnimateTo("left", target, expertScopeSlide))
				for _, option := range []struct{ scope, label string }{
					{ScopeGlobal, "全局"},
					{ScopeProject, "项目"},
				} {
					option := option
					b := ui.ButtonBase(c.Key("experts-scope:" + option.scope)).Grow(1).Height(30).Radius(8).
						AlignItems(ui.Center).Justify(ui.Center).Gap(4)
					active := p.Scope == option.scope
					b.Children(func() {
						color := pal.T.TextMuted
						if active {
							color = pal.T.Accent
						}
						ui.Text(c, i18n.T(option.label)).FontSize(10.5).FontWeight(600).TextColor(color)
						if active {
							ui.Icon(c, icons.IconCheck).FontSize(10).TextColor(pal.T.Accent)
						}
					})
					b.Label(i18n.T(option.label)).Tooltip(i18n.T("团队作用范围：") + i18n.T(option.label))
					if b.Clicked() {
						p.SetScope(h, option.scope)
					}
				}
			})
			// 范围联动提示：全局跨项目生效；项目范围显示工作目录，未选择时警示。
			if p.Scope == ScopeProject {
				cwd := p.Cwd
				if cwd == "" {
					cwd = h.ExpertsWorkspace()
				}
				if cwd == "" {
					ui.Text(c, i18n.T("项目范围需要已选择工作目录。")).
						FontSize(10.5).TextColor(pal.T.Warning).LineHeight(1.4)
				} else {
					ui.Text(c, i18n.T("仅对当前工作区生效：")+cwd).
						FontSize(10.5).TextColor(pal.T.TextMuted).Selectable().SingleLine()
				}
			} else {
				ui.Text(c, i18n.T("全局配置对所有项目生效；新建团队写入全局目录。")).
					FontSize(10.5).TextColor(pal.T.TextMuted).LineHeight(1.4)
			}
		})
	})
}

func (p *Panel) catalogCard(h Host, c *ui.Context, pal kit.Palette) {
	desc := "当前作用范围可使用的团队，包括内置只读条目；只有当前作用范围内的非内置团队可以编辑或删除。"
	if p.Scope == ScopeProject && p.Cwd != "" {
		desc = i18n.T("项目工作目录：") + p.Cwd + " · " + i18n.T(desc)
	}
	kit.GroupCard(c, pal, "团队目录", desc, func() {
		if p.List == nil {
			ui.Column(c).Padding(12, 14).Children(func() {
				ui.Text(c, i18n.T("尚未载入团队目录。")).FontSize(11).TextColor(pal.T.TextMuted)
			})
			return
		}
		items := ListItems(p.List)
		if len(items) == 0 {
			ui.Column(c).Padding(14).Gap(4).Children(func() {
				ui.Text(c, i18n.T("还没有团队")).FontSize(12).FontWeight(600).TextColor(pal.T.Text)
				ui.Text(c, i18n.T("点击“新建主角团”在当前作用范围创建第一个团队包。")).
					FontSize(10.5).TextColor(pal.T.TextMuted)
			})
			return
		}
		ui.Column(c).Children(func() {
			for index := range items {
				index := index
				if index > 0 {
					kit.DashedRule(c, pal)
				}
				p.catalogRow(h, c, pal, index, items[index])
			}
		})
	})
}

func (p *Panel) catalogRow(h Host, c *ui.Context, pal kit.Palette, index int, item Summary) {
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
	row := ui.Row(c).Key("expert-row:" + item.Name).Padding(11, 14).Gap(10).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(pal.Hover.Alpha(0.55))
	}
	row.Children(func() {
		ui.Box(c).Width(30).Height(30).Radius(8).Background(chip).
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).FontSize(14).TextColor(accent)
		})
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
				ui.Text(c, DisplayName(item)).FontSize(12.5).FontWeight(650).TextColor(pal.T.Text).SingleLine()
				kit.Badge(c, pal, SourceLabel(item.Source))
				if builtin {
					kit.Badge(c, pal, "只读")
				}
				if item.Invalid {
					kit.Badge(c, pal, "无效")
				}
			})
			description := SummaryDescription(item)
			if description == "" {
				description = "无描述"
			}
			ui.Text(c, description).FontSize(10.5).TextColor(pal.T.TextMuted).SingleLine()
		})
		if builtin {
			return
		}
		ui.Row(c).Gap(6).Children(func() {
			edit := expertsSmallButton(c, pal, fmt.Sprintf("expert-edit:%d", index), "编辑", false)
			edit.Label(i18n.T("编辑团队 ") + item.Name)
			edit.Tooltip(ScopeHint(item, p.Scope))
			edit.Disabled(!canEdit || busy)
			if edit.Clicked() && canEdit && !busy {
				p.OpenEditor(h, item.Name)
			}
			remove := expertsSmallButton(c, pal, fmt.Sprintf("expert-delete:%d", index), "删除", true)
			remove.Label(i18n.T("删除团队 ") + item.Name)
			remove.Tooltip(ScopeHint(item, p.Scope))
			remove.Disabled(!canEdit || busy)
			if remove.Clicked() && canEdit && !busy {
				p.RequestDelete(item.Name)
			}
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

func (p *Panel) editorCard(h Host, c *ui.Context, pal kit.Palette) {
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
	kit.SettingsCard(c, pal, title, desc, func() {
		if p.LoadingBundle {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				kit.StatusPill(c, pal, "running")
				ui.Text(c, i18n.T("正在读取团队包…")).FontSize(11).TextColor(pal.T.TextMuted)
			})
			return
		}
		key := "expert-draft"
		if draft.OriginalName != "" {
			key = "expert:" + draft.OriginalName
		}
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, i18n.T("团队类型")).FontSize(10.5).FontWeight(600).TextColor(pal.T.TextMuted).Width(90)
				ui.Select(c.Key(FieldKey(key, "type")), &draft.Kind, Types).
					FontSize(12).Height(32).Padding(0, 8).
					Background(kit.FieldTint(pal)).Radius(8).Border(1, pal.T.Border).Label(i18n.T("团队类型"))
				ui.Text(c, TypeLabel(draft.Kind)).FontSize(10).TextColor(pal.T.TextMuted)
			})
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, i18n.T("名称")).FontSize(10.5).FontWeight(600).TextColor(pal.T.TextMuted)
				input := ui.TextInput(c.Key(FieldKey(key, "name")), &draft.Name).FontSize(12).Height(32).
					Padding(0, 8).Placeholder(i18n.T("例如 my-expert")).
					Background(kit.FieldTint(pal)).Radius(8).Border(1, pal.T.Border).Label(i18n.T("团队标识（Name）"))
				input.Disabled(!draft.IsNew)
				if !draft.IsNew {
					ui.Text(c, i18n.T("已创建的团队标识不可修改。")).
						FontSize(9.5).TextColor(pal.T.TextMuted)
				}
			})
			p.labeledInput(c, pal, FieldKey(key, "display-zh"), "显示名称（中文）", "可选", &draft.DisplayZh)
			p.labeledInput(c, pal, FieldKey(key, "display-en"), "显示名称（English）", "可选", &draft.DisplayEn)
			p.labeledInput(c, pal, FieldKey(key, "agent-name"), "主 Agent 标识",
				"agent 类型必填；留空时使用 lead 成员", &draft.AgentName)
			p.labeledInput(c, pal, FieldKey(key, "category"), "分类 ID", "可选", &draft.Category)
		})
		p.membersEditor(c, pal, key, draft, busy)
		p.agentsEditor(c, pal, key, draft, busy)
		ui.Row(c).AlignItems(ui.Center).Justify(ui.End).Gap(7).Children(func() {
			label := i18n.T("保存团队")
			hint := i18n.T("保存团队 ") + draft.Name
			if draft.IsNew {
				label = i18n.T("创建团队")
				hint = i18n.T("创建团队 ") + draft.Name
			}
			save := kit.DarkButtonE(c, pal, FieldKey(key, "save"), label)
			save.Label(hint).Tooltip(i18n.T("通过 mothx/manage/experts 写入"))
			save.Disabled(busy)
			if save.Clicked() && !busy {
				p.Save(h)
			}
			cancel := kit.PillButtonE(c, pal, FieldKey(key, "cancel"), i18n.T("取消"))
			cancel.Label(i18n.T("取消编辑团队"))
			cancel.Disabled(busy)
			if cancel.Clicked() && !busy {
				p.CancelEditor()
			}
			if !draft.IsNew {
				remove := kit.PillButtonE(c, pal, FieldKey(key, "delete"), i18n.T("删除"))
				remove.Label(i18n.T("删除团队 ") + draft.Name)
				remove.Background(pal.ErrorBg).Border(1, pal.T.Danger)
				remove.Disabled(busy)
				if remove.Clicked() && !busy {
					p.RequestDelete(draft.OriginalName)
				}
			}
		})
	})
}

func (p *Panel) labeledInput(c *ui.Context, pal kit.Palette, key, label, placeholder string, value *string) {
	ui.Column(c).Gap(3).Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(10.5).FontWeight(600).TextColor(pal.T.TextMuted)
		input := ui.TextInput(c.Key(key), value).FontSize(12).Height(32).Padding(0, 8).
			Background(kit.FieldTint(pal)).Radius(8).Border(1, pal.T.Border).Label(i18n.T(label))
		if placeholder != "" {
			input.Placeholder(i18n.T(placeholder))
		}
	})
}

func (p *Panel) membersEditor(c *ui.Context, pal kit.Palette, key string, draft *Draft, busy bool) {
	ui.Column(c).Padding(10).Radius(10).Background(kit.FieldTint(pal)).
		Border(1, pal.T.Border).Gap(8).Children(func() {
		ui.Text(c, i18n.T("成员")).FontSize(12).FontWeight(650).TextColor(pal.T.Text)
		ui.Text(c, i18n.T("编辑团队成员、角色与显示名；team 类型会据此生成 teamInfo。")).
			FontSize(10).TextColor(pal.T.TextMuted).LineHeight(1.35)
		for index := range draft.Members {
			index := index
			member := &draft.Members[index]
			ui.Column(c).Padding(9).Radius(9).Background(pal.T.Surface).
				Border(1, pal.T.Border).Gap(7).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, i18n.Tf("成员 %d", index+1)).FontSize(10.5).
						FontWeight(650).TextColor(pal.T.TextMuted).Grow(1)
					remove := kit.PillButtonE(c, pal, fmt.Sprintf("expert-member-remove:%s:%d", key, index), i18n.T("移除成员"))
					remove.Label(i18n.T("移除成员 ") + member.ID)
					remove.Disabled(busy)
					if remove.Clicked() && !busy {
						p.RemoveMember(index)
					}
				})
				ui.Row(c).AlignItems(ui.End).Gap(8).Children(func() {
					ui.Column(c).Gap(3).Grow(1).Children(func() {
						ui.Text(c, i18n.T("成员 ID")).FontSize(10.5).FontWeight(600).TextColor(pal.T.TextMuted)
						ui.TextInput(c.Key(fmt.Sprintf("expert-member-id:%s:%d", key, index)), &member.ID).
							FontSize(12).Height(32).Padding(0, 8).
							Background(kit.FieldTint(pal)).Radius(8).Border(1, pal.T.Border).Disabled(true)
					})
					ui.Column(c).Gap(3).Width(130).Children(func() {
						ui.Text(c, i18n.T("角色")).FontSize(10.5).FontWeight(600).TextColor(pal.T.TextMuted)
						ui.Select(c.Key(fmt.Sprintf("expert-member-role:%s:%d", key, index)), &member.Role, Roles).
							FontSize(12).Height(32).Padding(0, 8).
							Background(kit.FieldTint(pal)).Radius(8).Border(1, pal.T.Border).Label(i18n.T("成员角色"))
					})
				})
				p.labeledInput(c, pal, fmt.Sprintf("expert-member-name-zh:%s:%d", key, index), "成员名（中文）", "", &member.NameZh)
				p.labeledInput(c, pal, fmt.Sprintf("expert-member-name-en:%s:%d", key, index), "成员名（English）", "", &member.NameEn)
			})
		}
		ui.Row(c).AlignItems(ui.End).Gap(8).Children(func() {
			ui.Column(c).Gap(3).Grow(1).Children(func() {
				ui.Text(c, i18n.T("成员 ID")).FontSize(10.5).FontWeight(600).TextColor(pal.T.TextMuted)
				ui.TextInput(c.Key(FieldKey(key, "new-member")), &draft.NewMemberID).
					FontSize(12).Height(32).Padding(0, 8).Placeholder(i18n.T("例如 reviewer")).
					Background(kit.FieldTint(pal)).Radius(8).Border(1, pal.T.Border)
			})
			add := kit.PillButtonE(c, pal, FieldKey(key, "add-member"), i18n.T("添加成员"))
			add.Label(i18n.T("添加成员到团队"))
			add.Disabled(busy)
			if add.Clicked() && !busy {
				p.AddMember()
			}
		})
	})
}

func (p *Panel) agentsEditor(c *ui.Context, pal kit.Palette, key string, draft *Draft, busy bool) {
	ui.Column(c).Padding(10).Radius(10).Background(kit.FieldTint(pal)).
		Border(1, pal.T.Border).Gap(8).Children(func() {
		ui.Text(c, i18n.T("Agent 源文件")).FontSize(12).FontWeight(650).TextColor(pal.T.Text)
		ui.Text(c, i18n.T("每个 Agent 对应 agents/<id>.md 完整源文件（含 frontmatter）；保存时由 Runtime 校验。")).
			FontSize(10).TextColor(pal.T.TextMuted).LineHeight(1.35)
		for index := range draft.Agents {
			index := index
			agent := &draft.Agents[index]
			ui.Column(c).Padding(9).Radius(9).Background(pal.T.Surface).
				Border(1, pal.T.Border).Gap(7).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, "Agent "+agent.ID).FontSize(10.5).
						FontWeight(650).TextColor(pal.T.TextMuted).Grow(1)
					remove := kit.PillButtonE(c, pal, fmt.Sprintf("expert-agent-remove:%s:%d", key, index), i18n.T("移除 Agent"))
					remove.Label(i18n.T("移除 Agent ") + agent.ID)
					remove.Disabled(busy)
					if remove.Clicked() && !busy {
						p.RemoveAgent(index)
					}
				})
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, i18n.T("Agent 源文件")).FontSize(10.5).FontWeight(600).TextColor(pal.T.TextMuted)
					ui.TextAreaBase(c.Key(fmt.Sprintf("expert-agent-source:%s:%d", key, index)), &agent.Source).
						FontSize(11.5).Lines(6, 18).Padding(6, 8).
						Background(kit.FieldTint(pal)).Radius(8).Border(1, pal.T.Border)
				})
			})
		}
		ui.Row(c).AlignItems(ui.End).Gap(8).Children(func() {
			ui.Column(c).Gap(3).Grow(1).Children(func() {
				ui.Text(c, "Agent ID").FontSize(10.5).FontWeight(600).TextColor(pal.T.TextMuted)
				ui.TextInput(c.Key(FieldKey(key, "new-agent")), &draft.NewAgentID).
					FontSize(12).Height(32).Padding(0, 8).Placeholder(i18n.T("例如 reviewer")).
					Background(kit.FieldTint(pal)).Radius(8).Border(1, pal.T.Border)
			})
			add := kit.PillButtonE(c, pal, FieldKey(key, "add-agent"), i18n.T("添加 Agent"))
			add.Label(i18n.T("添加 Agent 源文件"))
			add.Disabled(busy)
			if add.Clicked() && !busy {
				p.AddAgent()
			}
		})
	})
}

func FieldKey(draftKey, field string) string {
	return "expert:" + draftKey + ":" + field
}

// dialogs renders the Native delete confirmation above the
// settings page.
func (p *Panel) Dialogs(h Host, c *ui.Context, pal kit.Palette) {
	if !h.SettingsOpen() {
		return
	}
	if p.PendingDeleteOpen {
		p.deleteDialog(h, c, pal)
	}
}

func (p *Panel) deleteDialog(h Host, c *ui.Context, pal kit.Palette) {
	dialog := kit.Dialog(c, "expert-delete", &p.PendingDeleteOpen, func(backdrop, dialog ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.55))
		dialog.Width(440).Padding(18).Radius(14).Background(kit.FieldTint(pal)).
			Border(1, pal.T.Border).Gap(10)
		dialog.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, icons.IconAlert).FontSize(16).TextColor(pal.T.Danger)
				ui.Text(c, i18n.T("删除团队？")).FontSize(14).FontWeight(650).TextColor(pal.T.Text).Grow(1)
			})
			ui.Text(c, i18n.Tf("删除团队「%s」？此操作不可恢复。", p.PendingDeleteName)).
				FontSize(11.5).TextColor(pal.T.Text).LineHeight(1.4)
			ui.Text(c, i18n.T("内置团队只读；此操作不会删除其它作用范围中的同名团队。")).
				FontSize(11.5).TextColor(pal.T.TextMuted).LineHeight(1.4)
			ui.Row(c).AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
				cancel := kit.PillButtonE(c, pal, "experts-delete-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消删除团队"))
				if cancel.Clicked() {
					p.CancelDelete()
				}
				confirm := kit.PillButtonE(c, pal, "experts-delete-confirm", i18n.T("确认删除"))
				confirm.Label(i18n.T("确认删除团队"))
				confirm.Background(pal.ErrorBg).Border(1, pal.T.Danger)
				confirm.Disabled(p.Deleting)
				if confirm.Clicked() && !p.Deleting {
					p.ConfirmDelete(h)
				}
			})
		})
	})
	if dialog.Dismissed() {
		p.CancelDelete()
	}
}
