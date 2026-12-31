package providers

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

// View renders the real provider manager inside the Native
// three-pane Settings view. The full catalog/editor requires manageProviders
// plus manageProviderConfig; when the latter is absent the panel degrades to
// the legitimate settings/providers-list operations (defaults, set default,
// test) without exposing unavailable editors or fake settings controls.
func (p *Panel) View(h host.Base, pal kit.Palette) {
	caps := p.Capabilities(h)
	if !caps.Catalog && !caps.Settings {
		kit.SettingsCard(pal, "供应商", "当前运行时未公开供应商管理能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageProviders 或 manageSettings。")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
		})
		return
	}

	if p.Loading && p.Catalog == nil && p.Settings == nil {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取供应商目录…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
		})
		return
	}

	if p.Err != "" {
		p.errCard(h, pal, p.Err)
	}
	if p.Status != "" {
		p.statusBanner(pal)
	}
	if p.Loading && (p.Catalog != nil || p.Settings != nil) {
		ui.Text(i18n.T("正在刷新供应商目录…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	if caps.Settings {
		p.defaultsCard(h, pal)
	}

	if !caps.Config {
		p.fallbackPane(h, pal)
		return
	}

	if p.Catalog == nil {
		if p.Err == "" {
			kit.SettingsCard(pal, "供应商目录", "尚未载入供应商目录。", func() {
				ui.Text(i18n.T("正在等待 ACP 返回供应商目录。")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
			})
		}
		return
	}

	ui.Row().Style(s.Align(s.Start), s.Gap(12)).Children(func() {
		p.catalogColumn(pal)
		p.editorColumn(h, pal)
	})
}

func (p *Panel) errCard(h host.Base, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("供应商管理不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.Capabilities(h).Catalog {
			kit.PillButtonE(pal, "provider-retry", i18n.T("重试")).Label(i18n.T("重试加载供应商")).OnClick(func() {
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
		} else if p.Saving || p.DefaultsSaving || p.Deleting || p.Testing || p.Discovering {
			kit.StatusPill(pal, "running")
		}
		ui.Text(i18n.T(p.Status)).Style(s.FontSize(11), s.TextColor(color), s.Grow(1))
	})
}

func (p *Panel) defaultsCard(h host.Base, pal kit.Palette) {
	kit.SettingsCard(pal, "默认供应商与模型", "选择默认供应商和模型，保存后用于新会话。", func() {
		if p.SettingsErr != "" {
			ui.Text(i18n.T(p.SettingsErr)).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger)).Selectable()
		}
		if p.Settings == nil {
			ui.Text(i18n.T("正在读取默认设置…")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
			return
		}
		providers := p.ConfigIDs()
		if len(providers) == 0 {
			ui.Text(i18n.T("尚未配置任何供应商，无法保存默认值。")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
			return
		}

		ui.Column().Style(s.Gap(10)).Children(func() {
			p.labeledCombobox(pal, "provider-default-provider", "默认供应商", providers, &p.DefaultsProvider, func() {
				p.DefaultsModel = DefaultModelFor(p.Catalog, p.DefaultsProvider, "")
				kit.Repaint()
			})

			models := ModelIDsFor(p.Catalog, p.DefaultsProvider)
			if len(models) > 0 {
				effective := DefaultModelFor(p.Catalog, p.DefaultsProvider, p.DefaultsModel)
				p.DefaultsModel = effective
				p.labeledCombobox(pal, "provider-default-model", "默认模型", models, &p.DefaultsModel, kit.Repaint)
			} else {
				p.DefaultsModel = ""
				ui.Text(i18n.T("所选供应商在模型目录中没有可用模型。")).Style(s.FontSize(10.5), s.TextColor(pal.T.Warning))
			}
			p.labeledSelect(pal, "provider-default-thinking", "思考级别", providerThinkingLevels, &p.DefaultsThinking)

			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				btn := kit.DarkButtonE(pal, "provider-default-save", i18n.T("保存默认值"))
				btn.Disabled(p.DefaultsSaving || p.DefaultsModel == "" || len(providers) == 0)
				btn.Label(i18n.T("保存默认供应商、模型与思考级别")).Tooltip(i18n.T("写入全局 settings.json"))
				btn.OnClick(func() {
					if !p.DefaultsSaving {
						p.SaveDefaults(h)

					}

					kit.Repaint()
				})
			})
		})
	})
}

