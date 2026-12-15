package skillhub

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// View renders the Native SkillHub manager. Configuration and
// catalogue capabilities are gated independently: manageSkillHub owns the
// global token-free market configuration, while manageSkillHubCatalog owns the
// session-bound marketplace browser. No panel reads settings.json or a skill
// directory directly.
func (p *Panel) View(h Host, pal kit.Palette) {
	if !p.ConfigCapable(h) && !p.CatalogCapable(h) {
		kit.SettingsCard(pal, "SkillHub", "当前运行时不支持 SkillHub 配置或市场目录。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageSkillHub 与 manageSkillHubCatalog；当前版本不会显示或调用占位表单。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}

	kit.IntTabs(&p.Tab, i18n.T("浏览市场"), i18n.T("市场配置"))

	if p.Tab == 1 {
		p.ConfigPane(h, pal)
		return
	}
	p.BrowsePane(h, pal)
}

func (p *Panel) ConfigPane(h Host, pal kit.Palette) {
	if !p.ConfigCapable(h) {
		kit.SettingsCard(pal, "SkillHub 配置", "当前运行时未公开 SkillHub 配置能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageSkillHub；市场浏览仍可通过另一项能力独立使用。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}
	if p.ConfigLoading && !p.ConfigLoaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取 SkillHub 配置…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
		})
		return
	}
	if p.ConfigErr != "" {
		p.ConfigErrorCard(h, pal, p.ConfigErr)
		if !p.ConfigLoaded {
			return
		}
	}
	if p.ConfigStatus != "" {
		p.StatusBanner(pal, p.ConfigStatus, p.ConfigStatusIsError, p.ConfigSaving)
	}
	if p.ConfigLoading && p.ConfigLoaded {
		ui.Text(i18n.T("正在刷新 SkillHub 配置…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	kit.SettingsCard(pal, "默认行为", "默认市场与安装范围决定市场浏览和新安装的初始选择。", func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			ids := MarketIDs(p.Markets)
			if p.DefaultMarket != "" && !Contains(ids, p.DefaultMarket) {
				ids = append([]string{p.DefaultMarket}, ids...)
			}
			if len(ids) > 0 {
				kit.SettingsSelect(pal, "skillhub-default-market", "默认市场", ids, &p.DefaultMarket)
			} else {
				p.LabeledInput(pal, "skillhub-default-market-text", "默认市场", &p.DefaultMarket, p.ConfigSaving)
			}
			kit.SettingsSelect(pal, "skillhub-default-scope", "默认安装范围", []string{"project", "global"}, &p.DefaultInstallScope)
			p.LabeledTextArea(pal, "skillhub-official-handles", "官方推荐 Handles（每行一个）", &p.OfficialHandles, 3, p.ConfigSaving)
			ui.Text(i18n.T("Token 只写入服务端；已配置状态只会显示为布尔标记，从不回显。")).
				Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted))
		})
	})

	kit.SettingsCard(pal, "市场源", "编辑市场端点与 Token；清空 Token 与提交新 Token 互斥。", func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			if len(p.Markets) == 0 {
				ui.Column().Style(s.Padding(14), s.Radius(9), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(4)).Children(func() {
					ui.Text(i18n.T("尚未配置市场源")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text))
					ui.Text(i18n.T("添加市场并保存后，市场浏览会按默认市场选择。")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
				})
			} else {
				for index := range p.Markets {
					index := index
					p.MarketEditor(pal, index)
				}
			}
			ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				add := kit.PillButtonE(pal, "skillhub-add-market", i18n.T("添加市场"))
				add.Label(i18n.T("添加 SkillHub 市场"))
				add.Disabled(p.ConfigSaving || p.ConfigLoading)
				add.OnClick(func() {
					if !p.ConfigSaving && !p.ConfigLoading {
						p.OpenAddMarket(h)

					}

					kit.Repaint()
				})
				save := kit.DarkButtonE(pal, "skillhub-save-config", i18n.T("保存配置"))
				save.Label(i18n.T("保存 SkillHub 配置"))
				save.Disabled(p.ConfigSaving || p.ConfigLoading)
				save.OnClick(func() {
					if !p.ConfigSaving && !p.ConfigLoading {
						p.SaveConfig(h)

					}

					kit.Repaint()
				})
			})
		})
	})
}

func Contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func (p *Panel) MarketEditor(pal kit.Palette, index int) {
	if index < 0 || index >= len(p.Markets) {
		return
	}
	market := &p.Markets[index]
	busy := p.ConfigSaving || p.ConfigLoading
	ui.Column().Style(s.Padding(10), s.Radius(9), s.Background(kit.FieldTint(pal)), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconShop).Style(s.FontSize(15), s.TextColor(pal.T.Accent))
			ui.Text(market.ID).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1), s.SingleLine(true))
			if market.Configured {
				kit.Badge(pal, "Token 已配置")
			} else {
				kit.Badge(pal, "Token 未配置")
			}
			remove := kit.PillButtonE(pal, fmt.Sprintf("skillhub-remove-market:%d", index), i18n.T("移除"))
			remove.Label(i18n.T("移除市场 ") + market.ID)
			remove.Disabled(busy)
			remove.OnClick(func() {
				if !busy {
					p.RemoveMarket(index)

				}

				kit.Repaint()
			})
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1)).Children(func() {
				p.LabeledInput(pal, fmt.Sprintf("skillhub-market-name:%d", index), "名称", &market.Name, busy)
			})
			ui.Column().Style(s.Grow(1)).Children(func() {
				p.LabeledInput(pal, fmt.Sprintf("skillhub-market-site:%d", index), "站点 URL", &market.SiteURL, busy)
			})
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1)).Children(func() {
				p.LabeledInput(pal, fmt.Sprintf("skillhub-market-api:%d", index), "API URL", &market.APIURL, busy)
			})
			ui.Column().Style(s.Grow(1)).Children(func() {
				status := "尚未配置 Token"
				if market.Configured {
					status = "已配置 Token；留空保持不变"
				}
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("API Token").Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
					token := kit.StringInput(&market.Token).
						Password(true).
						Placeholder(status).Key(fmt.Sprintf("skillhub-market-token:%d", index)).
						Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).
						Label("API Token（只写）")
					token.Disabled(busy || market.ClearToken)
					token.OnChange(func() {
						if strings.TrimSpace(market.Token) != "" {
							market.ClearToken = false
						}
					})
				})
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			enabled := kit.BoolCheckbox(&market.Enabled, i18n.T("启用该市场")).Style(s.FontSize(11.5))
			enabled.Disabled(busy)
			clear := kit.BoolCheckbox(&market.ClearToken, i18n.T("清除已保存的 Token")).Style(s.FontSize(11.5))
			clear.Disabled(busy || !market.Configured)
			clear.OnChange(func() {
				if market.ClearToken {
					market.Token = ""
				}
			})
		})
	})
}

func (p *Panel) BrowsePane(h Host, pal kit.Palette) {
	if !p.CatalogCapable(h) {
		kit.SettingsCard(pal, "SkillHub 市场", "当前运行时未公开 SkillHub 市场目录能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageSkillHubCatalog；市场目录请求必须绑定活动会话。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}
	if strings.TrimSpace(h.CurrentSession()) == "" {
		kit.SettingsCard(pal, "技能市场需要活动会话", "先在对话中打开或新建会话，再回来浏览与安装在线技能。", func() {
			kit.DarkButtonE(pal, "skillhub-open-session", i18n.T("新建会话")).OnClick(func() {
				h.StartNewTask()

				kit.Repaint()
			})
		})
		return
	}
	if p.CatalogLoading && !p.CatalogLoaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取 SkillHub 市场目录…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
		})
		return
	}
	if p.CatalogErr != "" {
		p.CatalogErrorCard(h, pal, p.CatalogErr)
		if !p.CatalogLoaded || p.SessionID == "" {
			return
		}
	}
	if p.CatalogStatus != "" {
		p.StatusBanner(pal, p.CatalogStatus, p.CatalogStatusIsError, p.ActionBusy != "" || p.SearchBusy)
	}
	if p.CatalogLoading && p.CatalogLoaded {
		ui.Text(i18n.T("正在刷新市场目录…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	busy := p.BrowseBusy()
	kit.SettingsCard(pal, "市场目录", "在线目录、详情与安装都通过 ACP 投影；安装目录由 Runtime 工作区决定。", func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			if p.WorkDir != "" {
				ui.Text(i18n.T("工作区：")+p.WorkDir).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted)).Selectable()
			}
			ui.Row().Style(s.Gap(8)).Children(func() {
				ids := make([]string, 0, len(p.MarketInfos))
				for _, market := range p.MarketInfos {
					if id := strings.TrimSpace(market.ID); id != "" {
						ids = append(ids, id)
					}
				}
				if len(ids) == 0 {
					ui.Text(i18n.T("当前运行时没有可用市场。")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.Grow(1))
				} else {
					ui.Column().Style(s.Grow(1)).Children(func() {
						kit.SettingsSelect(pal, "skillhub-browse-market", "市场", ids, &p.SelectedMarket).OnChange(func() {
							OnMarketChanged(&p.State)
							p.LoadCategories(h)
						})
					})
				}
				targetLabels := TargetLabels(p.Targets)
				if len(targetLabels) == 0 {
					ui.Column().Style(s.Grow(1)).Children(func() {
						ui.Text(i18n.T("安装目录不可用")).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger))
					})
				} else {
					ui.Column().Style(s.Grow(1)).Children(func() {
						kit.SettingsSelect(pal, "skillhub-browse-target", "安装目录", targetLabels, &p.TargetLabel).OnChange(func() {
							OnTargetChanged(&p.State)
						})
					})
				}
			})
			p.CategoryRow(h, pal)
			p.SortRow(h, pal)
			ui.Row().Style(s.Align(s.End), s.Gap(8)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
					ui.Text(i18n.T("搜索在线技能")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
					search := kit.StringInput(&p.Query).
						Placeholder(i18n.T("输入关键词；留空浏览热门技能")).Key("skillhub-query").
						Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T("搜索在线技能"))
					search.Disabled(busy)
				})
				btn := kit.DarkButtonE(pal, "skillhub-search", i18n.T("搜索"))
				btn.Label(i18n.T("搜索 SkillHub 市场"))
				btn.Disabled(busy)
				btn.OnClick(func() {
					if !busy {
						p.Search(h)

					}

					kit.Repaint()
				})
				refresh := kit.PillButtonE(pal, "skillhub-refresh", i18n.T("刷新目录"))
				refresh.Label(i18n.T("刷新 SkillHub 市场目录"))
				refresh.Disabled(busy)
				refresh.OnClick(func() {
					if !busy {
						p.RefreshCatalog(h)

					}

					kit.Repaint()
				})
			})
			if p.TargetPath != "" {
				ui.Text(i18n.T("安装目标：")+p.TargetScope+" · "+p.TargetPath).
					Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted)).Selectable()
			}
		})
	})

	p.ResultsCard(h, pal)
	p.InstalledCard(h, pal)
}

