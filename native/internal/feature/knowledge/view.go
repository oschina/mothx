package knowledge

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/feature/providers"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// View renders the native knowledge-base manager inside the
// Settings View. Every fact comes from the ACP management projection: the
// source directory is read-only and is never scanned by this client, and
// deletion never removes the user's files.
func (p *Panel) View(h Host, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(pal, "知识库", "当前运行时未公开知识库管理能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageKnowledgeBases；当前版本不会显示或调用占位表单。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}

	p.PaneHeader(pal)

	if p.Loading && !p.Loaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取知识库配置与索引状态…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
		})
		return
	}
	if p.Err != "" {
		p.ErrCard(h, pal, p.Err)
		if !p.Loaded {
			return
		}
	}
	if p.Status != "" {
		p.StatusBanner(pal)
	}
	if p.Loading && p.Loaded {
		ui.Text(i18n.T("正在刷新知识库投影…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	if len(p.Views) == 0 && !p.Creating {
		ui.Column().Style(s.Padding(16), s.Radius(10), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(4)).Children(func() {
			ui.Text(i18n.T("还没有知识库")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text))
			ui.Text(i18n.T("创建后可立即扫描，并使用本地索引预览查询。")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
		})
	}
	for index := range p.Views {
		view := p.Views[index]
		p.BaseCard(h, pal, &view, false)
	}
	if p.Creating {
		p.BaseCard(h, pal, nil, true)
	}
}

func (p *Panel) PaneHeader(pal kit.Palette) {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Icon(icons.IconBook).Style(s.FontSize(18), s.TextColor(pal.T.Accent))
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(i18n.T("目录知识库")).Style(s.FontSize(13), s.FontWeight(650), s.TextColor(pal.T.Text))
			ui.Text(i18n.T("将本地目录建立为可重建的图谱索引。资料只通过 Runtime 与 ACP 管理，不会被 Native 直接读取。")).
				Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
		})
		add := kit.DarkButtonE(pal, "knowledge-add", i18n.T("新建知识库"))
		add.Label(i18n.T("新建知识库")).Tooltip(i18n.T("创建目录知识库"))
		add.Disabled(!p.Loaded || p.Loading || p.Creating || p.Defaults == nil)
		add.OnClick(func() {
			if p.Loaded && !p.Loading && !p.Creating && p.Defaults != nil {
				p.OpenNew()

			}

			kit.Repaint()
		})
	})
}

func (p *Panel) ErrCard(h Host, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("知识库管理不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.Capable(h) {
			kit.PillButtonE(pal, "knowledge-retry", i18n.T("重试")).Label(i18n.T("重试加载知识库")).OnClick(func() {
				p.Loaded = false
				p.StartLoad(h)

				kit.Repaint()
			})
		}
	})
}

