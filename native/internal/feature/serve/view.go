package serve

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/feature/host"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// View renders the Native equivalent of the Desktop ServePanel
// inside the Settings View. It is capability-gated by manageServeConfig and
// only calls mothx/manage/serve/get and mothx/manage/serve/patch. It never
// reads serve.json directly, starts a server, or changes the running ACP
// Desktop Runtime.
func (p *Panel) View(h host.Base, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(pal, "Serve 配置", "当前运行时未公开 Serve 配置管理能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageServeConfig；当前版本不会显示或调用占位表单。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}

	if p.Loading && !p.Loaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取 Serve 配置…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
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
		ui.Text(i18n.T("正在刷新 Serve 配置…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	ui.Text(i18n.T("这些设置仅保存到全局 serve.json，供以后启动 mothx serve 使用；不会重启或改变当前 ACP Desktop Runtime。")).
		Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))

	busy := p.Loading || p.Saving
	form := &p.Form

	kit.SettingsCard(pal, "运行时 / API", "Serve 监听地址、超时、并发与日志级别。", func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			p.textInput(pal, "serve-listen", "监听地址", "例如 127.0.0.1:7872", &form.Listen, busy)
			p.textInput(pal, "serve-webui-dir", "Web UI 目录", "例如 ui/dist", &form.WebUIDir, busy)
			p.textInput(pal, "serve-request-timeout", "请求超时（秒）", "", &form.RequestTimeout, busy)
			p.textInput(pal, "serve-background-run-max", "后台运行最大时长（秒）", "", &form.BackgroundRunMax, busy)
			p.textInput(pal, "serve-max-concurrent", "最大并发请求数", "0 表示不限制", &form.MaxConcurrent, busy)
			p.selectField(pal, "serve-log-level", "日志级别", serveLogLevels, &form.LogLevel, busy)
			p.selectField(pal, "serve-default-mode", "默认模式", serveModes, &form.DefaultMode, busy)
			p.selectField(pal, "serve-default-thinking", "默认思考等级", serveThinkingLevels, &form.DefaultThinking, busy)
			p.selectField(pal, "serve-system-prompt-mode", "系统提示词模式", serveSystemPromptModes, &form.SystemPromptMode, busy)
		})
	})

	kit.SettingsCard(pal, "功能开关", "启用或禁用 Serve 提供的功能模块。", func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			p.checkbox(pal, "serve-feature-webui", "Web UI", &form.WebUI, busy)
			p.checkbox(pal, "serve-feature-openai-api", "OpenAI API", &form.OpenAIAPI, busy)
			p.checkbox(pal, "serve-feature-multi-agent", "Subagent", &form.MultiAgent, busy)
			p.checkbox(pal, "serve-feature-cron", "Cron", &form.CronFeature, busy)
			p.checkbox(pal, "serve-feature-memory", "Memory", &form.MemoryFeature, busy)
		})
	})

	kit.SettingsCard(pal, "能力开关", "控制 Agent 可使用的扩展能力。", func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			p.checkbox(pal, "serve-enable-workflows", "启用工作流", &form.EnableWorkflows, busy)
			p.checkbox(pal, "serve-enable-web-search", "启用 Web 搜索", &form.EnableWebSearch, busy)
			p.checkbox(pal, "serve-enable-browser", "启用浏览器", &form.EnableBrowser, busy)
			p.checkbox(pal, "serve-enable-artifact", "启用 WebUI/API 制品发布", &form.EnableArtifact, busy)
			p.checkbox(pal, "serve-enable-a2a-master", "启用 A2A Master", &form.EnableA2AMaster, busy)
		})
	})

	kit.SettingsCard(pal, "输出与工具可见性", "控制工具调用与系统提示词的暴露方式。", func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			p.selectField(pal, "serve-tool-mode", "工具可见性模式", serveToolModes, &form.ToolMode, busy)
			p.selectField(pal, "serve-tool-detail", "工具详情", serveToolDetails, &form.ToolDetail, busy)
		})
	})

	kit.SettingsCard(pal, "自动化与记忆", "Cron 与 Memory 的启停及路径。", func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			p.checkbox(pal, "serve-cron-enabled", "启用 Cron", &form.CronFeature, busy)
			p.textInput(pal, "serve-cron-interval", "Cron 检查间隔（秒）", "", &form.CronInterval, busy)
			p.checkbox(pal, "serve-memory-enabled", "启用 Memory", &form.MemoryFeature, busy)
			p.textInput(pal, "serve-memory-path", "Memory 文件路径", "留空使用默认路径", &form.MemoryPath, busy)
		})
	})

	kit.SettingsCard(pal, "安全", "智能审批等安全策略。", func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			p.checkbox(pal, "serve-smart-approvals", "渠道按风险审批", &form.SmartApprovals, busy)
		})
	})

	kit.SettingsCard(pal, "会话限制", "控制会话空闲超时与最大会话数（0 表示不限）。", func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			p.textInput(pal, "serve-idle-timeout", "空闲超时（秒）", "", &form.IdleTimeout, busy)
			p.textInput(pal, "serve-max-sessions", "最大会话数", "0 表示不限", &form.MaxSessions, busy)
		})
	})

	kit.SettingsCard(pal, "Agent 行为", "运行时长、压力阈值与回合限制。", func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			p.textInput(pal, "serve-max-turns", "最大回合数", "", &form.MaxTurns, busy)
			p.checkbox(pal, "serve-budget-pressure", "预算压力", &form.BudgetPressure, busy)
			p.checkbox(pal, "serve-context-pressure", "上下文压力", &form.ContextPressure, busy)
			p.textInput(pal, "serve-budget-threshold", "预算压力阈值（0-1）", "", &form.BudgetThreshold, busy)
			p.textInput(pal, "serve-context-threshold", "上下文压力阈值（0-1）", "", &form.ContextThreshold, busy)
			p.textInput(pal, "serve-run-stale-timeout", "运行无事件超时（秒）", "", &form.RunStaleTimeout, busy)
			p.textInput(pal, "serve-run-max-duration", "运行最大时长（秒）", "", &form.RunMaxDuration, busy)
			p.textInput(pal, "serve-agent-background-run-max", "后台运行最大时长（秒）", "", &form.AgentBackgroundRunMax, busy)
		})
	})

	kit.SettingsCard(pal, "Lobster 模式", "开启后强制 yolo 模式并禁用沙箱。", func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			p.checkbox(pal, "serve-lobster-mode", "Lobster 模式", &form.LobsterMode, busy)
		})
	})

	p.saveRow(h, pal, busy)
}

