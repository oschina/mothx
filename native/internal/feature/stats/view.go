package stats

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/feature/host"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// View 是统计页的高级破圈布局：KPI 火花条带（大读数 + 迷你趋势条 + 前后半段
// 变化徽章）、滑轨窗口工具栏、Tokens 构成环、渐变趋势柱与明细行列表。
// 数据全部来自 mothx/manage/stats/*，不产生任何本地派生事实（变化百分比只是
// 对同一窗口内数据的比例计算）。
func (p *Panel) View(h host.Base, c *ui.Context, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(c, pal, "使用统计", "当前运行时未公开使用统计能力。", func() {
			ui.Text(c, i18n.T("需要 ACP 能力 manageStats；当前版本不会显示或调用占位图表。")).
				FontSize(11).TextColor(pal.T.TextMuted).LineHeight(1.45)
		})
		return
	}
	if p.Loading && !p.Loaded {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, icons.IconRefresh).FontSize(13).TextColor(pal.T.TextMuted)
			ui.Text(c, i18n.T("正在读取使用统计…")).FontSize(12).TextColor(pal.T.TextMuted)
		})
		return
	}
	if p.Err != "" {
		p.errCard(h, c, pal, p.Err)
		if !p.Loaded {
			return
		}
	}
	if p.Status != "" || (p.Loading && p.Loaded) {
		p.statusBanner(c, pal)
	}
	p.kpiBand(c, pal)
	p.toolbarCard(h, c, pal)
	p.tokenShareCard(c, pal)
	p.trendCard(c, pal)
	p.detailCard(c, pal)
}

// kpiBand 是四张 KPI 卡：运行主卡（Accent 淡染）+ 会话/Tokens/成本，卡底附
// 迷你趋势条，副标题给出输入/输出拆分与前后半段变化。
func (p *Panel) kpiBand(c *ui.Context, pal kit.Palette) {
	summary := p.Summary
	tokens := TokensTotal(summary.Tokens)
	runSeries := seriesFromPoints(p.Points, func(pt PointView) float64 { return float64(pt.Runs) })
	tokenSeries := seriesFromPoints(p.Points, func(pt PointView) float64 { return float64(pt.Tokens) })
	ui.Row(c).Gap(10).Children(func() {
		p.kpiCard(c, pal, "运行", fmt.Sprintf("%d", summary.Runs), p.deltaChip(pal, runSeries), runSeries, pal.T.Accent, pal.Active, 1.3)
		p.kpiCard(c, pal, "会话", fmt.Sprintf("%d", summary.Sessions), "", nil, pal.T.Text, fieldCard(pal), 1)
		p.kpiCard(c, pal, "Tokens", FormatTokenCount(tokens),
			i18n.Tf("输入 %s · 输出 %s", FormatTokenCount(summary.Tokens.Input), FormatTokenCount(summary.Tokens.Output)),
			tokenSeries, pal.T.Accent, fieldCard(pal), 1)
		p.kpiCard(c, pal, "成本", FormatCost(summary.Cost), untilLabel(summary.Until), nil, pal.T.Text, fieldCard(pal), 1)
	})
	if summary.Cost == 0 {
		ui.Text(c, i18n.T("当前统计 schema 不记录价格，成本恒为 0；这是 ACP 侧已记录的限制，而非本地隐藏。")).
			FontSize(9.5).TextColor(pal.T.TextMuted).LineHeight(1.35)
	}
}

func untilLabel(until string) string {
	if until == "" {
		return ""
	}
	return i18n.T("截至 ") + until
}

func fieldCard(pal kit.Palette) ui.Color {
	if pal.Dark {
		return pal.T.Surface
	}
	return pal.Composer
}

// deltaChip 计算窗口后半段相对前半段的变化；数据不足或前半段为 0 时不显示。
func (p *Panel) deltaChip(pal kit.Palette, series []float64) string {
	if len(series) < 4 {
		return ""
	}
	half := len(series) / 2
	var before, after float64
	for _, v := range series[:half] {
		before += v
	}
	for _, v := range series[half:] {
		after += v
	}
	if before <= 0 || after <= 0 {
		return ""
	}
	delta := (after - before) / before * 100
	sign := "+"
	if delta < 0 {
		sign = ""
	}
	return i18n.T("较前半段") + fmt.Sprintf(" %s%.0f%%", sign, delta)
}