func (p *Panel) StatusBanner(pal kit.Palette) {
	color := pal.T.TextMuted
	bg := pal.Thought
	if p.StatusIsError {
		color = pal.T.Danger
		bg = pal.ErrorBg
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(7, 10), s.Radius(8), s.Background(bg), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Children(func() {
		if p.StatusIsError {
			ui.Icon(icons.IconAlert).Style(s.FontSize(13), s.TextColor(color))
		} else if PanelBusy(&p.State) {
			kit.StatusPill(pal, "running")
		}
		ui.Text(i18n.T(p.Status)).Style(s.FontSize(11), s.TextColor(color), s.Grow(1))
	})
}

func (p *Panel) BaseCard(h Host, pal kit.Palette, view *BaseView, creating bool) {
	key := NewDraftKey
	if view != nil {
		key = DraftKey(view.KnowledgeBase.ID)
	}
	draft := p.EnsureDraft(key)
	p.NormalizeDraft(draft)

	title := strings.TrimSpace(draft.Name)
	if title == "" {
		if creating {
			title = "新知识库"
		} else if view != nil {
			title = view.KnowledgeBase.Name
		}
	}
	if title == "" {
		title = "未命名知识库"
	}
	desc := "选择知识来源目录、预处理类型、模型和扫描计划后保存。"
	if view != nil {
		desc = StatusText(*view)
	}
	busy := p.MutationBlocked()

	ui.Column().Style(s.Padding(14), s.Radius(12), s.Background(pal.T.Surface), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconBook).Style(s.FontSize(16), s.TextColor(pal.T.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Text(i18n.T(title)).Style(s.FontSize(13), s.FontWeight(650), s.TextColor(pal.T.Text), s.SingleLine(true))
					if creating {
						kit.Badge(pal, "新建")
					}
					if !draft.Enabled {
						kit.Badge(pal, "已停用")
					}
					if view != nil && view.Indexing != nil && view.Indexing.Running {
						kit.Badge(pal, "索引中")
					}
				})
				ui.Text(i18n.T(desc)).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
			})
		})

		p.TextInput(pal, knowledgeFieldKey(key, "name"), "名称", "", &draft.Name)
		p.RootField(h, pal, key, draft)
		p.SelectField(pal, knowledgeFieldKey(key, "profile"), "预处理类型", Profiles, &draft.PreprocessProfile)
		p.ProviderField(pal, key, draft)
		p.ModelField(pal, key, draft)
		p.SelectField(pal, knowledgeFieldKey(key, "mode"), "模式", Modes, &draft.Mode)
		p.TextInput(pal, knowledgeFieldKey(key, "thinking"), "思考等级（可选）", "", &draft.ThinkingLevel)
		p.TextInput(pal, knowledgeFieldKey(key, "schedule"), "扫描周期",
			"manual / hourly / daily / @every 6h / 5 段 cron", &draft.Schedule)
		kit.BoolCheckbox(&draft.Enabled, i18n.T("启用知识库")).Key(knowledgeFieldKey(key, "enabled")).Style(s.FontSize(11.5))

		if view != nil && view.Snapshot != nil {
			ui.Text(StatsText(view.Snapshot)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
		}
		if view != nil {
			p.ScheduleStatus(h, pal, view.KnowledgeBase.ID, key)
		}
		if view != nil && p.MCPCapable(h) {
			p.MCPCard(h, pal, view.KnowledgeBase.ID, key, busy)
		}
		if view != nil && (p.RunsCapable(h) || p.SourcesCapable(h) || p.GraphCapable(h)) {
			p.InsightsPanel(h, pal, view.KnowledgeBase.ID, key, busy)
		}

		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(7)).Children(func() {
			saveLabel := "保存配置"
			if creating {
				saveLabel = "创建知识库"
			}
			save := kit.DarkButtonE(pal, knowledgeFieldKey(key, "save"), i18n.T(saveLabel))
			save.Label(i18n.T(saveLabel))
			save.Disabled(busy)
			save.OnClick(func() {
				if !busy {
					id := ""
					if view != nil {
						id = view.KnowledgeBase.ID
					}
					p.Save(h, id)

				}

				kit.Repaint()
			})
			if creating {
				cancel := kit.PillButtonE(pal, knowledgeFieldKey(key, "cancel"), i18n.T("取消"))
				cancel.Label(i18n.T("取消新建知识库"))
				cancel.OnClick(func() {
					p.CancelNew()

					kit.Repaint()
				})
				return
			}
			refresh := kit.PillButtonE(pal, knowledgeFieldKey(key, "refresh"), i18n.T("刷新"))
			refresh.Label(i18n.T("刷新知识库状态"))
			refresh.Disabled(busy)
			refresh.OnClick(func() {
				if !busy && view != nil {
					p.Refresh(h, view.KnowledgeBase.ID)

				}

				kit.Repaint()
			})
			scan := kit.PillButtonE(pal, knowledgeFieldKey(key, "scan"), i18n.T("立即扫描"))
			scan.Label(i18n.T("立即扫描知识库"))
			scan.Disabled(busy || !draft.Enabled)
			scan.OnClick(func() {
				if !busy && draft.Enabled && view != nil {
					p.Scan(h, view.KnowledgeBase.ID)

				}

				kit.Repaint()
			})
			remove := kit.PillButtonE(pal, knowledgeFieldKey(key, "delete"), i18n.T("删除"))
			remove.Label(i18n.T("删除知识库配置和索引"))
			remove.Style(s.Background(pal.ErrorBg)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Danger))
			remove.Disabled(busy)
			remove.OnClick(func() {
				if !busy && view != nil {
					p.RequestDelete(view.KnowledgeBase.ID)

				}

				kit.Repaint()
			})
		})
	})
}

