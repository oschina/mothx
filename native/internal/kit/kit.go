package kit

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
)

// Palette is the shared rendering palette. It is owned by the private kit
// package so business panels can render without importing the composition
// shell.
type Palette struct {
	T        *ui.Theme
	Sidebar  style.Color
	Bubble   style.Color
	Hover    style.Color
	Composer style.Color
	Chip     style.Color
	Thought  style.Color
	Active   style.Color
	ErrorBg  style.Color
	WarnBg   style.Color
	OkBg     style.Color
	// Dark 让共享组件在深浅主题下选择不同的层次关系（如设置卡片的浮起方向）。
	Dark bool
	// Canvas 是设置工作区的画布底色：比卡片低一档，保证白色卡片与背景可分辨。
	Canvas style.Color
}

// repaint is bumped by every handler that changes app state. The root view
// watches it and rebuilds the shell, reproducing the pre-1.0 immediate pass
// while elements keep their own mounted state between unrelated events.
var repaint = ui.NewSignal(0)

// Repaint asks the root view to build again after an event changed state.
func Repaint() { repaint.Set(repaint.Get() + 1) }

// RepaintSignal is the root view's dependency on Repaint.
func RepaintSignal() *ui.Signal[int] { return repaint }

func StringInput(p *string) *ui.TextInputElement {
	sig := ui.NewSignal(*p)
	t := ui.TextInput(sig)
	t.OnChange(func() { *p = sig.Get() })
	return t
}

func StringArea(p *string) *ui.TextAreaElement {
	sig := ui.NewSignal(*p)
	t := ui.TextArea(sig)
	t.OnChange(func() { *p = sig.Get() })
	return t
}

func BoolCheckbox(p *bool, label string) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.Checkbox(sig, label).OnChange(func() {
		*p = sig.Get()
		Repaint()
	})
}

// BoolCheckboxWith is BoolCheckbox with a dependent update: onChange runs after
// the bound value changed, so a caller can keep a write-only input in sync with
// its clear toggle.
func BoolCheckboxWith(p *bool, label string, onChange func()) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.Checkbox(sig, label).OnChange(func() {
		*p = sig.Get()
		if onChange != nil {
			onChange()
		}
		Repaint()
	})
}

func BoolSwitch(p *bool, label string) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.Switch(sig, label).OnChange(func() {
		*p = sig.Get()
		Repaint()
	})
}

func StringSelect(p *string, options []string) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.Select(sig, options).OnChange(func() {
		*p = sig.Get()
		Repaint()
	})
}

func StringCombobox(p *string, options []string) *ui.TextInputElement {
	sig := ui.NewSignal(*p)
	t := ui.Combobox(sig, options)
	t.OnChange(func() { *p = sig.Get() })
	return t
}

func IntTabs(p *int, labels ...string) *ui.ChoiceElement {
	sig := ui.NewSignal(*p)
	t := ui.Tabs(sig, labels...)
	t.OnChange(func() {
		*p = sig.Get()
		Repaint()
	})
	return t
}

func IntSegmented(p *int, labels ...string) *ui.ChoiceElement {
	sig := ui.NewSignal(*p)
	t := ui.Segmented(sig, labels...)
	t.OnChange(func() {
		*p = sig.Get()
		Repaint()
	})
	return t
}

func FloatSlider(p *float64, lo, hi float64) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.Slider(sig, lo, hi).OnChange(func() { *p = sig.Get() })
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
func IconButton(p Palette, icon *ui.SVG, label string, size float32, action func()) {
	b := ui.ButtonBase().Style(style.Width(28), style.Height(28), style.Radius(7), style.Justify(style.Center), style.Align(style.Center), style.Hover(style.Background(p.Hover)))
	b.Children(func() {
		ui.Icon(icon).Style(style.FontSize(size), style.TextColor(p.T.TextMuted))
	})
	b.Label(i18n.T(label)).Tooltip(i18n.T(label))
	b.OnClick(func() {
		action()
		Repaint()
	})
}

