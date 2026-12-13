package desktop

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// worktreeDialog projects the shared worktree manager. It is a chat-header
// popover in Desktop; Native renders the same read/write surface as a modal so
// creation, readiness, reset, and removal stay explicit.
func (a *nativeApp) worktreeDialog(p palette) {
	if !a.worktreeCapable() || !a.worktree.Open {
		return
	}
	panel := &a.worktree
	kit.Dialog("worktree", &panel.Open, a.closeWorktreePanel, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(680)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(p.T.Background)).Style(s.BorderWidth(1), s.BorderColor(p.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconBranch).Style(s.FontSize(16), s.TextColor(p.T.Accent))
				ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Text(T("隔离工作树")).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(p.T.Text))
						badge(p, worktreeSummary(len(panel.Worktrees)))
						if panel.Creating {
							statusPill(p, "running")
						}
					})
					ui.Text(panel.BaseCwd).Style(s.FontSize(10), s.TextColor(p.T.TextMuted), s.SingleLine(true)).Selectable()
				})
				refresh := ui.Button(T("刷新")).Key("worktree-refresh").Label(T("刷新工作树"))
				refresh.Disabled(panel.Loading || panel.Creating)
				refresh.OnClick(func() {
					if !panel.Loading && !panel.Creating {
						a.loadWorktrees()

					}

					a.repaint()
				})
				closeBtn := ui.Button(T("关闭")).Key("worktree-close").Label(T("关闭工作树面板"))
				closeBtn.OnClick(func() {
					a.closeWorktreePanel()

					a.repaint()
				})
			})

			ui.Text(T("创建、删除与重置由共享 Runtime 执行 git 操作与目录授权；Native 只提交目录和可选名称。")).
				Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.LineHeight(1.4))

			if panel.Status != "" {
				ui.Text(T(panel.Status)).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.SingleLine(true))
			}
			if panel.Err != "" {
				ui.Column().Style(s.Padding(10), s.Radius(9), s.Background(p.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28))).Children(func() {
					ui.Text(T(panel.Err)).Style(s.FontSize(11), s.TextColor(p.T.Danger)).Selectable()
				})
			}

			a.worktreeCreateRow(p)

			ui.Box().Style(s.Height(1), s.Background(p.T.Border))
			ui.ScrollView().Style(s.Height(260)).Children(func() {
				ui.Column().Style(s.Gap(8)).Children(func() {
					if panel.Loading && !panel.Loaded {
						ui.Text(T("正在读取工作树…")).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
						return
					}
					if len(panel.Worktrees) == 0 {
						ui.Text(worktreeSummary(0)).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
						return
					}
					for _, tree := range panel.Worktrees {
						a.worktreeRow(p, tree)
					}
				})
			})
		})
	})
	if panel.ConfirmOpen {
		a.worktreeConfirmDialog(p)
	}
}

func (a *nativeApp) worktreeCreateRow(p palette) {
	panel := &a.worktree
	busy := panel.Creating || panel.Loading
	ui.Row().Style(s.Align(s.End), s.Gap(10)).Children(func() {
		ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
			ui.Text(T("新工作树名称（可选）")).Style(s.FontSize(10), s.TextColor(p.T.TextMuted))
			input := kit.StringInput(&panel.DraftName).
				Placeholder(T("留空由 Runtime 命名")).Key("worktree-name").Style(s.FontSize(11.5), s.Height(32), s.Padding(0, 8), s.Background(p.T.Background), s.Radius(8), s.BorderWidth(1), s.BorderColor(p.T.Border)).Label(T("新工作树名称"))
			input.Disabled(busy)
		})
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text(T("创建后")).Style(s.FontSize(10), s.TextColor(p.T.TextMuted))
			kit.BoolCheckbox(&panel.OpenInNewChat, T("在新会话打开")).Key("worktree-open-new-chat").Style(s.FontSize(10.5))
		})
		create := ui.PrimaryButton(T("创建工作树")).Key("worktree-create")
		create.Label(T("创建隔离工作树"))
		create.Disabled(busy)
		create.OnClick(func() {
			if !busy {
				a.createWorktree()

			}

			a.repaint()
		})
	})
}

