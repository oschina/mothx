package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
	// settingsApplicationPane renders the full Application settings form inside the
	// detail pane of the new settings view. Groups follow the reference row-list
	// card language; load/save/error/reconnect behavior stays intact.
)

func (a *nativeApp) settingsApplicationPane(p palette) {
	a.settingsLoadingOrError(p)
	if !a.settingsLoading && a.settingsErr == "" && a.settingsView != nil {
		ui.Column().Style(s.Gap(18)).Children(func() {
			a.settingsDefaultsCard(p)
			a.settingsSafetyCard(p)
			a.settingsToolsGroup(p)
			a.settingsContextGroup(p)
			a.settingsOtherGroup(p)
		})
	}
	a.settingsFooter(p)
}

func (a *nativeApp) settingsLoadingOrError(p palette) {
	if a.settingsLoading {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(T("正在读取应用设置…")).Style(s.FontSize(12), s.TextColor(p.T.TextMuted))
		})
	}
	if a.settingsErr != "" {
		ui.Column().Style(s.Padding(10), s.Radius(10), s.Background(p.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconAlert).Style(s.FontSize(16), s.TextColor(p.T.Danger))
				ui.Text(T("应用设置不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(p.T.Danger))
			})
			ui.Text(T(a.settingsErr)).Style(s.FontSize(11), s.TextColor(p.T.TextMuted)).Selectable()
			ui.Row().Style(s.Align(s.Center), s.Justify(s.Start), s.Gap(8)).Children(func() {
				pillButton(p, "settings-retry", "重试", func() { a.retryLoadSettings() })
				pillButton(p, "settings-close-error", "关闭", func() { a.closeSettings() })
			})
		})
	}
}

func (a *nativeApp) settingsFooter(p palette) {
	if a.settingsStatus != "" {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			if a.settingsSaving {
				statusPill(p, "running")
			}
			ui.Text(T(a.settingsStatus)).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.SingleLine(true), s.Grow(1))
		})
	}
	ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
		pillButton(p, "settings-cancel", "取消", func() { a.closeSettings() })
		b := ui.ButtonBase().Key("settings-save").Style(s.Height(30), s.Padding(0, 14), s.Radius(8), s.Background(p.T.Text), s.Align(s.Center), s.Justify(s.Center))
		b.Disabled(a.settingsSaving || a.settingsLoading || a.settingsView == nil || a.settingsErr != "")
		b.Style(s.Hover(s.Background(p.T.Text.Alpha(0.85))))
		b.Children(func() {
			ui.Text(T("保存")).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.T.Background))
		})
		b.Label(T("保存"))
		b.OnClick(func() {
			if !a.settingsSaving && !a.settingsLoading && a.settingsView != nil && a.settingsErr == "" {
				a.saveApplicationSettings()

			}

			a.repaint()
		})
	})
}

// settingsFieldBlock holds the wide text fields of a group below its row list.
func settingsFieldBlock(body func()) {
	ui.Column().Style(s.Padding(0, 14, 12, 14), s.Gap(10)).Children(body)
}

func (a *nativeApp) settingsCollapsibleGroup(p palette, key, title, desc string, open *bool, body func()) {
	a.settingsCard(p, title, desc, func() {
		label := T("展开") + " · " + T(title)
		if *open {
			label = T("收起") + " · " + T(title)
		}
		pillButton(p, key, label, func() { *open = !*open })
		if !*open {
			return
		}
		body()
	})
}

func (a *nativeApp) settingsDefaultsCard(p palette) {
	a.settingsCard(p, "默认模式与审批", "Agent 自动使用沙盒，Yolo 和 OS 默认不使用沙盒；命令可能以宿主进程权限访问工作区外资源。", func() {
		rows := []func(){
			func() {
				settingRow(p, iconSliders, "默认模式", "", func() {
					kit.StringSelect(&a.settingsForm.DefaultMode, []string{"agent", "yolo", "os"}).Key("defaultMode").Style(s.Width(150))
				})
			},
		}
		if a.settingsForm.HasAIReview {
			rows = append(rows, func() {
				settingRow(p, iconCheck, "Agent AI 自动审批", "开启时由 AI 独立代审，你可随时主动接管；审查失败会拒绝该次操作，不会自动转人工审批；关闭时由你审批。", func() {
					kit.BoolSwitch(&a.settingsForm.AIAutoReview, "").Key("ai-auto-review")
				})
			})
		}
		groupRows(p, rows...)
	})
}

