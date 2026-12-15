package desktop

import (
	"fmt"
	"github.com/oschina/mothx/native/internal/kit"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pageGapCard is the Native projection of Desktop's capability gap card. It
// explains which ACP feature is missing instead of rendering a disabled form.
func (a *nativeApp) pageGapCard(p palette, icon *ui.SVG, title, desc string) {
	ui.Column().Style(s.Padding(18), s.Radius(12), s.Background(p.Thought), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(18), s.TextColor(p.T.TextMuted))
			ui.Text(T(title)).Style(s.FontSize(13), s.FontWeight(650), s.TextColor(p.T.Text), s.Grow(1))
		})
		ui.Text(T(desc)).Style(s.FontSize(11), s.TextColor(p.T.TextMuted), s.LineHeight(1.45))
	})
}

// skillsPageMarket is Desktop's SkillHubCatalog page projection: a hero with
// search, market/category chips, a card grid, and the installed list. Market
// configuration and local skill toggles stay in Settings; this page only
// browses, installs, activates, updates, and uninstalls through ACP.
func (a *nativeApp) skillsPageMarket(p palette) {
	panel := &a.skillhub
	if !a.skillHubCatalogCapable() {
		a.pageGapCard(p, iconShop, "技能市场不可用",
			"当前运行时未声明 manageSkillHubCatalog；市场目录请求必须绑定活动会话。")
		return
	}
	if strings.TrimSpace(a.currentSession) == "" {
		a.skillsPageMarketSessionRequired(p)
		return
	}
	if panel.CatalogLoading && !panel.CatalogLoaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 2)).Children(func() {
			ui.Icon(iconRefresh).Style(s.FontSize(13), s.TextColor(p.T.TextMuted))
			ui.Text(T("正在读取 SkillHub 市场目录…")).Style(s.FontSize(11.5), s.TextColor(p.T.TextMuted))
		})
		return
	}
	if panel.CatalogErr != "" {
		a.skillHubCatalogErrorCard(p, panel.CatalogErr)
		if !panel.CatalogLoaded || panel.SessionID == "" {
			return
		}
	}
	if panel.CatalogStatus != "" {
		a.skillHubStatusBanner(p, panel.CatalogStatus, panel.CatalogStatusIsError, panel.ActionBusy != "" || panel.SearchBusy)
	}
	if panel.CatalogLoading && panel.CatalogLoaded {
		ui.Text(T("正在刷新市场目录…")).Style(s.FontSize(10), s.TextColor(p.T.TextMuted))
	}

	a.skillHubPageHero(p)
	a.skillHubPageResults(p)
	a.skillHubPageInstalled(p)
}

func (a *nativeApp) skillsPageMarketSessionRequired(p palette) {
	ui.Column().Style(s.Padding(18), s.Radius(12), s.Background(p.T.Surface), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(9)).Children(func() {
			ui.Box().Style(s.Width(36), s.Height(36), s.Radius(10), s.Background(p.Active), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				ui.Icon(iconShop).Style(s.FontSize(18), s.TextColor(p.T.Accent))
			})
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(T("技能市场需要活动会话")).Style(s.FontSize(13), s.FontWeight(650), s.TextColor(p.T.Text))
				ui.Text(T("先在对话中打开或新建会话，再回来浏览与安装在线技能。")).
					Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.LineHeight(1.4))
			})
			ui.PrimaryButton(T("新建会话")).Key("skills-market-open-session").OnClick(func() {
				a.startNewTask()

				a.repaint()
			})
		})
	})
}