func (p *Panel) ResultsCard(h Host, pal kit.Palette) {
	desc := "搜索或浏览当前市场。安装前会使用上方选定的目录与范围。"
	if p.ResultsTotal > 0 {
		desc = i18n.Tf("共 %d 个结果；%s", p.ResultsTotal, i18n.T(desc))
	}
	var action func()
	if site := p.MarketSiteURL(); site != "" {
		action = func() {
			official := kit.PillButtonE(pal, "skillhub-official-site", i18n.T("官网"))
			official.Style(s.Height(24), s.Padding(0, 8))
			official.Label(i18n.T("在浏览器打开当前市场官网"))
			official.OnClick(func() {
				if err := kit.OpenExternalURL(site); err != nil {
					p.CatalogStatus = i18n.Tf("无法打开官网：%s", err.Error())
					p.CatalogStatusIsError = true
				}

				kit.Repaint()
			})
		}
	}
	kit.SettingsCardAction(pal, "在线技能", desc, action, func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			if p.SearchBusy {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
					ui.Text(i18n.T("正在搜索技能…")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
				})
				return
			}
			if p.SearchErr != "" {
				ui.Text(i18n.T(p.SearchErr)).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger)).Selectable()
			}
			if !p.ResultsLoaded {
				ui.Text(i18n.T("输入关键词搜索，或留空后点击“搜索”浏览当前市场热门技能。")).
					Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
				return
			}
			if len(p.Results) == 0 {
				ui.Column().Style(s.Padding(14), s.Radius(9), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(4)).Children(func() {
					ui.Text(i18n.T("没有找到匹配技能")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text))
					ui.Text(i18n.T("尝试更换市场、缩短关键词或清空关键词浏览热门技能。")).
						Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
				})
				return
			}
			for index := range p.Results {
				index := index
				if index > 0 {
					kit.Rule(pal)
				}
				p.ResultRow(h, pal, index)
			}
			if p.ResultsQuery != "" {
				ui.Text(i18n.T("结果关键词：")+p.ResultsQuery).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted))
			}
		})
	})
}