func (a *nativeApp) settingsToolsGroup(p palette) {
	a.settingsCollapsibleGroup(p, "settings-group-tools", "工具与扩展", "计划与制品、Web 搜索、工具执行与图像生成。", &a.settingsToolsOpen, func() {
		groupRows(p,
			func() {
				settingRow(p, iconList, "启用 Plan 工具", "", func() {
					kit.BoolSwitch(&a.settingsForm.EnablePlanTool, "").Key("def-plan")
				})
			},
			func() {
				settingRow(p, iconDoc, "启用 TUI/CLI 制品发布", "", func() {
					kit.BoolSwitch(&a.settingsForm.EnableArtifact, "").Key("def-artifact")
				})
			},
			func() {
				settingRow(p, iconChat, "启用 Desktop (ACP) 制品发布", "", func() {
					kit.BoolSwitch(&a.settingsForm.EnableACPArtifact, "").Key("def-acp-artifact")
				})
			},
			func() {
				settingRow(p, iconSearch, "启用 Web 搜索", "", func() {
					kit.BoolSwitch(&a.settingsForm.WebSearchEnabled, "").Key("tool-web")
				})
			},
			func() {
				settingRow(p, iconSliders, "工具执行方式", "", func() {
					kit.StringSelect(&a.settingsForm.ToolMode, []string{"parallel", "sequential"}).Key("toolMode").Style(s.Width(150))
				})
			},
			func() {
				settingRow(p, iconX, "清除已保存的 Token", "", func() {
					kit.BoolSwitch(&a.settingsForm.ClearWebSearchToken, "").Key("tool-clear-token")
				})
			},
		)
		settingsFieldBlock(func() {
			a.settingsBackendSelect(p)
			a.settingsTextInputWidth(p, "webSearchProvider", "凭证供应商", &a.settingsForm.WebSearchProvider, 220)
			a.settingsTextInputWidth(p, "webSearchBaseURL", "搜索 Base URL", &a.settingsForm.WebSearchBaseURL, 460)
			a.settingsTokenInputWidth(p, "webSearchToken", "搜索 API Token", &a.settingsForm.WebSearchToken,
				a.settingsForm.WebSearchTokenConfigured, "已配置 Token", "尚未配置 Token", 420)
			a.settingsTextInputWidth(p, "toolConcurrency", "工具最大并发数", &a.settingsForm.ToolConcurrency, 180)
		})
		groupRows(p,
			func() {
				settingRow(p, iconImage, "启用图像生成", "", func() {
					kit.BoolSwitch(&a.settingsForm.ImageEnabled, "").Key("img-enabled")
				})
			},
			func() {
				settingRow(p, iconX, "保存时清除图像 TOKEN", "", func() {
					kit.BoolSwitch(&a.settingsForm.ClearImageToken, "").Key("img-clear-token")
				})
			},
		)
		settingsFieldBlock(func() {
			a.settingsTextInputWidth(p, "imageProvider", "图像供应商", &a.settingsForm.ImageProvider, 220)
			a.settingsTextInputWidth(p, "imageAPI", "图像 API 类型", &a.settingsForm.ImageAPI, 200)
			a.settingsTextInputWidth(p, "imageBaseURL", "图像 Base URL", &a.settingsForm.ImageBaseURL, 460)
			a.settingsTextInputWidth(p, "imageModel", "图像模型", &a.settingsForm.ImageModel, 240)
			a.settingsTokenInputWidth(p, "imageToken", "图像 API Token", &a.settingsForm.ImageToken,
				a.settingsForm.ImageTokenConfigured, "Token 已配置；留空保持不变", "尚未配置 Token", 420)
		})
	})
}

