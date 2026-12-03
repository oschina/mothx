package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// 本文件是「系统」分类下运行时与关于两个二级页的重构实现：状态读数卡 +
// 参考语言行列表 + 品牌 Hero（conic 渐变环），与旧版纯文本堆叠完全不同。

// settingsStatCard 是系统页的状态读数卡：大号读数 + 小标签，悬停浮起。
func settingsStatCard(c *ui.Context, p palette, label, value string, accent ui.Color) {
	bg := p.Composer
	if p.Dark {
		bg = p.T.Surface
	}
	card := ui.Column(c).Grow(1).Padding(12, 14).Radius(12).Background(bg).Border(1, p.T.Border).Gap(2)
	if p.Dark {
		card.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.35))
	} else {
		card.Shadow(0, 1, 3, 0, ui.RGBA(24, 34, 46, 0.05))
	}
	if card.Hovered() {
		card.Shadow(0, 8, 24, 0, ui.RGBA(24, 34, 46, 0.12))
	}
	card.Children(func() {
		ui.Text(c, value).FontSize(15).FontWeight(750).TextColor(accent).SingleLine()
		ui.Text(c, T(label)).FontSize(10).FontWeight(600).TextColor(p.T.TextMuted).SingleLine()
	})
}

func (a *nativeApp) runtimeVersionLabel() string {
	if strings.TrimSpace(a.runtimeVersion) == "" {
		return T("未知")
	}
	return "mothx " + a.runtimeVersion
}