func (p *Panel) RootField(h Host, pal kit.Palette, key string, draft *BaseDraft) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T("知识源目录")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			kit.StringInput(&draft.RootDir).
				Placeholder(i18n.T("选择本地目录…")).Key(knowledgeFieldKey(key, "root")).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Grow(1))
			choose := kit.PillButtonE(pal, knowledgeFieldKey(key, "choose-root"), i18n.T("选择目录"))
			choose.Label(i18n.T("选择知识源目录"))
			choose.OnClick(func() {
				p.ChooseRoot(h, key)

				kit.Repaint()
			})
		})
	})
}

func (p *Panel) ProviderField(pal kit.Palette, key string, draft *BaseDraft) {
	for _, warning := range p.SetupErrors {
		ui.Text(i18n.T(warning)).Style(s.FontSize(10.5), s.TextColor(pal.T.Warning))
	}
	options := []string{}
	if p.Defaults != nil {
		options = p.Defaults.Providers
	}
	if len(options) == 0 {
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text(i18n.T("供应商")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("没有可用的供应商目录")).Style(s.FontSize(11.5), s.TextColor(pal.T.TextMuted))
		})
		return
	}
	p.SelectField(pal, knowledgeFieldKey(key, "provider"), "供应商", options, &draft.Provider)
}

func (p *Panel) ModelField(pal kit.Palette, key string, draft *BaseDraft) {
	var models []providers.CatalogModel
	if p.Defaults != nil {
		models = p.Defaults.Models
	}
	choices := ModelChoices(models, draft.Provider)
	if len(choices) == 0 {
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text(i18n.T("模型")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("没有可用模型")).Style(s.FontSize(11.5), s.TextColor(pal.T.TextMuted))
		})
		draft.Model = ""
		return
	}
	for _, choice := range choices {
		if choice == draft.Model {
			p.SelectField(pal, knowledgeFieldKey(key, "model"), "模型", choices, &draft.Model)
			return
		}
	}
	draft.Model = choices[0]
	p.SelectField(pal, knowledgeFieldKey(key, "model"), "模型", choices, &draft.Model)
}

func (p *Panel) ScheduleStatus(h Host, pal kit.Palette, id, key string) {
	schedule, ok := p.Schedules[id]
	if !ok {
		return
	}
	busy := p.MutationBlocked()
	ui.Column().Style(s.Gap(5), s.Padding(9), s.Radius(9), s.Background(kit.FieldTint(pal)), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Icon(icons.IconClock).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("扫描计划")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		})
		ui.Text(ScheduleText(schedule)).Style(s.FontSize(11), s.TextColor(pal.T.Text))
		if schedule.LastStatus != "" {
			ui.Text(i18n.Tf("上次结果：%s", i18n.T(schedule.LastStatus))).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
		}
		if !schedule.RootAvailable {
			ui.Text(i18n.T("知识源目录不可用，已停止触发；恢复目录后请手动重扫。")).
				Style(s.FontSize(10.5), s.TextColor(pal.T.Danger), s.LineHeight(1.35))
		}
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			label := "恢复"
			action := "恢复知识库扫描计划"
			if schedule.Enabled {
				label = "暂停"
				action = "暂停知识库扫描计划"
			}
			btn := kit.PillButtonE(pal, knowledgeFieldKey(key, "schedule-toggle"), i18n.T(label))
			btn.Label(i18n.T(action))
			btn.Disabled(busy)
			btn.OnClick(func() {
				if !busy {
					p.ToggleSchedule(h, id)

				}

				kit.Repaint()
			})
		})
	})
}

