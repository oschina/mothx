package mcp

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/icons"
	"github.com/oschina/mothx/native/internal/kit"
)

// View renders the native MCP server manager inside the Settings
// View. It is capability-gated by manageMcp and only calls
// mothx/manage/mcp/list and mothx/manage/mcp/set; the panel never reads
// mcp.json directly.
func (p *Panel) View(h Host, pal kit.Palette) {
	if !p.Capable(h) {
		kit.SettingsCard(pal, "MCP", "当前运行时未公开 MCP 管理能力。", func() {
			ui.Text(i18n.T("需要 ACP 能力 manageMcp；当前版本不会显示或调用占位表单。")).
				Style(s.FontSize(11), s.TextColor(pal.T.TextMuted), s.LineHeight(1.45))
		})
		return
	}

	if p.Loading && !p.Loaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconRefresh).Style(s.FontSize(13), s.TextColor(pal.T.TextMuted))
			ui.Text(i18n.T("正在读取 MCP 服务器配置…")).Style(s.FontSize(12), s.TextColor(pal.T.TextMuted))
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
		ui.Text(i18n.T("正在刷新 MCP 服务器配置…")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
	}

	kit.SettingsCard(pal, "MCP 作用域", "全局配置写入 mcp.json；项目配置属于当前会话的工作目录，由 Runtime 校验目录授权。", func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			p.ScopeButton(h, pal, ScopeGlobal, "全局")
			p.ScopeButton(h, pal, ScopeProject, "项目（当前会话）")
			if p.Scope == ScopeProject && h.CurrentSession() == "" {
				ui.Text(i18n.T("请先打开一个会话再管理项目 MCP。")).Style(s.FontSize(10.5), s.TextColor(pal.T.Warning))
			}
		})
	})

	desc := "全局 mcp.json 服务器列表；保存会通过 mcp/set 完整替换列表。"
	if p.Scope == ScopeProject {
		desc = "当前会话工作目录下的项目 MCP 服务器列表；保存会通过 mcp/set 完整替换列表。"
	}
	kit.SettingsCard(pal, "MCP 服务器", desc, func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			if p.Path != "" {
				ui.Text(i18n.T("配置文件：")+p.Path).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted)).Selectable()
			}
			if len(p.Servers) == 0 {
				ui.Column().Style(s.Padding(14), s.Radius(9), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Gap(4)).Children(func() {
					ui.Text(i18n.T("尚未配置 MCP 服务器")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.T.Text))
					ui.Text(i18n.T("新增 stdio、http 或 sse 服务器后保存即可生效。")).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted))
				})
			} else {
				ui.Column().Children(func() {
					for index := range p.Servers {
						index := index
						if index > 0 {
							kit.Rule(pal)
						}
						p.ServerRow(pal, index)
					}
				})
			}
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				add := kit.DarkButtonE(pal, "mcp-add", i18n.T("新增服务器"))
				add.Label(i18n.T("新增 MCP 服务器")).Tooltip(i18n.T("打开原生 MCP 服务器编辑对话框"))
				add.Disabled(p.Saving || p.Deleting)
				add.OnClick(func() {
					if !p.Saving && !p.Deleting {
						p.OpenNewDraft()

					}

					kit.Repaint()
				})
			})
		})
	})
}

func (p *Panel) ErrCard(h Host, pal kit.Palette, message string) {
	ui.Column().Style(s.Padding(12), s.Radius(10), s.Background(pal.ErrorBg), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 107, 107, 0.28)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.IconAlert).Style(s.FontSize(15), s.TextColor(pal.T.Danger))
			ui.Text(i18n.T("MCP 管理不可用")).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(pal.T.Danger))
		})
		ui.Text(i18n.T(message)).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)).Selectable()
		if p.Capable(h) {
			kit.PillButtonE(pal, "mcp-retry", i18n.T("重试")).Label(i18n.T("重试加载 MCP 服务器")).OnClick(func() {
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
		} else if p.Saving || p.Deleting {
			kit.StatusPill(pal, "running")
		}
		ui.Text(i18n.T(p.Status)).Style(s.FontSize(11), s.TextColor(color), s.Grow(1))
	})
}

