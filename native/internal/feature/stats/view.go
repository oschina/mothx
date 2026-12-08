package stats

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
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
func (p *Panel) View(h host.Base, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(pal, "使用统计", "当前运行时未公开使用统计能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageStats；当前版本不会显示或调用占位图表。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}
	if p.Loading && !p.Loaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取使用统计…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
		})
		return
	}
	if p.Err != "" {
		p.errCard(h, pal, p.Err)
		if !p.Loaded {
			return
		}
	}
	if p.Status != "" || (p.Loading && p.Loaded) {
		p.statusBanner(pal)
	}
	p.kpiBand(pal)
	p.toolbarCard(h, pal)
	p.tokenShareCard(pal)
	p.trendCard(pal)
	p.detailCard(pal)
}

// kpiBand 是四张 KPI 卡：运行主卡（Accent 淡染）+ 会话/Tokens/成本，卡底附
// 迷你趋势条，副标题给出输入/输出拆分与前后半段变化。
func (p *Panel) kpiBand(pal kit.Palette) {
	summary := p.Summary
	tokens := TokensTotal(summary.Tokens)
	runSeries := seriesFromPoints(p.Points, func(pt PointView) float64 { return float64(pt.Runs) })
	tokenSeries := seriesFromPoints(p.Points, func(pt PointView) float64 { return float64(pt.Tokens) })
	ui.Row().Style(s.Gap(10)).Children(func() {
		p.kpiCard(pal, "运行", fmt.Sprintf("%d", summary.Runs), p.deltaChip(pal, runSeries), runSeries, pal.T.Accent, pal.Active, 1.3)
		p.kpiCard(pal, "会话", fmt.Sprintf("%d", summary.Sessions), "", nil, pal.T.Text, fieldCard(pal), 1)
		p.kpiCard(pal, "Tokens", FormatTokenCount(tokens),
			i18n.Tf("输入 %s · 输出 %s", FormatTokenCount(summary.Tokens.Input), FormatTokenCount(summary.Tokens.Output)),
			tokenSeries, pal.T.Accent, fieldCard(pal), 1)
		p.kpiCard(pal, "成本", FormatCost(summary.Cost), untilLabel(summary.Until), nil, pal.T.Text, fieldCard(pal), 1)
	})
	if summary.Cost == 0 {
		ui.Text(i18n.T("当前统计 schema 不记录价格，成本恒为 0；这是 ACP 侧已记录的限制，而非本地隐藏。")).
			Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.35))
	}
}

func untilLabel(until string) string {
	if until == "" {
		return ""
	}
	return i18n.T("截至 ") + until
}

func fieldCard(pal kit.Palette) s.Color {
	return pal.T.Surface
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

func (p *Panel) kpiCard(pal kit.Palette, label, value, sub string, series []float64, accent, bg s.Color, grow float32) {
	card := ui.Column().Style(s.Grow(grow), s.Padding(12, 14), s.Radius(12), s.Background(bg), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(3))
	card.Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10), s.FontWeight(650), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
		ui.Text(value).Style(s.FontSize(21), s.FontWeight(800), s.TextColor(accent), s.SingleLine(true))
		if sub != "" {
			ui.Text(sub).Style(s.FontSize(9), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
		}
		p.sparkBars(pal, series, accent)
	})
}