func (a *nativeApp) settingsContextGroup(p palette) {
	a.settingsCollapsibleGroup(p, "settings-group-context", "上下文与重试", "项目上下文文件、长会话压缩与模型请求重试。", &a.settingsContextOpen, func() {
		groupRows(p,
			func() {
				settingRow(p, iconBook, "加载上下文文件", "", func() {
					kit.BoolSwitch(&a.settingsForm.ContextEnabled, "").Key("ctx-enabled")
				})
			},
			func() {
				settingRow(p, iconCpu, "启用上下文压缩", "", func() {
					kit.BoolSwitch(&a.settingsForm.CompactionEnabled, "").Key("ctx-compaction")
				})
			},
			func() {
				settingRow(p, iconRefresh, "重试模型请求", "", func() {
					kit.BoolSwitch(&a.settingsForm.RetryEnabled, "").Key("rt-retry")
				})
			},
		)
		settingsFieldBlock(func() {
			a.settingsTextArea(p, "extraFiles", "额外上下文文件（每行一个）", &a.settingsForm.ExtraFiles, 3)
			a.settingsTextInputWidth(p, "reserveTokens", "预留 Tokens", &a.settingsForm.ReserveTokens, 200)
			a.settingsTextInputWidth(p, "keepRecentTokens", "保留最近 Tokens", &a.settingsForm.KeepRecentTokens, 200)
			a.settingsTextInputWidth(p, "tokenizer", "Tokenizer", &a.settingsForm.Tokenizer, 220)
			a.settingsTextInputWidth(p, "tokenizerModel", "Tokenizer 模型", &a.settingsForm.TokenizerModel, 260)
			a.settingsTextArea(p, "compactionTemplate", "压缩模板", &a.settingsForm.CompactionTemplate, 3)
			a.settingsTextInputWidth(p, "maxRetries", "模型请求最大重试次数", &a.settingsForm.MaxRetries, 180)
			a.settingsTextInputWidth(p, "baseDelay", "模型请求重试基础延迟（ms）", &a.settingsForm.BaseDelay, 180)
		})
	})
}

func (a *nativeApp) settingsBackendSelect(p palette) {
	backend := a.settingsForm.WebSearchBackend
	kit.SettingsSelect(p, "webSearchBackend", "搜索后端", []string{"deepseek", "yuanbao"}, &backend).OnChange(func() {
		a.onWebSearchBackendChanged(backend)
	})
}

func (a *nativeApp) settingsOtherGroup(p palette) {
	a.settingsCollapsibleGroup(p, "settings-group-other", "其他", "提交署名、启动时更新检查与任务完成提醒。", &a.settingsOtherOpen, func() {
		groupRows(p,
			func() {
				settingRow(p, iconSpark, "使用作者模式", "", func() {
					kit.BoolSwitch(&a.settingsForm.Authored, "").Key("def-authored")
				})
			},
			func() {
				settingRow(p, iconRefresh, "启动时检查更新", "", func() {
					kit.BoolSwitch(&a.settingsForm.UpdateCheck, "").Key("def-update")
				})
			},
			func() {
				settingRow(p, iconAlert, "任务完成系统提醒", "任务完成、失败或未完成时发送系统通知；默认开启。", func() {
					kit.BoolSwitch(&a.settingsForm.TaskNotifications, "").Key("def-task-notifications")
				})
			},
		)
	})
}

func (a *nativeApp) settingsSafetyCard(p palette) {
	a.settingsCard(p, "高级安全设置", "沙盒与审批规则", func() {
		label := "展开"
		if a.settingsSecurityOpen {
			label = "收起"
		}
		pillButton(p, "settings-security", label, func() { a.settingsSecurityOpen = !a.settingsSecurityOpen })
		if !a.settingsSecurityOpen {
			return
		}
		groupRows(p,
			func() {
				desc := "auto 跟随模式，其他级别应用于所有模式"
				if a.settingsForm.SandboxLevel == "strict" {
					desc = "旧值 Strict（只读）；选择 auto 或 standard 更新。"
				}
				settingRow(p, iconSliders, "沙箱级别", desc, func() {
					kit.StringSelect(&a.settingsForm.SandboxLevel, []string{"auto", "standard"}).Key("sandboxLevel").Style(s.Width(150))
				})
			},
			func() {
				settingRow(p, iconBranch, "保护 Git 元数据", "阻止工具改写仓库的 .git 元数据。", func() {
					kit.BoolSwitch(&a.settingsForm.ProtectGit, "").Key("sb-git")
				})
			},
			func() {
				settingRow(p, iconCheck, "写入前要求确认", "", func() {
					kit.BoolSwitch(&a.settingsForm.ConfirmWrite, "").Key("sb-confirm")
				})
			},
		)
		settingsFieldBlock(func() {
			a.settingsTextArea(p, "allowedWrite", "允许写入路径（每行一个）", &a.settingsForm.AllowedWrite, 3)
			a.settingsTextArea(p, "deniedPaths", "禁止访问路径（每行一个）", &a.settingsForm.DeniedPaths, 3)
			a.settingsTextArea(p, "bashWhitelist", "Bash 自动批准前缀（每行一个）", &a.settingsForm.BashWhitelist, 3)
			a.settingsTextArea(p, "bashBlacklist", "Bash 强制确认前缀（每行一个）", &a.settingsForm.BashBlacklist, 3)
		})
	})
}