func (p *Panel) ServerRow(pal kit.Palette, index int) {
	if index < 0 || index >= len(p.Servers) {
		return
	}
	server := p.Servers[index]
	enabled := ServerEnabled(server)
	// 行列表形态：图标芯片 + 信息列 + 行尾 26 高小胶囊操作，替代旧的嵌套小卡片。
	row := ui.Row().Key("mcp-server:"+server.Name).Style(s.Padding(10, 14), s.Gap(10), s.Align(s.Center))
	row.Style(s.Hover(s.Background(pal.Hover.Alpha(0.55))))
	row.Children(func() {
		chip := pal.Chip
		color := pal.T.TextMuted
		if enabled {
			color = pal.T.Accent
		}
		ui.Box().Style(s.Width(30), s.Height(30), s.Radius(8), s.Background(chip), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
			ui.Icon(icons.IconGlobe).Style(s.FontSize(14), s.TextColor(color))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Text(server.Name).Style(s.FontSize(12.5), s.FontWeight(650), s.TextColor(pal.T.Text), s.SingleLine(true))
				kit.Badge(pal, ServerType(server))
				if enabled {
					kit.Badge(pal, "已启用")
				} else {
					kit.Badge(pal, "已停用")
				}
			})
			ui.Text(ServerDescription(server)).Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.SingleLine(true))
		})
		ui.Row().Style(s.Gap(6)).Children(func() {
			edit := kit.SmallPillButtonE(pal, fmt.Sprintf("mcp-edit:%d", index), "编辑", false)
			edit.Label(i18n.T("编辑 MCP 服务器 ") + server.Name)
			edit.Disabled(p.Saving || p.Deleting)
			edit.OnClick(func() {
				if !p.Saving && !p.Deleting {
					p.OpenEditDraft(index)

				}

				kit.Repaint()
			})
			remove := kit.SmallPillButtonE(pal, fmt.Sprintf("mcp-delete:%d", index), "删除", true)
			remove.Label(i18n.T("删除 MCP 服务器 ") + server.Name)
			remove.Disabled(p.Saving || p.Deleting)
			remove.OnClick(func() {
				if !p.Saving && !p.Deleting {
					p.RequestDelete(index)

				}

				kit.Repaint()
			})
		})
	})
}

func ServerDescription(server ServerView) string {
	transport := "stdio"
	switch ServerType(server) {
	case "http":
		transport = "http: " + server.URL
	case "sse":
		transport = "sse: " + server.URL
		if server.MessageURL != "" {
			transport += " → " + server.MessageURL
		}
	default:
		command := strings.TrimSpace(server.Command + " " + JoinArgs(server.Args))
		transport = "stdio: " + command
	}
	parts := []string{transport}
	if len(server.Env) > 0 {
		parts = append(parts, fmt.Sprintf("env: %d", len(server.Env)))
	}
	if len(server.Headers) > 0 {
		parts = append(parts, fmt.Sprintf("headers: %d", len(server.Headers)))
	}
	return strings.Join(parts, " · ")
}

// Dialogs renders the Native add/edit and delete confirmation
// dialogs above the settings page. Neither is a browser or OS prompt.
func (p *Panel) Dialogs(h Host, pal kit.Palette) {
	if !h.SettingsOpen() {
		return
	}
	if p.PendingDelete {
		p.DeleteDialog(h, pal)
	}
	if p.EditorOpen {
		p.EditorDialog(h, pal)
	}
}

func (p *Panel) DeleteDialog(h Host, pal kit.Palette) {
	kit.Dialog("mcp-delete", &p.PendingDelete, p.CancelDelete, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(430)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconAlert).Style(s.FontSize(16), s.TextColor(pal.T.Danger))
				ui.Text(i18n.T("删除 MCP 服务器？")).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
			})
			name := ""
			if p.PendingDeleteIndex >= 0 && p.PendingDeleteIndex < len(p.Servers) {
				name = p.Servers[p.PendingDeleteIndex].Name
			}
			deleteDesc := "将从全局配置中删除 %q。保存会完整替换服务器列表，其余服务器保持不变。"
			if p.Scope == ScopeProject {
				deleteDesc = "将从项目配置中删除 %q。保存会完整替换服务器列表，其余服务器保持不变。"
			}
			ui.Text(i18n.Tf(deleteDesc, name)).
				Style(s.FontSize(11.5), s.TextColor(pal.T.TextMuted)).Selectable()
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				cancel := kit.PillButtonE(pal, "mcp-delete-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消删除 MCP 服务器"))
				cancel.OnClick(func() {
					p.CancelDelete()

					kit.Repaint()
				})
				confirm := kit.PillButtonE(pal, "mcp-delete-confirm", i18n.T("确认删除"))
				confirm.Label(i18n.T("确认删除 MCP 服务器"))
				confirm.Style(s.Background(pal.ErrorBg)).Style(s.BorderWidth(1), s.BorderColor(pal.T.Danger))
				confirm.Disabled(p.Deleting || name == "")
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

