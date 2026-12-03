package desktop

import "github.com/egoist/mygo/ui"

// settingsApplicationPane renders the full Application settings form inside the
// detail pane of the new settings view. Groups follow the reference row-list
// card language; load/save/error/reconnect behavior stays intact.
func (a *nativeApp) settingsApplicationPane(c *ui.Context, p palette) {
	a.settingsLoadingOrError(c, p)
	if !a.settingsLoading && a.settingsErr == "" && a.settingsView != nil {
		ui.Column(c).Gap(18).Children(func() {
			a.settingsDefaultsCard(c, p)
			a.settingsContextCard(c, p)
			a.settingsToolsCard(c, p)
			a.settingsImageCard(c, p)
			a.settingsRuntimeCard(c, p)
			a.settingsSafetyCard(c, p)
		})
	}
	a.settingsFooter(c, p)
}

func (a *nativeApp) settingsLoadingOrError(c *ui.Context, p palette) {
	if a.settingsLoading {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, T("正在读取应用设置…")).FontSize(12).TextColor(p.T.TextMuted)
		})
	}
	if a.settingsErr != "" {
		ui.Column(c).Padding(10).Radius(10).Background(p.ErrorBg).
			Border(1, ui.RGBA(255, 107, 107, 0.28)).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, iconAlert).FontSize(16).TextColor(p.T.Danger)
				ui.Text(c, T("应用设置不可用")).FontSize(12).FontWeight(650).TextColor(p.T.Danger)
			})
			ui.Text(c, T(a.settingsErr)).FontSize(11).TextColor(p.T.TextMuted).Selectable()
			ui.Row(c).AlignItems(ui.Center).Justify(ui.Start).Gap(8).Children(func() {
				pillButton(c, p, "settings-retry", "重试", func() { a.retryLoadSettings() })
				pillButton(c, p, "settings-close-error", "关闭", func() { a.closeSettings() })
			})
		})
	}
}

func (a *nativeApp) settingsFooter(c *ui.Context, p palette) {
	if a.settingsStatus != "" {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			if a.settingsSaving {
				statusPill(c, p, "running")
			}
			ui.Text(c, T(a.settingsStatus)).FontSize(10.5).TextColor(p.T.TextMuted).SingleLine().Grow(1)
		})
	}
	ui.Row(c).AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
		pillButton(c, p, "settings-cancel", "取消", func() { a.closeSettings() })
		b := ui.ButtonBase(c.Key("settings-save")).Height(30).Padding(0, 14).Radius(8).
			Background(p.T.Text).AlignItems(ui.Center).Justify(ui.Center)
		b.Disabled(a.settingsSaving || a.settingsLoading)
		if b.Hovered() {
			b.Background(p.T.Text.Alpha(0.85))
		}
		b.Children(func() {
			ui.Text(c, T("保存")).FontSize(11.5).FontWeight(600).TextColor(p.T.Background)
		})
		b.Label(T("保存"))
		if b.Clicked() && !a.settingsSaving && !a.settingsLoading {
			a.saveApplicationSettings()
		}
	})
}

// settingsFieldBlock holds the wide text fields of a group below its row list.
func settingsFieldBlock(c *ui.Context, body func()) {
	ui.Column(c).Padding(0, 14, 12, 14).Gap(10).Children(body)
}

func (a *nativeApp) settingsDefaultsCard(c *ui.Context, p palette) {
	a.settingsCard(c, p, "默认行为", "影响新会话与 Agent 的默认执行策略。", func() {
		groupRows(c, p,
			func() {
				settingRow(c, p, iconSliders, "默认模式", "", func() {
					ui.Select(c.Key("defaultMode"), &a.settingsForm.DefaultMode, []string{"agent", "plan", "yolo", "os"}).Width(150)
				})
			},
			func() {
				settingRow(c, p, iconList, "启用 Plan 工具", "", func() { ui.Switch(c.Key("def-plan"), &a.settingsForm.EnablePlanTool) })
			},
			func() {
				settingRow(c, p, iconDoc, "启用 TUI/CLI 制品发布", "", func() { ui.Switch(c.Key("def-artifact"), &a.settingsForm.EnableArtifact) })
			},
			func() {
				settingRow(c, p, iconChat, "启用 Desktop (ACP) 制品发布", "", func() { ui.Switch(c.Key("def-acp-artifact"), &a.settingsForm.EnableACPArtifact) })
			},
			func() {
				settingRow(c, p, iconSpark, "使用作者模式", "", func() { ui.Switch(c.Key("def-authored"), &a.settingsForm.Authored) })
			},
			func() {
				settingRow(c, p, iconRefresh, "启动时检查更新", "", func() { ui.Switch(c.Key("def-update"), &a.settingsForm.UpdateCheck) })
			},
		)
	})
}

