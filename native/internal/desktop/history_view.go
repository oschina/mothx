package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// historyView is the task-library projection corresponding to Desktop's
// HistoryView. It renders paginated mothx/session/listAll rows, project/scope
// filters, and the additive session operations. Every row and action is a
// projection of Runtime-owned state; this view never reads a database or the
// workspace settings file.
func (a *nativeApp) historyView(p palette) {
	panel := &a.historyPanel
	right := float32(12)
	left := float32(18)
	ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.Background(p.T.Background)).Children(func() {
		ui.Row().Style(style.Height(52), style.Padding(0, right, 0, left), style.Align(style.Center), style.Gap(10), style.BorderColor(p.T.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			back := ui.Button(T("返回对话")).Key("history-back").Label(T("返回对话"))
			back.OnClick(func() {
				a.closeHistory()

				a.repaint()
			})
			ui.Column().Style(style.Gap(1), style.Grow(1)).Children(func() {
				ui.Text(T("会话历史")).Style(style.FontSize(14), style.FontWeight(650))
				ui.Text(T("全部会话、项目归属与最新运行状态")).Style(style.FontSize(10), style.TextColor(p.T.TextMuted))
			})
			refresh := ui.Button(T("刷新")).Key("history-refresh").Label(T("刷新会话历史"))
			refresh.Disabled(panel.Loading || panel.LoadingMore)
			refresh.OnClick(func() {
				if !panel.Loading && !panel.LoadingMore {
					a.refreshHistory()

				}

				a.repaint()
			})
		})
		ui.Column().Style(style.Grow(1), style.Padding(18, 24, 12, 24), style.Gap(10)).Children(func() {
			a.historyFilters(p)
			a.historySearchRow(p)
			if panel.Status != "" {
				ui.Text(T(panel.Status)).Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted), style.SingleLine(true))
			}
			if panel.Err != "" {
				a.historyErrorCard(p, panel.Err)
			}
			if panel.Loading && !panel.Loaded {
				ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
					ui.Icon(iconRefresh).Style(style.FontSize(13), style.TextColor(p.T.TextMuted))
					ui.Text(T("正在读取会话历史…")).Style(style.FontSize(12), style.TextColor(p.T.TextMuted))
				})
				return
			}
			ui.ScrollView().Style(style.Grow(1)).Children(func() {
				ui.Column().Style(style.Gap(0)).Children(func() {
					sessions := a.historyVisibleSessions()
					if len(sessions) == 0 {
						ui.Text(T(a.historyEmptyReason())).Style(style.FontSize(12), style.TextColor(p.T.TextMuted), style.Padding(12, 4))
						return
					}
					for _, session := range sessions {
						a.historyRow(p, session)
					}
					if panel.LoadingMore {
						ui.Row().Style(style.Align(style.Center), style.Gap(8), style.Padding(8, 4)).Children(func() {
							ui.Icon(iconRefresh).Style(style.FontSize(12), style.TextColor(p.T.TextMuted))
							ui.Text(T("正在加载更多…")).Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted))
						})
					} else if panel.NextCursor != "" {
						more := ui.Button(T("加载更多")).Key("history-more").Label(T("加载更多会话"))
						more.Disabled(panel.Loading)
						more.OnClick(func() {
							if !panel.Loading {
								a.loadMoreHistory()

							}

							a.repaint()
						})
					}
				})
			})
		})
	})
}

func (a *nativeApp) historyFilters(p palette) {
	panel := &a.historyPanel
	if !a.historyListCapable() && !a.historyProjectsCapable() {
		return
	}
	ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Wrap(true)).Children(func() {
		a.historyScopeChip(p, "all", "", "全部")
		a.historyScopeChip(p, "ungrouped", "", "未归类")
		for _, project := range a.projects {
			project := project
			label := project.Name
			if project.SessionCount != nil {
				label = fmt.Sprintf("%s (%d)", project.Name, *project.SessionCount)
			}
			a.historyScopeChip(p, "project", project.ID, label)
		}
		if a.historyProjectsCapable() {
			ui.Box().Style(style.Width(6))
			create := ui.Button(T("新建项目")).Key("history-project-create").Label(T("新建项目"))
			create.Disabled(panel.ProjectDialogBusy)
			create.OnClick(func() {
				if !panel.ProjectDialogBusy {
					a.openProjectDialog(projectDialogCreate, "")

				}

				a.repaint()
			})
			if panel.Scope == "project" && panel.ProjectID != "" {
				if project, ok := a.projectByID(panel.ProjectID); ok {
					a.projectMenu(p, project, "history")
				}
			}
		}
	})
}