// sparkBars 是卡底的迷你趋势条：均匀采样 ≤16 个点，按高度比例绘制。
func (p *Panel) sparkBars(pal kit.Palette, series []float64, accent s.Color) {
	ui.Row().Style(s.Height(18), s.Gap(2), s.Align(s.End)).Children(func() {
		const cells = 16
		if len(series) == 0 {
			ui.Box().Style(s.Grow(1), s.Height(2), s.Background(pal.Chip), s.Radius(1))
			return
		}
		max := 0.0
		for _, v := range series {
			if v > max {
				max = v
			}
		}
		if max <= 0 {
			ui.Box().Style(s.Grow(1), s.Height(2), s.Background(pal.Chip), s.Radius(1))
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
			ui.Box().Style(s.Grow(1), s.Height(height), s.Radius(2), s.Background(color))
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
func (p *Panel) toolbarCard(h host.Base, pal kit.Palette) {
	kit.GroupCard(pal, "统计窗口", "汇总与趋势使用同一个时间窗口；趋势按所选粒度分桶。", func() {
		ui.Row().Style(s.Padding(12, 14), s.Gap(10), s.Align(s.End)).Children(func() {
			ui.Row().Style(s.Height(34), s.Padding(3), s.Radius(10), s.Background(pal.Chip), s.Gap(2)).Children(func() {
				for _, days := range []int{7, 14, 30} {
					days := days
					p.windowButton(h, pal, days)
				}
			})
			ui.Column().Style(s.Gap(3), s.Width(130)).Children(func() {
				ui.Text(i18n.T("分桶粒度")).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
				selectEl := kit.FieldSelect(pal, "stats-group", &p.Group, GroupOptions, 0).Style(s.Height(30)).Style(s.FontSize(11))
				selectEl.OnChange(func() {
					if !p.Loading {
						p.Group = NormalizeGroup(p.Group)
						p.Reload(h)
						kit.Repaint()
					}
				})
			})
			refresh := kit.PillButtonE(pal, "stats-refresh", i18n.T("刷新"))
			refresh.Label(i18n.T("刷新使用统计"))
			refresh.Disabled(p.Loading)
			refresh.OnClick(func() {
				if !p.Loading {
					p.Reload(h)

				}

				kit.Repaint()
			})
		})
	})
}

func (p *Panel) windowButton(h host.Base, pal kit.Palette, days int) {
	label := i18n.Tf("%d 天", days)
	b := ui.ButtonBase().Key(fmt.Sprintf("stats-window:%d", days)).Style(s.Height(28), s.Padding(0, 12), s.Radius(8), s.Align(s.Center), s.Justify(s.Center))
	if p.Days == days {
		b.Style(s.Background(pal.Active)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Accent))
	} else {
		b.Style(s.Hover(s.Background(pal.Hover)))
	}
	b.Children(func() {
		color := pal.T.TextMuted
		if p.Days == days {
			color = pal.T.Accent
		}
		ui.Text(i18n.T(label)).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(color))
	})
	b.Label(label).Tooltip(WindowLabel(days))
	b.OnClick(func() {
		p.SetWindow(h, days)

		kit.Repaint()
	})
}

// tokenShareCard 是 Tokens 构成环：conic 渐变的双段环 + 中心总量 + 图例行。
func (p *Panel) tokenShareCard(pal kit.Palette) {
	tokens := p.Summary.Tokens
	total := TokensTotal(tokens)
	kit.GroupCard(pal, "Tokens 构成", "输入与输出占比来自同一统计窗口。", func() {
		if total <= 0 {
			ui.Column().Style(s.Padding(12, 14)).Children(func() {
				ui.Text(i18n.T("该窗口内没有 token 记录")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
			})
			return
		}
		inputShare := float32(tokens.Input) / float32(total)
		if inputShare < 0 || inputShare > 1 {
			inputShare = 0
		}
		// 渐变堆叠占比条：左列大号总量，右侧 100% 堆叠条 + 图例，稳定且直观。
		ui.Row().Style(s.Padding(16, 16), s.Gap(20), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Width(120)).Children(func() {
				ui.Text(FormatTokenCount(total)).Style(s.FontSize(22), s.FontWeight(800), s.TextColor(pal.T.Text))
				ui.Text(i18n.T("总计")).Style(s.FontSize(9), s.TextColor(pal.T.TextMuted))
			})
			ui.Column().Style(s.Grow(1), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Height(14), s.Radius(7), s.Overflow(s.ClipX)).Children(func() {
					inputBar := ui.Box().Style(s.Height(14), s.Grow(inputShare))
					inputBar.Style(s.Background(pal.T.Accent))
					outputBar := ui.Box().Style(s.Height(14), s.Grow(1-inputShare))
					outputBar.Style(s.Background(pal.T.Success))
				})
				p.shareRow(pal, pal.T.Accent, i18n.T("输入"), tokens.Input, total)
				p.shareRow(pal, pal.T.Success, i18n.T("输出"), tokens.Output, total)
			})
		})
	})
}

func (p *Panel) shareRow(pal kit.Palette, color s.Color, label string, value, total int64) {
	pct := 0.0
	if total > 0 {
		pct = float64(value) / float64(total) * 100
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(color))
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(pal.T.Text), s.Width(48))
		ui.Text(FormatTokenCount(value)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.Grow(1))
		ui.Textf("%.0f%%", pct).Style(s.FontSize(11), s.FontWeight(650), s.TextColor(pal.T.Text))
	})
}