func (a *nativeApp) skillHubPageHero(p palette) {
	panel := &a.skillhub
	busy := a.skillHubBrowseBusy()
	ui.Column().Style(s.Padding(14), s.Radius(12), s.Background(p.T.Surface), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(9)).Children(func() {
			ui.Box().Style(s.Width(36), s.Height(36), s.Radius(10), s.Background(p.Active), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				ui.Icon(iconShop).Style(s.FontSize(18), s.TextColor(p.T.Accent))
			})
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(T("技能市场")).Style(s.FontSize(15), s.FontWeight(650), s.TextColor(p.T.Text))
				ui.Text(T("在线目录、详情与安装都通过 ACP 投影；安装目录由 Runtime 工作区决定。")).
					Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.LineHeight(1.35))
			})
			if a.skillHubConfigCapable() {
				ui.Button(T("市场配置")).Key("skills-market-config").OnClick(func() {
					a.openSettingsTab("skillhub")

					a.repaint()
				})
			}
			refresh := ui.Button(T("刷新目录")).Key("skills-market-refresh")
			refresh.Disabled(busy)
			refresh.OnClick(func() {
				if !busy {
					a.refreshSkillHubCatalog()

				}

				a.repaint()
			})
		})

		ui.Row().Style(s.Align(s.End), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
				search := kit.StringInput(&panel.Query).
					Placeholder(T("搜索在线技能；留空浏览当前市场热门技能")).Key("skills-market-query").
					Style(s.FontSize(12), s.Height(34), s.Padding(0, 10), s.Background(p.T.Background), s.Radius(8), s.BorderWidth(1), s.BorderColor(p.T.Border)).
					Label(T("搜索在线技能"))
				search.Disabled(busy)
			})
			search := ui.PrimaryButton(T("搜索")).Key("skills-market-search")
			search.Label(T("搜索 SkillHub 市场"))
			search.Disabled(busy)
			search.OnClick(func() {
				if !busy {
					a.searchSkillHub()

				}

				a.repaint()
			})
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
			ui.Text(T("市场")).Style(s.FontSize(9.5), s.FontWeight(600), s.TextColor(p.T.TextMuted))
			if len(panel.MarketInfos) == 0 {
				ui.Text(T("当前运行时没有可用市场。")).Style(s.FontSize(10), s.TextColor(p.T.TextMuted))
			}
			for _, market := range panel.MarketInfos {
				market := market
				id := strings.TrimSpace(market.ID)
				if id == "" {
					continue
				}
				label := strings.TrimSpace(market.Name)
				if label == "" {
					label = id
				}
				active := id == panel.SelectedMarket
				b := ui.ButtonBase().Key("skills-market:"+id).Style(s.Height(26), s.Padding(0, 10), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(p.T.Border))
				if active {
					b.Style(s.Background(p.Active))
				} else {
					b.Style(s.Hover(s.Background(p.Hover)))
				}
				b.Children(func() {
					color := p.T.Text
					if active {
						color = p.T.Accent
					}
					ui.Text(T(label)).Style(s.FontSize(10.5), s.TextColor(color), s.SingleLine(true))
				})
				b.Label(T(label))
				b.Disabled(busy)
				b.OnClick(func() {
					if !active && !busy {
						panel.SelectedMarket = id
						skillHubOnMarketChanged(panel)
						a.loadSkillHubCategories()
						a.searchSkillHub()

					}

					a.repaint()
				})
			}
		})
		a.skillHubCategoryRow(p)
		a.skillHubSortRow(p)

		targetLabels := skillHubTargetLabels(panel.Targets)
		if len(targetLabels) > 0 {
			ui.Row().Style(s.Align(s.End), s.Gap(8)).Children(func() {
				ui.Column().Style(s.Grow(1)).Children(func() {
					old := panel.TargetLabel
					a.settingsSelect(p, "skills-market-target", "安装目录", targetLabels, &panel.TargetLabel)
					if old != panel.TargetLabel {
						skillHubOnTargetChanged(panel)
					}
				})
				if panel.TargetPath != "" {
					ui.Text(T("安装目标：")+panel.TargetScope+" · "+panel.TargetPath).
						Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.SingleLine(true), s.MaxWidth(360))
				}
			})
		}
	})
}