func (a *nativeApp) historyScopeChip(p palette, scope, projectID, label string) {
	panel := &a.historyPanel
	active := panel.Scope == scope && panel.ProjectID == projectID
	key := "history-scope:" + scope
	if projectID != "" {
		key += ":" + projectID
	}
	b := ui.ButtonBase().Key(key).Style(style.Height(28), style.Padding(0, 11), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.BorderWidth(1), style.BorderColor(p.T.Border))
	if active {
		b.Style(style.Background(p.Active))
	} else {
		b.Style(style.Hover(style.Background(p.Hover)))
	}
	b.Children(func() {
		color := p.T.Text
		if active {
			color = p.T.Accent
		}
		ui.Text(T(label)).Style(style.FontSize(11), style.TextColor(color), style.SingleLine(true))
	})
	b.Label(T(label)).Tooltip(Tf("筛选 %s", T(label)))
	b.OnClick(func() {
		a.setHistoryScope(scope, projectID)

		a.repaint()
	})
}

func (a *nativeApp) historySearchRow(p palette) {
	panel := &a.historyPanel
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		input := kit.StringInput(&a.historyQuery).Placeholder(T("搜索会话标题、工作区、供应商或模型")).Key("history-query").
			Style(style.FontSize(12), style.Height(34), style.Padding(0, 9), style.Background(p.Chip), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border)).
			Label(T("搜索会话"))
		input.Disabled(panel.Loading)
		search := ui.Button(T("搜索")).Key("history-search").Label(T("搜索会话"))
		search.Disabled(panel.Loading)
		search.OnClick(func() {
			if !panel.Loading {
				a.applyHistoryQuery()

			}

			a.repaint()
		})
		clear := ui.Button(T("清空")).Key("history-search-clear").Label(T("清空会话搜索"))
		clear.Disabled(panel.Loading || (a.historyQuery == "" && panel.AppliedQuery == ""))
		clear.OnClick(func() {
			if !panel.Loading {
				a.clearHistoryQuery()

			}

			a.repaint()
		})
		if panel.AppliedQuery != "" {
			badge(p, "筛选："+panel.AppliedQuery)
		}
	})
}

func (a *nativeApp) historyRow(p palette, s listedSession) {
	// Each MyGo TextHighlight belongs to exactly one element, so the title and
	// meta line get their own mark instead of sharing one match counter.
	titleHL := a.historyTextHighlight()
	metaHL := a.historyTextHighlight()
	ui.Row().Style(style.Align(style.Center), style.Gap(8), style.Padding(8, 10), style.Radius(10), style.Margin(0, 0, 6, 0), style.Background(p.T.Background), style.BorderWidth(1), style.BorderColor(p.T.Border)).Children(func() {
		main := ui.ButtonBase().Key("history:"+s.SessionID).Style(style.Grow(1), style.Padding(2, 4), style.Align(style.Center), style.Gap(10))
		main.Style(style.Hover(style.Background(p.Hover)))
		main.Children(func() {
			ui.Icon(iconChat).Style(style.FontSize(15), style.TextColor(p.T.Accent))
			ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
				title := sessionDisplayTitle(s.Title)
				if title == "" {
					title = T("未命名会话")
				}
				ui.Row().Style(style.Align(style.Center), style.Gap(5)).Children(func() {
					ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.SingleLine(true)).HighlightText(titleHL)
					if s.Meta.Pinned {
						ui.Icon(iconPin).Style(style.FontSize(11), style.TextColor(p.T.Accent))
					}
					if projectID := sessionProjectID(s); projectID != "" {
						badge(p, a.projectName(projectID))
					}
					if status := a.worktreeStatusLabel(s.Cwd); status != "" {
						badge(p, "工作树："+status)
					}
				})
				meta := strings.Join([]string{s.Cwd, strings.Trim(strings.Join([]string{s.Provider, s.Model}, " / "), " / "), relativeTime(s.UpdatedAt)}, " · ")
				ui.Text(meta).Style(style.FontSize(10), style.TextColor(p.T.TextMuted), style.SingleLine(true)).HighlightText(metaHL)
			})
			statusPill(p, historySessionStatus(s))
		})
		main.Label(Tf("打开会话 %s", sessionDisplayTitle(s.Title)))
		main.OnClick(func() {
			a.closeHistory()
			a.selectSession(s)

			a.repaint()
		})
		a.sessionMenu(p, s, "history")
	})
}