// trendCard 用纯色柱（旧版扁平元素）给出首末日期与图例。
func (p *Panel) trendCard(pal kit.Palette) {
	kit.GroupCard(pal, "运行趋势", i18n.Tf("%s · 按 %s 分桶", WindowLabel(p.Days), i18n.T(GroupLabel(p.Group))), func() {
		if len(p.Points) == 0 {
			ui.Column().Style(s.Padding(12, 14)).Children(func() {
				ui.Text(i18n.T("该窗口内没有运行记录")).Style(s.FontSize(11.5), s.TextColor(pal.T.TextMuted))
			})
			return
		}
		max := MaxRuns(p.Points)
		ui.Column().Style(s.Padding(12, 14, 6, 14), s.Gap(6)).Children(func() {
			ui.ScrollView().Style(s.Grow(1)).Children(func() {
				ui.Row().Style(s.Align(s.End), s.Height(96), s.Gap(3), s.Padding(2, 2)).Children(func() {
					for _, point := range p.Points {
						point := point
						height := BarHeight(point.Runs, max)
						track := ui.Column().Style(s.Height(84), s.Width(16), s.Justify(s.End)).Children(func() {
							ui.Box().Style(s.Width(16), s.Height(84), s.Radius(4), s.Background(pal.Chip.Alpha(0.35))).Children(func() {
								if point.Runs > 0 {
									bar := ui.Box().Style(s.Position(s.Absolute), s.Left(1), s.Right(1), s.Bottom(1), s.Height(height), s.Radius(3), s.Background(pal.T.Accent))
									bar.Tooltip(i18n.Tf("%s · %d 次运行 · %s tokens", point.Date, point.Runs, FormatTokenCount(point.Tokens)))
								}
							})
						})
						track.Tooltip(i18n.Tf("%s · %d 次运行 · %s tokens", point.Date, point.Runs, FormatTokenCount(point.Tokens)))
					}
				})
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				first := p.Points[0]
				last := p.Points[len(p.Points)-1]
				ui.Text(i18n.Tf("%s → %s · %d 个分桶", first.Date, last.Date, len(p.Points))).
					Style(s.FontSize(10), s.TextColor(pal.T.TextMuted), s.Grow(1))
				ui.Text(i18n.T("条形：运行次数")).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
			})
		})
	})
}

// detailCard 是最近分桶的明细行列表（日期/运行/Tokens/成本），有据可查。
func (p *Panel) detailCard(pal kit.Palette) {
	kit.GroupCard(pal, "明细", "最近最多 10 个分桶的原始读数。", func() {
		if len(p.Points) == 0 {
			ui.Column().Style(s.Padding(12, 14)).Children(func() {
				ui.Text(i18n.T("该窗口内没有运行记录")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
			})
			return
		}
		start := len(p.Points) - 10
		if start < 0 {
			start = 0
		}
		ui.Column().Children(func() {
			for idx := start; idx < len(p.Points); idx++ {
				idx := idx
				if idx > start {
					kit.Rule(pal)
				}
				point := p.Points[idx]
				row := ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(8, 14))
				row.Style(s.Hover(s.Background(pal.Hover.Alpha(0.55))))
				row.Children(func() {
					ui.Icon(icons.IconClock).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
					ui.Text(point.Date).Style(s.FontSize(11), s.TextColor(pal.T.Text), s.Grow(1), s.SingleLine(true))
					ui.Text(i18n.Tf("%d 次运行", point.Runs)).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.Width(90))
					ui.Text(FormatTokenCount(point.Tokens)).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.Width(70))
					ui.Text(FormatCost(point.Cost)).Style(s.FontSize(10.5), s.TextColor(pal.T.Text), s.Width(70))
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

func (p *Panel) errCard(h host.Base, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("使用统计不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.Capable(h) {
			kit.PillButtonE(pal, "stats-retry", i18n.T("重试")).Label(i18n.T("重试加载使用统计")).OnClick(func() {
				p.Loaded = false
				p.StartLoad(h)

				kit.Repaint()
			})
		}
	})
}

func (p *Panel) statusBanner(pal kit.Palette) {
	message := p.Status
	if message == "" {
		message = "正在刷新使用统计…"
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(7, 10), s.Radius(8), s.Background(pal.Thought), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Children(func() {
		if p.Loading {
			kit.StatusPill(pal, "running")
		}
		ui.Text(i18n.T(strings.TrimSpace(message))).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.Grow(1))
	})
}
