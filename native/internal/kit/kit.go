package kit

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
)

// Palette is the shared rendering palette. It is owned by the private kit
// package so business panels can render without importing the composition
// shell.
type Palette struct {
	T        *ui.Theme
	Sidebar  ui.Color
	Bubble   ui.Color
	Hover    ui.Color
	Composer ui.Color
	Chip     ui.Color
	Thought  ui.Color
	Active   ui.Color
	ErrorBg  ui.Color
	WarnBg   ui.Color
	OkBg     ui.Color
	// Dark 让共享组件在深浅主题下选择不同的层次关系（如设置卡片的浮起方向）。
	Dark bool
	// Canvas 是设置工作区的画布底色：比卡片低一档，保证白色卡片与背景可分辨。
	Canvas ui.Color
}

// Veiled projects the translucent chrome surfaces Desktop uses over an app-wide
// background so text stays readable on any image. Dialogs and menus keep their
// opaque theme surfaces.
func (p Palette) Veiled() Palette {
	p.T.Background = p.T.Background.Alpha(0.72)
	p.Sidebar = p.Sidebar.Alpha(0.72)
	p.Bubble = p.Bubble.Alpha(0.82)
	p.Hover = p.Hover.Alpha(0.72)
	p.Composer = p.Composer.Alpha(0.82)
	p.Chip = p.Chip.Alpha(0.82)
	p.Thought = p.Thought.Alpha(0.82)
	return p
}

// IconButton renders one compact icon action.
func IconButton(c *ui.Context, p Palette, icon *ui.SVG, label string, size float32, action func()) bool {
	b := ui.ButtonBase(c).Size(28, 28).Radius(7).Justify(ui.Center).AlignItems(ui.Center)
	if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(size).TextColor(p.T.TextMuted)
	})
	b.Label(i18n.T(label)).Tooltip(i18n.T(label))
	if b.Clicked() {
		action()
		return true
	}
	return false
}

// Badge renders one compact metadata pill.
func Badge(c *ui.Context, p Palette, text string) {
	ui.Box(c).Padding(2, 6).Radius(4).Border(1, p.T.Border).Children(func() {
		ui.Text(c, i18n.T(text)).FontSize(8).FontWeight(700).LetterSpacing(0.7).TextColor(p.T.TextMuted)
	})
}

// StatusPill renders the canonical status vocabulary shared by every panel.
func StatusPill(c *ui.Context, p Palette, status string) {
	label := status
	color := p.T.TextMuted
	bg := p.Chip
	switch status {
	case "pending":
		label = i18n.T("等待")
	case "in_progress", "running":
		label = i18n.T("运行中")
		color = p.T.Accent
		bg = p.Active
	case "completed":
		label = i18n.T("完成")
		color = p.T.Success
		bg = p.OkBg
	case "failed":
		label = i18n.T("失败")
		color = p.T.Danger
		bg = p.ErrorBg
	case "cancelled":
		label = i18n.T("已取消")
	case "incomplete":
		label = i18n.T("未完成")
		color = p.T.Warning
		bg = p.WarnBg
	case "正在另一进程执行", "正在此进程执行", "远端任务仍在执行":
		color = p.T.Accent
		bg = p.Active
	case "Session 正被占用", "正在恢复遗留执行", "正在确认执行状态":
		color = p.T.Warning
		bg = p.WarnBg
	case "遗留执行恢复失败":
		color = p.T.Danger
		bg = p.ErrorBg
	case "无法确认执行状态":
		color = p.T.TextMuted
		bg = p.Chip
	default:
		label = i18n.T(label)
	}
	ui.Box(c).Padding(1, 6).Radius(999).Background(bg).Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(9).TextColor(color)
	})
}

// PageHeader renders the shared page title block.
func PageHeader(c *ui.Context, p Palette, title, subtitle string) {
	ui.Column(c).Margin(0, 0, 20, 0).Gap(4).Children(func() {
		ui.Text(c, i18n.T(title)).FontSize(19).FontWeight(700).TextColor(p.T.Text)
		ui.Text(c, i18n.T(subtitle)).FontSize(12.5).TextColor(p.T.TextMuted).LineHeight(1.4)
	})
}

// PageContent is Desktop's PageInner: a centered column with fixed page
// padding. Pages keep their title and action rows inside it.
func PageContent(c *ui.Context, maxWidth float32, children func()) {
	ui.Column(c).MaxWidth(maxWidth).WidthPercent(94).Margin(0, ui.Auto).
		Padding(24, 0, 48, 0).Gap(14).Children(children)
}