// Badge renders one compact metadata pill.
func Badge(p Palette, text string) {
	ui.Box().Style(style.Padding(2, 6), style.Radius(4), style.BorderWidth(1), style.BorderColor(p.T.Border)).Children(func() {
		ui.Text(i18n.T(text)).Style(style.FontSize(8), style.FontWeight(700), style.LetterSpacing(0.7), style.TextColor(p.T.TextMuted))
	})
}

// StatusPill renders the canonical status vocabulary shared by every panel.
func StatusPill(p Palette, status string) {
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
	ui.Box().Style(style.Padding(1, 6), style.Radius(999), style.Background(bg)).Children(func() {
		ui.Text(i18n.T(label)).Style(style.FontSize(9), style.TextColor(color))
	})
}

// PageHeader renders the shared page title block.
func PageHeader(p Palette, title, subtitle string) {
	ui.Column().Style(style.Margin(0, 0, 20, 0), style.Gap(4)).Children(func() {
		ui.Text(i18n.T(title)).Style(style.FontSize(19), style.FontWeight(700), style.TextColor(p.T.Text))
		ui.Text(i18n.T(subtitle)).Style(style.FontSize(12.5), style.TextColor(p.T.TextMuted), style.LineHeight(1.4))
	})
}

// PageContent is Desktop's PageInner: a centered column with fixed page
// padding. Pages keep their title and action rows inside it.
func PageContent(maxWidth float32, children func()) {
	ui.Column().Style(style.MaxWidth(maxWidth), style.Width(style.Percent(94)), style.Margin(0, style.AutoMargin), style.Padding(24, 0, 48, 0), style.Gap(14)).Children(children)
}

// SettingsCard renders the shared settings card shell. It now follows the
// reference group-card language (title/description outside the card, white
// raised card body) so every feature settings pane upgrades uniformly; use
// GroupCard + SettingRow when the body is a row list instead of a form.
func SettingsCard(p Palette, title, desc string, body func()) {
	SettingsCardAction(p, title, desc, nil, body)
}

// SettingsCardAction is SettingsCard with a trailing header control.
func SettingsCardAction(p Palette, title, desc string, action func(), body func()) {
	GroupCardAction(p, title, desc, action, func() {
		ui.Column().Style(style.Padding(12, 14), style.Gap(10)).Children(body)
	})
}

func SettingsTextInput(p Palette, key, label string, value *string) {
	SettingsTextInputWidth(p, key, label, value, 0)
}

// SettingsTextInputWidth 是限宽变体：width>0 时字段列（标签+输入框）收窄到该
// 宽度，数值/短参数不再撑满整行；width<=0 等同默认全宽。
func SettingsTextInputWidth(p Palette, key, label string, value *string, width float32) {
	column := ui.Column().Style(style.Gap(3))
	if width > 0 {
		column.Style(style.Width(width))
	}
	column.Children(func() {
		ui.Text(i18n.T(label)).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.T.TextMuted))
		StringInput(value).Key(key).Style(style.FontSize(12), style.Height(32), style.Padding(0, 8), style.Background(p.T.Background), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border))
	})
}

func SettingsTextArea(p Palette, key, label string, value *string, lines int) {
	ui.Column().Style(style.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.T.TextMuted))
		StringArea(value).Lines(lines, lines*3).Key(key).Style(style.FontSize(12), style.Padding(6, 8), style.Background(p.T.Background), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border))
	})
}

func SettingsSelect(p Palette, key, label string, options []string, value *string) ui.Element {
	var selectBox ui.Element
	ui.Column().Style(style.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.T.TextMuted))
		selectBox = StringSelect(value, options).Key(key).Style(style.FontSize(12), style.Height(32), style.Padding(0, 8), style.Background(p.T.Background), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border))
	})
	return selectBox
}

func SettingsTokenInput(p Palette, key, label string, value *string, configured bool, configuredText, unsetText string) {
	SettingsTokenInputWidth(p, key, label, value, configured, configuredText, unsetText, 0)
}

