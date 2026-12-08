package memory

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/feature/host"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// View renders the Native equivalent of the Desktop MemoryPanel inside the
// Settings View. It is capability-gated by manageMemory and only calls
// mothx/manage/memory/get and mothx/manage/memory/put; the panel never reads
// memory.md or settings.json directly.
func (p *Panel) View(h host.Base, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(pal, "全局记忆", "当前运行时未公开记忆管理能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageMemory；当前版本不会显示或调用占位表单。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}

	if p.Loading && !p.Loaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取全局记忆…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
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
		ui.Text(i18n.T("正在刷新全局记忆…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	desc := "全局 memory.md 文本；保存会通过 memory/put 整体替换该文件。"
	if path := strings.TrimSpace(p.Path); path != "" {
		desc = i18n.T("文件 ") + path + " · " + i18n.T(desc)
	}
	kit.SettingsCard(pal, "全局记忆", desc, func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(i18n.T("记忆内容")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted), s.Grow(1))
				if source := strings.TrimSpace(p.Source); source != "" {
					kit.Badge(pal, source)
				}
				kit.Badge(pal, "memory.md")
			})
			area := kit.StringArea(&p.Content).
				Lines(10, 20).
				Placeholder(i18n.T("在这里记录希望 Agent 长期遵守的全局记忆…")).Key("memory-content").
				Style(s.FontSize(12), s.LineHeight(1.45), s.Padding(8, 10), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).
				Label("memory.md")
			area.Disabled(p.Saving)

			current := ContentBytes(p.Content)
			over := !ContentValid(p.Content)
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				color := pal.T.TextMuted
				if over {
					color = pal.T.Danger
				}
				ui.Text(i18n.Tf("大小：%d 字节 · 当前 %d 字节 · 上限 1 MB（%d 字节）", p.Size, current, MaxBytes)).
					Style(s.FontSize(10), s.TextColor(color), s.Grow(1))
				ui.Text(i18n.T("更新时间：")+i18n.T(UpdatedAtLabel(p.UpdatedAt))).
					Style(s.FontSize(10), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
			})
			if over {
				ui.Text(i18n.Tf("内容超过 1 MB 上限 %d 字节，必须缩减后才能保存。", current-MaxBytes)).
					Style(s.FontSize(10.5), s.TextColor(pal.T.Danger)).Selectable()
			}

			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				if p.Saving {
					kit.StatusPill(pal, "running")
				}
				save := kit.DarkButtonE(pal, "memory-save", i18n.T("保存记忆"))
				save.Label(i18n.T("保存全局记忆")).Tooltip(i18n.T("通过 mothx/manage/memory/put 整体替换 memory.md"))
				save.Disabled(p.Saving || p.Loading || over)
				save.OnClick(func() {
					if !p.Saving && !p.Loading && !over {
						p.SaveContent(h)

					}

					kit.Repaint()
				})
			})
		})
	})
}

func UpdatedAtLabel(updatedAt string) string {
	updatedAt = strings.TrimSpace(updatedAt)
	if updatedAt == "" {
		return "尚未写入"
	}
	parsed, err := time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, updatedAt)
	}
	if err != nil {
		return updatedAt
	}
	relative := kit.RelativeTime(updatedAt)
	if relative == "" {
		return parsed.Local().Format("2006-01-02 15:04:05")
	}
	return relative + " · " + parsed.Local().Format("2006-01-02 15:04:05")
}

func (p *Panel) errCard(h host.Base, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("记忆管理不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.Capable(h) {
			kit.PillButtonE(pal, "memory-retry", i18n.T("重试")).Label(i18n.T("重试加载全局记忆")).OnClick(func() {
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
