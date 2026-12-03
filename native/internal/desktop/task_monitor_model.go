package desktop

import (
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

type taskMonitorSource struct {
	AttachmentID string `json:"attachmentId"`
	Filename     string `json:"filename"`
	Kind         string `json:"kind"`
	MediaType    string `json:"mediaType"`
	Size         int    `json:"size"`
}

// taskMonitorEffect 是 Runtime 文件效果台账的一行投影（mothx/session/file-effects）：
// 覆盖 shell/工具/制品等一切来源在 run 边界差分观测到的文件，只读追溯、不含内容。
type taskMonitorEffect struct {
	Path   string `json:"path"`
	Change string `json:"change"`
	Size   int64  `json:"size"`
	RunID  string `json:"runId"`
}

type taskMonitorCatalogs struct {
	SessionID string
	Loading   bool
	Err       string
	Skills    []taskMonitorSkill
	Servers   []taskMonitorServer
	Sources   []taskMonitorSource
	Effects   []taskMonitorEffect
}

func (a *nativeApp) toggleTaskMonitor() {
	a.taskMonitor = !a.taskMonitor
	a.saveNativePreferences()
	if a.taskMonitor {
		a.refreshTaskMonitorCatalogs()
	}
}

func (a *nativeApp) refreshTaskMonitorCatalogs() {
	client := a.client()
	sessionID := a.currentSession
	if client == nil || sessionID == "" {
		return
	}
	features := a.featureSnapshot()
	if !features["manageSkills"] && !features["manageMcp"] && !features["attachmentList"] && !features["sessionFileEffects"] {
		return
	}
	cwd := a.cwd
	seq := atomic.LoadInt64(&a.reloadSeq)
	a.taskMonitorCatalogs.Loading = true
	a.taskMonitorCatalogs.Err = ""
	go func() {
		cats := taskMonitorCatalogs{SessionID: sessionID}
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
		if features["attachmentList"] {
			raw, err := client.Call("mothx/attachment/list", map[string]any{"sessionId": sessionID, "status": "input"})
			fail(err)
			if err == nil {
				var view struct {
					Attachments []taskMonitorSource `json:"attachments"`
				}
				fail(json.Unmarshal(raw, &view))
				cats.Sources = view.Attachments
			}
		}
		if features["sessionFileEffects"] {
			raw, err := client.Call("mothx/session/file-effects", map[string]any{"sessionId": sessionID, "limit": 200})
			fail(err)
			if err == nil {
				var view struct {
					Effects []taskMonitorEffect `json:"effects"`
				}
				fail(json.Unmarshal(raw, &view))
				cats.Effects = view.Effects
			}
		}
		a.dispatch(func() {
			if atomic.LoadInt64(&a.reloadSeq) != seq || a.currentSession != sessionID || a.client() != client {
				return
			}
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

// taskMonitorWebPages projects web_search/web_fetch tool calls; the tool name
// survives in the canonical title ("web_fetch: url=…"), kind alone is "other".
func (a *nativeApp) taskMonitorWebPages() []*chatMessage {
	var out []*chatMessage
	for _, m := range a.messages {
		if m.Kind != messageTool {
			continue
		}
		if strings.HasPrefix(m.ToolTitle, "web_fetch") || strings.HasPrefix(m.ToolTitle, "web_search") {
			out = append(out, m)
		}
	}
	return out
}

func taskMonitorWebTarget(m *chatMessage) string {
	for _, key := range []string{"url", "query"} {
		if v, ok := m.ToolInput[key].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	if i := strings.Index(m.ToolTitle, ": "); i >= 0 {
		return m.ToolTitle[i+2:]
	}
	return m.ToolTitle
}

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

// taskMonitorFileChange is one tool-written file projected from canonical
// tool_call locations. It is a change list, never an artifact: only
// publish_artifact owns deliverable attachments.
type taskMonitorFileChange struct {
	Path   string
	ToolID string
	Status string
}

// taskMonitorOutputFile 是产出分区"文件"子组的合并行：台账（canonical、覆盖
// 一切来源）优先，运行中尚未入台账的工具写出文件以 live 状态补充。
type taskMonitorOutputFile struct {
	Path   string
	Change string
	Status string
	Bytes  int64
}

func (a *nativeApp) taskMonitorOutputFiles() []taskMonitorOutputFile {
	seen := map[string]bool{}
	out := make([]taskMonitorOutputFile, 0, 16)
	for _, effect := range a.taskMonitorCatalogs.Effects {
		if effect.Path == "" || seen[effect.Path] {
			continue
		}
		seen[effect.Path] = true
		out = append(out, taskMonitorOutputFile{Path: effect.Path, Change: effect.Change, Bytes: effect.Size})
	}
	for _, change := range a.taskMonitorFileChanges() {
		if seen[change.Path] {
			continue
		}
		seen[change.Path] = true
		out = append(out, taskMonitorOutputFile{Path: change.Path, Status: change.Status})
	}
	return out
}

// taskMonitorFileChanges projects write/edit/delete/move tool locations,
// deduplicated by path with the latest status winning.
func (a *nativeApp) taskMonitorFileChanges() []taskMonitorFileChange {
	order := []string{}
	byPath := map[string]taskMonitorFileChange{}
	for _, m := range a.messages {
		if m.Kind != messageTool {
			continue
		}
		writes := m.ToolKind == "edit" ||
			strings.HasPrefix(m.ToolTitle, "delete:") || strings.HasPrefix(m.ToolTitle, "move:") ||
			m.ToolTitle == "delete" || m.ToolTitle == "move"
		if !writes {
			continue
		}
		for _, loc := range m.ToolLocations {
			if strings.TrimSpace(loc) == "" {
				continue
			}
			if _, ok := byPath[loc]; !ok {
				order = append(order, loc)
			}
			byPath[loc] = taskMonitorFileChange{Path: loc, ToolID: m.ToolID, Status: m.ToolStatus}
		}
	}
	out := make([]taskMonitorFileChange, 0, len(order))
	for _, path := range order {
		out = append(out, byPath[path])
	}
	return out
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