func (p *Panel) ResultRow(h Host, pal kit.Palette, index int) {
	if index < 0 || index >= len(p.Results) {
		return
	}
	skill := p.Results[index]
	state := skill.Installed
	active := state != nil && state.Active
	if !active {
		active = Active(p.ActiveSkills, InstalledName(skill))
	}
	busy := p.BrowseBusy()
	ui.Column().Style(s.Padding(9), s.Radius(9), s.Background(kit.FieldTint(pal)), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(7)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			h.SkillIconElement(pal, skill, 18)
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Text(Title(skill)).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Text), s.SingleLine(true))
					if market := strings.TrimSpace(skill.Market); market != "" {
						kit.Badge(pal, market)
					}
					if version := strings.TrimSpace(skill.Version); version != "" {
						kit.Badge(pal, "v"+version)
					}
					if state != nil {
						if state.UpdateAvailable {
							kit.Badge(pal, "可更新")
						} else if active {
							kit.Badge(pal, "已激活")
						} else {
							kit.Badge(pal, "已安装")
						}
					}
					if skill.Suspicious {
						kit.Badge(pal, "可疑")
					}
				})
				description := strings.TrimSpace(skill.Description)
				if description == "" {
					description = "无描述"
				}
				ui.Text(description).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
				meta := SkillMeta(skill)
				if meta != "" {
					ui.Text(meta).Style(s.FontSize(9), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
				}
			})
			detail := kit.PillButtonE(pal, fmt.Sprintf("skillhub-detail:%s:%s", skill.Market, skill.ID), i18n.T("详情"))
			detail.Label(i18n.T("查看技能详情 ") + Title(skill))
			detail.Disabled(busy)
			detail.OnClick(func() {
				if !busy {
					p.OpenDetail(h, skill.Market, skill.ID)

				}

				kit.Repaint()
			})
			if state == nil {
				install := kit.DarkButtonE(pal, fmt.Sprintf("skillhub-install:%s:%s", skill.Market, skill.ID), i18n.T("安装"))
				install.Label(i18n.T("安装技能 ") + Title(skill))
				install.Disabled(busy || p.TargetPath == "")
				install.OnClick(func() {
					if !busy && p.TargetPath != "" {
						p.Install(h, skill.Market, skill.ID, skill.Version)

					}

					kit.Repaint()
				})
			} else if state.UpdateAvailable {
				update := kit.DarkButtonE(pal, fmt.Sprintf("skillhub-update:%s:%s", skill.Market, skill.ID), i18n.T("更新"))
				update.Label(i18n.T("更新技能 ") + Title(skill))
				update.Disabled(busy || p.TargetPath == "")
				update.OnClick(func() {
					if !busy && p.TargetPath != "" {
						p.InstallWithOverwrite(h, skill.Market, skill.ID, skill.Version, true)

					}

					kit.Repaint()
				})
			}
			if state != nil {
				activate := kit.PillButtonE(pal, fmt.Sprintf("skillhub-activate:%s:%s", skill.Market, skill.ID), i18n.T("激活"))
				activate.Label(i18n.T("在当前会话激活技能 ") + Title(skill))
				activate.Disabled(busy || active)
				activate.OnClick(func() {
					if !busy && !active {
						p.Activate(h, skill.Market, skill.ID, InstalledName(skill))

					}

					kit.Repaint()
				})
				remove := kit.PillButtonE(pal, fmt.Sprintf("skillhub-uninstall:%s:%s", skill.Market, skill.ID), i18n.T("卸载"))
				remove.Label(i18n.T("卸载技能 ") + Title(skill))
				remove.Disabled(busy)
				remove.OnClick(func() {
					if !busy {
						scope := state.Scope
						if scope == "" {
							scope = p.TargetScope
						}
						p.RequestUninstall(h, skill.Market, skill.ID, scope, InstalledName(skill))

					}

					kit.Repaint()
				})
			}
		})
	})
}

func SkillMeta(skill Skill) string {
	parts := make([]string, 0, 4)
	if author := strings.TrimSpace(skill.Author); author != "" {
		parts = append(parts, i18n.T("作者 ")+author)
	}
	if category := strings.TrimSpace(skill.Category); category != "" {
		parts = append(parts, category)
	}
	if len(skill.Tags) > 0 {
		parts = append(parts, strings.Join(skill.Tags, " / "))
	}
	if skill.Downloads > 0 {
		parts = append(parts, i18n.Tf("%d 下载", skill.Downloads))
	}
	if skill.Stars > 0 {
		parts = append(parts, i18n.Tf("%d %s", skill.Stars, i18n.T("Star")))
	}
	if status := strings.TrimSpace(skill.SecurityStatusName); status != "" {
		parts = append(parts, status)
	}
	return strings.Join(parts, " · ")
}

