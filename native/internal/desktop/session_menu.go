package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// This file owns the compact session/project action menus shared by the
// sidebar task tree, the history view, and the chat header. Every action is a
// projection of an ACP capability and reuses the canonical mutation path; the
// menu never keeps its own session or project state.

func (a *nativeApp) sessionMenu(p palette, session listedSession, scope string) {
	if session.SessionID == "" {
		return
	}
	key := "session-menu:" + scope + ":" + session.SessionID
	b := ui.ButtonBase().Key(key).Style(s.Width(22), s.Height(22), s.Radius(6), s.Justify(s.Center), s.Align(s.Center))
	b.Style(s.Hover(s.Background(p.Hover)))
	b.Children(func() {
		ui.Icon(iconMore).Style(s.FontSize(14), s.TextColor(p.T.TextMuted))
	})
	label := "会话操作"
	if scope == "header" {
		label = "当前会话操作"
	}
	b.Label(T(label)).Tooltip(T(label))
	b.PopoverMenuButton(func(m *ui.Menu) {
		a.buildSessionMenu(m, session)
	}, ui.PopoverMenuButtonOptions{Panel: kit.MenuPanelAttr()})
}

func (a *nativeApp) buildSessionMenu(m *ui.Menu, session listedSession) {
	prefix := "session:" + session.SessionID + ":"
	m.Style(s.MaxWidth(280))
	metaCapable := a.historySessionMetaCapable()
	if metaCapable {
		pinned := session.Meta.Pinned
		label := "置顶"
		if pinned {
			label = "取消置顶"
		}
		m.Item(T(label)).ID(prefix + "pin").OnClick(func() {
			a.toggleHistoryPin(session)

			a.repaint()
		})
	}
	m.Item(T("重命名…")).ID(prefix + "rename").OnClick(func() {
		a.openHistoryDialog(historyDialogRename, session.SessionID)

		a.repaint()
	})
	if a.sessionRunActive(session) {
		m.Item(T("停止运行")).ID(prefix + "cancel").OnClick(func() {
			a.cancelSessionRun(session.SessionID)

			a.repaint()
		})
	}

	if session.SessionID == a.currentSession && len(a.messages) > 0 {
		m.Separator()
		m.Item(T("复制完整转录")).ID(prefix + "copy-transcript").OnClick(func() {
			a.copyTranscript()

			a.repaint()
		})
		m.Item(T("导出转录…")).ID(prefix + "export-transcript").OnClick(func() {
			a.exportTranscript()

			a.repaint()
		})
	}

	if a.historyProjectsCapable() && metaCapable {
		m.Separator()
		projectID := sessionProjectID(session)
		m.Submenu(T("移动到项目"), func(sub *ui.Menu) {
			if len(a.projects) == 0 {
				sub.Item(T("尚未创建项目")).ID(prefix + "project:none").Disabled(true)
			}
			for _, project := range a.projects {
				project := project
				item := sub.Item(project.Name).ID(prefix + "project:" + project.ID).Radio(project.ID == projectID)
				item.OnClick(func() {
					a.runHistoryProjectAssignment(session, project.ID)

					a.repaint()
				})
			}
			if projectID != "" {
				sub.Separator()
				sub.Item(T("移出项目")).ID(prefix + "project:remove").OnClick(func() {
					a.runHistoryProjectAssignment(session, "")

					a.repaint()
				})
			}
		})
		m.Item(T("新建项目并移动…")).ID(prefix + "project:create").OnClick(func() {
			a.openProjectDialogForSession(projectDialogCreate, "", session.SessionID)

			a.repaint()
		})
	}

	m.Separator()
	busy := a.sessionRunActive(session)
	if a.historyWorkDirCapable() {
		item := m.Item(T("设置工作目录…")).ID(prefix + "workdir").Disabled(busy)
		item.OnClick(func() {
			if !busy {
				a.chooseHistoryWorkDir(session)
			}
			a.repaint()
		})
	}
	if a.historyForkCapable() {
		item := m.Item(T("Fork 会话")).ID(prefix + "fork").Disabled(busy)
		item.OnClick(func() {
			if !busy {
				a.forkHistorySession(session)
			}
			a.repaint()
		})
	}

	m.Separator()
	item := m.Item(T("删除会话…")).ID(prefix + "delete").Danger()
	if busy {
		item.Disabled(true)
	} else {
		item.OnClick(func() {
			a.openHistoryDialog(historyDialogDelete, session.SessionID)
			a.repaint()
		})
	}
}

// projectMenu is the compact project-row action menu. Creating a project is
// also available from the section header.
func (a *nativeApp) projectMenu(p palette, project projectView, scope string) {
	b := ui.ButtonBase().Key("project-menu:"+scope+":"+project.ID).Style(s.Width(22), s.Height(22), s.Radius(6), s.Justify(s.Center), s.Align(s.Center))
	b.Style(s.Hover(s.Background(p.Hover)))
	b.Children(func() {
		ui.Icon(iconMore).Style(s.FontSize(14), s.TextColor(p.T.TextMuted))
	})
	b.Label(T("项目操作")).Tooltip(T("项目操作"))
	b.PopoverMenuButton(func(m *ui.Menu) {
		m.Style(s.MaxWidth(220))
		m.Item(T("新建项目…")).ID("project:" + scope + ":" + project.ID + ":create").OnClick(func() {
			a.openProjectDialog(projectDialogCreate, "")

			a.repaint()
		})
		m.Item(T("重命名项目…")).ID("project:" + scope + ":" + project.ID + ":rename").OnClick(func() {
			a.openProjectDialog(projectDialogRename, project.ID)

			a.repaint()
		})
		m.Separator()
		m.Item(T("删除项目…")).ID("project:" + scope + ":" + project.ID + ":delete").Danger().OnClick(func() {
			a.openProjectDialog(projectDialogDelete, project.ID)

			a.repaint()
		})
	}, ui.PopoverMenuButtonOptions{Panel: kit.MenuPanelAttr()})
}

// sessionStatusDot draws the same per-session run vocabulary Desktop uses.
// The canonical lastRun projection decides the color; the client never turns a
// missing projection into a running state.
func sessionStatusDot(p palette, kind string) {
	color := p.T.TextMuted
	switch kind {
	case "working", "planning":
		color = p.T.Accent
	case "pending":
		color = p.T.Warning
	case "completed":
		color = p.T.Success
	case "failed", "incomplete":
		color = p.T.Danger
	case "cancelled":
		color = p.T.TextMuted
	}
	ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(color))
}