func (p *Panel) EditorDialog(h Host, pal kit.Palette) {
	kit.Dialog("mcp-editor", &p.EditorOpen, p.CloseEditor, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(620)).Style(s.Padding(18)).Style(s.Radius(14)).Style(s.Background(kit.FieldTint(pal))).Style(s.BorderWidth(1), s.BorderColor(pal.T.Border)).Style(s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icons.IconGlobe).Style(s.FontSize(16), s.TextColor(pal.T.Accent))
				title := "新建 MCP 服务器"
				if p.EditingIndex >= 0 {
					title = "编辑 MCP 服务器"
				}
				ui.Text(i18n.T(title)).Style(s.FontSize(14), s.FontWeight(650), s.TextColor(pal.T.Text), s.Grow(1))
			})
			editorDesc := "保存会通过 mothx/manage/mcp/set 完整替换全局服务器列表。"
			if p.Scope == ScopeProject {
				editorDesc = "保存会通过 mothx/manage/mcp/set 完整替换项目服务器列表。"
			}
			ui.Text(i18n.T(editorDesc)).
				Style(s.FontSize(10.5), s.TextColor(pal.T.TextMuted), s.LineHeight(1.4))
			ui.ScrollView().Style(s.Height(430)).Children(func() {
				ui.Column().Style(s.Gap(10)).Children(func() {
					p.LabeledInput(pal, "mcp-name", "名称", &p.Draft.Name)
					ui.Column().Style(s.Gap(3)).Children(func() {
						ui.Text(i18n.T("类型")).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
						kit.StringSelect(&p.Draft.Type, mcpServerTypes).Key("mcp-type").
							Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).
							Label(i18n.T("MCP 传输类型"))
					})
					kit.BoolCheckbox(&p.Draft.Enabled, i18n.T("启用该服务器")).Style(s.FontSize(11.5))
					if p.Draft.Type == "stdio" {
						p.LabeledInput(pal, "mcp-command", "命令", &p.Draft.Command)
						p.LabeledInput(pal, "mcp-args", "参数（空格分隔；含空格的参数用引号包住）", &p.Draft.ArgsInput)
					} else {
						p.LabeledInput(pal, "mcp-url", "URL", &p.Draft.URL)
						if p.Draft.Type == "sse" {
							p.LabeledInput(pal, "mcp-message-url", "消息 URL", &p.Draft.MessageURL)
						}
					}
					p.PairEditor(pal, "headers", "请求头", "添加请求头", p.Draft.Headers)
					p.PairEditor(pal, "env", "环境变量", "添加环境变量", p.Draft.Env)
				})
			})
			if p.DialogErr != "" {
				ui.Text(i18n.T(p.DialogErr)).Style(s.FontSize(10.5), s.TextColor(pal.T.Danger)).Selectable()
			}
			ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
				cancel := kit.PillButtonE(pal, "mcp-cancel", i18n.T("取消"))
				cancel.Label(i18n.T("取消编辑 MCP 服务器"))
				cancel.OnClick(func() {
					p.CloseEditor()

					kit.Repaint()
				})
				save := kit.DarkButtonE(pal, "mcp-save", i18n.T("保存"))
				save.Label(i18n.T("保存 MCP 服务器"))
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

func (p *Panel) LabeledInput(pal kit.Palette, key, label string, value *string) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted))
		kit.StringInput(value).Key(key).Style(s.FontSize(12), s.Height(32), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border)).Label(i18n.T(label))
	})
}

func (p *Panel) PairEditor(pal kit.Palette, kind, label, addLabel string, pairs []PairDraft) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(i18n.T(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.T.TextMuted), s.Grow(1))
			add := kit.PillButtonE(pal, "mcp-add-"+kind, i18n.T(addLabel))
			add.Label(i18n.T(addLabel))
			add.OnClick(func() {
				p.AddPair(kind)

				kit.Repaint()
			})
		})
		if len(pairs) == 0 {
			ui.Text(i18n.Tf("尚未添加%s。", i18n.T(label))).Style(s.FontSize(10), s.TextColor(pal.T.TextMuted))
			return
		}
		for index := range pairs {
			entry := &pairs[index]
			index := index
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				kit.StringInput(&entry.Name).
					Placeholder(i18n.T("名称")).Key(fmt.Sprintf("mcp-%s-name:%d", kind, index)).
					Style(s.FontSize(11.5), s.Height(30), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Grow(1)).
					Label(i18n.T(label) + " " + i18n.T("名称"))
				kit.StringInput(&entry.Value).
					Placeholder(i18n.T("值")).Key(fmt.Sprintf("mcp-%s-value:%d", kind, index)).
					Style(s.FontSize(11.5), s.Height(30), s.Padding(0, 8), s.Background(kit.FieldTint(pal)), s.Radius(8), s.BorderWidth(1), s.BorderColor(pal.T.Border), s.Grow(1)).
					Label(i18n.T(label) + " " + i18n.T("值"))
				remove := kit.PillButtonE(pal, fmt.Sprintf("mcp-%s-remove:%d", kind, index), i18n.T("移除"))
				remove.Label(i18n.T("移除") + " " + i18n.T(label))
				remove.OnClick(func() {
					p.RemovePair(kind, index)

					kit.Repaint()
				})
			})
		}
	})
}

func (p *Panel) ScopeButton(h Host, pal kit.Palette, scope, label string) {
	m := p
	active := m.Scope == scope
	b := ui.ButtonBase().Key("mcp-scope:"+scope).Style(s.Height(30), s.Padding(0, 12), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(pal.T.Border))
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
		ui.Text(i18n.T(label)).Style(s.FontSize(11), s.TextColor(color))
	})
	b.Label(i18n.T(label))
	b.OnClick(func() {
		p.SwitchScope(h, scope)

		kit.Repaint()
	})
}