func (p *Panel) InstalledCard(h Host, pal kit.Palette) {
	kit.SettingsCard(pal, "已安装技能", "来自当前工作区与全局技能目录的市场技能；本地技能不可卸载。", func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			if len(p.Installed) == 0 {
				ui.Text(i18n.T("尚无已安装的市场技能。")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
				return
			}
			busy := p.BrowseBusy()
			for index := range p.Installed {
				index := index
				entry := p.Installed[index]
				name := strings.TrimSpace(entry.Name)
				if name == "" {
					name = strings.TrimSpace(entry.ID)
				}
				active := entry.Active || Active(p.ActiveSkills, name)
				ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Padding(7, 9), s.Radius(8), s.Background(kit.FieldTint(pal)), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Children(func() {
					ui.Icon(icons.IconSpark).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
					ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
							ui.Text(name).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(pal.T.Text), s.SingleLine(true))
							if entry.Market != "" {
								kit.Badge(pal, entry.Market)
							}
							if entry.Scope != "" {
								kit.Badge(pal, entry.Scope)
							}
							if active {
								kit.Badge(pal, "已激活")
							}
							if entry.Local {
								kit.Badge(pal, "本地")
							}
						})
						meta := strings.TrimSpace(strings.Join(NonEmptyStrings(entry.Version, entry.Dir), " · "))
						if meta != "" {
							ui.Text(meta).Style(s.FontSize(9), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
						}
					})
					activate := kit.PillButtonE(pal, fmt.Sprintf("skillhub-installed-activate:%d", index), i18n.T("激活"))
					activate.Label(i18n.T("在当前会话激活技能 ") + name)
					activate.Disabled(busy || active || name == "")
					activate.OnClick(func() {
						if !busy && !active && name != "" {
							p.Activate(h, entry.Market, entry.ID, name)

						}

						kit.Repaint()
					})
					remove := kit.PillButtonE(pal, fmt.Sprintf("skillhub-installed-uninstall:%d", index), i18n.T("卸载"))
					remove.Label(i18n.T("卸载技能 ") + name)
					remove.Disabled(busy || entry.Local || entry.Market == "" || entry.ID == "")
					remove.OnClick(func() {
						if !busy && !entry.Local {
							p.RequestUninstall(h, entry.Market, entry.ID, entry.Scope, name)

						}

						kit.Repaint()
					})
				})
			}
		})
	})
}

func NonEmptyStrings(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			out = append(out, value)
		}
	}
	return out
}

// PrettyJSON formats an optional ACP JSON payload for the detail
// dialog. Empty or malformed payloads are omitted rather than echoed raw.
func PrettyJSON(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return ""
	}
	return strings.TrimSpace(buf.String())
}

func (p *Panel) StatusBanner(pal kit.Palette, status string, isError, busy bool) {
	color := pal.T.TextMuted
	bg := pal.Thought
	if isError {
		color = pal.T.Danger
		bg = pal.ErrorBg
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(7, 10), s.Radius(8), s.Background(bg), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Children(func() {
		if isError {
			ui.Icon(icons.IconAlert).Style(s.FontSize(13), s.TextColor(color))
		} else if busy {
			kit.StatusPill(pal, "running")
		}
		ui.Text(i18n.T(status)).Style(s.FontSize(11), s.TextColor(color), s.Grow(1))
	})
}

func (p *Panel) ConfigErrorCard(h Host, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("SkillHub 配置不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.ConfigCapable(h) {
			kit.PillButtonE(pal, "skillhub-config-retry", i18n.T("重试")).Label(i18n.T("重试加载 SkillHub 配置")).OnClick(func() {
				p.ConfigLoaded = false
				p.StartPanelLoad(h)

				kit.Repaint()
			})
		}
	})
}

func (p *Panel) CatalogErrorCard(h Host, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("SkillHub 市场不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.CatalogCapable(h) {
			kit.PillButtonE(pal, "skillhub-catalog-retry", i18n.T("重试")).Label(i18n.T("重试加载 SkillHub 市场")).OnClick(func() {
				p.CatalogLoaded = false
				p.CatalogErr = ""
				p.StartPanelLoad(h)

				kit.Repaint()
			})
		}
	})
}

func (p *Panel) LabeledInput(pal kit.Palette, key, label string, value *string, disabled bool) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		input := kit.StringInput(value).Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(label)
		input.Disabled(disabled)
	})
}

func (p *Panel) LabeledTextArea(pal kit.Palette, key, label string, value *string, lines int, disabled bool) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		area := kit.StringArea(value).Lines(lines, lines*3).Key(key).Style(s.FontSize(12), s.Padding(6, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border))
		area.Disabled(disabled)
	})
}

