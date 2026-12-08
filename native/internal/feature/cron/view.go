package cron

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// View renders the Native equivalent of the Desktop CronPanel in
// the Settings View. It is capability-gated by manageCron and only calls
// mothx/manage/cron/list, create, update, remove, and run; schedules and run
// state remain Runtime-owned and this panel never starts a local scheduler.
func (p *Panel) View(h Host, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(pal, "定时任务", "当前运行时未公开定时任务管理能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageCron；当前版本不会显示或调用占位表单。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}

	if p.Loading && !p.Loaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取定时任务…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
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
		ui.Text(i18n.T("正在刷新定时任务…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	desc := "调度随 Native/ACP 在线生效；任务持久化在共享 Cron 存储，由 Runtime 执行。"
	kit.SettingsCard(pal, "定时任务", desc, func() {
		ui.Column().Style(s.Gap(9)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Icon(icons.IconClock).Style(s.FontSize(15), s.TextColor(pal.T.Accent))
				if p.Enabled {
					if p.Running {
						kit.Badge(pal, "调度器运行中")
					} else {
						kit.Badge(pal, "调度器已停止")
					}
				} else {
					kit.Badge(pal, "调度器未启用")
				}
				kit.Badge(pal, i18n.Tf("%d 个任务", len(p.Jobs)))
				ui.Text(i18n.T("由 ACP 调度器执行")).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted), s.Grow(1))
				refresh := kit.PillButtonE(pal, "cron-refresh", i18n.T("刷新"))
				refresh.Label(i18n.T("刷新定时任务列表"))
				refresh.Disabled(p.Loading || p.Busy())
				refresh.OnClick(func() {
					if !p.Loading && !p.Busy() {
						p.StartRefresh(h)

					}

					kit.Repaint()
				})
				add := kit.DarkButtonE(pal, "cron-add", i18n.T("新建任务"))
				add.Label(i18n.T("新建定时任务")).Tooltip(i18n.T("打开原生定时任务编辑对话框"))
				add.Disabled(p.Loading || p.Busy())
				add.OnClick(func() {
					if !p.Loading && !p.Busy() {
						p.OpenNewDraft()

					}

					kit.Repaint()
				})
			})
			if len(p.Jobs) == 0 {
				ui.Column().Style(s.Padding(14), s.Radius(9), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(4)).Children(func() {
					ui.Text(i18n.T("还没有定时任务")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text))
					ui.Text(i18n.T("新建任务后，Native 会通过 ACP 管理共享 Cron 调度器。")).
						Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
				})
			} else {
				ui.Column().Children(func() {
					for index := range p.Jobs {
						index := index
						if index > 0 {
							kit.Rule(pal)
						}
						p.JobRow(h, pal, index)
					}
				})
			}
		})
	})
}

func (p *Panel) ErrCard(h Host, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("定时任务管理不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.Capable(h) {
			kit.PillButtonE(pal, "cron-retry", i18n.T("重试")).Label(i18n.T("重试加载定时任务")).OnClick(func() {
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
		} else if p.Saving || p.Deleting || p.RunningJobID != "" || p.TogglingID != "" {
			kit.StatusPill(pal, "running")
		}
		ui.Text(i18n.T(p.Status)).Style(s.FontSize(11), s.TextColor(color), s.Grow(1))
	})
}

func (p *Panel) JobRow(h Host, pal kit.Palette, index int) {
	if index < 0 || index >= len(p.Jobs) {
		return
	}
	job := p.Jobs[index]
	busy := p.Loading || p.Busy()
	// 平铺为列表行：不再逐条嵌套小卡片，分隔由外层虚线发丝承担。
	container := ui.Column().Key("cron-job:"+job.ID).Style(s.Padding(10, 14), s.Gap(7))
	container.Style(s.Hover(s.Background(pal.Hover.Alpha(0.55))))
	container.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			color := pal.T.TextMuted
			if job.Enabled {
				color = pal.T.Accent
			}
			ui.Icon(icons.IconClock).Style(s.FontSize(15), s.TextColor(color))
			ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Text(JobDisplayName(job)).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Text), s.SingleLine(true))
					if mode := strings.TrimSpace(job.Mode); mode != "" {
						kit.Badge(pal, mode)
					}
					if job.OneShot || strings.TrimSpace(job.Schedule) == "" || strings.EqualFold(strings.TrimSpace(job.Schedule), "@once") {
						kit.Badge(pal, "单次")
					}
					if job.Enabled {
						kit.Badge(pal, "已启用")
					} else {
						kit.Badge(pal, "已暂停")
					}
				})
				ui.Text(JobMeta(job)).Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted)).Selectable()
				if prompt := strings.TrimSpace(job.Prompt); prompt != "" {
					ui.Text(kit.TruncateOneLine(prompt, 180)).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
				}
				if lastError := strings.TrimSpace(job.LastError); lastError != "" {
					ui.Text(i18n.T("最近错误：")+lastError).Style(s.FontSize(9.5), s.TextColor(pal.T.Danger), s.SingleLine(true)).Selectable()
				}
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(6)).Children(func() {
			run := kit.PillButtonE(pal, fmt.Sprintf("cron-run:%d", index), i18n.T("立即运行"))
			run.Label(i18n.T("立即运行定时任务 ") + JobDisplayName(job))
			run.Disabled(busy)
			run.OnClick(func() {
				if !busy {
					p.Run(h, index)

				}

				kit.Repaint()
			})
			toggleLabel := "暂停"
			if !job.Enabled {
				toggleLabel = "恢复"
			}
			toggle := kit.PillButtonE(pal, fmt.Sprintf("cron-toggle:%d", index), i18n.T(toggleLabel))
			if job.Enabled {
				toggle.Label(i18n.T("暂停定时任务 ") + JobDisplayName(job))
			} else {
				toggle.Label(i18n.T("恢复定时任务 ") + JobDisplayName(job))
			}
			toggle.Disabled(busy)
			toggle.OnClick(func() {
				if !busy {
					p.Toggle(h, index)

				}

				kit.Repaint()
			})
			edit := kit.PillButtonE(pal, fmt.Sprintf("cron-edit:%d", index), i18n.T("编辑"))
			edit.Label(i18n.T("编辑定时任务 ") + JobDisplayName(job))
			edit.Disabled(busy)
			edit.OnClick(func() {
				if !busy {
					p.OpenEditDraft(index)

				}

				kit.Repaint()
			})
			remove := kit.PillButtonE(pal, fmt.Sprintf("cron-delete:%d", index), i18n.T("删除"))
			remove.Label(i18n.T("删除定时任务 ") + JobDisplayName(job))
			remove.Style(s.Background(pal.ErrorBg)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Danger))
			remove.Disabled(busy)
			remove.OnClick(func() {
				if !busy {
					p.RequestDelete(index)

				}

				kit.Repaint()
			})
		})
	})
}

