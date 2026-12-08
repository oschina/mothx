package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// 本文件是「系统」分类下运行时与关于两个二级页的重构实现：状态读数卡 +
// 参考语言行列表 + 品牌 Hero（conic 渐变环），与旧版纯文本堆叠完全不同。

// settingsStatCard 是系统页的状态读数卡：大号读数 + 小标签，悬停浮起。
func settingsStatCard(p palette, label, value string, accent s.Color) {
	card := ui.Column().Style(s.Grow(1), s.Padding(12, 14), s.Radius(12), s.Background(p.T.Surface), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(2))
	card.Children(func() {
		ui.Text(value).Style(s.FontSize(15), s.FontWeight(750), s.TextColor(accent), s.SingleLine(true))
		ui.Text(T(label)).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(p.T.TextMuted), s.SingleLine(true))
	})
}

func (a *nativeApp) runtimeVersionLabel() string {
	if strings.TrimSpace(a.runtimeVersion) == "" {
		return T("未知")
	}
	return "mothx " + a.runtimeVersion
}

func (a *nativeApp) settingsRuntimePane(p palette) {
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
	ui.Row().Style(s.Gap(10)).Children(func() {
		status := ui.Column().Style(s.Grow(1.35), s.Padding(12, 14), s.Radius(12), s.Background(connBg), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(3))
		status.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(connColor))
				ui.Text(T("连接状态")).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(p.T.TextMuted))
			})
			ui.Text(T(a.connectionLabel())).Style(s.FontSize(15), s.FontWeight(750), s.TextColor(connColor), s.SingleLine(true))
		})
		settingsStatCard(p, "运行版本", a.runtimeVersionLabel(), p.T.Text)
		settingsStatCard(p, "构建版本", a.version(), p.T.Text)
		settingsStatCard(p, "ACP 协议", "ACP v1", p.T.Accent)
	})
	// 解析的运行时：参考行列表，操作收进行尾胶囊。
	a.settingsCard(p, "解析的运行时", "优先级：--mothx-bin > Native 持久化选择 > MOTHX_BIN > PATH > 仓库 bin/；更改后重连 ACP。", func() {
		rows := []func(){
			func() {
				settingRow(p, iconServer, "可执行文件", bin, func() {
					ui.Row().Style(s.Gap(6)).Children(func() {
						choose := kit.PillButtonE(p, "runtime-binary-choose", "选择 mothx 二进制…")
						choose.Label(T("选择 mothx 二进制…"))
						choose.Disabled(a.conn == connStarting)
						choose.OnClick(func() {
							if a.conn != connStarting {
								a.chooseRuntimeBinary()

							}

							a.repaint()
						})
						if getRuntimeBinaryPreference() != "" {
							clear := kit.SmallPillButtonE(p, "runtime-binary-clear", "清除选择", true)
							clear.Label(T("清除选择"))
							clear.Disabled(a.conn == connStarting)
							clear.OnClick(func() {
								if a.conn != connStarting {
									a.binaryRollbackPending = false
									a.binaryRollbackPrevious = ""
									setRuntimeBinaryPreference("", true)
									addDiagnostic("info", "runtime binary preference cleared")
									a.reconnectACP()

								}

								a.repaint()
							})
						}
					})
				})
			},
			func() {
				settingRow(p, iconBranch, "解析来源", "", func() {
					badge(p, runtimeSourceLabel(origin))
				})
			},
		}
		if preference := getRuntimeBinaryPreference(); preference != "" {
			rows = append(rows, func() {
				settingRow(p, iconPin, "持久化选择", preference, nil)
			})
		}
		if pathBin, err := exec.LookPath("mothx"); err == nil {
			rows = append(rows, func() {
				settingRow(p, iconGlobe, "PATH 中的 mothx", pathBin, nil)
			})
		}
		if envBin := os.Getenv("MOTHX_BIN"); envBin != "" {
			rows = append(rows, func() {
				settingRow(p, iconTerminal, "MOTHX_BIN", envBin, nil)
			})
		}
		if launchBinaryOverride != "" {
			rows = append(rows, func() {
				settingRow(p, iconZap, "启动参数 --mothx-bin", launchBinaryOverride, nil)
			})
		}
		groupRows(p, rows...)
	})
	// 连接：状态胶囊 + 行尾重连按钮。
	a.settingsCard(p, "连接", "ACP 子进程状态。重启会关闭当前会话运行时；会话历史仍由 Runtime 持有。", func() {
		groupRows(p,
			func() {
				settingRow(p, iconZap, "连接状态", "", func() {
					statusPill(p, a.connectionLabel())
				})
			},
			func() {
				settingRow(p, iconRefresh, "会话运行时", "", func() {
					label := "重启连接"
					if a.conn == connFailed || a.conn == connIdle {
						label = "重试连接"
					}
					btn := kit.PillButtonE(p, "runtime-reconnect", label)
					btn.Label(T(label))
					btn.Disabled(a.conn == connStarting)
					btn.OnClick(func() {
						if a.conn != connStarting {
							a.reconnectACP()

						}

						a.repaint()
					})
				})
			},
		)
		if a.connErr != "" {
			ui.Text(T(a.connErr)).Style(s.FontSize(10.5), s.TextColor(p.T.Danger), s.Padding(0, 14, 12, 14)).Selectable()
		}
	})
	// 诊断：动作行 + 检查结果行列表（状态点 + 标题/详情/修复）。
	a.settingsCard(p, "诊断", "通过共享 Runtime 的 mothx/doctor 检查配置、Provider、沙箱与会话数据库。", func() {
		ui.Row().Style(s.Padding(12, 14, 4, 14), s.Align(s.Center), s.Gap(8)).Children(func() {
			run := kit.DarkButtonE(p, "runtime-doctor", "运行诊断")
			run.Label(T("运行 mothx/doctor 诊断"))
			run.Disabled(!a.doctorCapable() || a.runtime.DoctorLoading)
			run.OnClick(func() {
				if a.doctorCapable() && !a.runtime.DoctorLoading {
					a.runDoctor()

				}

				a.repaint()
			})
			if !a.doctorCapable() {
				ui.Text(T("当前运行时未公开 doctor 能力。")).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.Grow(1))
			} else if a.runtime.DoctorStatus != "" {
				ui.Text(T(a.runtime.DoctorStatus)).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.SingleLine(true), s.Grow(1))
			}
		})
		if a.runtime.DoctorErr != "" {
			ui.Text(T(a.runtime.DoctorErr)).Style(s.FontSize(10.5), s.TextColor(p.T.Danger), s.Padding(0, 14, 8, 14)).Selectable()
		}
		if a.runtime.Doctor != nil {
			ui.Column().Style(s.Padding(0, 0, 6, 0)).Children(func() {
				for idx, check := range a.runtime.Doctor.Checks {
					idx, check := idx, check
					if idx > 0 {
						kit.Rule(p)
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
					ui.Row().Style(s.Padding(10, 14), s.Gap(10), s.Align(s.Start)).Children(func() {
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(color), s.Margin(5, 0, 0, 0))
						ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
							title := check.Title
							if title == "" {
								title = check.ID
							}
							if title == "" {
								title = T("检查")
							}
							ui.Textf("%s · %s", title, T(doctorStatusLabel(check.Status))).
								Style(s.FontSize(12), s.FontWeight(650), s.TextColor(p.T.Text))
							if check.Detail != "" {
								ui.Text(check.Detail).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.LineHeight(1.35))
							}
							if check.Fix != "" {
								ui.Text(T("修复：")+check.Fix).Style(s.FontSize(10.5), s.TextColor(p.T.Accent), s.LineHeight(1.35))
							}
						})
					})
				}
			})
		} else if a.doctorCapable() && a.runtime.DoctorStatus == "" {
			ui.Text(T("尚未运行诊断。")).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.Padding(0, 14, 12, 14))
		}
	})
	// ACP 日志：等宽文本块。
	a.settingsCard(p, "ACP 日志", "最近捕获的 ACP stderr；仅保存在当前窗口内存中。", func() {
		ui.Column().Style(s.Padding(12, 14)).Children(func() {
			if len(a.stderr) == 0 {
				ui.Text(T("没有捕获到 stderr。")).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted))
				return
			}
			ui.Text(strings.Join(a.stderr, "\n")).Style(s.Font("monospace"), s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.LineHeight(1.35)).Selectable()
		})
	})
	a.settingsCard(p, "主进程诊断日志", "Native shell 的连接、请求与错误生命周期；可过滤和清空。", func() {
		ui.Column().Style(s.Padding(12, 14)).Children(func() {
			a.diagnosticLogView(p)
		})
	})
}