func (a *nativeApp) historyErrorCard(p palette, message string) {
	ui.Column().Style(style.Padding(10), style.Radius(9), style.Background(p.ErrorBg), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 107, 107, 0.28)), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Icon(iconAlert).Style(style.FontSize(14), style.TextColor(p.T.Danger))
			ui.Text(T(message)).Style(style.FontSize(11), style.TextColor(p.T.TextMuted), style.Grow(1)).Selectable()
			retry := ui.Button(T("重试")).Key("history-retry").Label(T("重试加载会话历史"))
			retry.OnClick(func() {
				a.refreshHistory()

				a.repaint()
			})
		})
	})
}

// --- dialogs ----------------------------------------------------------------

func (a *nativeApp) historyDialogs(p palette) {
	panel := &a.historyPanel
	if panel.DialogOpen {
		switch panel.DialogKind {
		case historyDialogRename, historyDialogProject:
			a.historyEditDialog(p)
		case historyDialogDelete:
			a.historyDeleteDialog(p)
		}
	}
	if panel.ProjectDialogOpen {
		a.historyProjectDialog(p)
	}
}

func (a *nativeApp) historyEditDialog(p palette) {
	panel := &a.historyPanel
	title := "重命名会话"
	desc := "新标题会写入 Runtime 拥有的会话标题记录。"
	if panel.DialogKind == historyDialogProject {
		title = "项目归属"
		desc = "会话归属由 mothx/session/setMeta 持久化；选择“不归属项目”会清除归属。"
	}
	kit.Dialog("history-edit", &panel.DialogOpen, a.closeHistoryDialog, func(backdrop, dialog ui.Element) {
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.55)))
		dialog.Style(style.Width(460)).Style(style.Padding(18)).Style(style.Radius(14)).Style(style.Background(p.T.Background)).Style(style.BorderWidth(1), style.BorderColor(p.T.Border)).Style(style.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Icon(iconList).Style(style.FontSize(16), style.TextColor(p.T.Accent))
				ui.Text(T(title)).Style(style.FontSize(14), style.FontWeight(650), style.TextColor(p.T.Text), style.Grow(1))
			})
			ui.Text(T(desc)).Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted), style.LineHeight(1.4))
			if panel.DialogKind == historyDialogRename {
				kit.StringInput(&panel.DialogValue).
					Placeholder(T("会话标题")).Key("history-dialog-title").Style(style.FontSize(12), style.Height(34), style.Padding(0, 9), style.Background(p.Chip), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border)).
					Label(T("会话标题"))
			} else {
				a.historyProjectChoices(p)
			}
			if panel.DialogErr != "" {
				ui.Text(T(panel.DialogErr)).Style(style.FontSize(10.5), style.TextColor(p.T.Danger)).Selectable()
			}
			ui.Row().Style(style.Align(style.Center), style.Justify(style.End), style.Gap(8)).Children(func() {
				cancel := ui.Button(T("取消")).Key("history-dialog-cancel").Label(T("取消"))
				cancel.Disabled(panel.DialogBusy)
				cancel.OnClick(func() {
					if !panel.DialogBusy {
						a.closeHistoryDialog()

					}

					a.repaint()
				})
				confirm := ui.PrimaryButton(T("保存")).Key("history-dialog-confirm").Label(T("保存"))
				confirm.Disabled(panel.DialogBusy)
				confirm.OnClick(func() {
					if !panel.DialogBusy {
						a.confirmHistoryDialog()

					}

					a.repaint()
				})
			})
		})
	})
}