func (p *Panel) labeledSelect(pal kit.Palette, key, label string, options []string, value *string) {
	p.labeledChoice(pal, key, label, options, value, nil)
}

// labeledCombobox is a searchable select: typing filters the options, which
// matters for long provider and model lists.
func (p *Panel) labeledCombobox(pal kit.Palette, key, label string, options []string, value *string, changed func()) {
	p.labeledChoice(pal, key, label, options, value, changed)
}

func (p *Panel) labeledChoice(pal kit.Palette, key, label string, options []string, value *string, changed func()) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		if len(options) == 0 {
			ui.Text(i18n.T("无可选项")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
			return
		}
		if value != nil && *value != "" {
			options = SelectOptions(*value, options)
		}
		if changed != nil {
			kit.StringCombobox(value, options).OnChange(changed).Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(label)
			return
		}
		kit.StringSelect(value, options).Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(label)
	})
}

func (p *Panel) fallbackPane(h host.Base, pal kit.Palette) {
	caps := p.Capabilities(h)
	summaries := SummaryList(&p.State, caps.Settings)
	kit.SettingsCard(pal, "供应商目录", "当前运行时未公开 manageProviderConfig；这里只显示当前能力可支持的操作。", func() {
		if len(summaries) == 0 {
			ui.Text(i18n.T("尚未配置供应商。")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
			return
		}
		ui.Column().Children(func() {
			for index, provider := range summaries {
				provider := provider
				if index > 0 {
					kit.Rule(pal)
				}
				row := ui.Row().Key("provider-fallback:"+provider.Name).Style(s.Align(s.Center), s.Gap(8), s.Padding(8, 14))
				row.Style(s.Hover(s.Background(pal.Hover.Alpha(0.55))))
				row.Children(func() {
					ui.Icon(icons.IconCpu).Style(s.FontSize(15), s.TextColor(pal.T.Accent))
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Text(provider.Name).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text), s.SingleLine(true))
							if provider.IsDefault {
								kit.Badge(pal, "默认")
							}
							if provider.APIKeyConfigured {
								kit.Badge(pal, "已配置")
							}
						})
						desc := FallbackDescription(provider)
						ui.Text(desc).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
					})
					if caps.Catalog {
						test := kit.PillButtonE(pal, "provider-fallback-test:"+provider.Name, i18n.T("测试连接"))
						test.Label(i18n.T("测试供应商 ") + provider.Name + i18n.T(" 的连接")).Disabled(p.Testing)
						test.OnClick(func() {
							p.TestByName(h, provider.Name)

							kit.Repaint()
						})
					}
					if caps.Settings {
						setKey := kit.PillButtonE(pal, "provider-fallback-key:"+provider.Name, i18n.T("设置密钥"))
						setKey.Label(i18n.Tf("设置供应商密钥：%s", provider.Name))
						setKey.OnClick(func() {
							p.OpenFallbackKey(provider.Name)

							kit.Repaint()
						})
					}
					if caps.Settings && !provider.IsDefault {
						setDefault := kit.PillButtonE(pal, "provider-fallback-default:"+provider.Name, i18n.T("设为默认"))
						setDefault.Label(i18n.T("将 ") + provider.Name + i18n.T(" 设为默认供应商"))
						setDefault.OnClick(func() {
							p.SetDefault(h, provider.Name)

							kit.Repaint()
						})
					}
				})
			}
		})
	})
}

func FallbackDescription(provider Summary) string {
	masked := MaskedKey(provider.MaskedKey)
	if masked == "" {
		masked = i18n.T("未配置密钥")
	}
	parts := []string{masked}
	if provider.BaseURL != "" {
		parts = append(parts, provider.BaseURL)
	}
	if provider.ModelCount > 0 {
		parts = append(parts, i18n.Tf("%d 个模型", provider.ModelCount))
	}
	return strings.Join(parts, " · ")
}