// Dialogs renders the Native create/edit and delete confirmation
// dialogs above the settings page. Neither is a browser or OS prompt.
func (p *Panel) Dialogs(h Host, pal kit.Palette) {
	if (!h.SettingsOpen() && h.Page() != "automation") || !p.Capable(h) {
		return
	}
	if p.PendingDelete {
		p.deleteDialog(h, pal)
	}
	if p.EditorOpen {
		p.editorDialog(h, pal)
	}
}

func (p *Panel) deleteDialog(h Host, pal kit.Palette) {
	kit.Dialog("cron-delete", &p.PendingDelete, p.CancelDelete, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(430)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconAlert).Style(s.FontSize(16), s.TextColor(pal.T.Danger))
				ui.Text(i18n.T("删除定时任务？")).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
			})
			name := strings.TrimSpace(p.PendingDeleteID)
			if job, ok := p.JobByID(name); ok {
				name = JobDisplayName(job)
			}
			if name == "" {
				name = "该任务"
			}
			ui.Text(i18n.Tf("将从共享 Cron 存储中删除 %q。该操作不会删除历史会话或运行记录。", name)).
				Style(s.FontSize(11.5), s.TextColor(pal.T.TextMuted)).Selectable()
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				cancel := kit.PillButtonE(pal, "cron-delete-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消删除定时任务"))
				cancel.OnClick(func() {
					p.CancelDelete()

					kit.Repaint()
				})
				confirm := kit.PillButtonE(pal, "cron-delete-confirm", i18n.T("确认删除"))
				confirm.Label(i18n.T("确认删除定时任务"))
				confirm.Style(s.Background(pal.ErrorBg)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Danger))
				confirm.Disabled(p.Deleting || strings.TrimSpace(p.PendingDeleteID) == "")
				confirm.OnClick(func() {
					if !p.Deleting {
						p.ConfirmDelete(h)

					}

					kit.Repaint()
				})
			})
		})
	})
}

func (p *Panel) editorDialog(h Host, pal kit.Palette) {
	title := "新建定时任务"
	if strings.TrimSpace(p.EditingID) != "" {
		title = "编辑定时任务"
	}
	kit.Dialog("cron-editor", &p.EditorOpen, p.CloseEditor, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(580)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconClock).Style(s.FontSize(16), s.TextColor(pal.T.Accent))
				ui.Text(i18n.T(title)).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
			})
			ui.Text(i18n.T("通过 mothx/manage/cron/create 或 update 保存；调度表达式由共享 Cron 校验。")).
				Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
			ui.ScrollView().Style(s.Height(380)).Children(func() {
				ui.Column().Style(s.Gap(10)).Children(func() {
					p.labeledInput(pal, "cron-name", "名称", &p.Draft.Name)
					p.labeledInput(pal, "cron-schedule", "Cron 表达式", &p.Draft.Schedule)
					ui.Text(i18n.T("示例：@once、@every 30m、@hourly、@daily、@weekly、@monthly 或 5 段 cron。")).
						Style(s.FontSize(9.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
					ui.Column().Style(s.Gap(3)).Children(func() {
						ui.Text(i18n.T("模式")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
						kit.StringSelect(&p.Draft.Mode, Modes).Key("cron-mode").
							Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).
							Label(i18n.T("定时任务模式"))
					})
					kit.BoolCheckbox(&p.Draft.Enabled, i18n.T("启用任务")).Style(s.FontSize(11.5))
					ui.Column().Style(s.Gap(3)).Children(func() {
						ui.Text(i18n.T("任务提示词")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
						kit.StringArea(&p.Draft.Prompt).
							Lines(4, 8).
							Placeholder(i18n.T("描述每次调度时 Agent 需要完成的任务…")).Key("cron-prompt").
							Style(s.FontSize(12), s.LineHeight(1.45), s.Padding(6, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).
							Label(i18n.T("任务提示词"))
					})
				})
			})
			if p.DialogErr != "" {
				ui.Text(i18n.T(p.DialogErr)).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger)).Selectable()
			}
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				cancel := kit.PillButtonE(pal, "cron-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消编辑定时任务"))
				cancel.OnClick(func() {
					p.CloseEditor()

					kit.Repaint()
				})
				save := kit.DarkButtonE(pal, "cron-save", i18n.T("保存"))
				save.Label(i18n.T("保存定时任务"))
				save.Disabled(p.Saving)
				save.OnClick(func() {
					if !p.Saving {
						p.Save(h)

					}

					kit.Repaint()
				})
			})
		})
	})
}

func (p *Panel) labeledInput(pal kit.Palette, key, label string, value *string) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		kit.StringInput(value).Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T(label))
	})
}