func (a *nativeApp) settingsContextCard(c *ui.Context, p palette) {
	a.settingsCard(c, p, "上下文与压缩", "控制项目上下文文件和长会话的上下文压缩。", func() {
		groupRows(c, p,
			func() {
				settingRow(c, p, iconBook, "加载上下文文件", "", func() { ui.Switch(c.Key("ctx-enabled"), &a.settingsForm.ContextEnabled) })
			},
			func() {
				settingRow(c, p, iconCpu, "启用上下文压缩", "", func() { ui.Switch(c.Key("ctx-compaction"), &a.settingsForm.CompactionEnabled) })
			},
		)
		settingsFieldBlock(c, func() {
			a.settingsTextArea(c, p, "extraFiles", "额外上下文文件（每行一个）", &a.settingsForm.ExtraFiles, 3)
			a.settingsTextInputWidth(c, p, "reserveTokens", "预留 Tokens", &a.settingsForm.ReserveTokens, 200)
			a.settingsTextInputWidth(c, p, "keepRecentTokens", "保留最近 Tokens", &a.settingsForm.KeepRecentTokens, 200)
			a.settingsTextInputWidth(c, p, "tokenizer", "Tokenizer", &a.settingsForm.Tokenizer, 220)
			a.settingsTextInputWidth(c, p, "tokenizerModel", "Tokenizer 模型", &a.settingsForm.TokenizerModel, 260)
			a.settingsTextArea(c, p, "compactionTemplate", "压缩模板", &a.settingsForm.CompactionTemplate, 3)
		})
	})
}

func (a *nativeApp) settingsToolsCard(c *ui.Context, p palette) {
	a.settingsCard(c, p, "工具与搜索", "控制共享 Runtime 中的搜索、工具并发与图像生成。", func() {
		groupRows(c, p,
			func() {
				settingRow(c, p, iconSearch, "启用 Web 搜索", "", func() { ui.Switch(c.Key("tool-web"), &a.settingsForm.WebSearchEnabled) })
			},
			func() {
				settingRow(c, p, iconSliders, "工具执行方式", "", func() {
					ui.Select(c.Key("toolMode"), &a.settingsForm.ToolMode, []string{"parallel", "sequential"}).Width(150)
				})
			},
			func() {
				settingRow(c, p, iconX, "清除已保存的 Token", "", func() { ui.Switch(c.Key("tool-clear-token"), &a.settingsForm.ClearWebSearchToken) })
			},
		)
		settingsFieldBlock(c, func() {
			a.settingsBackendSelect(c, p)
			a.settingsTextInputWidth(c, p, "webSearchProvider", "凭证供应商", &a.settingsForm.WebSearchProvider, 220)
			a.settingsTextInputWidth(c, p, "webSearchBaseURL", "搜索 Base URL", &a.settingsForm.WebSearchBaseURL, 460)
			a.settingsTokenInputWidth(c, p, "webSearchToken", "搜索 API Token", &a.settingsForm.WebSearchToken,
				a.settingsForm.WebSearchTokenConfigured, "已配置 Token", "尚未配置 Token", 420)
			a.settingsTextInputWidth(c, p, "toolConcurrency", "工具最大并发数", &a.settingsForm.ToolConcurrency, 180)
		})
	})
}

func (a *nativeApp) settingsBackendSelect(c *ui.Context, p palette) {
	old := a.settingsForm.WebSearchBackend
	a.settingsSelect(c, p, "webSearchBackend", "搜索后端", []string{"deepseek", "yuanbao"}, &a.settingsForm.WebSearchBackend)
	if a.settingsForm.WebSearchBackend != old {
		a.onWebSearchBackendChanged(a.settingsForm.WebSearchBackend)
	}
}

func (a *nativeApp) settingsImageCard(c *ui.Context, p palette) {
	a.settingsCard(c, p, "图像生成", "独立图像生成工具的连接配置；Token 仅可提交，不会回显。", func() {
		groupRows(c, p,
			func() {
				settingRow(c, p, iconImage, "启用图像生成", "", func() { ui.Switch(c.Key("img-enabled"), &a.settingsForm.ImageEnabled) })
			},
			func() {
				settingRow(c, p, iconX, "保存时清除图像 TOKEN", "", func() { ui.Switch(c.Key("img-clear-token"), &a.settingsForm.ClearImageToken) })
			},
		)
		settingsFieldBlock(c, func() {
			a.settingsTextInputWidth(c, p, "imageProvider", "图像供应商", &a.settingsForm.ImageProvider, 220)
			a.settingsTextInputWidth(c, p, "imageAPI", "图像 API 类型", &a.settingsForm.ImageAPI, 200)
			a.settingsTextInputWidth(c, p, "imageBaseURL", "图像 Base URL", &a.settingsForm.ImageBaseURL, 460)
			a.settingsTextInputWidth(c, p, "imageModel", "图像模型", &a.settingsForm.ImageModel, 240)
			a.settingsTokenInputWidth(c, p, "imageToken", "图像 API Token", &a.settingsForm.ImageToken,
				a.settingsForm.ImageTokenConfigured, "Token 已配置；留空保持不变", "尚未配置 Token", 420)
		})
	})
}