// SettingsTokenInputWidth 是 Token 字段的限宽变体：width>0 时整列收窄。
func SettingsTokenInputWidth(p Palette, key, label string, value *string, configured bool, configuredText, unsetText string, width float32) {
	column := ui.Column().Style(style.Gap(3))
	if width > 0 {
		column.Style(style.Width(width))
	}
	column.Children(func() {
		ui.Row().Style(style.Align(style.Baseline), style.Gap(6)).Children(func() {
			ui.Text(i18n.T(label)).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.T.TextMuted))
			status := unsetText
			if configured {
				status = configuredText
			}
			ui.Text("["+i18n.T(status)+"]").Style(style.FontSize(9.5), style.TextColor(p.T.TextMuted))
		})
		// A token is masked while it is typed, like every other secret field.
		StringInput(value).Password(true).
			Placeholder(i18n.T("输入新 Token…")).Key(key).Style(style.FontSize(12), style.Height(32), style.Padding(0, 8), style.Background(p.T.Background), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border))
	})
}

// fieldSurface 是二级面板字段控件的统一底色：与旧版输入框一致，各主题
// 都用 p.T.Background，保持"可编辑"质感的旧词汇。
func fieldSurface(p Palette) style.Color {
	return p.T.Background
}

// FieldTint 导出字段/内嵌块的统一底色，供各二级面板迁移旧样式时使用。
func FieldTint(p Palette) style.Color { return fieldSurface(p) }

// SmallPillButtonE 是行内小胶囊（26 高）：与头部主按钮、分段控件形成三级
// 尺寸节奏；danger 染红。返回 Element 以保留 Disabled/Label/Tooltip 链式。
// 样式沿用旧版扁平按钮：细边框、悬停染底，无投影与渐变。
func SmallPillButtonE(p Palette, key, label string, danger bool) ui.Element {
	border := p.T.Border
	text := p.T.Text
	if danger {
		border = p.T.Danger
		text = p.T.Danger
	}
	base := style.Of(style.Height(26), style.Padding(0, 10), style.Radius(7), style.BorderWidth(1), style.BorderColor(border), style.Align(style.Center), style.Justify(style.Center))
	if danger {
		base = style.Of(base, style.Background(p.ErrorBg))
	} else {
		base = style.Of(base, style.Hover(style.Background(p.Hover)))
	}
	b := ui.ButtonBase().Key(key).Style(base)
	b.Children(func() {
		ui.Text(i18n.T(label)).Style(style.FontSize(10.5), style.TextColor(text))
	})
	return b.Label(i18n.T(label))
}

// FieldInput 是二级面板统一风格的文本输入控件（32 高、8 圆角、可选限宽）。
// 返回 Element 以保留 Disabled/Placeholder/Label 等链式调用。
func FieldInput(p Palette, key, placeholder string, value *string, width float32) ui.Element {
	input := StringInput(value)
	if placeholder != "" {
		input.Placeholder(i18n.T(placeholder))
	}
	input.Key(key).Style(style.FontSize(12), style.Height(32), style.Padding(0, 8), style.Background(fieldSurface(p)), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border))
	if width > 0 {
		input.Style(style.Width(width))
	}
	return input.Element
}

// FieldPassword 与 FieldInput 相同，但输入内容遮罩显示。
func FieldPassword(p Palette, key, placeholder string, value *string, width float32) ui.Element {
	input := StringInput(value)
	input.Password(true)
	if placeholder != "" {
		input.Placeholder(i18n.T(placeholder))
	}
	input.Key(key).Style(style.FontSize(12), style.Height(32), style.Padding(0, 8), style.Background(fieldSurface(p)), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border))
	if width > 0 {
		input.Style(style.Width(width))
	}
	return input.Element
}

// FieldSelect 是统一风格的下拉控件；width 为 0 时占满可用宽度。
func FieldSelect(p Palette, key string, value *string, options []string, width float32) ui.Element {
	sel := StringSelect(value, options)
	sel.Key(key).Style(style.FontSize(12), style.Height(32), style.Padding(0, 8), style.Background(fieldSurface(p)), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border))
	if width > 0 {
		sel.Style(style.Width(width))
	}
	return sel
}