// Dialogs renders the native add-market, detail, and uninstall
// dialogs. Uninstall is drawn last so its confirmation sits above an open
// detail dialog.
func (p *Panel) Dialogs(h Host, pal kit.Palette) {
	if !h.SettingsOpen() && h.Page() != "skills" {
		return
	}
	if p.DetailOpen {
		p.DetailDialog(h, pal)
	}
	if p.AddMarketOpen {
		p.AddMarketDialog(pal)
	}
	if p.UninstallOpen {
		p.UninstallDialog(h, pal)
	}
}

func (p *Panel) AddMarketDialog(pal kit.Palette) {
	kit.Dialog("skillhub-add-market", &p.AddMarketOpen, p.CloseAddMarket, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(430)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconShop).Style(s.FontSize(16), s.TextColor(pal.T.Accent))
				ui.Text(i18n.T("添加 SkillHub 市场")).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
			})
			ui.Text(i18n.T("市场 ID 是持久化配置键，例如 yuandun、skillhub.cn 或 clawhub.ai。")).
				Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
			p.LabeledInput(pal, "skillhub-add-market-id", "市场 ID", &p.AddMarketID, false)
			if p.AddMarketErr != "" {
				ui.Text(i18n.T(p.AddMarketErr)).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger)).Selectable()
			}
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				cancel := kit.PillButtonE(pal, "skillhub-add-market-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消添加市场"))
				cancel.OnClick(func() {
					p.CloseAddMarket()

					kit.Repaint()
				})
				add := kit.DarkButtonE(pal, "skillhub-add-market-confirm", i18n.T("添加"))
				add.Label(i18n.T("添加市场到草稿列表"))
				add.OnClick(func() {
					p.ConfirmAddMarket()

					kit.Repaint()
				})
			})
		})
	})
}

func (p *Panel) DetailDialog(h Host, pal kit.Palette) {
	kit.Dialog("skillhub-detail", &p.DetailOpen, p.CloseDetail, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(680)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			detail := p.Detail
			title := "技能详情"
			if detail != nil {
				title = Title(detail.Skill)
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				if detail != nil {
					h.SkillIconElement(pal, detail.Skill, 22)
				} else {
					ui.Icon(icons.IconSpark).Style(s.FontSize(17), s.TextColor(pal.T.Accent))
				}
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1), s.SingleLine(true))
			})
			if p.DetailBusy && detail == nil {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
					ui.Text(i18n.T("正在读取技能详情…")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
				})
			}
			if p.DetailErr != "" {
				ui.Text(i18n.T(p.DetailErr)).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger)).Selectable()
			}
			if detail != nil {
				p.DetailBody(pal, detail)
			}
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				close := kit.PillButtonE(pal, "skillhub-detail-close", i18n.T("关闭"))
				close.Label(i18n.T("关闭技能详情"))
				close.OnClick(func() {
					p.CloseDetail()

					kit.Repaint()
				})
				if detail != nil {
					p.DetailActions(h, pal, detail)
				}
			})
		})
	})
}