func (a *nativeApp) settingsAboutPane(p palette) {
	featureCount := 0
	for _, enabled := range a.featureSnapshot() {
		if enabled {
			featureCount++
		}
	}
	// 品牌 Hero：旧版扁平卡（Surface + 发丝边框），品牌蛾标直接居中，无渐变/光环。
	hero := ui.Column().Style(s.Padding(22, 16), s.Radius(14), s.Background(p.T.Surface), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Align(s.Center), s.Gap(6))
	hero.Children(func() {
		orb := ui.Box().Style(s.Width(66), s.Height(66), s.Radius(33), s.Background(p.Chip), s.Justify(s.Center), s.Align(s.Center))
		orb.Children(func() {
			mothxLogoView(38)
		})
		ui.Text("MothX").Style(s.FontSize(20), s.FontWeight(750), s.TextColor(p.T.Text))
		ui.Text("Make OSCHINA Tokens Harness eXecution").Style(s.FontSize(10.5), s.LetterSpacing(0.3), s.TextColor(p.T.TextMuted))
		ui.Row().Style(s.Gap(6)).Children(func() {
			aboutChip(p, fmt.Sprintf("Native v%s", a.version()), p.T.Accent)
			aboutChip(p, a.runtimeVersionLabel(), p.T.Success)
			aboutChip(p, runtime.GOOS+"/"+runtime.GOARCH, p.T.TextMuted)
		})
	})
	// 读数卡：能力数 / 连接状态 / 平台。
	ui.Row().Style(s.Gap(10)).Children(func() {
		settingsStatCard(p, "可用能力数", fmt.Sprintf("%d", featureCount), p.T.Text)
		settingsStatCard(p, "ACP 状态", a.connectionLabel(), p.T.Accent)
		settingsStatCard(p, "平台", runtime.GOOS+"/"+runtime.GOARCH, p.T.Text)
	})
	bin, origin := resolveMothxBinarySource()
	a.settingsCard(p, "关于与致谢", "版本、平台与运行时来源；MothX 由 OSCHINA 社区构建。", func() {
		groupRows(p,
			func() {
				settingRow(p, iconSpark, "MothX 版本", a.version(), func() {
					badge(p, "Native")
				})
			},
			func() {
				settingRow(p, iconServer, "运行时二进制", bin, nil)
			},
			func() {
				settingRow(p, iconBranch, "运行时来源", "", func() {
					badge(p, runtimeSourceLabel(origin))
				})
			},
			func() {
				settingRow(p, iconGlobe, "平台", runtime.GOOS+"/"+runtime.GOARCH, nil)
			},
		)
	})
}

// aboutChip 是 Hero 下方的小信息胶囊。
func aboutChip(p palette, text string, color s.Color) {
	ui.Box().Style(s.Padding(2, 8), s.Radius(999), s.Background(p.Chip), s.BorderWidth(1), s.BorderColor(p.T.Border)).Children(func() {
		ui.Text(text).Style(s.FontSize(9), s.FontWeight(600), s.TextColor(color), s.SingleLine(true))
	})
}