func (a *nativeApp) settingsRuntimePane(c *ui.Context, p palette) {
	bin, origin := resolveMothxBinarySource()
	connColor, connBg := p.T.Success, p.OkBg
	switch a.conn {
	case connStarting:
		connColor, connBg = p.T.Warning, p.WarnBg
	case connFailed:
		connColor, connBg = p.T.Danger, p.ErrorBg
	case connIdle:
		connColor, connBg = p.T.TextMuted, p.Chip
	}
	// 状态仪表行：连接状态主卡（按状态着色）+ 运行/构建/协议三张读数卡。
	ui.Row(c).Gap(10).Children(func() {
		status := ui.Column(c).Grow(1.35).Padding(12, 14).Radius(12).Background(connBg).Border(1, p.T.Border).Gap(3)
		if status.Hovered() {
			status.Shadow(0, 8, 24, 0, ui.RGBA(24, 34, 46, 0.12))
		}
		status.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c).Size(8, 8).Radius(4).Background(connColor)
				ui.Text(c, T("连接状态")).FontSize(10).FontWeight(600).TextColor(p.T.TextMuted)
			})
			ui.Text(c, T(a.connectionLabel())).FontSize(15).FontWeight(750).TextColor(connColor).SingleLine()
		})
		settingsStatCard(c, p, "运行版本", a.runtimeVersionLabel(), p.T.Text)
		settingsStatCard(c, p, "构建版本", a.version(), p.T.Text)
		settingsStatCard(c, p, "ACP 协议", "ACP v1", p.T.Accent)
	})
	// 解析的运行时：参考行列表，操作收进行尾胶囊。
	a.settingsCard(c, p, "解析的运行时", "优先级：--mothx-bin > Native 持久化选择 > MOTHX_BIN > PATH > 仓库 bin/；更改后重连 ACP。", func() {
		rows := []func(){
			func() {
				settingRow(c, p, iconServer, "可执行文件", bin, func() {
					ui.Row(c).Gap(6).Children(func() {
						choose := kit.PillButtonE(c, p, "runtime-binary-choose", "选择 mothx 二进制…")
						choose.Label(T("选择 mothx 二进制…"))
						choose.Disabled(a.conn == connStarting)
						if choose.Clicked() && a.conn != connStarting {
							a.chooseRuntimeBinary()
						}
						if getRuntimeBinaryPreference() != "" {
							clear := kit.SmallPillButtonE(c, p, "runtime-binary-clear", "清除选择", true)
							clear.Label(T("清除选择"))
							clear.Disabled(a.conn == connStarting)
							if clear.Clicked() && a.conn != connStarting {
								a.binaryRollbackPending = false
								a.binaryRollbackPrevious = ""
								setRuntimeBinaryPreference("", true)
								addDiagnostic("info", "runtime binary preference cleared")
								a.reconnectACP()
							}
						}
					})
				})
			},
			func() {
				settingRow(c, p, iconBranch, "解析来源", "", func() {
					badge(c, p, runtimeSourceLabel(origin))
				})
			},
		}
		if preference := getRuntimeBinaryPreference(); preference != "" {
			rows = append(rows, func() {
				settingRow(c, p, iconPin, "持久化选择", preference, nil)
			})
		}
		if pathBin, err := exec.LookPath("mothx"); err == nil {
			rows = append(rows, func() {
				settingRow(c, p, iconGlobe, "PATH 中的 mothx", pathBin, nil)
			})
		}
		if envBin := os.Getenv("MOTHX_BIN"); envBin != "" {
			rows = append(rows, func() {
				settingRow(c, p, iconTerminal, "MOTHX_BIN", envBin, nil)
			})
		}
		if launchBinaryOverride != "" {
			rows = append(rows, func() {
				settingRow(c, p, iconZap, "启动参数 --mothx-bin", launchBinaryOverride, nil)
			})
		}
		groupRows(c, p, rows...)
	})
	// 连接：状态胶囊 + 行尾重连按钮。
	a.settingsCard(c, p, "连接", "ACP 子进程状态。重启会关闭当前会话运行时；会话历史仍由 Runtime 持有。", func() {
		groupRows(c, p,
			func() {
				settingRow(c, p, iconZap, "连接状态", "", func() {
					statusPill(c, p, a.connectionLabel())
				})
			},
			func() {
				settingRow(c, p, iconRefresh, "会话运行时", "", func() {
					label := "重启连接"
					if a.conn == connFailed || a.conn == connIdle {
						label = "重试连接"
					}
					btn := kit.PillButtonE(c, p, "runtime-reconnect", label)
					btn.Label(T(label))
					btn.Disabled(a.conn == connStarting)
					if btn.Clicked() && a.conn != connStarting {
						a.reconnectACP()
					}
				})
			},
		)
		if a.connErr != "" {
			ui.Text(c, T(a.connErr)).FontSize(10.5).TextColor(p.T.Danger).Selectable().Padding(0, 14, 12, 14)
		}
	})
	// 诊断：动作行 + 检查结果行列表（状态点 + 标题/详情/修复）。
	a.settingsCard(c, p, "诊断", "通过共享 Runtime 的 mothx/doctor 检查配置、Provider、沙箱与会话数据库。", func() {
		ui.Row(c).Padding(12, 14, 4, 14).AlignItems(ui.Center).Gap(8).Children(func() {
			run := kit.DarkButtonE(c, p, "runtime-doctor", "运行诊断")
			run.Label(T("运行 mothx/doctor 诊断"))
			run.Disabled(!a.doctorCapable() || a.runtime.DoctorLoading)
			if run.Clicked() && a.doctorCapable() && !a.runtime.DoctorLoading {
				a.runDoctor()
			}
			if !a.doctorCapable() {
				ui.Text(c, T("当前运行时未公开 doctor 能力。")).FontSize(10.5).TextColor(p.T.TextMuted).Grow(1)
			} else if a.runtime.DoctorStatus != "" {
				ui.Text(c, T(a.runtime.DoctorStatus)).FontSize(10.5).TextColor(p.T.TextMuted).SingleLine().Grow(1)
			}
		})
		if a.runtime.DoctorErr != "" {
			ui.Text(c, T(a.runtime.DoctorErr)).FontSize(10.5).TextColor(p.T.Danger).Selectable().Padding(0, 14, 8, 14)
		}
		if a.runtime.Doctor != nil {
			ui.Column(c).Padding(0, 0, 6, 0).Children(func() {
				for idx, check := range a.runtime.Doctor.Checks {
					idx, check := idx, check
					if idx > 0 {
						kit.DashedRule(c, p)
					}
					color := p.T.TextMuted
					switch strings.ToLower(strings.TrimSpace(check.Status)) {
					case "ok", "pass", "passed":
						color = p.T.Success
					case "warn", "warning":
						color = p.T.Warning
					case "error", "fail", "failed":
						color = p.T.Danger
					}
					ui.Row(c).Padding(10, 14).Gap(10).AlignItems(ui.Start).Children(func() {
						ui.Box(c).Size(8, 8).Radius(4).Background(color).Margin(5, 0, 0, 0)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							title := check.Title
							if title == "" {
								title = check.ID
							}
							if title == "" {
								title = T("检查")
							}
							ui.Text(c, fmt.Sprintf("%s · %s", title, T(doctorStatusLabel(check.Status)))).
								FontSize(12).FontWeight(650).TextColor(p.T.Text)
							if check.Detail != "" {
								ui.Text(c, check.Detail).FontSize(10.5).TextColor(p.T.TextMuted).LineHeight(1.35)
							}
							if check.Fix != "" {
								ui.Text(c, T("修复：")+check.Fix).FontSize(10.5).TextColor(p.T.Accent).LineHeight(1.35)
							}
						})
					})
				}
			})
		} else if a.doctorCapable() && a.runtime.DoctorStatus == "" {
			ui.Text(c, T("尚未运行诊断。")).FontSize(10.5).TextColor(p.T.TextMuted).Padding(0, 14, 12, 14)
		}
	})
	// ACP 日志：等宽文本块。
	a.settingsCard(c, p, "ACP 日志", "最近捕获的 ACP stderr；仅保存在当前窗口内存中。", func() {
		ui.Column(c).Padding(12, 14).Children(func() {
			if len(a.stderr) == 0 {
				ui.Text(c, T("没有捕获到 stderr。")).FontSize(10.5).TextColor(p.T.TextMuted)
				return
			}
			ui.Text(c, strings.Join(a.stderr, "\n")).Font("monospace").FontSize(9.5).
				TextColor(p.T.TextMuted).LineHeight(1.35).Selectable()
		})
	})
	a.settingsCard(c, p, "主进程诊断日志", "Native shell 的连接、请求与错误生命周期；可过滤和清空。", func() {
		ui.Column(c).Padding(12, 14).Children(func() {
			a.diagnosticLogView(c, p)
		})
	})
}