func (a *nativeApp) settingsRuntimeCard(c *ui.Context, p palette) {
	a.settingsCard(c, p, "运行时行为", "控制重试和状态行显示行为。", func() {
		groupRows(c, p,
			func() {
				settingRow(c, p, iconRefresh, "启用重试", "", func() { ui.Switch(c.Key("rt-retry"), &a.settingsForm.RetryEnabled) })
			},
			func() {
				settingRow(c, p, iconList, "启用状态行", "", func() { ui.Switch(c.Key("rt-statusline"), &a.settingsForm.StatusLineEnabled) })
			},
		)
		settingsFieldBlock(c, func() {
			a.settingsTextInputWidth(c, p, "maxRetries", "最大重试次数", &a.settingsForm.MaxRetries, 180)
			a.settingsTextInputWidth(c, p, "baseDelay", "重试基础延迟（ms）", &a.settingsForm.BaseDelay, 180)
			a.settingsTextInputWidth(c, p, "statusType", "状态行类型", &a.settingsForm.StatusType, 200)
			a.settingsTextInputWidth(c, p, "statusCommand", "状态行命令", &a.settingsForm.StatusCommand, 340)
			a.settingsTextInputWidth(c, p, "statusPadding", "状态行间距", &a.settingsForm.StatusPadding, 180)
			a.settingsTextInputWidth(c, p, "statusRefresh", "刷新间隔", &a.settingsForm.StatusRefresh, 180)
			a.settingsTextInputWidth(c, p, "statusTimeout", "命令超时（ms）", &a.settingsForm.StatusTimeout, 180)
			a.settingsTextInputWidth(c, p, "statusFallback", "状态行回退方式", &a.settingsForm.StatusFallback, 320)
		})
	})
}

func (a *nativeApp) settingsSafetyCard(c *ui.Context, p palette) {
	a.settingsCard(c, p, "沙箱与审批", "影响 Agent 的工具隔离与交互审批。", func() {
		groupRows(c, p,
			func() {
				settingRow(c, p, iconServer, "启用沙箱", "", func() { ui.Switch(c.Key("sb-enabled"), &a.settingsForm.SandboxEnabled) })
			},
			func() {
				settingRow(c, p, iconSliders, "沙箱级别", "", func() {
					ui.Select(c.Key("sandboxLevel"), &a.settingsForm.SandboxLevel, []string{"none", "standard", "strict"}).Width(150)
				})
			},
			func() {
				settingRow(c, p, iconGlobe, "允许网络访问", "", func() { ui.Switch(c.Key("sb-network"), &a.settingsForm.AllowNetwork) })
			},
			func() {
				settingRow(c, p, iconBranch, "保护 Git 工作区", "", func() { ui.Switch(c.Key("sb-git"), &a.settingsForm.ProtectGit) })
			},
			func() {
				settingRow(c, p, iconCheck, "写入前要求确认", "", func() { ui.Switch(c.Key("sb-confirm"), &a.settingsForm.ConfirmWrite) })
			},
		)
		settingsFieldBlock(c, func() {
			a.settingsTextInputWidth(c, p, "bwrapPath", "bwrap 路径", &a.settingsForm.BwrapPath, 460)
			a.settingsTextInputWidth(c, p, "tmpSize", "临时目录大小", &a.settingsForm.TmpSize, 180)
			a.settingsTextArea(c, p, "allowedRead", "允许读取路径（每行一个）", &a.settingsForm.AllowedRead, 3)
			a.settingsTextArea(c, p, "allowedWrite", "允许写入路径（每行一个）", &a.settingsForm.AllowedWrite, 3)
			a.settingsTextArea(c, p, "deniedPaths", "禁止访问路径（每行一个）", &a.settingsForm.DeniedPaths, 3)
			a.settingsTextArea(c, p, "bashWhitelist", "Bash 自动批准前缀（每行一个）", &a.settingsForm.BashWhitelist, 3)
			a.settingsTextArea(c, p, "bashBlacklist", "Bash 强制确认前缀（每行一个）", &a.settingsForm.BashBlacklist, 3)
		})
	})
}