func (p *Panel) catalogColumn(pal kit.Palette) {
	ui.Column().Style(s.Width(s.Percent(42)), s.MaxWidth(260), s.Padding(10), s.Radius(12), s.Background(pal.T.Surface), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(8)).Children(func() {
		ui.Text(i18n.T("供应商目录")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Text))
		querySignal := ui.NewSignal(p.Search)
		ui.TextInput(querySignal).OnChange(func() { p.Search = querySignal.Peek() }).
			Placeholder(i18n.T("搜索供应商…")).Key("provider-catalog-search").
			Style(s.FontSize(11.5), s.Height(30), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).
			Label(i18n.T("搜索供应商"))
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			p.scopeButton(pal, "provider-scope-configured", "已配置", ScopeConfigured)
			p.scopeButton(pal, "provider-scope-all", "全部", ScopeAll)
		})
		ui.DynamicOn(querySignal.Get, func(_ string) {
			configs := p.FilteredConfigs()
			if len(configs) == 0 {
				ui.Column().Style(s.Padding(12), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(4)).Children(func() {
					ui.Text(i18n.T("没有匹配的供应商")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
					ui.Text(i18n.T("切换范围或新建供应商。")).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
				})
			} else {
				ui.ScrollView().Style(s.Height(360)).Children(func() {
					ui.Column().Style(s.Gap(3)).Children(func() {
						for _, config := range configs {
							config := config
							p.catalogRow(pal, config)
						}
					})
				})
			}

		})
		add := kit.PillButtonE(pal, "provider-add", i18n.T("新建供应商"))
		add.Label(i18n.T("新建供应商")).Tooltip(i18n.T("在编辑器中创建新的供应商配置"))
		add.Disabled(p.Saving || p.Deleting)
		add.OnClick(func() {
			p.StartNewDraft()

			kit.Repaint()
		})
	})
}

func (p *Panel) scopeButton(pal kit.Palette, key, label, scope string) {
	b := ui.ButtonBase().Key(key).Style(s.Grow(1), s.Height(28), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(pal.T.Border))
	if p.Scope == scope {
		b.Style(s.Background(pal.Active)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Accent))
	} else {
		b.Style(s.Hover(s.Background(pal.Hover)))
	}
	b.Children(func() {
		color := pal.T.TextMuted
		if p.Scope == scope {
			color = pal.T.Accent
		}
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(color))
	})
	b.Label(i18n.T(label)).Tooltip(i18n.Tf("供应商范围：%s", i18n.T(label)))
	b.OnClick(func() {
		p.Scope = scope

		kit.Repaint()
	})
}

func (p *Panel) catalogRow(pal kit.Palette, config ConfigView) {
	active := config.ID == p.ActiveID
	b := ui.ButtonBase().Key("provider-catalog:"+config.ID).Style(s.Padding(6, 7), s.Radius(8), s.Align(s.Center), s.Gap(7), s.BorderWidth(1), s.BorderColor(pal.T.Border))
	if active {
		b.Style(s.Background(pal.Active)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Accent))
	} else {
		b.Style(s.Hover(s.Background(pal.Hover)))
		b.Style(s.Background(kit.FieldTint(pal)))
	}
	b.Children(func() {
		color := pal.T.TextMuted
		if active {
			color = pal.T.Accent
		}
		ui.Icon(icons.IconCpu).Style(s.FontSize(14), s.TextColor(color))
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Text(config.ID).Style(s.FontSize(11.5), s.FontWeight(650), s.TextColor(pal.T.Text), s.SingleLine(true), s.Grow(1))
				if config.IsDefault {
					kit.Badge(pal, "默认")
				}
			})
			desc := ConfigDescription(config)
			ui.Text(desc).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
		})
	})
	b.Label(i18n.T("编辑供应商 ") + config.ID).Tooltip(config.Provider.BaseURL)
	b.OnClick(func() {
		p.SelectDraft(config.ID, true)

		kit.Repaint()
	})
}

func ConfigDescription(config ConfigView) string {
	masked := MaskedKey(config.MaskedKey)
	if masked == "" {
		masked = i18n.T("未配置密钥")
	}
	parts := []string{masked}
	if config.Provider.BaseURL != "" {
		parts = append(parts, config.Provider.BaseURL)
	}
	parts = append(parts, i18n.Tf("%d 个模型", len(config.Provider.Models)))
	return strings.Join(parts, " · ")
}

