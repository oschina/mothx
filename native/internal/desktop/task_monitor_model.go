package desktop

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"

	s "github.com/egoist/mygo/style"

	"github.com/oschina/mothx/native/internal/feature/mcp"
	"github.com/oschina/mothx/native/internal/feature/skills"
)

// The task-monitor dock projects canonical state only: transcript tool calls,
// artifact messages, and the live subagent roster render straight from the
// shell's existing projections. The manage-list sections (skills, MCP, input
// attachments) are the one part that needs a fetch; they are cached here per
// session and refreshed when the dock opens, never polled from a frame.
//
// The skill and MCP rows reuse the feature packages' wire types and request
// builders, so the ACP parity guard covers them and the dock cannot drift into
// a second management projection.

type taskMonitorSkill = skills.SkillView
type taskMonitorServer = mcp.ServerView

// taskMonitorChangedFile is one entry of the current worktree change projection.
// It is read from `git status` in the session cwd, never from a persisted ledger.
type taskMonitorChangedFile struct {
	Path   string
	Change string
}

type taskMonitorCatalogs struct {
	SessionID string
	Cwd       string
	// Loaded reports whether one snapshot completed for this SessionID/Cwd. A
	// mismatched snapshot is stale and the dock shows "正在读取…", never a
	// previous session's rows.
	Loaded bool

	// Each source keeps its own error so a failed skill read never hides a
	// successful MCP projection (or the other way around).
	SkillsErr     string
	GlobalMCPErr  string
	ProjectMCPErr string

	Skills         []taskMonitorSkill
	GlobalServers  []taskMonitorServer
	ProjectServers []taskMonitorServer

	Changes        []taskMonitorChangedFile
	ChangesNotRepo bool
	ChangesErr     string
}

func (a *nativeApp) toggleTaskMonitor() {
	a.taskMonitor = !a.taskMonitor
	a.saveNativePreferences()
	if a.taskMonitor {
		a.refreshTaskMonitorCatalogs()
	}
}

// taskMonitorCatalogChanged refreshes the dock's skill/MCP snapshot when the
// management panels write configuration while the dock is visible.
func (a *nativeApp) taskMonitorCatalogChanged() {
	if a.taskMonitor {
		a.refreshTaskMonitorCatalogs()
	}
}

// taskMonitorCwd is the task monitor's name for the shared working directory
// resolver: git status and the manage queries must hit the session's real
// worktree, never the launch-time quick-start scratch.
func (a *nativeApp) taskMonitorCwd() string {
	return a.currentWorkDir()
}

func (a *nativeApp) refreshTaskMonitorCatalogs() {
	cwd := a.taskMonitorCwd()
	client := a.client()
	sessionID := a.currentSession
	features := a.featureSnapshot()
	seq := atomic.LoadInt64(&a.reloadSeq)
	go func() {
		cats := taskMonitorCatalogs{SessionID: sessionID, Cwd: cwd, Loaded: true}
		if cwd != "" {
			changes, notRepo, err := gitWorkdirChanges(context.Background(), cwd)
			if err != nil {
				cats.ChangesErr = err.Error()
			} else {
				cats.Changes = changes
				cats.ChangesNotRepo = notRepo
			}
		}
		// Skills are workspace-scoped: an open session is not required, only an
		// absolute cwd for project skill discovery.
		wantSkills := features["manageSkills"] && cwd != ""
		wantMCP := features["manageMcp"]
		if client == nil {
			if wantSkills {
				cats.SkillsErr = "尚未连接到 MothX ACP。"
			}
			if wantMCP {
				cats.GlobalMCPErr = "尚未连接到 MothX ACP。"
			}
		} else {
			if wantSkills {
				fetchTaskMonitorSkills(client, cwd, sessionID, &cats)
			}
			if wantMCP {
				// A session sees the global list plus its own project list; project
				// scope is authorized by the active Runtime session, so it is only
				// requested while one is open.
				cats.GlobalServers, cats.GlobalMCPErr = fetchTaskMonitorMCP(client, mcp.ScopeGlobal, "")
				if sessionID != "" {
					cats.ProjectServers, cats.ProjectMCPErr = fetchTaskMonitorMCP(client, mcp.ScopeProject, sessionID)
				}
			}
		}
		a.dispatch(func() {
			if atomic.LoadInt64(&a.reloadSeq) != seq || a.currentSession != sessionID || a.taskMonitorCwd() != cwd {
				return
			}
			a.taskMonitorCatalogs = cats
		})
	}()
}

func fetchTaskMonitorSkills(client *acpClient, cwd, sessionID string, cats *taskMonitorCatalogs) {
	raw, err := client.Call("mothx/manage/skills/list", skills.BuildSessionListRequest(cwd, sessionID))
	if err != nil {
		cats.SkillsErr = "读取技能列表失败：" + err.Error()
		return
	}
	var view skills.ListView
	if err := json.Unmarshal(raw, &view); err != nil {
		cats.SkillsErr = "技能列表响应无效：" + err.Error()
		return
	}
	cats.Skills = view.Skills
}