func (a *nativeApp) historyProjectChoices(p palette) {
	ui.Column().Style(style.Gap(4)).Children(func() {
		a.historyProjectChoice(p, "", "不归属项目")
		for _, project := range a.projects {
			a.historyProjectChoice(p, project.ID, project.Name)
		}
		if len(a.projects) == 0 {
			ui.Text(T("尚未创建项目；可先在筛选栏新建项目。")).
				Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted))
		}
	})
}

func (a *nativeApp) historyProjectChoice(p palette, id, label string) {
	panel := &a.historyPanel
	active := panel.DialogValue == id
	b := ui.ButtonBase().Key("history-project-choice:"+id).Style(style.Height(30), style.Padding(6, 10), style.Radius(8), style.Align(style.Center), style.Gap(8), style.BorderWidth(1), style.BorderColor(p.T.Border))
	if active {
		b.Style(style.Background(p.Active))
	} else {
		b.Style(style.Hover(style.Background(p.Hover)))
	}
	b.Children(func() {
		color := p.T.Text
		if active {
			color = p.T.Accent
		}
		ui.Icon(iconList).Style(style.FontSize(13), style.TextColor(color))
		ui.Text(T(label)).Style(style.FontSize(11.5), style.TextColor(color), style.Grow(1))
	})
	b.Label(label)
	b.OnClick(func() {
		panel.DialogValue = id

		a.repaint()
	})
}

func (a *nativeApp) historyDeleteDialog(p palette) {
	panel := &a.historyPanel
	kit.Dialog("history-delete", &panel.DialogOpen, a.closeHistoryDialog, func(backdrop, dialog ui.Element) {
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.55)))
		dialog.Style(style.Width(440)).Style(style.Padding(18)).Style(style.Radius(14)).Style(style.Background(p.T.Background)).Style(style.BorderWidth(1), style.BorderColor(p.T.Border)).Style(style.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Icon(iconAlert).Style(style.FontSize(16), style.TextColor(p.T.Danger))
				ui.Text(T("删除会话？")).Style(style.FontSize(14), style.FontWeight(650), style.TextColor(p.T.Text), style.Grow(1))
			})
			name := strings.TrimSpace(panel.DialogTitle)
			if name == "" {
				name = panel.DialogSession
			}
			ui.Text(Tf("将从 Runtime 的会话库删除 %q 及其运行记录。", name)).
				Style(style.FontSize(11.5), style.TextColor(p.T.TextMuted)).Selectable()
			ui.Text(T("该操作不可恢复；正在运行的会话必须先停止。")).
				Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted), style.LineHeight(1.4))
			if panel.DialogErr != "" {
				ui.Text(T(panel.DialogErr)).Style(style.FontSize(10.5), style.TextColor(p.T.Danger)).Selectable()
			}
			ui.Row().Style(style.Align(style.Center), style.Justify(style.End), style.Gap(8)).Children(func() {
				cancel := ui.Button(T("取消")).Key("history-delete-cancel").Label(T("取消删除会话"))
				cancel.Disabled(panel.DialogBusy)
				cancel.OnClick(func() {
					if !panel.DialogBusy {
						a.closeHistoryDialog()

					}

					a.repaint()
				})
				confirm := ui.Button(T("确认删除")).Key("history-delete-confirm").Label(T("确认删除会话"))
				confirm.Style(style.Background(p.ErrorBg)).Style(style.BorderWidth(1), style.BorderColor(p.T.Danger))
				confirm.Disabled(panel.DialogBusy)
				confirm.OnClick(func() {
					if !panel.DialogBusy {
						a.confirmHistoryDialog()

					}

					a.repaint()
				})
			})
		})
	})
}