func (p *Panel) kpiCard(c *ui.Context, pal kit.Palette, label, value, sub string, series []float64, accent, bg ui.Color, grow float32) {
	card := ui.Column(c).Grow(grow).Padding(12, 14).Radius(12).Background(bg).Border(1, pal.T.Border).Gap(3)
	if card.Hovered() {
		card.Shadow(0, 8, 24, 0, ui.RGBA(24, 34, 46, 0.12))
	} else if pal.Dark {
		card.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.35))
	} else {
		card.Shadow(0, 1, 3, 0, ui.RGBA(24, 34, 46, 0.05))
	}
	card.Children(func() {
		ui.Text(c, i18n.T(label)).FontSize(10).FontWeight(650).TextColor(pal.T.TextMuted).SingleLine()
		ui.Text(c, value).FontSize(21).FontWeight(800).TextColor(accent).SingleLine()
		if sub != "" {
			ui.Text(c, sub).FontSize(9).TextColor(pal.T.TextMuted).SingleLine()
		}
		p.sparkBars(c, pal, series, accent)
	})
}

// sparkBars 是卡底的迷你趋势条：均匀采样 ≤16 个点，按高度比例绘制。
func (p *Panel) sparkBars(c *ui.Context, pal kit.Palette, series []float64, accent ui.Color) {
	ui.Row(c).Height(18).Gap(2).AlignItems(ui.End).Children(func() {
		const cells = 16
		if len(series) == 0 {
			ui.Box(c).Grow(1).Height(2).Background(pal.Chip).Radius(1)
			return
		}
		max := 0.0
		for _, v := range series {
			if v > max {
				max = v
			}
		}
		if max <= 0 {
			ui.Box(c).Grow(1).Height(2).Background(pal.Chip).Radius(1)
			return
		}
		step := float64(len(series)) / cells
		for i := 0; i < cells; i++ {
			idx := int(float64(i) * step)
			if idx >= len(series) {
				idx = len(series) - 1
			}
			height := float32(series[idx]/max)*16 + 2
			color := accent.Alpha(0.85)
			if series[idx] <= 0 {
				color = pal.Chip
			}
			ui.Box(c).Grow(1).Height(height).Radius(2).Background(color)
		}
	})
}

func seriesFromPoints(points []PointView, value func(PointView) float64) []float64 {
	out := make([]float64, 0, len(points))
	for _, point := range points {
		out = append(out, value(point))
	}
	return out
}

// toolbarCard 是滑轨式窗口工具栏：分段窗口按钮 + 粒度下拉 + 刷新，卡片内一次性
// 排布，替代旧的满行散控件。
func (p *Panel) toolbarCard(h host.Base, c *ui.Context, pal kit.Palette) {
	kit.GroupCard(c, pal, "统计窗口", "汇总与趋势使用同一个时间窗口；趋势按所选粒度分桶。", func() {
		ui.Row(c).Padding(12, 14).Gap(10).AlignItems(ui.End).Children(func() {
			ui.Row(c).Height(34).Padding(3).Radius(10).Background(pal.Chip).Gap(2).Children(func() {
				for _, days := range []int{7, 14, 30} {
					days := days
					p.windowButton(h, c, pal, days)
				}
			})
			ui.Column(c).Gap(3).Width(130).Children(func() {
				ui.Text(c, i18n.T("分桶粒度")).FontSize(10).TextColor(pal.T.TextMuted)
				selectEl := kit.FieldSelect(c, pal, "stats-group", &p.Group, GroupOptions, 0).Height(30).FontSize(11)
				if selectEl.Changed() && !p.Loading {
					p.Group = NormalizeGroup(p.Group)
					p.Reload(h)
				}
			})
			refresh := kit.PillButtonE(c, pal, "stats-refresh", i18n.T("刷新"))
			refresh.Label(i18n.T("刷新使用统计"))
			refresh.Disabled(p.Loading)
			if refresh.Clicked() && !p.Loading {
				p.Reload(h)
			}
		})
	})
}

func (p *Panel) windowButton(h host.Base, c *ui.Context, pal kit.Palette, days int) {
	label := i18n.Tf("%d 天", days)
	b := ui.ButtonBase(c.Key(fmt.Sprintf("stats-window:%d", days))).Height(28).Padding(0, 12).
		Radius(8).AlignItems(ui.Center).Justify(ui.Center)
	if p.Days == days {
		bg := pal.Composer
		if pal.Dark {
			bg = pal.T.Surface
		}
		b.Background(bg).Border(1, pal.T.Accent.Alpha(0.45))
		b.Shadow(0, 2, 6, 0, ui.RGBA(24, 34, 46, 0.10))
	} else if b.Hovered() {
		b.Background(pal.Hover)
	}
	b.Children(func() {
		color := pal.T.TextMuted
		if p.Days == days {
			color = pal.T.Accent
		}
		ui.Text(c, i18n.T(label)).FontSize(11).FontWeight(600).TextColor(color)
	})
	b.Label(label).Tooltip(WindowLabel(days))
	if b.Clicked() {
		p.SetWindow(h, days)
	}
}