func (a *nativeApp) settingsAboutPane(c *ui.Context, p palette) {
	featureCount := 0
	for _, enabled := range a.featureSnapshot() {
		if enabled {
			featureCount++
		}
	}
	// 品牌 Hero：渐变底卡 + conic 渐变环包住品牌蛾标，形成立体光环。
	hero := ui.Column(c).Padding(22, 16).Radius(14).Border(1, p.T.Border).AlignItems(ui.Center).Gap(6).
		LinearGradient(ui.LinearGradient{From: p.Active, To: p.T.Surface, Angle: 120})
	if hero.Hovered() {
		hero.Shadow(0, 10, 30, 0, ui.RGBA(24, 34, 46, 0.14))
	} else if p.Dark {
		hero.Shadow(0, 2, 10, 0, ui.RGBA(0, 0, 0, 0.35))
	} else {
		hero.Shadow(0, 2, 10, 0, ui.RGBA(24, 34, 46, 0.06))
	}
	hero.Children(func() {
		orb := ui.Box(c).Size(66, 66).Radius(33).Border(1.5, ui.Color{}).
			Justify(ui.Center).AlignItems(ui.Center)
		orb.BorderConicGradient(ui.ConicGradient{Stops: []ui.GradientStop{
			{Color: p.T.Accent, At: 0},
			{Color: p.T.AccentHover, At: 0.5},
			{Color: p.T.Accent, At: 0.99},
		}})
		if p.Dark {
			orb.Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, 0.45))
		} else {
			orb.Shadow(0, 6, 18, 0, ui.RGBA(24, 34, 46, 0.18))
		}
		orb.Children(func() {
			mothxLogoView(c, 38)
		})
		ui.Text(c, "MothX").FontSize(20).FontWeight(750).TextColor(p.T.Text)
		ui.Text(c, "Make OSCHINA Tokens Harness eXecution").FontSize(10.5).LetterSpacing(0.3).
			TextColor(p.T.TextMuted)
		ui.Row(c).Gap(6).Children(func() {
			aboutChip(c, p, fmt.Sprintf("Native v%s", a.version()), p.T.Accent)
			aboutChip(c, p, a.runtimeVersionLabel(), p.T.Success)
			aboutChip(c, p, runtime.GOOS+"/"+runtime.GOARCH, p.T.TextMuted)
		})
	})
	// 读数卡：能力数 / 连接状态 / 平台。
	ui.Row(c).Gap(10).Children(func() {
		settingsStatCard(c, p, "可用能力数", fmt.Sprintf("%d", featureCount), p.T.Text)
		settingsStatCard(c, p, "ACP 状态", a.connectionLabel(), p.T.Accent)
		settingsStatCard(c, p, "平台", runtime.GOOS+"/"+runtime.GOARCH, p.T.Text)
	})
	bin, origin := resolveMothxBinarySource()
	a.settingsCard(c, p, "关于与致谢", "版本、平台与运行时来源；MothX 由 OSCHINA 社区构建。", func() {
		groupRows(c, p,
			func() {
				settingRow(c, p, iconSpark, "MothX 版本", a.version(), func() {
					badge(c, p, "Native")
				})
			},
			func() {
				settingRow(c, p, iconServer, "运行时二进制", bin, nil)
			},
			func() {
				settingRow(c, p, iconBranch, "运行时来源", "", func() {
					badge(c, p, runtimeSourceLabel(origin))
				})
			},
			func() {
				settingRow(c, p, iconGlobe, "平台", runtime.GOOS+"/"+runtime.GOARCH, nil)
			},
		)
	})
}

// aboutChip 是 Hero 下方的小信息胶囊。
func aboutChip(c *ui.Context, p palette, text string, color ui.Color) {
	ui.Box(c).Padding(2, 8).Radius(999).Background(p.Chip).Border(1, p.T.Border).Children(func() {
		ui.Text(c, text).FontSize(9).FontWeight(600).TextColor(color).SingleLine()
	})
}