func (a *nativeApp) historyProjectDialog(p palette) {
	panel := &a.historyPanel
	title := "新建项目"
	deleteMode := panel.ProjectDialogKind == projectDialogDelete
	if panel.ProjectDialogKind == projectDialogRename {
		title = "重命名项目"
	} else if deleteMode {
		title = "删除项目"
	}
	kit.Dialog("history-project", &panel.ProjectDialogOpen, a.closeProjectDialog, func(backdrop, dialog ui.Element) {
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.55)))
		dialog.Style(style.Width(440)).Style(style.Padding(18)).Style(style.Radius(14)).Style(style.Background(p.T.Background)).Style(style.BorderWidth(1), style.BorderColor(p.T.Border)).Style(style.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Icon(iconList).Style(style.FontSize(16), style.TextColor(p.T.Accent))
				ui.Text(T(title)).Style(style.FontSize(14), style.FontWeight(650), style.TextColor(p.T.Text), style.Grow(1))
			})
			if deleteMode {
				ui.Text(Tf("删除项目「%s」？会话本身会保留，但会清除其项目归属。", panel.ProjectDialogName)).
					Style(style.FontSize(11.5), style.TextColor(p.T.TextMuted), style.LineHeight(1.45))
			} else {
				ui.Text(T("项目只是会话分组元数据，由 Runtime 持久化；它不改变工作区授权。")).
					Style(style.FontSize(10.5), style.TextColor(p.T.TextMuted), style.LineHeight(1.4))
				kit.StringInput(&panel.ProjectDialogName).
					Placeholder(T("项目名称")).Key("history-project-name").Style(style.FontSize(12), style.Height(34), style.Padding(0, 9), style.Background(p.Chip), style.Radius(8), style.BorderWidth(1), style.BorderColor(p.T.Border)).
					Label(T("项目名称"))
			}
			if panel.ProjectDialogErr != "" {
				ui.Text(T(panel.ProjectDialogErr)).Style(style.FontSize(10.5), style.TextColor(p.T.Danger)).Selectable()
			}
			ui.Row().Style(style.Align(style.Center), style.Justify(style.End), style.Gap(8)).Children(func() {
				cancel := ui.Button(T("取消")).Key("history-project-cancel").Label(T("取消项目操作"))
				cancel.Disabled(panel.ProjectDialogBusy)
				cancel.OnClick(func() {
					if !panel.ProjectDialogBusy {
						a.closeProjectDialog()

					}

					a.repaint()
				})
				label := "保存"
				if deleteMode {
					label = "确认删除"
				}
				confirm := ui.Button(T(label)).Key("history-project-confirm").Label(T(label))
				if deleteMode {
					confirm.Style(style.Background(p.ErrorBg)).Style(style.BorderWidth(1), style.BorderColor(p.T.Danger))
				}
				confirm.Disabled(panel.ProjectDialogBusy)
				confirm.OnClick(func() {
					if !panel.ProjectDialogBusy {
						a.confirmProjectDialog()

					}

					a.repaint()
				})
			})
		})
	})
}

// executionStatusLabel projects Runtime's cross-process execution state with
// the same wording WebUI uses, so a row can say that another process owns the
// run instead of the ambiguous "running".
func executionStatusLabel(exec *executionState) string {
	if exec == nil {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(exec.State)) {
	case "reserved":
		return "Session 正被占用"
	case "local":
		return "正在此进程执行"
	case "external":
		return "正在另一进程执行"
	case "detached_remote":
		return "远端任务仍在执行"
	case "orphaned":
		return "正在恢复遗留执行"
	case "recovery_failed":
		return "遗留执行恢复失败"
	case "inconsistent":
		return "正在确认执行状态"
	case "unknown":
		return "无法确认执行状态"
	}
	return ""
}

func historySessionStatus(s listedSession) string {
	// The Runtime execution snapshot is authoritative for ownership, while
	// lastRun remains the durable fallback for older servers and idle rows.
	if label := executionStatusLabel(s.Meta.Execution); label != "" {
		return label
	}
	if s.Meta.LastRun != nil {
		if s.Meta.LastRun.Active {
			return "运行中"
		}
		switch s.Meta.LastRun.Status {
		case "completed":
			return "已完成"
		case "failed", "expired", "timed_out":
			return "失败"
		case "incomplete":
			return "未完成"
		case "cancelled", "canceled":
			return "已取消"
		case "waiting_for_approval", "waiting_for_question", "pending":
			return "等待输入"
		}
	}
	return "空闲"
}