// tokenShareCard 是 Tokens 构成环：conic 渐变的双段环 + 中心总量 + 图例行。
func (p *Panel) tokenShareCard(c *ui.Context, pal kit.Palette) {
	tokens := p.Summary.Tokens
	total := TokensTotal(tokens)
	kit.GroupCard(c, pal, "Tokens 构成", "输入与输出占比来自同一统计窗口。", func() {
		if total <= 0 {
			ui.Column(c).Padding(12, 14).Children(func() {
				ui.Text(c, i18n.T("该窗口内没有 token 记录")).FontSize(10.5).TextColor(pal.T.TextMuted)
			})
			return
		}
		inputShare := float32(tokens.Input) / float32(total)
		if inputShare < 0 || inputShare > 1 {
			inputShare = 0
		}
			// 渐变堆叠占比条：左列大号总量，右侧 100% 堆叠条 + 图例，稳定且直观。
		ui.Row(c).Padding(16, 16).Gap(20).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Width(120).Children(func() {
				ui.Text(c, FormatTokenCount(total)).FontSize(22).FontWeight(800).TextColor(pal.T.Text)
				ui.Text(c, i18n.T("总计")).FontSize(9).TextColor(pal.T.TextMuted)
			})
			ui.Column(c).Grow(1).Gap(8).Children(func() {
				ui.Row(c).Height(14).Radius(7).ClipX().Children(func() {
					inputBar := ui.Box(c).Height(14).Grow(inputShare)
					inputBar.LinearGradient(ui.LinearGradient{From: pal.T.AccentHover, To: pal.T.Accent, Angle: 90})
					outputBar := ui.Box(c).Height(14).Grow(1 - inputShare)
					outputBar.LinearGradient(ui.LinearGradient{From: pal.T.Success.Alpha(0.9), To: pal.T.Success, Angle: 90})
				})
				p.shareRow(c, pal, pal.T.Accent, i18n.T("输入"), tokens.Input, total)
				p.shareRow(c, pal, pal.T.Success, i18n.T("输出"), tokens.Output, total)
			})
		})
	})
}

func (p *Panel) shareRow(c *ui.Context, pal kit.Palette, color ui.Color, label string, value, total int64) {
	pct := 0.0
	if total > 0 {
		pct = float64(value) / float64(total) * 100
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Box(c).Width(8).Height(8).Radius(4).Background(color)
		ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(pal.T.Text).Width(48)
		ui.Text(c, FormatTokenCount(value)).FontSize(11).TextColor(pal.T.TextMuted).Grow(1)
		ui.Text(c, fmt.Sprintf("%.0f%%", pct)).FontSize(11).FontWeight(650).TextColor(pal.T.Text)
	})
}

// trendCard 用渐变柱替代纯色柱，并给出首末日期与图例。
func (p *Panel) trendCard(c *ui.Context, pal kit.Palette) {
	kit.GroupCard(c, pal, "运行趋势", i18n.Tf("%s · 按 %s 分桶", WindowLabel(p.Days), i18n.T(GroupLabel(p.Group))), func() {
		if len(p.Points) == 0 {
			ui.Column(c).Padding(12, 14).Children(func() {
				ui.Text(c, i18n.T("该窗口内没有运行记录")).FontSize(11.5).TextColor(pal.T.TextMuted)
			})
			return
		}
		max := MaxRuns(p.Points)
		ui.Column(c).Padding(12, 14, 6, 14).Gap(6).Children(func() {
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Row(c).AlignItems(ui.End).Height(96).Gap(3).Padding(2, 2).Children(func() {
					for _, point := range p.Points {
						point := point
						height := BarHeight(point.Runs, max)
						track := ui.Column(c).Height(84).Width(16).Justify(ui.End).Children(func() {
							ui.Box(c).Width(16).Height(84).Radius(4).Background(pal.Chip.Alpha(0.35)).Children(func() {
								if point.Runs > 0 {
									bar := ui.Box(c).Absolute().Left(1).Right(1).Bottom(1).Height(height).Radius(3).
										LinearGradient(ui.LinearGradient{From: pal.T.AccentHover, To: pal.T.Accent, Angle: 180})
									bar.Tooltip(i18n.Tf("%s · %d 次运行 · %s tokens", point.Date, point.Runs, FormatTokenCount(point.Tokens)))
								}
							})
						})
						track.Tooltip(i18n.Tf("%s · %d 次运行 · %s tokens", point.Date, point.Runs, FormatTokenCount(point.Tokens)))
					}
				})
			})
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				first := p.Points[0]
				last := p.Points[len(p.Points)-1]
				ui.Text(c, i18n.Tf("%s → %s · %d 个分桶", first.Date, last.Date, len(p.Points))).
					FontSize(10).TextColor(pal.T.TextMuted).Grow(1)
				ui.Text(c, i18n.T("条形：运行次数")).FontSize(10).TextColor(pal.T.TextMuted)
			})
		})
	})
}

