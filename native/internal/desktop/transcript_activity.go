package desktop

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// transcriptRow is one row of the visible transcript. The canonical messages
// stay in a.messages; this projection only folds consecutive reasoning and
// tool blocks into one activity. A single thought or a single tool keeps its
// existing row, and every other kind is its own standalone row.
type transcriptRow struct {
	Key     string
	Message *chatMessage
	Group   *chatActivity
	Header  bool
	// A list retains an equal keyed item. Snapshot structural changes even
	// when the underlying message pointer stays the same.
	done     bool
	hasText  bool
	images   int
	decision *decision
	// signature captures non-text structural changes a row renders outside
	// the reactive streamText signals (e.g. tool status/title, thought duration).
	signature string
}

func messageTranscriptRow(m *chatMessage) transcriptRow {
	return transcriptRow{
		Key: m.ID, Message: m, done: m.Done, hasText: m.Text != "",
		images: len(m.Images), decision: m.Decision, signature: memberSignature(m),
	}
}

// memberSignature captures the non-streaming fields a row's chrome depends on.
// Streaming thought text itself is delivered through streamText signals.
func memberSignature(m *chatMessage) string {
	if m == nil {
		return ""
	}
	switch m.Kind {
	case messageThought:
		return fmt.Sprintf("t:%t:%t:%d", m.Done, m.Collapsed, m.ThoughtDuration)
	case messageTool:
		return fmt.Sprintf("tool:%s:%s:%s:%t:%t:%d:%d:%d:%d",
			m.ToolStatus, m.ToolTitle, m.ToolKind, m.Done, m.ToolExpanded,
			len(m.ToolText), len(m.ToolDiffs), len(m.ToolLocations), len(m.ToolImages))
	}
	return ""
}

// groupRow projects one activity group into comparable rows. Equal rows keep
// their mounted DOM/List children so streaming text deltas do not remount
// expanded thoughts or tool cards.
func (a *nativeApp) groupRows(group *chatActivity, expanded bool) []transcriptRow {
	summary := summarizeActivity(group)
	signature := strings.Join([]string{
		activitySummaryLabel(summary), activitySummaryMeta(summary),
		boundedActivityNames(summary.toolNames, 96), fmt.Sprint(summary.runningThought != nil),
	}, "\x00")
	out := []transcriptRow{{
		Key: group.Key, Group: group, Header: true, signature: signature,
	}}
	if expanded {
		for _, member := range group.Members {
			if member.Kind == messageThought && member.Text == "" {
				continue
			}
			out = append(out, transcriptRow{
				Key: member.ID, Message: member, Group: group,
				done: member.Done, hasText: member.Text != "", images: len(member.Images),
				decision: member.Decision, signature: memberSignature(member),
			})
		}
	}
	return out
}

// chatActivity groups consecutive messageThought/messageTool blocks. It is
// rebuilt from the canonical transcript on every frame; only the user's
// expansion choice is remembered, keyed by the first block's canonical id.
type chatActivity struct {
	Key     string
	Members []*chatMessage
}

func isActivityMember(m *chatMessage) bool {
	return m != nil && (m.Kind == messageThought || m.Kind == messageTool)
}

// transcriptRows projects the visible rows from a.messages. A run of two or
// more consecutive thought/tool blocks becomes one activity header; while the
// activity is expanded its members become rows of their own, so a long tool
// output stays inside the List's virtualization. Any other message kind ends
// the run.
func (a *nativeApp) transcriptRows() []transcriptRow {
	rows := make([]transcriptRow, 0, len(a.messages))
	for i := 0; i < len(a.messages); {
		first := a.messages[i]
		if !isActivityMember(first) {
			rows = append(rows, messageTranscriptRow(first))
			i++
			continue
		}
		last := i + 1
		for last < len(a.messages) && isActivityMember(a.messages[last]) {
			last++
		}
		if last-i == 1 {
			rows = append(rows, messageTranscriptRow(first))
			i = last
			continue
		}
		group := a.cachedActivityGroup(first.ID, a.messages[i:last])
		rows = append(rows, a.groupRows(group, a.activityExpanded(group.Key))...)
		i = last
	}
	return rows
}

func (a *nativeApp) cachedActivityGroup(key string, members []*chatMessage) *chatActivity {
	if a.activityGroups == nil {
		a.activityGroups = make(map[string]*chatActivity)
	}
	if group, ok := a.activityGroups[key]; ok && slices.Equal(group.Members, members) {
		return group
	}
	group := &chatActivity{Key: "activity:" + key, Members: slices.Clone(members)}
	a.activityGroups[key] = group
	return group
}

