package tui

import (
	"strings"
	"time"

	agentpkg "github.com/oschina/mothx/agent"
)

// resetTranscriptState clears rendered conversation bookkeeping without
// changing session/provider configuration.
func (a *App) resetTranscriptState() {
	a.invalidateToolModalCache()
	a.messages = nil
	a.hiddenEventIdx = make(map[int]bool)
	a.toolResults = nil
	a.toolGroupSeq = 0
	a.liveContent = ""
	a.currentPlan = nil
	a.assistantRaw = make(map[int]string)
	a.assistantBuilders = make(map[int]*strings.Builder)
	a.assistantRendered = make(map[int]string)
	a.assistantDirty = make(map[int]bool)
	a.mdRenderer = nil
	a.configureMarkdownRenderer()
	a.thinkRaw = make(map[int]string)
	a.thinkBuilders = make(map[int]*strings.Builder)
	a.printedMessageIdx = make(map[int]bool)
	a.agentActivities = make(map[agentpkg.AgentID]*agentActivity)
	a.agentActivityOrder = nil
	a.currentAssistantIdx = -1
	a.currentThinkIdx = -1
	a.liveAssistant = liveStreamFrame{}
	a.liveThinking = liveStreamFrame{}
	a.currentApprovalIdx = -1
	a.closeToolModal()
	a.closeESMPanel()
}

func (a *App) clearQueuedInput() {
	// Aborting a run intentionally keeps the pre-session/headless prompts queued
	// so they can still start in order. Runtime-owned submissions, however, are
	// canceled through the coordinator; their watchers release any unbound input
	// resources and collapse the projection rows.
	a.cancelPendingSubmissions()
	a.discardInputEvents()
}

func (a *App) discardInputEvents() {
	a.inputQueueMu.Lock()
	a.inputQueue = a.inputQueue[:0]
	a.inputQueueTickActive = false
	a.inputQueueTickLate = 0
	a.lastInputTime = time.Time{}
	a.lastInputEventTime = time.Time{}
	a.inputQueueMu.Unlock()
}
