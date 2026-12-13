package skills

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// View renders the Native skills manager inside the Settings
// View. It is capability-gated by manageSkills and only calls
// mothx/manage/skills/list and mothx/manage/skills/set for the selected
// workspace; the panel never reads settings.json or skill directories.
func (p *Panel) View(h Host, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(pal, "技能", "当前运行时未公开技能管理能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageSkills；当前版本不会显示或调用占位表单。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}

	if p.Loading && !p.Loaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取技能列表…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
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
		ui.Text(i18n.T("正在刷新技能列表…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	desc := "技能由 Runtime 从内置、全局与当前工作区目录发现；开关写入全局禁用列表并即时生效。"
	if p.Cwd != "" {
		desc = i18n.T("工作区 ") + p.Cwd + " · " + i18n.T(desc)
	}
	kit.SettingsCard(pal, "技能", desc, func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			if p.Cwd != "" {
				ui.Text(i18n.T("发现目录：")+p.Cwd).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted)).Selectable()
			}
			if len(p.Skills) == 0 {
				ui.Column().Style(s.Padding(14), s.Radius(9), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(4)).Children(func() {
					ui.Text(i18n.T("当前工作区没有可用技能")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text))
					ui.Text(i18n.T("在项目的 .skills 目录或全局技能目录中添加 SKILL.md 后重试。")).
						Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
				})
			} else {
				ui.Column().Children(func() {
					for index := range p.Skills {
						index := index
						if index > 0 {
							kit.Rule(pal)
						}
						p.row(h, pal, index)
					}
				})
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(i18n.Tf("共 %d 个技能", len(p.Skills))).
					Style(s.FontSize(10), s.TextColor(pal.T.TextMuted), s.Grow(1))
				refresh := kit.PillButtonE(pal, "skills-refresh", i18n.T("刷新"))
				refresh.Label(i18n.T("刷新技能列表"))
				refresh.Disabled(p.Loading || p.Toggling != "")
				refresh.OnClick(func() {
					if !p.Loading && p.Toggling == "" {
						p.Loaded = false
						p.StartLoad(h)

					}

					kit.Repaint()
				})
			})
		})
	})
}

func (p *Panel) errCard(h Host, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("技能管理不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.Capable(h) {
			kit.PillButtonE(pal, "skills-retry", i18n.T("重试")).Label(i18n.T("重试加载技能列表")).OnClick(func() {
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
		} else if p.Toggling != "" {
			kit.StatusPill(pal, "running")
		}
		ui.Text(i18n.T(p.Status)).Style(s.FontSize(11), s.TextColor(color), s.Grow(1))
	})
}

func (p *Panel) row(h Host, pal kit.Palette, index int) {
	if index < 0 || index >= len(p.Skills) {
		return
	}
	skill := p.Skills[index]
	enabled := Enabled(skill)
	source := strings.TrimSpace(skill.Source)
	toggling := p.Toggling == Name(skill)
	busy := p.Toggling != "" || p.Loading
	// 平铺列表行：悬停浅高亮，分隔由外层虚线发丝承担。
	container := ui.Column().Key("skill-row:"+Name(skill)).Style(s.Padding(9, 14), s.Gap(7))
	container.Style(s.Hover(s.Background(pal.Hover.Alpha(0.55))))
	container.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			color := pal.T.TextMuted
			if enabled {
				color = pal.T.Accent
			}
			ui.Icon(icons.IconSpark).Style(s.FontSize(15), s.TextColor(color))
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Text(skill.Name).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Text), s.SingleLine(true))
					if source != "" {
						kit.Badge(pal, source)
					}
					if enabled {
						kit.Badge(pal, "已启用")
					} else {
						kit.Badge(pal, "已停用")
					}
					if toggling {
						kit.StatusPill(pal, "running")
					}
				})
				description := Description(skill)
				if description == "" {
					description = i18n.T("无描述")
				}
				ui.Text(description).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
			})
			// Label the button with the action it performs (skills/set flips the
			// current state); a state label read as the opposite action.
			label := "启用"
			hint := "点击启用技能 "
			if enabled {
				label = "停用"
				hint = "点击停用技能 "
			}
			toggle := kit.PillButtonE(pal, fmt.Sprintf("skill-toggle:%d", index), i18n.T(label))
			toggle.Label(i18n.T(hint) + skill.Name)
			toggle.Tooltip(i18n.T(hint) + skill.Name)
			toggle.Disabled(busy)
			toggle.OnClick(func() {
				if !busy {
					p.Toggle(h, index)

				}

				kit.Repaint()
			})
		})
	})
}