func (p *Panel) editorColumn(h host.Base, pal kit.Palette) {
	ui.Column().Style(s.Grow(1), s.Padding(12), s.Radius(12), s.Background(pal.T.Surface), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(10)).Children(func() {
		if p.Draft == nil {
			ui.Column().Style(s.Padding(18), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
				ui.Text(i18n.T("选择一个供应商开始编辑")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text))
				ui.Text(i18n.T("或点击左侧“新建供应商”。")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
			})
			return
		}
		if p.oauth != nil {
			p.oauthControls(h, pal)
			return
		}
		p.editorHeader(h, pal)

		kit.IntTabs(&p.EditorTab, i18n.T("连接"), i18n.T("模型"), i18n.T("高级"))

		switch p.EditorTab {
		case EditorModels:
			p.modelsTab(h, pal)
		case providerEditorAdvanced:
			p.advancedTab(pal)
		default:
			p.oauthControls(h, pal)
			p.connectionTab(pal)
		}
	})
}

func (p *Panel) editorHeader(h host.Base, pal kit.Palette) {
	draft := p.Draft
	isNew := p.OriginalID == "" && ConfigByID(p.Catalog, draft.ID) == nil
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(9)).Children(func() {
			ui.Icon(icons.IconCpu).Style(s.FontSize(17), s.TextColor(pal.T.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(draft.ID).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.SingleLine(true))
					if draft.IsDefault {
						kit.Badge(pal, "默认")
					}
					if isNew {
						kit.Badge(pal, "新建")
					}
				})
				sub := strings.TrimSpace(strings.Join([]string{draft.Vendor, draft.BaseURL}, " · "))
				if sub == "" {
					sub = "尚未填写连接信息"
				}
				ui.Text(i18n.T(sub)).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
			test := kit.PillButtonE(pal, "provider-test", i18n.T("测试连接"))
			test.Label(i18n.T("测试供应商 ") + draft.ID + i18n.T(" 的连接")).Tooltip(i18n.T("发送一次最小请求，不会显示密钥"))
			test.Disabled(isNew || p.Testing || p.Saving || p.Deleting)
			test.OnClick(func() {
				p.TestDraft(h)

				kit.Repaint()
			})
			save := kit.DarkButtonE(pal, "provider-save", i18n.T("保存供应商"))
			save.Label(i18n.T("保存供应商 ") + draft.ID)
			save.Disabled(p.Saving || p.Testing || p.Deleting)
			save.OnClick(func() {
				p.Save(h)

				kit.Repaint()
			})
		})
	})
}

func (p *Panel) connectionTab(pal kit.Palette) {
	draft := p.Draft
	isNew := p.OriginalID == "" && ConfigByID(p.Catalog, draft.ID) == nil
	canRename := isNew || draft.GlobalOverride
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text(i18n.T("供应商 ID")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
			id := kit.StringInput(&draft.ID).Key("provider-id").Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T("供应商 ID"))
			id.Disabled(!canRename)
			if !canRename {
				ui.Text(i18n.T("内置预置 ID 不可重命名；保存后会创建全局覆盖配置。")).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted))
			}
		})
		p.labeledInput(pal, "provider-vendor", "供应商 Vendor", &draft.Vendor)
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text(i18n.T("API 类型")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
			options := SelectOptions(strings.TrimSpace(draft.API), providerAPIChoices)
			if len(options) == 0 {
				options = []string{"openai-chat"}
			}
			kit.StringSelect(&draft.API, options).Key("provider-api").Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T("API 类型"))
		})
		p.labeledInput(pal, "provider-base-url", "Base URL", &draft.BaseURL)
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Row().Style(s.Align(s.Baseline), s.Gap(6)).Children(func() {
				ui.Text(i18n.T("API 密钥")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
				state := "尚未配置"
				if draft.APIKeyConfigured {
					state = "已配置"
				}
				if draft.MaskedKey != "" {
					state += " · " + draft.MaskedKey
				}
				ui.Text("["+state+"]").Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted))
			})
			placeholder := i18n.T("输入新密钥；留空保持不变")
			if draft.MaskedKey != "" {
				placeholder = i18n.Tf("留空保持不变（当前 %s）", draft.MaskedKey)
			}
			key := kit.StringInput(&p.Secret.APIKey).Password(true).
				Placeholder(placeholder).Key("provider-api-key").
				Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T("API 密钥（只写）"))
			key.OnChange(func() {
				if strings.TrimSpace(p.Secret.APIKey) != "" {
					p.Secret.ClearKey = false
				}
			})
			ui.Text(i18n.T("密钥只写入服务端，不会回显、记录或保存在 Native 状态输出中。")).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted))
		})
		p.labeledInput(pal, "provider-http-proxy", "HTTP 代理", &draft.HTTPProxy)
		kit.BoolCheckbox(&draft.ForceHTTP11, i18n.T("强制 HTTP/1.1")).Style(s.FontSize(11.5))
	})
}