func (p *Panel) MCPCard(h Host, pal kit.Palette, id, key string, busy bool) {
	entry, exists := p.MCPEntry(id)
	willEnable := !exists || !MCPEnabled(entry)
	status := "未配置"
	if exists {
		if MCPEnabled(entry) {
			status = "已启用"
		} else {
			status = "已停用"
		}
	}
	if p.MCPErr != "" {
		// The list read failed, so nothing here is known to be unconfigured.
		status = "未知"
	}
	action := "快速添加 MCP"
	if willEnable {
		if exists {
			action = "启用 MCP 工具"
		}
	} else {
		action = "停用 MCP 工具"
	}
	ui.Column().Style(s.Padding(10), s.Radius(10), s.Background(kit.FieldTint(pal)), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(6)).Children(func() {
		ui.Text(i18n.T("MCP 快速接入")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Text))
		if p.MCPErr != "" {
			ui.Text(i18n.T(p.MCPErr)).Style(s.FontSize(10.5), s.TextColor(pal.T.Warning)).Selectable()
		}
		ui.Text(i18n.T("一键添加标准 MCP 工具，让新会话可搜索此知识库。无需填写命令或参数。")).
			Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(i18n.T("MCP 状态：")+i18n.T(status)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.Grow(1))
			btn := kit.PillButtonE(pal, knowledgeFieldKey(key, "mcp"), i18n.T(action))
			btn.Label(i18n.T(action))
			btn.Disabled(busy)
			btn.OnClick(func() {
				if !busy {
					p.ApplyMCP(h, id)

				}

				kit.Repaint()
			})
		})
		ui.Text(i18n.T("此操作仅对新创建或重新加载的 ACP 会话生效；更改后需新建或重载会话。")).
			Style(s.FontSize(10), s.TextColor(pal.T.TextMuted), s.LineHeight(1.35))
	})
}

func (p *Panel) InsightsPanel(h Host, pal kit.Palette, id, key string, busy bool) {
	ins := p.Insights[id]
	if ins == nil {
		ins = &InsightsState{}
		if p.Insights == nil {
			p.Insights = make(map[string]*InsightsState)
		}
		p.Insights[id] = ins
	}
	if ins.Tab < 0 {
		ins.Tab = 0
	}

	ui.Column().Style(s.Padding(10), s.Radius(10), s.Background(kit.FieldTint(pal)), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(7)).Children(func() {
		tabKinds := make([]string, 0, 2)
		labels := make([]string, 0, 2)
		if p.RunsCapable(h) {
			tabKinds = append(tabKinds, "runs")
			labels = append(labels, i18n.T("索引历史"))
		}
		if p.SourcesCapable(h) {
			tabKinds = append(tabKinds, "sources")
			labels = append(labels, i18n.T("来源浏览"))
		}

		ui.Row().Style(s.Align(s.Center), s.Justify(s.End)).Children(func() {
			clear := kit.PillButtonE(pal, knowledgeFieldKey(key, "clear"), i18n.T("清除索引"))
			clear.Label(i18n.T("清除知识库索引"))
			clear.Disabled(busy)
			clear.OnClick(func() {
				if !busy {
					p.RequestClear(id)

				}

				kit.Repaint()
			})
		})

		if ins.Err != "" {
			ui.Text(i18n.T(ins.Err)).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger), s.LineHeight(1.35))
		}
		if len(tabKinds) > 0 {
			if ins.Tab >= len(tabKinds) || ins.Tab < 0 {
				ins.Tab = 0
			}

			kit.IntTabs(&ins.Tab, labels...).Key(knowledgeFieldKey(key, "insights-tabs"))

			switch tabKinds[ins.Tab] {
			case "runs":
				p.RunsTab(h, pal, id, key, ins)
			case "sources":
				p.SourcesTab(pal, ins)
			}
		}
		p.QueryPreview(h, pal, id, key, ins)
	})
}

func (p *Panel) RunsTab(h Host, pal kit.Palette, id, key string, ins *InsightsState) {
	if len(ins.Runs) == 0 {
		ui.Text(i18n.T("暂无索引运行记录")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
		return
	}
	for index, run := range ins.Runs {
		run := run
		last := index == len(ins.Runs)-1
		ui.Column().Style(s.Gap(2), s.Padding(2, 0, 7, 0)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(i18n.T(run.Status)).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text))
				if run.Active {
					kit.Badge(pal, "当前活动")
				}
				ui.Box().Style(s.Grow(1))
				detail := kit.PillButtonE(pal, "knowledge:"+key+":run-detail:"+run.RunID, i18n.T("详情"))
				detail.Label(i18n.T("查看索引运行详情"))
				detail.Disabled(ins.RunDetailBusy)
				detail.OnClick(func() {
					if !ins.RunDetailBusy {
						p.LoadRunDetail(h, id, run.RunID)

					}

					kit.Repaint()
				})
			})
			window := FormatDate(run.StartedAt)
			if finished := FormatDate(run.FinishedAt); finished != "" {
				window += " → " + finished
			}
			if window != "" {
				ui.Text(window).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
			}
			ui.Text(RunStatsText(run)).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
			if run.ErrorSummary != "" {
				ui.Text(i18n.T("失败诊断：")+run.ErrorSummary).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger), s.LineHeight(1.35))
			}
			if ins.RunDetailBusy && ins.RunDetailID == run.RunID {
				ui.Text(i18n.T("正在读取运行详情…")).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
			} else if ins.RunDetailErr != "" && ins.RunDetailID == run.RunID {
				ui.Text(i18n.T(ins.RunDetailErr)).Style(s.FontSize(10), s.TextColor(pal.T.Danger), s.LineHeight(1.35))
			} else if ins.RunDetail != nil && ins.RunDetail.RunID == run.RunID {
				detailText := i18n.T("运行 ") + ins.RunDetail.RunID
				if ins.RunDetail.SnapshotID != "" {
					detailText += i18n.T(" · 快照 ") + ins.RunDetail.SnapshotID
				}
				ui.Text(detailText).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted)).Selectable()
				if ins.RunDetail.ErrorCode != "" {
					ui.Text(i18n.T("错误码：")+ins.RunDetail.ErrorCode).Style(s.FontSize(10), s.TextColor(pal.T.Danger))
				}
			}
			if !last {
				ui.Box().Style(s.Height(1), s.Background(pal.T.Border))
			}
		})
	}
}