// SettingsCard renders the shared settings card shell. It now follows the
// reference group-card language (title/description outside the card, white
// raised card body) so every feature settings pane upgrades uniformly; use
// GroupCard + SettingRow when the body is a row list instead of a form.
func SettingsCard(c *ui.Context, p Palette, title, desc string, body func()) {
	GroupCard(c, p, title, desc, func() {
		ui.Column(c).Padding(12, 14).Gap(10).Children(body)
	})
}

func SettingsTextInput(c *ui.Context, p Palette, key, label string, value *string) {
	SettingsTextInputWidth(c, p, key, label, value, 0)
}

// SettingsTextInputWidth 是限宽变体：width>0 时字段列（标签+输入框）收窄到该
// 宽度，数值/短参数不再撑满整行；width<=0 等同默认全宽。
func SettingsTextInputWidth(c *ui.Context, p Palette, key, label string, value *string, width float32) {
	column := ui.Column(c).Gap(3)
	if width > 0 {
		column.Width(width)
	}
	column.Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(10.5).FontWeight(600).TextColor(p.T.TextMuted)
		ui.TextInput(c.Key(key), value).FontSize(12).Height(32).Padding(0, 8).
			Background(p.T.Background).Radius(8).Border(1, p.T.Border)
	})
}

func SettingsTextArea(c *ui.Context, p Palette, key, label string, value *string, lines int) {
	ui.Column(c).Gap(3).Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(10.5).FontWeight(600).TextColor(p.T.TextMuted)
		ui.TextAreaBase(c.Key(key), value).FontSize(12).Lines(lines, lines*3).
			Padding(6, 8).Background(p.T.Background).Radius(8).Border(1, p.T.Border)
	})
}

func SettingsSelect(c *ui.Context, p Palette, key, label string, options []string, value *string) {
	ui.Column(c).Gap(3).Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(10.5).FontWeight(600).TextColor(p.T.TextMuted)
		ui.Select(c, value, options).FontSize(12).Height(32).Padding(0, 8).
			Background(p.T.Background).Radius(8).Border(1, p.T.Border)
	})
}

func SettingsTokenInput(c *ui.Context, p Palette, key, label string, value *string, configured bool, configuredText, unsetText string) {
	SettingsTokenInputWidth(c, p, key, label, value, configured, configuredText, unsetText, 0)
}

// SettingsTokenInputWidth 是 Token 字段的限宽变体：width>0 时整列收窄。
func SettingsTokenInputWidth(c *ui.Context, p Palette, key, label string, value *string, configured bool, configuredText, unsetText string, width float32) {
	column := ui.Column(c).Gap(3)
	if width > 0 {
		column.Width(width)
	}
	column.Children(func() {
		ui.Row(c).AlignItems(ui.Baseline).Gap(6).Children(func() {
			ui.Text(c, i18n.T(label)).FontSize(10.5).FontWeight(600).TextColor(p.T.TextMuted)
			status := unsetText
			if configured {
				status = configuredText
			}
			ui.Text(c, "["+i18n.T(status)+"]").FontSize(9.5).TextColor(p.T.TextMuted)
		})
		// A token is masked while it is typed, like every other secret field.
		ui.TextInput(c.Key(key), value).Password().FontSize(12).Height(32).Padding(0, 8).
			Placeholder(i18n.T("输入新 Token…")).Background(p.T.Background).Radius(8).Border(1, p.T.Border)
	})
}

// fieldSurface 是二级面板字段控件的统一底色：浅色用芯片灰、深色用近黑，
// 让输入框在白色卡片上有可分辨的"可编辑"质感。
func fieldSurface(p Palette) ui.Color {
	if p.Dark {
		return p.T.Background
	}
	return p.Chip
}

// FieldTint 导出字段/内嵌块的统一底色，供各二级面板迁移旧样式时使用。
func FieldTint(p Palette) ui.Color { return fieldSurface(p) }

// SmallPillButtonE 是行内小胶囊（26 高）：与头部主按钮、分段控件形成三级
// 尺寸节奏；danger 染红。返回 Element 以保留 Disabled/Label/Tooltip 链式。
func SmallPillButtonE(c *ui.Context, p Palette, key, label string, danger bool) ui.Element {
	bg := p.Composer
	if p.Dark {
		bg = p.T.Surface
	}
	border := p.T.Border
	text := p.T.Text
	if danger {
		bg = p.ErrorBg
		border = p.T.Danger
		text = p.T.Danger
	}
	b := ui.ButtonBase(c.Key(key)).Height(26).Padding(0, 10).Radius(7).
		Background(bg).Border(1, border).AlignItems(ui.Center).Justify(ui.Center)
	if b.Hovered() {
		if danger {
			b.Background(p.ErrorBg)
		} else {
			b.Background(p.Hover)
			b.Border(1, p.T.Accent.Alpha(0.45))
		}
		b.Shadow(0, 2, 6, 0, ui.RGBA(24, 34, 46, 0.10))
	}
	b.Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(10.5).TextColor(text)
	})
	return b.Label(i18n.T(label))
}