func (p *Panel) labeledInput(pal kit.Palette, key, label string, value *string) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		kit.StringInput(value).Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(label)
	})
}

func (p *Panel) modelsTab(h host.Base, pal kit.Palette) {
	draft := p.Draft
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(i18n.T("模型目录")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
		add := kit.PillButtonE(pal, "provider-add-model", i18n.T("添加模型"))
		add.Label(i18n.T("添加模型"))
		add.OnClick(func() {
			draft.Models = append(draft.Models, ModelDefaultsFor(p.Catalog))

			kit.Repaint()
		})
		discover := kit.PillButtonE(pal, "provider-discover", i18n.T("发现模型"))
		discover.Label(i18n.T("从供应商发现模型")).Tooltip(i18n.T("调用 providers/discover，结果需确认后才会加入"))
		discover.Disabled(p.Discovering || p.Saving)
		discover.OnClick(func() {
			p.DiscoverModels(h)

			kit.Repaint()
		})
	})
	if len(draft.Models) == 0 {
		ui.Text(i18n.T("该供应商还没有模型。添加模型或使用“发现模型”。")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
		return
	}
	ui.Column().Style(s.Gap(8)).Children(func() {
		for i := range draft.Models {
			p.modelRow(pal, i)
		}
	})
}

func (p *Panel) modelRow(pal kit.Palette, index int) {
	draft := p.Draft
	if draft == nil || index < 0 || index >= len(draft.Models) {
		return
	}
	model := &draft.Models[index]
	ui.Column().Style(s.Padding(9), s.Radius(9), s.Background(kit.FieldTint(pal)), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(i18n.Tf("模型 %d", index+1)).Style(s.FontSize(10.5), s.FontWeight(650), s.TextColor(pal.T.TextMuted), s.Grow(1))
			remove := kit.PillButtonE(pal, fmt.Sprintf("provider-remove-model:%d", index), i18n.T("移除模型"))
			remove.Label(i18n.T("移除模型 ") + model.ID)
			remove.OnClick(func() {
				draft.Models = append(draft.Models[:index], draft.Models[index+1:]...)

				kit.Repaint()
			})
		})
		p.labeledInput(pal, fmt.Sprintf("provider-model-id:%d", index), "模型 ID", &model.ID)
		p.labeledInput(pal, fmt.Sprintf("provider-model-name:%d", index), "模型名称", &model.Name)
		p.labeledInput(pal, fmt.Sprintf("provider-model-context:%d", index), "上下文窗口", &model.ContextWindow)
		p.labeledInput(pal, fmt.Sprintf("provider-model-max:%d", index), "最大 Tokens", &model.MaxTokens)
		p.labeledInput(pal, fmt.Sprintf("provider-model-input:%d", index), "输入类型（逗号分隔）", &model.Input)
		kit.BoolCheckbox(&model.Reasoning, i18n.T("支持推理")).Style(s.FontSize(11.5))
	})
}