func (a *nativeApp) worktreeRow(p palette, tree worktreeView) {
	panel := &a.worktree
	ui.Column().Style(s.Padding(9, 10), s.Radius(9), s.Background(p.T.Background), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(iconBranch).Style(s.FontSize(14), s.TextColor(p.T.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Text(worktreeDisplayName(tree)).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(p.T.Text), s.SingleLine(true))
					badge(p, worktreeStatusLabel(tree.Status))
					if tree.External {
						badge(p, "外部")
					}
					if branch := strings.TrimSpace(tree.Branch); branch != "" {
						badge(p, branch)
					}
				})
				ui.Text(tree.Directory).Style(s.FontSize(10), s.TextColor(p.T.TextMuted), s.SingleLine(true)).Selectable()
				if tree.Error != "" {
					ui.Text(T(tree.Error)).Style(s.FontSize(10), s.TextColor(p.T.Danger), s.SingleLine(true))
				}
			})
			if panel.BusyDirectory == tree.Directory {
				statusPill(p, "running")
			}
			if !tree.External {
				open := ui.Button(T("打开会话")).Key("worktree-use:" + tree.Directory).Label(T("在此工作树新建会话"))
				open.Disabled(a.running || a.loadingSession != "" || !worktreeReady(tree))
				open.OnClick(func() {
					if !a.running && a.loadingSession == "" && worktreeReady(tree) {
						a.closeWorktreePanel()
						a.newChatIn(tree.Directory)

					}

					a.repaint()
				})
				if a.worktreeResetCapable() {
					reset := ui.Button(T("重置")).Key("worktree-reset:" + tree.Directory).Label(T("重置工作树"))
					reset.Disabled(panel.ConfirmBusy || panel.Creating)
					reset.OnClick(func() {
						if !panel.ConfirmBusy && !panel.Creating {
							a.askResetWorktree(tree)

						}

						a.repaint()
					})
				}
				remove := ui.Button(T("移除")).Key("worktree-remove:" + tree.Directory).Label(T("移除工作树"))
				remove.Style(s.Background(p.ErrorBg)).Style(s.BorderWidth(1), s.BorderColor(p.T.Danger))
				remove.Disabled(panel.ConfirmBusy || panel.Creating)
				remove.OnClick(func() {
					if !panel.ConfirmBusy && !panel.Creating {
						a.askRemoveWorktree(tree)

					}

					a.repaint()
				})
			}
		})
	})
}

func (a *nativeApp) worktreeConfirmDialog(p palette) {
	panel := &a.worktree
	title := T("移除工作树？")
	desc := T("将删除该工作树的整个目录（含未提交的改动和未跟踪文件）并删除对应分支；正在运行的会话需要 Runtime 允许后才会被强制停止。")
	label := T("确认移除")
	if panel.ConfirmKind == worktreeConfirmReset {
		title = T("重置工作树？")
		desc = T("将把工作树硬重置到默认分支并清理未跟踪文件；未提交的改动和未跟踪文件会被删除。")
		label = T("确认重置工作树")
	}
	kit.Dialog("worktree-confirm", &panel.ConfirmOpen, a.closeWorktreeConfirm, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(460)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(p.T.Background)).Style(s.BorderWidth(1), s.BorderColor(p.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconAlert).Style(s.FontSize(16), s.TextColor(p.T.Danger))
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(p.T.Text), s.Grow(1))
			})
			ui.Text(worktreeDisplayName(panel.ConfirmTree)+" · "+panel.ConfirmTree.Directory).
				Style(s.FontSize(11), s.TextColor(p.T.TextMuted), s.LineHeight(1.4)).Selectable()
			ui.Text(desc).Style(s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.LineHeight(1.4))
			if panel.ConfirmErr != "" {
				ui.Text(T(panel.ConfirmErr)).Style(s.FontSize(10.5), s.TextColor(p.T.Danger)).Selectable()
			}
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				cancel := ui.Button(T("取消")).Key("worktree-confirm-cancel").Label(T("取消工作树操作"))
				cancel.Disabled(panel.ConfirmBusy)
				cancel.OnClick(func() {
					if !panel.ConfirmBusy {
						a.closeWorktreeConfirm()

					}

					a.repaint()
				})
				confirm := ui.Button(label).Key("worktree-confirm-ok").Label(label)
				confirm.Style(s.Background(p.ErrorBg)).Style(s.BorderWidth(1), s.BorderColor(p.T.Danger))
				confirm.Disabled(panel.ConfirmBusy)
				confirm.OnClick(func() {
					if !panel.ConfirmBusy {
						a.confirmWorktreeAction()

					}

					a.repaint()
				})
			})
		})
	})
}