// FieldInput 是二级面板统一风格的文本输入控件（32 高、8 圆角、可选限宽）。
// 返回 Element 以保留 Disabled/Placeholder/Label 等链式调用。
func FieldInput(c *ui.Context, p Palette, key, placeholder string, value *string, width float32) ui.Element {
	input := ui.TextInput(c.Key(key), value).FontSize(12).Height(32).Padding(0, 8).
		Background(fieldSurface(p)).Radius(8).Border(1, p.T.Border)
	if placeholder != "" {
		input.Placeholder(i18n.T(placeholder))
	}
	if width > 0 {
		input.Width(width)
	}
	return input
}

// FieldPassword 与 FieldInput 相同，但输入内容遮罩显示。
func FieldPassword(c *ui.Context, p Palette, key, placeholder string, value *string, width float32) ui.Element {
	input := FieldInput(c, p, key, placeholder, value, width)
	input.Password()
	return input
}

// FieldSelect 是统一风格的下拉控件；width 为 0 时占满可用宽度。
func FieldSelect(c *ui.Context, p Palette, key string, value *string, options []string, width float32) ui.Element {
	sel := ui.Select(c.Key(key), value, options).FontSize(12).Height(32).Padding(0, 8).
		Background(fieldSurface(p)).Radius(8).Border(1, p.T.Border)
	if width > 0 {
		sel.Width(width)
	}
	return sel
}

// FieldArea 是统一风格的多行输入。lines 为初始可见行数。
func FieldArea(c *ui.Context, p Palette, key, placeholder string, value *string, lines int) ui.Element {
	area := ui.TextAreaBase(c.Key(key), value).FontSize(12).Lines(lines, lines*3).
		Padding(6, 8).Background(fieldSurface(p)).Radius(8).Border(1, p.T.Border)
	if placeholder != "" {
		area.Placeholder(i18n.T(placeholder))
	}
	return area
}

func PlanStepMarker(c *ui.Context, p Palette, status string) {
	color := p.T.Border
	switch status {
	case "completed":
		color = p.T.Accent
	case "in_progress", "running":
		color = p.T.Accent
	case "failed":
		color = p.T.Danger
	}
	box := ui.Box(c).Size(15, 15).Radius(8).Border(1.5, color).
		Justify(ui.Center).AlignItems(ui.Center).Margin(1, 0, 0, 0)
	switch status {
	case "completed":
		box.Background(color).Children(func() {
			ui.Icon(c, icons.IconCheck).FontSize(9).TextColor(p.T.AccentText)
		})
	case "in_progress", "running":
		box.Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(p.T.Accent)
		})
	case "failed":
		box.Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(p.T.Danger)
		})
	}
}

func PlanProgressBar(c *ui.Context, p Palette, completed, total int) {
	percent := 0
	if total > 0 {
		percent = completed * 100 / total
	}
	const barWidth = 264
	ui.Row(c).Height(8).WidthPercent(100).Radius(4).Background(p.Chip).Clip().Children(func() {
		if percent > 0 {
			ui.Box(c).Height(8).Width(float32(barWidth * percent / 100)).Radius(4).Background(p.T.Accent)
		}
	})
}

func CopyButton(c *ui.Context, p Palette, text string) {
	b := ui.ButtonBase(c).Padding(3, 6).Radius(6).Gap(4).AlignItems(ui.Center)
	if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		ui.Icon(c, icons.IconFile).FontSize(11).TextColor(p.T.TextMuted)
		ui.Text(c, i18n.T("复制")).FontSize(9.8).TextColor(p.T.TextMuted)
	})
	b.Label(i18n.T("复制")).Tooltip(i18n.T("复制回复"))
	if b.Clicked() {
		c.Services().WriteClipboard(text)
	}
}