func (p *Panel) textInput(pal kit.Palette, key, label, placeholder string, value *string, disabled bool) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		input := kit.StringInput(value)
		if placeholder != "" {
			input.Placeholder(i18n.T(placeholder))
		}
		input.Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T(label))
		input.Disabled(disabled)
	})
}

func (p *Panel) selectField(pal kit.Palette, key, label string, options []string, value *string, disabled bool) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		selectEl := kit.StringSelect(value, options).Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T(label))
		selectEl.Disabled(disabled)
	})
}

func (p *Panel) checkbox(pal kit.Palette, key, label string, value *bool, disabled bool) {
	box := kit.BoolCheckbox(value, i18n.T(label)).Key(key).Style(s.FontSize(11.5))
	box.Disabled(disabled)
}

func (p *Panel) saveRow(h host.Base, pal kit.Palette, busy bool) {
	ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
		if p.Saving {
			kit.StatusPill(pal, "running")
			ui.Text(i18n.T("保存中…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
		}
		reload := kit.PillButtonE(pal, "serve-reload", i18n.T("重新加载"))
		reload.Label(i18n.T("重新加载 Serve 配置"))
		reload.Disabled(busy)
		reload.OnClick(func() {
			if !busy {
				p.Loaded = false
				p.StartLoad(h)

			}

			kit.Repaint()
		})
		save := kit.DarkButtonE(pal, "serve-save", i18n.T("保存 Serve 配置"))
		save.Label(i18n.T("保存 Serve 配置")).Tooltip(i18n.T("通过 mothx/manage/serve/patch 写入全局 serve.json"))
		save.Disabled(busy || !p.Loaded)
		save.OnClick(func() {
			if !busy && p.Loaded {
				p.Save(h)

			}

			kit.Repaint()
		})
	})
}

func (p *Panel) errCard(h host.Base, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("Serve 配置不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.Capable(h) {
			kit.PillButtonE(pal, "serve-retry", i18n.T("重试")).Label(i18n.T("重试加载 Serve 配置")).OnClick(func() {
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
