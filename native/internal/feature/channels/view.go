package channels

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// View renders the Native equivalent of the Desktop ChannelsPanel inside the
// Settings View. Configuration is capability-gated by manageChannels and only
// calls mothx/manage/channels/get and mothx/manage/channels/patch. Live runtime
// and QR login controls are separately gated by manageChannelRuntime and only
// run from explicit buttons; configuration reads and saves still never start a
// channel or log in. The panel never reads serve.json directly.
func (p *Panel) View(h Host, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(pal, "消息通道", "当前运行时未公开消息通道管理能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageChannels；当前版本不会显示或调用占位表单。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}

	if p.Loading && !p.Loaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取消息通道…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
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
		ui.Text(i18n.T("正在刷新消息通道…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	ui.Text(i18n.T("保存后点击「应用已保存配置」启用更改，也可以扫码连接微信或 QQ。")).
		Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))

	if p.RuntimeCapable(h) {
		p.RuntimeCard(h, pal)
	}

	busy := p.Loading || p.Saving != ""

	kit.SettingsCard(pal, "Channel 制品", "控制 WeChat、Feishu 和 QQ 会话是否可发布并发送生成的制品。", func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			enabled := kit.BoolCheckbox(&p.Artifact, i18n.T("启用 Channel 制品发布")).Style(s.FontSize(11.5))
			enabled.Disabled(busy)
			p.saveRow(h, pal, "artifact", "保存制品设置", busy)
		})
	})

	kit.SettingsCard(pal, "WeChat", "配置 WeChat iLink 凭据路径与工作目录。", func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			enabled := kit.BoolCheckbox(&p.WechatEnabled, i18n.T("启用")).Style(s.FontSize(11.5))
			enabled.Disabled(busy)
			p.labeledInput(pal, "channels-wechat-workdir", "工作目录",
				"例如 /home/user/wechat-workspace", &p.WechatWorkDir, false, busy)
			autoTyping := kit.BoolCheckbox(&p.WechatAutoTyping, i18n.T("自动输入（autoTyping）")).Style(s.FontSize(11.5))
			autoTyping.Disabled(busy)
			p.secretField(pal, "channels-wechat-credential", "凭据文件路径",
				p.WechatCredentialConfigured, "凭据已配置（留空保持）", "未配置凭据",
				"输入新的凭据文件路径…", &p.WechatCredential, busy || p.WechatClearCredential)
			clear := kit.BoolCheckboxWith(&p.WechatClearCredential, i18n.T("清除凭据"), func() {
				if p.WechatClearCredential {
					p.WechatCredential = ""
				}
			}).Style(s.FontSize(11.5))
			clear.Disabled(busy)
			ui.Text(i18n.T("凭据只写入服务端，不会回显或保存在 Native 状态输出中。")).
				Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted))
			p.saveRow(h, pal, "wechat", "保存 WeChat 配置", busy)
			p.loginControls(h, pal, LoginPlatformWechat)
		})
	})

	kit.SettingsCard(pal, "Feishu", "配置 Feishu（Lark）应用 ID、密钥与工作目录。", func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			enabled := kit.BoolCheckbox(&p.FeishuEnabled, i18n.T("启用")).Style(s.FontSize(11.5))
			enabled.Disabled(busy)
			p.labeledInput(pal, "channels-feishu-workdir", "工作目录",
				"例如 /home/user/feishu-workspace", &p.FeishuWorkDir, false, busy)
			p.secretField(pal, "channels-feishu-appid", "App ID",
				p.FeishuAppIDConfigured, "App ID 已配置（留空保持）", "未配置 App ID",
				"输入新的 App ID…", &p.FeishuAppID, busy || p.FeishuClearAppID)
			clearAppID := kit.BoolCheckboxWith(&p.FeishuClearAppID, i18n.T("清除 App ID"), func() {
				if p.FeishuClearAppID {
					p.FeishuAppID = ""
				}
			}).Style(s.FontSize(11.5))
			clearAppID.Disabled(busy)
			p.secretField(pal, "channels-feishu-appsecret", "App Secret",
				p.FeishuAppSecretConfigured, "App Secret 已配置（留空保持）", "未配置 App Secret",
				"输入新的 App Secret…", &p.FeishuAppSecret, busy || p.FeishuClearSecret)
			clearSecret := kit.BoolCheckboxWith(&p.FeishuClearSecret, i18n.T("清除 App Secret"), func() {
				if p.FeishuClearSecret {
					p.FeishuAppSecret = ""
				}
			}).Style(s.FontSize(11.5))
			clearSecret.Disabled(busy)
			ui.Text(i18n.T("App ID 与 App Secret 只写入服务端，不会回显或保存在 Native 状态输出中。")).
				Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted))
			p.saveRow(h, pal, "feishu", "保存 Feishu 配置", busy)
		})
	})

	if h.FeatureEnabled("manageQQChannel") {
		kit.SettingsCard(pal, "QQ", "配置 QQ 应用 ID、App Secret 与工作目录。", func() {
			ui.Column().Style(s.Gap(8)).Children(func() {
				enabled := kit.BoolCheckbox(&p.QQEnabled, i18n.T("启用")).Style(s.FontSize(11.5))
				enabled.Disabled(busy)
				p.labeledInput(pal, "channels-qq-workdir", "工作目录",
					"例如 /home/user/qq-workspace", &p.QQWorkDir, false, busy)
				p.secretField(pal, "channels-qq-appid", "App ID",
					p.QQAppIDConfigured, "App ID 已配置（留空保持）", "未配置 App ID",
					"输入新的 App ID…", &p.QQAppID, busy || p.QQClearAppID)
				clearAppID := kit.BoolCheckboxWith(&p.QQClearAppID, i18n.T("清除 App ID"), func() {
					if p.QQClearAppID {
						p.QQAppID = ""
					}
				}).Style(s.FontSize(11.5))
				clearAppID.Disabled(busy)
				p.secretField(pal, "channels-qq-appsecret", "App Secret",
					p.QQAppSecretConfigured, "App Secret 已配置（留空保持）", "未配置 App Secret",
					"输入新的 App Secret…", &p.QQAppSecret, busy || p.QQClearSecret)
				clearSecret := kit.BoolCheckboxWith(&p.QQClearSecret, i18n.T("清除 App Secret"), func() {
					if p.QQClearSecret {
						p.QQAppSecret = ""
					}
				}).Style(s.FontSize(11.5))
				clearSecret.Disabled(busy)
				ui.Text(i18n.T("App ID 与 App Secret 只写入服务端，不会回显或保存在 Native 状态输出中。")).
					Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted))
				p.saveRow(h, pal, "qq", "保存 QQ 配置", busy)
				p.loginControls(h, pal, LoginPlatformQQ)
			})
		})
	}

	if p.DeliveriesCapable(h) {
		p.DeliveriesCard(h, pal)
	}
}