// FormatThoughtDuration renders reasoning time compactly: 0.4s, 12s, or 1m 05s.
func FormatThoughtDuration(d time.Duration) string {
	if d < 100*time.Millisecond {
		return "<0.1s"
	}
	if d < time.Second {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	total := int(d.Round(time.Second) / time.Second)
	if total < 60 {
		return fmt.Sprintf("%ds", total)
	}
	minutes, seconds := total/60, total%60
	if seconds == 0 {
		return fmt.Sprintf("%dm", minutes)
	}
	return fmt.Sprintf("%dm %02ds", minutes, seconds)
}

// ThoughtPreview projects the compact tail of a still-streaming thought for
// the collapsed live row, mirroring Desktop's 600-character preview window.
func ThoughtPreview(text string) string {
	runes := []rune(text)
	if len(runes) > 600 {
		runes = runes[len(runes)-600:]
	}
	return strings.Join(strings.Fields(string(runes)), " ")
}

func HumanCount(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	if n < 1_000_000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprintf("%.1fm", float64(n)/1_000_000)
}

func MediaLabel(media string) string {
	if media == "" {
		return ""
	}
	return " · " + media
}

func HumanBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

// PageStat renders one compact page metric card.
func PageStat(c *ui.Context, p Palette, label, value, hint string) {
	ui.Column(c).Width(190).Padding(11, 12).Radius(10).Background(p.T.Surface).
		Border(1, p.T.Border).Gap(3).Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(9.5).FontWeight(600).TextColor(p.T.TextMuted)
		ui.Text(c, i18n.T(value)).FontSize(20).FontWeight(650).TextColor(p.T.Text)
		if hint != "" {
			ui.Text(c, i18n.T(hint)).FontSize(9).TextColor(p.T.TextMuted).SingleLine()
		}
	})
}

// RelativeTime renders a canonical RFC3339 timestamp for compact metadata.
func RelativeTime(iso string) string {
	if iso == "" {
		return ""
	}
	tm, err := time.Parse(time.RFC3339Nano, iso)
	if err != nil {
		if tm, err = time.Parse(time.RFC3339, iso); err != nil {
			return ""
		}
	}
	d := time.Since(tm)
	if i18n.CurrentLocale() == "en" {
		switch {
		case d < time.Minute:
			return "just now"
		case d < time.Hour:
			return fmt.Sprintf("%dm ago", int(d.Minutes()))
		case d < 24*time.Hour:
			return fmt.Sprintf("%dh ago", int(d.Hours()))
		case d < 7*24*time.Hour:
			return fmt.Sprintf("%dd ago", int(d.Hours()/24))
		case d < 365*24*time.Hour:
			return tm.Format("Jan 02")
		default:
			return tm.Format("2006-01-02")
		}
	}
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%d 天", int(d.Hours()/24))
	case d < 365*24*time.Hour:
		return tm.Format("01-02")
	default:
		return tm.Format("2006-01-02")
	}
}

// TruncateOneLine keeps a single-line metadata preview bounded by runes.
func TruncateOneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if n <= 0 {
		if s == "" {
			return ""
		}
		return "…"
	}
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}

// GroupCard is the reference settings language: the group title and description
// sit outside the card, and the white card holds a row list. SettingsCard stays
// untouched for consumers outside the settings view.
func GroupCard(c *ui.Context, p Palette, title, desc string, body func()) {
	ui.Column(c).Gap(8).Children(func() {
		ui.Column(c).Gap(2).Padding(0, 2).Children(func() {
			ui.Text(c, i18n.T(title)).FontSize(13.5).FontWeight(650).TextColor(p.T.Text)
			if desc != "" {
				ui.Text(c, i18n.T(desc)).FontSize(11).TextColor(p.T.TextMuted).LineHeight(1.45)
			}
		})
		// 卡片始终比画布亮一档：浅色主题为纯白浮起，深色主题用抬升灰；
		// 悬停时加投影，给行列表一个可感知的"高级"层次与可点性暗示。
		cardBg := p.Composer
		if p.Dark {
			cardBg = p.T.Surface
		}
		card := ui.Column(c).Radius(12).Background(cardBg).Border(1, p.T.Border)
		if p.Dark {
			card.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.35))
		} else {
			card.Shadow(0, 1, 3, 0, ui.RGBA(24, 34, 46, 0.05))
		}
		if card.Hovered() {
			card.Shadow(0, 8, 24, 0, ui.RGBA(24, 34, 46, 0.12))
		}
		card.Children(func() {
			body()
		})
	})
}