func (p *Panel) advancedTab(pal kit.Palette) {
	draft := p.Draft
	ui.Column().Style(s.Gap(10)).Children(func() {
		if draft.GlobalOverride {
			ui.Column().Style(s.Padding(9), s.Radius(9), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(7)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(icons.IconAlert).Style(s.FontSize(14), s.TextColor(pal.T.Danger))
					ui.Text(i18n.T("危险区域")).Style(s.FontSize(11.5), s.FontWeight(650), s.TextColor(pal.T.Danger), s.Grow(1))
					remove := kit.PillButtonE(pal, "provider-remove-override", i18n.T("重置 / 移除"))
					remove.Label(i18n.T("重置或移除供应商 ") + draft.ID)
					remove.Disabled(draft.IsDefault || p.Deleting)
					remove.OnClick(func() {
						p.RequestDelete()

						kit.Repaint()
					})
				})
				if draft.IsDefault {
					ui.Text(i18n.T("当前默认供应商不能移除；请先在“默认供应商与模型”中切换默认供应商。")).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
				} else {
					ui.Text(i18n.T("预置供应商会恢复内置配置，自定义供应商会被删除。")).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
				}
			})
		} else {
			ui.Text(i18n.T("该供应商使用内置预置配置；保存后会创建全局覆盖。")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
		}
		p.labeledInput(pal, "provider-thinking-format", "思考格式", &draft.ThinkingFormat)
		p.labeledInput(pal, "provider-max-images", "每次请求最大图片数（-1 表示不限）", &draft.MaxImagesPerRequest)
		kit.BoolCheckbox(&draft.CacheControl, i18n.T("启用提示缓存（cacheControl）")).Style(s.FontSize(11.5))
		ui.Column().Style(s.Gap(2)).Children(func() {
			clear := kit.BoolCheckbox(&p.Secret.ClearKey, i18n.T("保存时清除已配置的 API 密钥")).Style(s.FontSize(11.5))
			clear.OnChange(func() {
				if p.Secret.ClearKey {
					p.Secret.APIKey = ""
				}
			})
			ui.Text(i18n.T("仅在保存时提交空密钥以清除；普通保存不会发送密钥。")).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted))
		})
	})
}

// dialogs renders the Native confirmation and discovery
// dialogs above the settings page. Neither is a browser/native prompt.
func (p *Panel) Dialogs(h host.Base, pal kit.Palette) {
	if !h.SettingsOpen() {
		return
	}
	if p.PendingDelete {
		p.deleteDialog(h, pal)
	}
	if p.DiscoverOpen {
		p.discoverDialog(pal)
	}
	if p.FallbackKeyOpen {
		p.fallbackKeyDialog(h, pal)
	}
}

func (p *Panel) fallbackKeyDialog(h host.Base, pal kit.Palette) {
	kit.Dialog("provider-fallback-key", &p.FallbackKeyOpen, p.CloseFallbackKey, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(430)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconCpu).Style(s.FontSize(16), s.TextColor(pal.T.Accent))
				ui.Text(i18n.Tf("设置供应商密钥：%s", p.FallbackKeyName)).
					Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1), s.SingleLine(true))
			})
			ui.Text(i18n.T("密钥只写入服务端，不会回显。")).
				Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
			key := kit.StringInput(&p.FallbackKeyValue).
				Password(true).
				Placeholder(i18n.T("输入新密钥；留空保持不变")).Key("provider-fallback-key-input").
				Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).
				Label(i18n.T("API 密钥（只写）"))
			key.Disabled(p.FallbackKeySaving)
			if p.FallbackKeyErr != "" {
				ui.Text(i18n.T(p.FallbackKeyErr)).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger)).Selectable()
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				cancel := kit.PillButtonE(pal, "provider-fallback-key-cancel", i18n.T("取消"))
				cancel.Disabled(p.FallbackKeySaving)
				cancel.OnClick(func() {
					if !p.FallbackKeySaving {
						p.CloseFallbackKey()

					}

					kit.Repaint()
				})
				ui.Spacer()
				save := kit.DarkButtonE(pal, "provider-fallback-key-save", i18n.T("保存"))
				save.Disabled(p.FallbackKeySaving)
				save.OnClick(func() {
					if !p.FallbackKeySaving {
						p.SaveFallbackKey(h)

					}

					kit.Repaint()
				})
			})
		})
	})
}