func (p *Panel) SourcesTab(pal kit.Palette, ins *InsightsState) {
	if len(ins.Sources) == 0 {
		ui.Text(i18n.T("当前快照暂无来源文件")).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted))
		return
	}
	for index, source := range ins.Sources {
		source := source
		last := index == len(ins.Sources)-1
		ui.Column().Style(s.Gap(2), s.Padding(2, 0, 7, 0)).Children(func() {
			title := strings.TrimSpace(source.Title)
			if title == "" {
				title = source.RelativePath
			}
			ui.Text(title).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text)).Selectable()
			if source.RelativePath != "" && source.RelativePath != title {
				ui.Text(source.RelativePath).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted)).Selectable()
			}
			ui.Text(SourceMeta(source)).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
			if !last {
				ui.Box().Style(s.Height(1), s.Background(pal.T.Border))
			}
		})
	}
}

func (p *Panel) QueryPreview(h Host, pal kit.Palette, id, key string, ins *InsightsState) {
	if !p.GraphCapable(h) {
		return
	}
	view := p.ViewByID(id)
	if view == nil || view.Snapshot == nil {
		return
	}
	ui.Column().Style(s.Gap(6), s.Padding(2, 0, 0, 0)).Children(func() {
		ui.Text(i18n.T("查询预览（仅调试）")).Style(s.FontSize(11), s.FontWeight(650), s.TextColor(pal.T.Text))
		ui.Text(i18n.T("返回有界图谱证据，不会注入主会话上下文。")).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			kit.StringInput(&ins.Query).
				Placeholder(i18n.T("输入关键词…")).Key(knowledgeFieldKey(key, "query")).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(pal.T.Surface), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Grow(1))
			btn := kit.PillButtonE(pal, knowledgeFieldKey(key, "query-run"), i18n.T("查询"))
			btn.Label(i18n.T("预览查询知识库"))
			btn.Disabled(ins.QueryBusy)
			btn.OnClick(func() {
				if !ins.QueryBusy {
					p.RunQuery(h, id)

				}

				kit.Repaint()
			})
		})
		if ins.QueryBusy {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				kit.StatusPill(pal, "running")
				ui.Text(i18n.T("正在查询活动快照…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
			})
		}
		if ins.QueryErr != "" {
			ui.Text(i18n.T(ins.QueryErr)).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger), s.LineHeight(1.35))
		}
		if ins.QueryResult != nil {
			p.QueryResult(pal, ins.QueryResult)
		}
	})
}