func (p *Panel) labeledInput(pal kit.Palette, key, label, placeholder string, value *string, password, disabled bool) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		input := kit.StringInput(value)
		input.Placeholder(i18n.T(placeholder))
		if password {
			input.Password(true)
		}
		input.Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).
			Label(i18n.T(label))
		input.Disabled(disabled)
	})
}

// channelsSecretField renders a write-only credential input. The configured
// flag comes from the server, while the input is always empty unless the user
// is currently typing a replacement; a stored secret is never rendered.
func (p *Panel) secretField(pal kit.Palette, key, label string, configured bool, configuredText, unsetText, placeholder string, value *string, busy bool) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Row().Style(s.Align(s.Baseline), s.Gap(6)).Children(func() {
			ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
			status := ConfiguredLabel(configured, configuredText, unsetText)
			ui.Text("["+i18n.T(status)+"]").Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted))
		})
		p.labeledInput(pal, key, label, placeholder, value, true, busy)
	})
}

func (p *Panel) saveRow(h Host, pal kit.Palette, section, label string, disabled bool) {
	ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
		if p.Saving == section {
			kit.StatusPill(pal, "running")
			ui.Text(i18n.T("保存中…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
		}
		save := kit.DarkButtonE(pal, "channels-save:"+section, i18n.T(label))
		save.Label(i18n.T(label))
		save.Disabled(disabled)
		save.OnClick(func() {
			if !disabled {
				p.SaveSection(h, section)

			}

			kit.Repaint()
		})
	})
}

func (p *Panel) errCard(h Host, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("消息通道管理不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.Capable(h) {
			kit.PillButtonE(pal, "channels-retry", i18n.T("重试")).Label(i18n.T("重试加载消息通道")).OnClick(func() {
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
		} else if p.Saving != "" {
			kit.StatusPill(pal, "running")
		}
		ui.Text(i18n.T(p.Status)).Style(s.FontSize(11), s.TextColor(color), s.Grow(1))
	})
}

// channelsConfiguredLabel is a small helper used by tests and the view to keep
// the configured/unset wording consistent without exposing a stored value.
func ConfiguredLabel(configured bool, configuredText, unsetText string) string {
	if configured {
		return configuredText
	}
	return unsetText
}