// FieldArea 是统一风格的多行输入。lines 为初始可见行数。
func FieldArea(p Palette, key, placeholder string, value *string, lines int) ui.Element {
	area := StringArea(value)
	area.Lines(lines, lines*3)
	if placeholder != "" {
		area.Placeholder(i18n.T(placeholder))
	}
	area.Key(key).Style(style.FontSize(12), style.Padding(6, 8), style.Background(fieldSurface(p)), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border))
	return area.Element
}

func PlanStepMarker(p Palette, status string) {
	color := p.T.Border
	switch status {
	case "completed":
		color = p.T.Accent
	case "in_progress", "running":
		color = p.T.Accent
	case "failed":
		color = p.T.Danger
	}
	box := ui.Box().Style(style.Width(15), style.Height(15), style.Radius(8), style.BorderWidth(1.5), style.BorderColor(color), style.Justify(style.Center), style.Align(style.Center), style.Margin(1, 0, 0, 0))
	switch status {
	case "completed":
		box.Style(style.Background(color)).Children(func() {
			ui.Icon(icons.IconCheck).Style(style.FontSize(9), style.TextColor(p.T.AccentText))
		})
	case "in_progress", "running":
		box.Children(func() {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(p.T.Accent))
		})
	case "failed":
		box.Children(func() {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(p.T.Danger))
		})
	}
}

func PlanProgressBar(p Palette, completed, total int) {
	percent := 0
	if total > 0 {
		percent = completed * 100 / total
	}
	const barWidth = 264
	ui.Row().Style(style.Height(8), style.Width(style.Percent(100)), style.Radius(4), style.Background(p.Chip), style.Overflow(style.Clip)).Children(func() {
		if percent > 0 {
			ui.Box().Style(style.Height(8), style.Width(float32(barWidth*percent/100)), style.Radius(4), style.Background(p.T.Accent))
		}
	})
}

func CopyButton(p Palette, text string) {
	c := ui.Current()
	b := ui.ButtonBase().Style(style.Padding(3, 6), style.Radius(6), style.Gap(4), style.Align(style.Center), style.Hover(style.Background(p.Hover)))
	b.Children(func() {
		ui.Icon(icons.IconFile).Style(style.FontSize(11), style.TextColor(p.T.TextMuted))
		ui.Text(i18n.T("复制")).Style(style.FontSize(9.8), style.TextColor(p.T.TextMuted))
	})
	b.Label(i18n.T("复制")).Tooltip(i18n.T("复制回复"))
	b.OnClick(func() {
		c.WriteClipboard(text)
		Repaint()
	})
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
func PageStat(p Palette, label, value, hint string) {
	ui.Column().Style(style.Width(190), style.Padding(11, 12), style.Radius(10), style.Background(p.T.Surface), style.BorderWidth(1), style.BorderColor(p.T.Border), style.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(style.FontSize(9.5), style.FontWeight(600), style.TextColor(p.T.TextMuted))
		ui.Text(i18n.T(value)).Style(style.FontSize(20), style.FontWeight(650), style.TextColor(p.T.Text))
		if hint != "" {
			ui.Text(i18n.T(hint)).Style(style.FontSize(9), style.TextColor(p.T.TextMuted), style.SingleLine(true))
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

// GroupCard is the settings group shell: the group title and description sit
// outside the card, and the card holds a row list. The card body follows the
// old flat design vocabulary (p.T.Surface with a hairline border, no shadow).
func GroupCard(p Palette, title, desc string, body func()) {
	GroupCardAction(p, title, desc, nil, body)
}

// GroupCardAction is GroupCard with a trailing header control, so an optional
// action (for example a manual site link) can sit beside the card title without
// changing the shared card body layout.
func GroupCardAction(p Palette, title, desc string, action func(), body func()) {
	ui.Column().Style(style.Gap(8)).Children(func() {
		ui.Row().Style(style.Align(style.Start), style.Gap(10), style.Padding(0, 2)).Children(func() {
			ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
				ui.Text(i18n.T(title)).Style(style.FontSize(13.5), style.FontWeight(650), style.TextColor(p.T.Text))
				if desc != "" {
					ui.Text(i18n.T(desc)).Style(style.FontSize(11), style.TextColor(p.T.TextMuted), style.LineHeight(1.45))
				}
			})
			if action != nil {
				action()
			}
		})
		card := ui.Column().Style(style.Radius(12), style.Background(p.T.Surface), style.BorderWidth(1), style.BorderColor(p.T.Border))
		card.Children(func() {
			body()
		})
	})
}

// SettingRow is one row inside a GroupCard: icon chip, title/description, and a
// trailing control, mirroring the reference settings row anatomy.
func SettingRow(p Palette, icon *ui.SVG, title, desc string, control func()) {
	row := ui.Row().Style(style.Padding(12, 14), style.Gap(12), style.Align(style.Center), style.Hover(style.Background(p.Hover)))
	row.Children(func() {
		ui.Box().Style(style.Width(34), style.Height(34), style.Radius(9), style.Background(p.Chip), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			ui.Icon(icon).Style(style.FontSize(15), style.TextColor(p.T.TextMuted))
		})
		ui.Column().Style(style.Gap(3), style.Grow(1)).Children(func() {
			ui.Text(i18n.T(title)).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.T.Text))
			if desc != "" {
				ui.Text(i18n.T(desc)).Style(style.FontSize(11), style.TextColor(p.T.TextMuted), style.LineHeight(1.5))
			}
		})
		if control != nil {
			control()
		}
	})
}