// SettingRow is one row inside a GroupCard: icon chip, title/description, and a
// trailing control, mirroring the reference settings row anatomy.
func SettingRow(c *ui.Context, p Palette, icon *ui.SVG, title, desc string, control func()) {
	row := ui.Row(c).Padding(12, 14).Gap(12).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(p.Hover.Alpha(0.55))
	}
	row.Children(func() {
		ui.Box(c).Width(34).Height(34).Radius(9).Background(p.Chip).
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).FontSize(15).TextColor(p.T.TextMuted)
		})
		ui.Column(c).Gap(3).Grow(1).Children(func() {
			ui.Text(c, i18n.T(title)).FontSize(12.5).FontWeight(600).TextColor(p.T.Text)
			if desc != "" {
				ui.Text(c, i18n.T(desc)).FontSize(11).TextColor(p.T.TextMuted).LineHeight(1.5)
			}
		})
		if control != nil {
			control()
		}
	})
}

// DashedRule is the hairline between two rows of a group card.
func DashedRule(c *ui.Context, p Palette) {
	ui.Box(c).Height(1).Margin(0, 14).BorderWidth(1, 0, 0, 0).
		BorderColor(p.T.Border).BorderStyle(ui.BorderDashed)
}

// GroupRows stacks row builders with dashed hairlines between them.
func GroupRows(c *ui.Context, p Palette, rows ...func()) {
	for i, row := range rows {
		if i > 0 {
			DashedRule(c, p)
		}
		row()
	}
}

// PillButton is the reference secondary control: a raised white pill with a
// quiet border that lifts and tints toward the accent on hover.
func PillButton(c *ui.Context, p Palette, key, label string, action func()) bool {
	bg := p.Composer
	if p.Dark {
		bg = p.T.Surface
	}
	b := ui.ButtonBase(c.Key(key)).Height(30).Padding(0, 12).Radius(8).
		Background(bg).Border(1, p.T.Border).AlignItems(ui.Center).Justify(ui.Center)
	if b.Hovered() {
		b.Background(p.Hover)
		b.Border(1, p.T.Accent.Alpha(0.45))
		b.Shadow(0, 2, 6, 0, ui.RGBA(24, 34, 46, 0.10))
	}
	b.Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(11.5).TextColor(p.T.Text)
	})
	b.Label(i18n.T(label))
	if b.Clicked() {
		action()
		return true
	}
	return false
}

// PillButtonE mirrors PillButton for call sites that keep Element semantics
// (Clicked, Disabled, Label chaining) inside feature panes.
func PillButtonE(c *ui.Context, p Palette, key, label string) ui.Element {
	bg := p.Composer
	if p.Dark {
		bg = p.T.Surface
	}
	b := ui.ButtonBase(c.Key(key)).Height(30).Padding(0, 12).Radius(8).
		Background(bg).Border(1, p.T.Border).AlignItems(ui.Center).Justify(ui.Center)
	if b.Hovered() {
		b.Background(p.Hover)
		b.Border(1, p.T.Accent.Alpha(0.45))
		b.Shadow(0, 2, 6, 0, ui.RGBA(24, 34, 46, 0.10))
	}
	b.Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(11.5).TextColor(p.T.Text)
	})
	return b.Label(i18n.T(label)).Tooltip(i18n.T(label))
}

// DarkButtonE mirrors DarkButton for call sites that keep Element semantics.
func DarkButtonE(c *ui.Context, p Palette, key, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(30).Padding(0, 14).Radius(8).
		Background(p.T.Text).AlignItems(ui.Center).Justify(ui.Center)
	if b.Hovered() {
		b.Background(p.T.Text.Alpha(0.85))
		b.Translate(0, -1)
		b.Shadow(0, 6, 14, 0, ui.RGBA(0, 0, 0, 0.18))
	}
	b.Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(11.5).FontWeight(600).TextColor(p.T.Background)
	})
	return b.Label(i18n.T(label)).Tooltip(i18n.T(label))
}

// DarkButton is the reference primary control: an ink-colored pill with a
// hover lift.
func DarkButton(c *ui.Context, p Palette, key, label string, action func()) bool {
	b := ui.ButtonBase(c.Key(key)).Height(30).Padding(0, 14).Radius(8).
		Background(p.T.Text).AlignItems(ui.Center).Justify(ui.Center)
	if b.Hovered() {
		b.Background(p.T.Text.Alpha(0.85))
		b.Translate(0, -1)
		b.Shadow(0, 6, 14, 0, ui.RGBA(0, 0, 0, 0.18))
	}
	b.Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(11.5).FontWeight(600).TextColor(p.T.Background)
	})
	b.Label(i18n.T(label))
	if b.Clicked() {
		action()
		return true
	}
	return false
}
