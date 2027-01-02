package desktop

import (
	"strconv"
	"strings"
)

// esmObjective is the shell's projection of the Runtime-owned Enable
// Supervisor Mode objective. It is rendered from the canonical
// _mothx/session_event event=esm projection and never becomes a second store:
// the shell keeps no objective state of its own and re-reads nothing.
type esmObjective struct {
	Status           string
	Objective        string
	Phase            string
	TokensUsed       int64
	TimeUsedMS       int64
	ProgressSummary  string
	RemainingWork    []string
	BlockedCount     int
	BlockedReason    string
	RejectionCount   int
	RecoveryCount    int
	RecoveryReason   string
	CompletionReason string
	CompletionReview string
}

// esmActive reports whether the projected objective still represents open
// work. "none" and "complete" are terminal for display purposes.
func (o esmObjective) esmActive() bool {
	switch o.Status {
	case "", "none", "complete":
		return false
	}
	return true
}

// esmStatusLabel projects the canonical status vocabulary for the shell.
func esmStatusLabel(status string) string {
	switch status {
	case "active":
		return "进行中"
	case "paused":
		return "已暂停"
	case "blocked":
		return "已阻塞"
	case "usage_limited":
		return "用量受限"
	case "complete_candidate":
		return "待审计"
	case "complete":
		return "已完成"
	}
	return "未设置"
}

// applyESMEvent folds one canonical objective projection into the per-session
// cache. A background session's objective must not replace the visible one.
func (a *nativeApp) applyESMEvent(ev sessionEvent) {
	if ev.SessionID == "" {
		return
	}
	if a.esmObjectives == nil {
		a.esmObjectives = make(map[string]esmObjective)
	}
	if ev.Status == "" || ev.Status == "none" {
		delete(a.esmObjectives, ev.SessionID)
		return
	}
	a.esmObjectives[ev.SessionID] = esmObjective{
		Status:           ev.Status,
		Objective:        ev.Objective,
		Phase:            ev.Phase,
		TokensUsed:       ev.TokensUsed,
		TimeUsedMS:       ev.TimeUsedMS,
		ProgressSummary:  ev.ProgressSummary,
		RemainingWork:    append([]string(nil), ev.RemainingWork...),
		BlockedCount:     ev.BlockedCount,
		BlockedReason:    ev.BlockedReason,
		RejectionCount:   ev.RejectionCount,
		RecoveryCount:    ev.RecoveryCount,
		RecoveryReason:   ev.RecoveryReason,
		CompletionReason: ev.CompletionReason,
		CompletionReview: ev.CompletionReview,
	}
}

// currentESMObjective returns the projected objective of the open task.
func (a *nativeApp) currentESMObjective() (esmObjective, bool) {
	if a.currentSession == "" || a.esmObjectives == nil {
		return esmObjective{}, false
	}
	obj, ok := a.esmObjectives[a.currentSession]
	return obj, ok
}

// esmSummaryLine is the one-line composer hint for an active objective. It
// stays empty when no objective is projected so the footer stays quiet.
func (a *nativeApp) esmSummaryLine() string {
	obj, ok := a.currentESMObjective()
	if !ok || !obj.esmActive() {
		return ""
	}
	// Each fragment is translated on its own: the composed line is never a
	// dictionary key, so a single T() over the whole line would leak Chinese.
	parts := []string{"ESM", T(esmStatusLabel(obj.Status))}
	if obj.Phase != "" {
		parts = append(parts, obj.Phase)
	}
	if obj.TokensUsed > 0 {
		parts = append(parts, humanCount(int(obj.TokensUsed))+" tokens")
	}
	if obj.BlockedCount > 0 {
		parts = append(parts, T("阻塞")+" "+strconv.Itoa(obj.BlockedCount))
	}
	return strings.Join(parts, " · ")
}