func (p *Panel) deleteDialog(h host.Base, pal kit.Palette) {
	draft := p.Draft
	kit.Dialog("provider-delete", &p.PendingDelete, p.CancelDelete, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(430)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconAlert).Style(s.FontSize(16), s.TextColor(pal.T.Danger))
				ui.Text(i18n.T("重置或移除供应商配置？")).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
			})
			id := ""
			if draft != nil {
				id = draft.ID
			}
			ui.Text(i18n.Tf("将移除 %q 的全局覆盖。预置供应商会恢复内置配置，自定义供应商会从目录中删除。", id)).
				Style(s.FontSize(11.5), s.TextColor(pal.T.TextMuted)).Selectable()
			ui.Text(i18n.T("此操作不会发送或显示任何 API 密钥。")).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				cancel := kit.PillButtonE(pal, "provider-delete-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消重置或移除供应商"))
				cancel.OnClick(func() {
					p.CancelDelete()

					kit.Repaint()
				})
				confirm := kit.PillButtonE(pal, "provider-delete-confirm", i18n.T("确认移除"))
				confirm.Label(i18n.T("确认重置或移除供应商"))
				confirm.Style(s.Background(pal.ErrorBg)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Danger))
				confirm.Disabled(draft == nil || draft.IsDefault)
				confirm.OnClick(func() {
					p.ConfirmDelete(h)

					kit.Repaint()
				})
			})
		})
	})
}

func (p *Panel) discoverDialog(pal kit.Palette) {
	kit.Dialog("provider-discover", &p.DiscoverOpen, p.CloseDiscover, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(560)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconSpark).Style(s.FontSize(16), s.TextColor(pal.T.Accent))
				ui.Text(i18n.T("发现模型")).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
			})
			ui.Text(i18n.T("从当前供应商获取可用模型。选择后会加入编辑器草稿，仍需保存供应商才会生效。")).
				Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
			querySignal := ui.NewSignal(p.DiscoverSearch)
			ui.TextInput(querySignal).OnChange(func() { p.DiscoverSearch = querySignal.Peek() }).
				Placeholder(i18n.T("搜索发现的模型…")).Key("provider-discover-search").
				Style(s.FontSize(11.5), s.Height(30), s.Padding(0, 8), s.Background(pal.T.Surface), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T("搜索发现的模型"))
			ui.DynamicOn(querySignal.Get, func(_ string) {
				query := strings.ToLower(strings.TrimSpace(p.DiscoverSearch))
				shown := make([]Model, 0, len(p.DiscoverCandidates))
				for _, candidate := range p.DiscoverCandidates {
					if query != "" && !strings.Contains(strings.ToLower(candidate.ID+" "+candidate.Name), query) {
						continue
					}
					shown = append(shown, candidate)
				}
				if len(shown) == 0 {
					ui.Text(i18n.T("没有匹配的模型。")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
				} else {
					ui.ScrollView().Style(s.Height(300)).Children(func() {
						ui.Column().Style(s.Gap(4)).Children(func() {
							for _, candidate := range shown {
								candidate := candidate
								selected := p.DiscoverSelected[candidate.ID]
								if selected == nil {
									value := false
									selected = &value
								}
								label := candidate.ID
								if candidate.Name != "" && candidate.Name != candidate.ID {
									label += " · " + candidate.Name
								}
								kit.BoolCheckbox(selected, label).Style(s.FontSize(11.5))
							}
						})
					})
				}

			})
			selectedCount := 0
			for _, selected := range p.DiscoverSelected {
				if selected != nil && *selected {
					selectedCount++
				}
			}
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Text(i18n.Tf("已选择 %d 个", selectedCount)).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.Grow(1))
				cancel := kit.PillButtonE(pal, "provider-discover-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消添加发现的模型"))
				cancel.OnClick(func() {
					p.CloseDiscover()

					kit.Repaint()
				})
				add := kit.DarkButtonE(pal, "provider-discover-add", i18n.T("添加选中模型"))
				add.Label(i18n.T("添加选中的发现模型"))
				add.Disabled(selectedCount == 0)
				add.OnClick(func() {
					if selectedCount > 0 {
						p.AddDiscoveredModels()

					}

					kit.Repaint()
				})
			})
		})
	})
}