func (a *nativeApp) skillHubPageResults(p palette) {
	panel := &a.skillhub
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(T("在线技能")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(p.T.Text))
			if panel.ResultsTotal > 0 {
				badge(p, fmt.Sprintf("%d", panel.ResultsTotal))
			}
			if site := panel.MarketSiteURL(); site != "" {
				official := kit.PillButtonE(p, "skills-market-official-site", T("官网"))
				official.Style(s.Height(24), s.Padding(0, 8))
				official.Label(T("在浏览器打开当前市场官网"))
				official.OnClick(func() {
					if err := kit.OpenExternalURL(site); err != nil {
						a.showToast(Tf("无法打开官网：%s", err.Error()))
					}

					a.repaint()
				})
			}
			ui.Spacer()
			if panel.ResultsQuery != "" {
				ui.Text(T("结果关键词：")+panel.ResultsQuery).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.SingleLine(true))
			}
		})
		if panel.SearchBusy {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconRefresh).Style(s.FontSize(13), s.TextColor(p.T.TextMuted))
				ui.Text(T("正在搜索技能…")).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
			})
			return
		}
		if panel.SearchErr != "" {
			ui.Text(T(panel.SearchErr)).Style(s.FontSize(10.5), s.TextColor(p.T.Danger)).Selectable()
		}
		if !panel.ResultsLoaded {
			ui.Text(T("输入关键词搜索，或留空后点击“搜索”浏览当前市场热门技能。")).
				Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.LineHeight(1.4))
			return
		}
		if len(panel.Results) == 0 {
			ui.Column().Style(s.Padding(16), s.Radius(10), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(4)).Children(func() {
				ui.Text(T("没有找到匹配技能")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.T.Text))
				ui.Text(T("尝试更换市场、缩短关键词或清空关键词浏览热门技能。")).
					Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted))
			})
			return
		}
		ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
			for index := range panel.Results {
				index := index
				a.skillHubPageResultCard(p, index)
			}
		})
	})
}

func (a *nativeApp) skillHubPageResultCard(p palette, index int) {
	panel := &a.skillhub
	if index < 0 || index >= len(panel.Results) {
		return
	}
	skill := panel.Results[index]
	installed := skill.Installed
	active := installed != nil && installed.Active
	if !active {
		active = skillHubActive(panel.ActiveSkills, skillHubInstalledName(skill))
	}
	busy := a.skillHubBrowseBusy()
	ui.Column().Style(s.Width(300), s.Padding(12), s.Radius(12), s.Background(p.T.Surface), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(7)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Box().Style(s.Width(30), s.Height(30), s.Radius(9), s.Background(p.Active), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				a.skillIconElement(p, skill, 30)
			})
			ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
				ui.Text(skillHubTitle(skill)).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(p.T.Text), s.SingleLine(true))
				meta := []string{}
				if market := strings.TrimSpace(skill.Market); market != "" {
					meta = append(meta, market)
				}
				if version := strings.TrimSpace(skill.Version); version != "" {
					meta = append(meta, "v"+version)
				}
				if author := strings.TrimSpace(skill.Author); author != "" {
					meta = append(meta, author)
				}
				if len(meta) > 0 {
					ui.Text(strings.Join(meta, " · ")).Style(s.FontSize(9.5), s.TextColor(p.T.TextMuted), s.SingleLine(true))
				}
			})
			if skill.Suspicious {
				badge(p, "可疑")
			}
			if installed != nil {
				if installed.UpdateAvailable {
					badge(p, "可更新")
				} else if active {
					badge(p, "已激活")
				} else {
					badge(p, "已安装")
				}
			}
		})
		description := strings.TrimSpace(skill.Description)
		if description == "" {
			description = T("无描述")
		}
		ui.Text(description).Style(s.FontSize(10), s.TextColor(p.T.TextMuted), s.LineHeight(1.35), s.MaxLines(3))
		meta := skillHubSkillMeta(skill)
		if meta != "" {
			ui.Text(meta).Style(s.FontSize(9), s.TextColor(p.T.TextMuted), s.SingleLine(true))
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Margin(2, 0, 0, 0)).Children(func() {
			detail := ui.Button(T("详情")).Key(fmt.Sprintf("skills-market-detail:%s:%s", skill.Market, skill.ID))
			detail.Label(T("查看技能详情 ") + skillHubTitle(skill))
			detail.Disabled(busy)
			detail.OnClick(func() {
				if !busy {
					a.openSkillHubDetail(skill.Market, skill.ID)

				}

				a.repaint()
			})
			if installed == nil {
				install := ui.PrimaryButton(T("安装")).Key(fmt.Sprintf("skills-market-install:%s:%s", skill.Market, skill.ID))
				install.Label(T("安装技能 ") + skillHubTitle(skill))
				install.Disabled(busy || panel.TargetPath == "")
				install.OnClick(func() {
					if !busy && panel.TargetPath != "" {
						a.installSkillHub(skill.Market, skill.ID, skill.Version)

					}

					a.repaint()
				})
			} else {
				if installed.UpdateAvailable {
					update := ui.PrimaryButton(T("更新")).Key(fmt.Sprintf("skills-market-update:%s:%s", skill.Market, skill.ID))
					update.Label(T("更新技能 ") + skillHubTitle(skill))
					update.Disabled(busy || panel.TargetPath == "")
					update.OnClick(func() {
						if !busy && panel.TargetPath != "" {
							a.installSkillHubWithOverwrite(skill.Market, skill.ID, skill.Version, true)

						}

						a.repaint()
					})
				}
				activate := ui.Button(T("激活")).Key(fmt.Sprintf("skills-market-activate:%s:%s", skill.Market, skill.ID))
				activate.Label(T("在当前会话激活技能 ") + skillHubTitle(skill))
				activate.Disabled(busy || active)
				activate.OnClick(func() {
					if !busy && !active {
						a.activateSkillHub(skill.Market, skill.ID, skillHubInstalledName(skill))

					}

					a.repaint()
				})
				remove := ui.Button(T("卸载")).Key(fmt.Sprintf("skills-market-uninstall:%s:%s", skill.Market, skill.ID))
				remove.Label(T("卸载技能 ") + skillHubTitle(skill))
				remove.Disabled(busy)
				remove.OnClick(func() {
					if !busy {
						scope := installed.Scope
						if scope == "" {
							scope = panel.TargetScope
						}
						a.requestUninstallSkillHub(skill.Market, skill.ID, scope, skillHubInstalledName(skill))

					}

					a.repaint()
				})
			}
		})
	})
}