func (p *Panel) QueryResult(pal kit.Palette, result *GraphQuery) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		summary := i18n.Tf("返回 %d 个分块 · %d 个节点", len(result.Chunks), len(result.Nodes))
		if result.Truncated {
			summary += i18n.T(" · 结果已截断")
		}
		ui.Text(summary).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
		if len(result.Chunks) == 0 {
			ui.Text(i18n.T("没有匹配的证据")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
			return
		}
		limit := len(result.Chunks)
		if limit > 5 {
			limit = 5
		}
		for _, chunk := range result.Chunks[:limit] {
			chunk := chunk
			ui.Column().Style(s.Gap(1), s.Padding(5, 7), s.Radius(8), s.Background(pal.T.Surface)).Children(func() {
				path := strings.TrimSpace(chunk.RelativePath)
				if path == "" {
					path = chunk.ID
				}
				ui.Textf("%s:%d-%d", path, chunk.StartLine, chunk.EndLine).
					Style(s.FontSize(10), s.TextColor(pal.T.TextMuted)).Selectable()
				ui.Text(Truncate(chunk.Text, 260)).Style(s.FontSize(10.5), s.TextColor(pal.T.Text), s.LineHeight(1.35))
			})
		}
	})
}

func (p *Panel) TextInput(pal kit.Palette, key, label, placeholder string, value *string) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		input := kit.StringInput(value)
		if placeholder != "" {
			input.Placeholder(placeholder)
		}
		input.Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border))
	})
}

func (p *Panel) SelectField(pal kit.Palette, key, label string, options []string, value *string) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		kit.StringSelect(value, options).Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T(label))
	})
}

func knowledgeFieldKey(draftKey, field string) string {
	return "knowledge:" + draftKey + ":" + field
}

// Dialogs renders Native delete/clear confirmations above the
// settings page. Neither action deletes the source directory.
func (p *Panel) Dialogs(h Host, pal kit.Palette) {
	if !h.SettingsOpen() && h.Page() != "library" {
		return
	}
	panel := p
	if panel.PendingDeleteOpen {
		p.DeleteDialog(h, pal)
	}
	if panel.PendingClearOpen {
		p.ClearDialog(h, pal)
	}
}

func (p *Panel) DeleteDialog(h Host, pal kit.Palette) {
	panel := p
	kit.Dialog("knowledge-delete", &panel.PendingDeleteOpen, p.CancelDelete, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(460)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconAlert).Style(s.FontSize(16), s.TextColor(pal.T.Danger))
				ui.Text(i18n.T("删除知识库？")).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
			})
			ui.Text(i18n.Tf("将删除「%s」的配置、索引和扫描计划。", panel.PendingDeleteName)).
				Style(s.FontSize(11.5), s.TextColor(pal.T.Text), s.LineHeight(1.4))
			if panel.PendingDeleteRoot != "" {
				ui.Text(i18n.T("知识源目录：")+panel.PendingDeleteRoot).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted)).Selectable()
			}
			ui.Text(i18n.T("知识源目录及其中的文件不会被删除。")).
				Style(s.FontSize(11.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				cancel := kit.PillButtonE(pal, "knowledge-delete-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消删除知识库"))
				cancel.OnClick(func() {
					p.CancelDelete()

					kit.Repaint()
				})
				confirm := kit.PillButtonE(pal, "knowledge-delete-confirm", i18n.T("确认删除"))
				confirm.Label(i18n.T("确认删除知识库"))
				confirm.Style(s.Background(pal.ErrorBg)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Danger))
				confirm.OnClick(func() {
					p.ConfirmDelete(h)

					kit.Repaint()
				})
			})
		})
	})
}

func (p *Panel) ClearDialog(h Host, pal kit.Palette) {
	panel := p
	kit.Dialog("knowledge-clear", &panel.PendingClearOpen, p.CancelClear, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(440)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconAlert).Style(s.FontSize(16), s.TextColor(pal.T.Warning))
				ui.Text(i18n.T("清除知识库索引？")).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
			})
			ui.Text(i18n.Tf("将清除「%s」的活动索引快照。", panel.PendingClearName)).
				Style(s.FontSize(11.5), s.TextColor(pal.T.Text), s.LineHeight(1.4))
			ui.Text(i18n.T("配置与知识源目录会保留；重新扫描前无法查询该知识库。")).
				Style(s.FontSize(11.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				cancel := kit.PillButtonE(pal, "knowledge-clear-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消清除知识库索引"))
				cancel.OnClick(func() {
					p.CancelClear()

					kit.Repaint()
				})
				confirm := kit.PillButtonE(pal, "knowledge-clear-confirm", i18n.T("确认清除"))
				confirm.Label(i18n.T("确认清除知识库索引"))
				confirm.Style(s.Background(pal.WarnBg)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Warning))
				confirm.OnClick(func() {
					p.ConfirmClear(h)

					kit.Repaint()
				})
			})
		})
	})
}