// Rule is the solid hairline between two rows of a group card, matching the
// old flat design's separator.
func Rule(p Palette) {
	ui.Box().Style(style.Height(1), style.Margin(0, 14), style.Background(p.T.Border))
}

// GroupRows stacks row builders with hairlines between them.
func GroupRows(p Palette, rows ...func()) {
	for i, row := range rows {
		if i > 0 {
			Rule(p)
		}
		row()
	}
}

// PillButton is the secondary control: the old flat bordered pill that fills
// with the hover tone on hover.
func PillButton(p Palette, key, label string, action func()) {
	b := ui.ButtonBase().Key(key).Style(style.Height(30), style.Padding(0, 12), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border), style.Align(style.Center), style.Justify(style.Center), style.Hover(style.Background(p.Hover)))
	b.Children(func() {
		ui.Text(i18n.T(label)).Style(style.FontSize(11.5), style.TextColor(p.T.Text))
	})
	b.Label(i18n.T(label))
	b.OnClick(func() {
		action()
		Repaint()
	})
}

// PillButtonE mirrors PillButton for call sites that keep Element semantics
// (Clicked, Disabled, Label chaining) inside feature panes.
func PillButtonE(p Palette, key, label string) ui.Element {
	b := ui.ButtonBase().Key(key).Style(style.Height(30), style.Padding(0, 12), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border), style.Align(style.Center), style.Justify(style.Center), style.Hover(style.Background(p.Hover)))
	b.Children(func() {
		ui.Text(i18n.T(label)).Style(style.FontSize(11.5), style.TextColor(p.T.Text))
	})
	return b.Label(i18n.T(label)).Tooltip(i18n.T(label))
}

// DarkButtonE mirrors DarkButton for call sites that keep Element semantics.
func DarkButtonE(p Palette, key, label string) ui.Element {
	b := ui.ButtonBase().Key(key).Style(style.Height(30), style.Padding(0, 14), style.Radius(8), style.Background(p.T.Text), style.Align(style.Center), style.Justify(style.Center), style.Hover(style.Background(p.T.Text.Alpha(0.85))))
	b.Children(func() {
		ui.Text(i18n.T(label)).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.T.Background))
	})
	return b.Label(i18n.T(label)).Tooltip(i18n.T(label))
}

// DarkButton is the primary control: a flat ink-colored pill.
func DarkButton(p Palette, key, label string, action func()) {
	b := ui.ButtonBase().Key(key).Style(style.Height(30), style.Padding(0, 14), style.Radius(8), style.Background(p.T.Text), style.Align(style.Center), style.Justify(style.Center), style.Hover(style.Background(p.T.Text.Alpha(0.85))))
	b.Children(func() {
		ui.Text(i18n.T(label)).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.T.Background))
	})
	b.Label(i18n.T(label))
	b.OnClick(func() {
		action()
		Repaint()
	})
}