func (p *Panel) DetailBody(pal kit.Palette, detail *Detail) {
	skill := detail.Skill
	state := detail.Installed
	ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
		if skill.Market != "" {
			kit.Badge(pal, skill.Market)
		}
		if skill.Version != "" {
			kit.Badge(pal, "v"+skill.Version)
		}
		if state != nil {
			if state.UpdateAvailable {
				kit.Badge(pal, "可更新")
			} else if state.Active {
				kit.Badge(pal, "已激活")
			} else {
				kit.Badge(pal, "已安装")
			}
			if state.Scope != "" {
				kit.Badge(pal, state.Scope)
			}
		}
		if skill.Suspicious {
			kit.Badge(pal, "可疑")
		}
	})
	if skill.Description != "" {
		ui.Text(skill.Description).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4)).Selectable()
	}
	if meta := SkillMeta(skill); meta != "" {
		ui.Text(meta).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
	}
	ui.ScrollView().Style(s.Height(360)).Children(func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			if detail.Readme != "" {
				ui.Text(detail.Readme).Style(s.FontSize(10.5), s.TextColor(pal.T.Text), s.LineHeight(1.45)).Selectable()
			} else {
				ui.Text(i18n.T("该市场未返回 README。")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
			}
			if len(detail.Files) > 0 {
				ui.Text(i18n.Tf("文件（%d）", len(detail.Files))).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
				for _, file := range detail.Files {
					line := file.Path
					if file.Size > 0 {
						line += fmt.Sprintf(" · %d bytes", file.Size)
					}
					ui.Text(line).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted)).Selectable()
				}
			}
			if text := PrettyJSON(detail.SecurityReports); text != "" {
				ui.Text(i18n.T("安全报告")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
				ui.Text(text).Style(s.Font("monospace"), s.FontSize(9.5), s.TextColor(pal.T.TextMuted)).Selectable()
			}
			if text := PrettyJSON(detail.Evaluation); text != "" {
				ui.Text(i18n.T("评估")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
				ui.Text(text).Style(s.Font("monospace"), s.FontSize(9.5), s.TextColor(pal.T.TextMuted)).Selectable()
			}
			if len(detail.DownloadSources) > 0 {
				ui.Text(i18n.T("下载来源")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
				for _, source := range detail.DownloadSources {
					line := strings.TrimSpace(source.Kind)
					if line != "" {
						line += " · "
					}
					line += source.URL
					ui.Text(line).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted)).Selectable()
				}
			}
		})
	})
	scope := p.TargetScope
	if state != nil && strings.TrimSpace(state.Scope) != "" {
		scope = state.Scope
	}
	ui.Text(i18n.Tf("安装目标：%s · %s", scope, p.TargetPath)).
		Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted)).Selectable()
	overwrite := kit.BoolCheckbox(&p.Overwrite, i18n.T("覆盖已存在的技能版本")).Style(s.FontSize(11))
	overwrite.Disabled(p.BrowseBusy())
	activate := kit.BoolCheckbox(&p.ActivateOnInstall, i18n.T("安装后立即在当前会话激活")).Style(s.FontSize(11))
	activate.Disabled(p.BrowseBusy())
}

func (p *Panel) DetailActions(h Host, pal kit.Palette, detail *Detail) {
	skill := detail.Skill
	state := detail.Installed
	busy := p.BrowseBusy()
	scope := p.TargetScope
	name := InstalledName(skill)
	if state != nil {
		if strings.TrimSpace(state.Scope) != "" {
			scope = state.Scope
		}
		if strings.TrimSpace(state.Name) != "" {
			name = state.Name
		}
	}
	installLabel := "安装"
	switch {
	case state != nil && state.UpdateAvailable:
		installLabel = "更新"
	case state != nil:
		installLabel = "重新安装"
	}
	install := kit.DarkButtonE(pal, "skillhub-detail-install", i18n.T(installLabel))
	install.Label(i18n.T(installLabel + "技能"))
	install.Disabled(busy || p.TargetPath == "")
	install.OnClick(func() {
		if !busy && p.TargetPath != "" {
			if state != nil && state.UpdateAvailable {
				p.InstallWithOverwrite(h, skill.Market, skill.ID, skill.Version, true)
			} else {
				p.Install(h, skill.Market, skill.ID, skill.Version)
			}

		}

		kit.Repaint()
	})
	if state != nil {
		active := state.Active || Active(p.ActiveSkills, name)
		activate := kit.PillButtonE(pal, "skillhub-detail-activate", i18n.T("激活"))
		activate.Label(i18n.T("在当前会话激活技能 ") + name)
		activate.Disabled(busy || active || name == "")
		activate.OnClick(func() {
			if !busy && !active && name != "" {
				p.Activate(h, skill.Market, skill.ID, name)

			}

			kit.Repaint()
		})
		remove := kit.PillButtonE(pal, "skillhub-detail-uninstall", i18n.T("卸载"))
		remove.Label(i18n.T("卸载技能 ") + name)
		remove.Disabled(busy || state.Local)
		remove.OnClick(func() {
			if !busy && !state.Local {
				p.RequestUninstall(h, skill.Market, skill.ID, scope, name)

			}

			kit.Repaint()
		})
	}
}

func (p *Panel) UninstallDialog(h Host, pal kit.Palette) {
	kit.Dialog("skillhub-uninstall", &p.UninstallOpen, p.CancelUninstall, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(460)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconAlert).Style(s.FontSize(16), s.TextColor(pal.T.Danger))
				ui.Text(i18n.T("卸载技能？")).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
			})
			ui.Text(i18n.Tf("将从 %s 范围删除 %s（%s/%s）。该操作只删除市场安装的副本。",
				p.UninstallScope, p.UninstallName, p.UninstallMarket, p.UninstallID)).
				Style(s.FontSize(11.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4)).Selectable()
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				cancel := kit.PillButtonE(pal, "skillhub-uninstall-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消卸载技能"))
				cancel.OnClick(func() {
					p.CancelUninstall()

					kit.Repaint()
				})
				confirm := kit.PillButtonE(pal, "skillhub-uninstall-confirm", i18n.T("确认卸载"))
				confirm.Label(i18n.T("确认卸载技能"))
				confirm.Style(s.Background(pal.ErrorBg)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Danger))
				confirm.Disabled(p.ActionBusy != "")
				confirm.OnClick(func() {
					if p.ActionBusy == "" {
						p.ConfirmUninstall(h)

					}

					kit.Repaint()
				})
			})
		})
	})
}

