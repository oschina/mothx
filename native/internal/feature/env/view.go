package env

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// View renders the Native equivalent of Desktop's EnvPanel. It is
// capability-gated by manageEnv and only calls mothx/manage/env/get and
// mothx/manage/env/patch. Stored values are never returned by ACP, so each row
// shows a masked, empty input whose placeholder says a value is configured.
func (p *Panel) View(h Host, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(pal, "环境变量", "当前运行时未公开环境变量管理能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageEnv；当前版本不会显示或调用占位表单。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}

	if p.Loading && !p.Loaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取环境变量…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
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
		ui.Text(i18n.T("正在刷新环境变量…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	ui.Text(i18n.T("环境变量持久化在全局 env.json；ACP 只返回变量名，已保存的值不会回显。输入新值即可替换，留空不会改动已保存的值。")).
		Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))

	busy := p.Saving || p.Loading
	names := p.VisibleNames()

	kit.SettingsCard(pal, "已配置变量", "值仅可写入，不回显；删除会在保存时提交 unset。", func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			if len(names) == 0 {
				ui.Column().Style(s.Padding(14), s.Radius(9), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(4)).Children(func() {
					ui.Text(i18n.T("尚未配置环境变量")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text))
					ui.Text(i18n.T("在下方新增变量后保存即可写入 env.json。")).
						Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
				})
				return
			}
			for index, name := range names {
				if index > 0 {
					kit.Rule(pal)
				}
				p.variableRow(pal, name, p.Drafts[name], busy)
			}
		})
	})

	kit.SettingsCard(pal, "新增变量", "变量名与值会在本地暂存，点击保存后一次性提交。", func() {
		ui.Row().Style(s.Align(s.End), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Gap(3), s.Width(200)).Children(func() {
				ui.Text(i18n.T("变量名")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
				input := kit.StringInput(&p.NewName).
					Placeholder("MY_VARIABLE").Key("env-new-name").Style(s.FontSize(11.5), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T("新变量名"))
				input.Disabled(busy)
			})
			ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
				ui.Text(i18n.T("变量值")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
				input := kit.StringInput(&p.NewValue)
				input.Password(true)
				input.Placeholder(i18n.T("变量值，仅提交不回显")).Key("env-new-value").Style(s.FontSize(11.5), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T("新变量值"))
				input.Disabled(busy)
			})
			add := kit.PillButtonE(pal, "env-add", i18n.T("新增")).Label(i18n.T("暂存新环境变量"))
			add.Disabled(busy)
			add.OnClick(func() {
				if !busy {
					p.Add()

				}

				kit.Repaint()
			})
			save := kit.DarkButtonE(pal, "env-save", i18n.T("保存"))
			save.Label(i18n.T("保存环境变量")).Tooltip(i18n.T("通过 mothx/manage/env/patch 提交 set/unset"))
			save.Disabled(busy)
			save.OnClick(func() {
				if !busy {
					p.SaveChanges(h)

				}

				kit.Repaint()
			})
		})
	})
}

func (p *Panel) variableRow(pal kit.Palette, name string, draft *Draft, busy bool) {
	if draft == nil {
		return
	}
	// 平铺列表行：去掉逐条嵌套卡片底色，悬停浅高亮，分隔由外层虚线承担。
	row := ui.Row().Key("env-row:"+name).Style(s.Align(s.End), s.Gap(10), s.Padding(8, 14))
	row.Style(s.Hover(s.Background(pal.Hover.Alpha(0.55))))
	row.Children(func() {
		ui.Column().Style(s.Gap(2), s.Width(190)).Children(func() {
			ui.Text(name).Style(s.FontSize(11.5), s.FontWeight(650), s.TextColor(pal.T.Text), s.SingleLine(true))
			if draft.IsNew {
				kit.Badge(pal, "待新增")
			} else {
				kit.Badge(pal, "已配置")
			}
		})
		ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
			ui.Text(i18n.T("替换值（留空保持原值）")).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
			input := kit.StringInput(&draft.Value)
			input.Password(true)
			input.Placeholder(i18n.T("已配置，不显示原值")).Key("env-value:"+name).Style(s.FontSize(11.5), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T("环境变量 ") + name + i18n.T(" 的值"))
			input.Disabled(busy)
			input.OnChange(func() {
				draft.Touched = strings.TrimSpace(draft.Value) != ""
				kit.Repaint()
			})
		})
		remove := kit.PillButtonE(pal, "env-remove:"+name, i18n.T("删除")).Label(i18n.T("删除环境变量 ") + name)
		remove.Disabled(busy)
		remove.OnClick(func() {
			if !busy {
				p.Remove(name)

			}

			kit.Repaint()
		})
	})
}

func (p *Panel) errCard(h Host, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("环境变量管理不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.Capable(h) {
			kit.PillButtonE(pal, "env-retry", i18n.T("重试")).Label(i18n.T("重试加载环境变量")).OnClick(func() {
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
		} else if p.Saving {
			kit.StatusPill(pal, "running")
		}
		ui.Text(i18n.T(p.Status)).Style(s.FontSize(11), s.TextColor(color), s.Grow(1))
	})
}