// fetchTaskMonitorMCP reads one MCP scope through the feature package's own
// scope builder, so the dock never derives project paths or scope names itself.
func fetchTaskMonitorMCP(client *acpClient, scope, sessionID string) ([]taskMonitorServer, string) {
	params, err := mcp.BuildScopeParams(scope, sessionID)
	if err != nil {
		return nil, err.Error()
	}
	raw, err := client.Call("mothx/manage/mcp/list", params)
	if err != nil {
		if scope == mcp.ScopeProject {
			return nil, "读取项目 MCP 配置失败：" + err.Error()
		}
		return nil, "读取 MCP 服务器配置失败：" + err.Error()
	}
	var view mcp.ListView
	if err := json.Unmarshal(raw, &view); err != nil {
		if scope == mcp.ScopeProject {
			return nil, "项目 MCP 配置响应无效：" + err.Error()
		}
		return nil, "MCP 服务器配置响应无效：" + err.Error()
	}
	return view.Servers, ""
}

// taskMonitorProcesses projects shell executions from canonical tool calls.
func (a *nativeApp) taskMonitorProcesses() []*chatMessage {
	var out []*chatMessage
	for _, m := range a.messages {
		if m.Kind == messageTool && m.ToolKind == "execute" {
			out = append(out, m)
		}
	}
	return out
}

// taskMonitorArtifacts projects artifact messages from canonical tool calls.
func (a *nativeApp) taskMonitorArtifacts() []*chatMessage {
	var out []*chatMessage
	for _, m := range a.messages {
		if m.Kind == messageArtifact && m.ArtifactID != "" {
			out = append(out, m)
		}
	}
	return out
}

func (a *nativeApp) taskMonitorSubagents() []subagentInfoView {
	return a.subagentRosters[a.currentSession]
}

// taskMonitorChangedFiles returns the git-status projection for the current
// worktree when the cached snapshot belongs to that directory.
func (a *nativeApp) taskMonitorChangedFiles() []taskMonitorChangedFile {
	cats := a.taskMonitorCatalogs
	if !cats.Loaded || cats.Cwd != a.taskMonitorCwd() {
		return nil
	}
	return cats.Changes
}

// conversationDigestTurn 是一轮对话摘要投影：用户的请求与随后 AI 的首条
// 回复文本（截断）。它是会话内容的只读导读，不改变任何 canonical 内容。
type conversationDigestTurn struct {
	// UserID 是该轮用户消息的 canonical ID：点击摘要轮时按它定位该轮开始。
	UserID    string
	User      string
	Assistant string
	liveReply *chatMessage
}

func (turn conversationDigestTurn) assistantLabel() string {
	if turn.liveReply != nil {
		return truncateDigestText(turn.liveReply.liveText().Get(), 110)
	}
	return turn.Assistant
}

func (a *nativeApp) conversationDigest(maxTurns int) []conversationDigestTurn {
	if maxTurns <= 0 {
		maxTurns = 3
	}
	turns := make([]conversationDigestTurn, 0, maxTurns)
	var current *conversationDigestTurn
	for _, m := range a.messages {
		switch m.Kind {
		case messageUser:
			if current != nil {
				turns = append(turns, *current)
			}
			current = &conversationDigestTurn{UserID: m.ID, User: truncateDigestText(m.Text, 64)}
		case messageAssistant:
			if current != nil && current.Assistant == "" && m.Text != "" {
				current.Assistant = truncateDigestText(m.Text, 110)
				if !m.Done {
					current.liveReply = m
				}
			}
		}
	}
	if current != nil {
		turns = append(turns, *current)
	}
	if len(turns) > maxTurns {
		turns = turns[len(turns)-maxTurns:]
	}
	return turns
}

func truncateDigestText(text string, limit int) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\n", " "))
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

// jumpToDigestTurn 把转录列表精确滚动到该轮用户消息所在行（该轮对话的开始），
// 而不是整个会话顶部；找不到锚点（已被裁剪）时返回 false。
func (a *nativeApp) jumpToDigestTurn(userID string) bool {
	if userID == "" {
		return false
	}
	for _, m := range a.messages {
		if m == nil || m.Kind != messageUser || m.ID != userID {
			continue
		}
		if a.list != nil {
			if index := a.transcriptRowIndex(a.transcriptRows(), m); index >= 0 {
				a.list.ScrollTo(index, s.Start)
			}
		}
		return true
	}
	return false
}

// conversationUserPips 提炼"我发给 AI 的提问"小点序列：每个用户消息一个锚点，
// 只保留我的内容（不含 AI 回复），默认上限 12 点（取最近的部分）。
func (a *nativeApp) conversationUserPips(maxPoints int) []conversationDigestTurn {
	if maxPoints <= 0 {
		maxPoints = 12
	}
	pips := make([]conversationDigestTurn, 0, maxPoints)
	for _, m := range a.messages {
		if m != nil && m.Kind == messageUser {
			pips = append(pips, conversationDigestTurn{UserID: m.ID, User: truncateDigestText(m.Text, 80)})
		}
	}
	if len(pips) > maxPoints {
		pips = pips[len(pips)-maxPoints:]
	}
	return pips
}