func (p *Panel) CategoryRow(h Host, pal kit.Palette) {
	categories := FlattenCategories(p.Categories)
	officialMarket := strings.EqualFold(strings.TrimSpace(p.SelectedMarket), "skillhub.cn")
	if len(categories) == 0 && p.CategoryErr == "" && !p.CategoryLoading && !officialMarket {
		return
	}
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			ui.Text(i18n.T("分类")).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
			p.CategoryChip(h, pal, "", "全部")
			for _, category := range categories {
				p.CategoryChip(h, pal, category.Key, CategoryName(category))
			}
			if strings.EqualFold(strings.TrimSpace(p.SelectedMarket), "skillhub.cn") {
				ui.Box().Style(s.Width(8))
				label := "官方推荐"
				if p.Official {
					label = "官方推荐：开"
				}
				b := ui.ButtonBase().Key("skillhub-official").Style(s.Height(26), s.Padding(0, 10), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(pal.T.Border))
				if p.Official {
					b.Style(s.Background(pal.Active))
				} else {
					b.Style(s.Hover(s.Background(pal.Hover)))
				}
				b.Children(func() {
					color := pal.T.Text
					if p.Official {
						color = pal.T.Accent
					}
					ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.TextColor(color))
				})
				b.Label(i18n.T("官方推荐技能"))
				b.OnClick(func() {
					if !p.BrowseBusy() {
						p.Official = !p.Official
						p.Search(h)

					}

					kit.Repaint()
				})
			}
		})
		if p.CategoryLoading {
			ui.Text(i18n.T("正在读取技能分类…")).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
		}
		if p.CategoryErr != "" {
			ui.Text(i18n.T(p.CategoryErr)).Style(s.FontSize(10), s.TextColor(pal.T.Danger)).Selectable()
		}
	})
}

func (p *Panel) CategoryChip(h Host, pal kit.Palette, key, label string) {
	active := p.Category == key
	b := ui.ButtonBase().Key("skillhub-category:"+key).Style(s.Height(26), s.Padding(0, 10), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(pal.T.Border))
	if active {
		b.Style(s.Background(pal.Active))
	} else {
		b.Style(s.Hover(s.Background(pal.Hover)))
	}
	b.Children(func() {
		color := pal.T.Text
		if active {
			color = pal.T.Accent
		}
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.TextColor(color), s.SingleLine(true))
	})
	b.Label(i18n.T(label))
	b.OnClick(func() {
		if !active && !p.BrowseBusy() {
			p.Category = key
			p.Official = false
			p.Search(h)

		}

		kit.Repaint()
	})
}

// SortRow mirrors Desktop's market sort switch. clawhub.ai does not
// support server-side sorting, so the row stays hidden there.
func (p *Panel) SortRow(h Host, pal kit.Palette) {
	if strings.EqualFold(strings.TrimSpace(p.SelectedMarket), "clawhub.ai") {
		return
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
		ui.Text(i18n.T("排序")).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		for _, option := range []struct{ ID, Label string }{
			{"downloads", "下载"},
			{"stars", "Star"},
			{"updated_at", "最新"},
		} {
			option := option
			p.SortChip(h, pal, option.ID, option.Label)
		}
	})
}

func (p *Panel) SortChip(h Host, pal kit.Palette, sort, label string) {
	current := p.Sort
	if current == "" {
		current = DefaultSort
	}
	active := current == sort
	b := ui.ButtonBase().Key("skillhub-sort:"+sort).Style(s.Height(26), s.Padding(0, 10), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(pal.T.Border))
	if active {
		b.Style(s.Background(pal.Active))
	} else {
		b.Style(s.Hover(s.Background(pal.Hover)))
	}
	b.Children(func() {
		color := pal.T.Text
		if active {
			color = pal.T.Accent
		}
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.TextColor(color), s.SingleLine(true))
	})
	b.Label(i18n.T(label))
	b.OnClick(func() {
		if !active && !p.BrowseBusy() {
			p.Sort = sort
			p.Official = false
			p.Search(h)

		}

		kit.Repaint()
	})
}