func (a *nativeApp) skillHubPageInstalled(p palette) {
	panel := &a.skillhub
	ui.Column().Style(s.Gap(7)).Children(func() {
		ui.Text(T("已安装技能")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(p.T.Text))
		if len(panel.Installed) == 0 {
			ui.Text(T("尚无已安装的市场技能。")).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted))
			return
		}
		busy := a.skillHubBrowseBusy()
		ui.Row().Style(s.Wrap(true), s.Gap(7)).Children(func() {
			for index := range panel.Installed {
				index := index
				entry := panel.Installed[index]
				name := strings.TrimSpace(entry.Name)
				if name == "" {
					name = strings.TrimSpace(entry.ID)
				}
				active := entry.Active || skillHubActive(panel.ActiveSkills, name)
				ui.Column().Style(s.Width(280), s.Padding(9, 10), s.Radius(9), s.Background(p.T.Background), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(5)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Icon(iconSpark).Style(s.FontSize(13), s.TextColor(p.T.TextMuted))
						ui.Text(name).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.T.Text), s.SingleLine(true), s.Grow(1))
						if entry.Market != "" {
							badge(p, entry.Market)
						}
						if active {
							badge(p, "已激活")
						}
						if entry.Local {
							badge(p, "本地")
						}
					})
					meta := strings.TrimSpace(strings.Join(nonEmptyStrings(entry.Version, entry.Dir), " · "))
					if meta != "" {
						ui.Text(meta).Style(s.FontSize(9), s.TextColor(p.T.TextMuted), s.SingleLine(true))
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						activate := ui.Button(T("激活")).Key(fmt.Sprintf("skills-market-installed-activate:%d", index))
						activate.Label(T("在当前会话激活技能 ") + name)
						activate.Disabled(busy || active || name == "")
						activate.OnClick(func() {
							if !busy && !active && name != "" {
								a.activateSkillHub(entry.Market, entry.ID, name)

							}

							a.repaint()
						})
						remove := ui.Button(T("卸载")).Key(fmt.Sprintf("skills-market-installed-uninstall:%d", index))
						remove.Label(T("卸载技能 ") + name)
						remove.Disabled(busy || entry.Local || entry.Market == "" || entry.ID == "")
						remove.OnClick(func() {
							if !busy && !entry.Local {
								a.requestUninstallSkillHub(entry.Market, entry.ID, entry.Scope, name)

							}

							a.repaint()
						})
					})
				})
			}
		})
	})
}