// detailCard 是最近分桶的明细行列表（日期/运行/Tokens/成本），有据可查。
func (p *Panel) detailCard(c *ui.Context, pal kit.Palette) {
	kit.GroupCard(c, pal, "明细", "最近最多 10 个分桶的原始读数。", func() {
		if len(p.Points) == 0 {
			ui.Column(c).Padding(12, 14).Children(func() {
				ui.Text(c, i18n.T("该窗口内没有运行记录")).FontSize(10.5).TextColor(pal.T.TextMuted)
			})
			return
		}
		start := len(p.Points) - 10
		if start < 0 {
			start = 0
		}
		ui.Column(c).Children(func() {
			for idx := start; idx < len(p.Points); idx++ {
				idx := idx
				if idx > start {
					kit.DashedRule(c, pal)
				}
				point := p.Points[idx]
				row := ui.Row(c).AlignItems(ui.Center).Gap(10).Padding(8, 14)
				if row.Hovered() {
					row.Background(pal.Hover.Alpha(0.55))
				}
				row.Children(func() {
					ui.Icon(c, icons.IconClock).FontSize(12).TextColor(pal.T.TextMuted)
					ui.Text(c, point.Date).FontSize(11).TextColor(pal.T.Text).Grow(1).SingleLine()
					ui.Text(c, i18n.Tf("%d 次运行", point.Runs)).FontSize(10.5).TextColor(pal.T.TextMuted).Width(90)
					ui.Text(c, FormatTokenCount(point.Tokens)).FontSize(10.5).TextColor(pal.T.TextMuted).Width(70)
					ui.Text(c, FormatCost(point.Cost)).FontSize(10.5).TextColor(pal.T.Text).Width(70)
				})
			}
		})
	})
}

func GroupLabel(group string) string {
	switch group {
	case "1h":
		return "小时"
	case "week":
		return "周"
	case "month":
		return "月"
	default:
		return "日"
	}
}

func FormatTokenCount(value int64) string {
	if value < 1000 {
		return fmt.Sprintf("%d", value)
	}
	if value < 1_000_000 {
		return fmt.Sprintf("%.1fK", float64(value)/1000)
	}
	return fmt.Sprintf("%.2fM", float64(value)/1_000_000)
}

func FormatCost(cost float64) string {
	return fmt.Sprintf("$%.4f", cost)
}

func (p *Panel) errCard(h host.Base, c *ui.Context, pal kit.Palette, message string) {
	ui.Column(c).Padding(12).Radius(10).Background(pal.ErrorBg).
		Border(1, ui.RGBA(255, 107, 107, 0.28)).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, icons.IconAlert).FontSize(15).TextColor(pal.T.Danger)
			ui.Text(c, i18n.T("使用统计不可用")).FontSize(12).FontWeight(650).TextColor(pal.T.Danger)
		})
		ui.Text(c, i18n.T(message)).FontSize(11).TextColor(pal.T.TextMuted).Selectable()
		if p.Capable(h) {
			if kit.PillButtonE(c, pal, "stats-retry", i18n.T("重试")).Label(i18n.T("重试加载使用统计")).Clicked() {
				p.Loaded = false
				p.StartLoad(h)
			}
		}
	})
}

func (p *Panel) statusBanner(c *ui.Context, pal kit.Palette) {
	message := p.Status
	if message == "" {
		message = "正在刷新使用统计…"
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(7, 10).Radius(8).Background(pal.Thought).
		Border(1, pal.T.Border).Children(func() {
		if p.Loading {
			kit.StatusPill(c, pal, "running")
		}
		ui.Text(c, i18n.T(strings.TrimSpace(message))).FontSize(11).TextColor(pal.T.TextMuted).Grow(1)
	})
}