// activityExpanded reports whether the person opened this activity. A new
// activity starts collapsed; the choice persists across repaints and replays
// until the transcript itself is reset.
func (a *nativeApp) activityExpanded(key string) bool {
	return a.activityOpen[key]
}

func (a *nativeApp) toggleActivity(key string) {
	if a.activityOpen == nil {
		a.activityOpen = make(map[string]bool)
	}
	a.activityOpen[key] = !a.activityOpen[key]
}

// transcriptRowIndex finds the visible row showing message. It is the
// projection-aware position used by digest jumps: activity rows shift the
// canonical message indexes.
func (a *nativeApp) transcriptRowIndex(rows []transcriptRow, message *chatMessage) int {
	for index, row := range rows {
		if row.Group == nil && row.Message == message {
			return index
		}
	}
	return -1
}

// activitySummary folds every member exactly once. Rendering a collapsed
// group uses this single pass for its label, preview, counts, and tool names;
// repeated counts over the same slice are what made long activities janky.
type activitySummary struct {
	hasThought     bool
	pendingThought bool
	runningThought *chatMessage
	thoughtCount   int
	toolCount      int
	toolRunning    int
	toolFailed     int
	toolNames      []string
	duration       time.Duration
}

func activityToolRunning(m *chatMessage) bool {
	switch m.ToolStatus {
	case "":
		return !m.Done
	case "pending", "in_progress":
		return true
	}
	return false
}

func activityToolFailed(m *chatMessage) bool {
	switch m.ToolStatus {
	case "failed", "cancelled", "incomplete":
		return true
	}
	return false
}

func summarizeActivity(group *chatActivity) activitySummary {
	var summary activitySummary
	if group == nil {
		return summary
	}
	summary.toolNames = make([]string, 0, len(group.Members))
	for _, member := range group.Members {
		if member == nil {
			continue
		}
		switch member.Kind {
		case messageThought:
			summary.hasThought = true
			if member.Text != "" {
				summary.thoughtCount++
			}
			if !member.Done {
				summary.pendingThought = true
				if member.Text != "" {
					summary.runningThought = member
				}
			}
			summary.duration += member.ThoughtDuration
		case messageTool:
			summary.toolCount++
			name := member.ToolTitle
			if name == "" {
				name = T("工具调用")
			}
			summary.toolNames = append(summary.toolNames, name)
			if activityToolFailed(member) {
				summary.toolFailed++
			} else if activityToolRunning(member) {
				summary.toolRunning++
			}
		}
	}
	return summary
}

func activityActive(group *chatActivity) bool {
	summary := summarizeActivity(group)
	return summary.pendingThought || summary.toolRunning > 0
}

func activitySummaryLabel(summary activitySummary) string {
	if summary.pendingThought {
		return T("思考中…")
	}
	if summary.toolRunning > 0 {
		return T("正在运行工具…")
	}
	if summary.hasThought {
		return T("已思考")
	}
	return T("工具活动")
}

func activityLabel(group *chatActivity) string {
	return activitySummaryLabel(summarizeActivity(group))
}

func activitySummaryMeta(summary activitySummary) string {
	parts := make([]string, 0, 5)
	if summary.thoughtCount == 1 {
		parts = append(parts, T("1 段思考"))
	} else if summary.thoughtCount > 1 {
		parts = append(parts, Tf("%d 段思考", summary.thoughtCount))
	}
	if summary.toolCount == 1 {
		parts = append(parts, T("1 个工具"))
	} else if summary.toolCount > 1 {
		parts = append(parts, Tf("%d 个工具", summary.toolCount))
	}
	if summary.toolRunning > 0 {
		parts = append(parts, Tf("%d 个运行中", summary.toolRunning))
	}
	if summary.toolFailed > 0 {
		parts = append(parts, Tf("%d 个失败", summary.toolFailed))
	}
	if summary.duration > 0 {
		parts = append(parts, formatThoughtDuration(summary.duration))
	}
	return strings.Join(parts, " · ")
}

func activityMeta(group *chatActivity) string {
	return activitySummaryMeta(summarizeActivity(group))
}

// boundedActivityNames keeps the collapsed tool summary a single bounded
// line even when a group contains many tool calls.
func boundedActivityNames(names []string, limit int) string {
	joined := strings.Join(names, " · ")
	runes := []rune(joined)
	if limit <= 0 || len(runes) <= limit {
		return joined
	}
	return string(runes[:limit]) + "…"
}
