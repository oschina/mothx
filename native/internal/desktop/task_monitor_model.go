package desktop

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
)

// The task-monitor dock projects canonical state only: transcript tool calls,
// artifact messages, and the live subagent roster render straight from the
// shell's existing projections. The manage-list sections (skills, MCP, input
// attachments) are the one part that needs a fetch; they are cached here per
// session and refreshed when the dock opens, never polled from a frame.

type taskMonitorSkill struct {
	Name    string `json:"name"`
	Enabled *bool  `json:"enabled,omitempty"`
}

type taskMonitorServer struct {
	Name    string `json:"name"`
	Enabled *bool  `json:"enabled,omitempty"`
}

// taskMonitorChangedFile is one entry of the current worktree change projection.
// It is read from `git status` in the session cwd, never from a persisted ledger.
type taskMonitorChangedFile struct {
	Path   string
	Change string
}

type taskMonitorCatalogs struct {
	SessionID      string
	Cwd            string
	Loading        bool
	Err            string
	Skills         []taskMonitorSkill
	Servers        []taskMonitorServer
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

// taskMonitorCwd is the task monitor's name for the shared working directory
// resolver: git status and the manage queries must hit the session's real
// worktree, never the launch-time quick-start scratch.
func (a *nativeApp) taskMonitorCwd() string {
	return a.currentWorkDir()
}

func (a *nativeApp) refreshTaskMonitorCatalogs() {
	cwd := a.taskMonitorCwd()
	if cwd == "" {
		return
	}
	client := a.client()
	sessionID := a.currentSession
	features := a.featureSnapshot()
	seq := atomic.LoadInt64(&a.reloadSeq)
	a.taskMonitorCatalogs.Loading = true
	a.taskMonitorCatalogs.Err = ""
	go func() {
		cats := taskMonitorCatalogs{SessionID: sessionID, Cwd: cwd}
		changes, notRepo, err := gitWorkdirChanges(context.Background(), cwd)
		if err != nil {
			cats.ChangesErr = err.Error()
		} else {
			cats.Changes = changes
			cats.ChangesNotRepo = notRepo
		}
		if client != nil && sessionID != "" {
			fail := func(err error) {
				if cats.Err == "" && err != nil {
					cats.Err = err.Error()
				}
			}
			if features["manageSkills"] {
				raw, err := client.Call("mothx/manage/skills/list", map[string]any{"cwd": cwd})
				fail(err)
				if err == nil {
					var view struct {
						Skills []taskMonitorSkill `json:"skills"`
					}
					fail(json.Unmarshal(raw, &view))
					cats.Skills = view.Skills
				}
			}
			if features["manageMcp"] {
				raw, err := client.Call("mothx/manage/mcp/list", map[string]any{"cwd": cwd})
				fail(err)
				if err == nil {
					var view struct {
						Servers []taskMonitorServer `json:"servers"`
					}
					fail(json.Unmarshal(raw, &view))
					cats.Servers = view.Servers
				}
			}
		}
		a.dispatch(func() {
			if atomic.LoadInt64(&a.reloadSeq) != seq || a.currentSession != sessionID || a.taskMonitorCwd() != cwd || a.client() != client {
				return
			}
			cats.Loading = false
			a.taskMonitorCatalogs = cats
		})
	}()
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
// worktree when it belongs to the current directory and refresh has settled.
func (a *nativeApp) taskMonitorChangedFiles() []taskMonitorChangedFile {
	cats := a.taskMonitorCatalogs
	if cats.Loading || cats.Cwd != a.taskMonitorCwd() {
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
	for index, m := range a.messages {
		if m != nil && m.ID == userID && m.Kind == messageUser {
			a.list.ScrollTo(index, ui.Start)
			return true
		}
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
