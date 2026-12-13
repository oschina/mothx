package desktop

import (
	"encoding/json"
	"strings"
	"sync/atomic"
)

// This file owns the Native Runtime diagnostics projection. Connection state
// and stderr are shell facts; mothx/doctor is the shared Runtime's check
// projection. The client never reads settings, the database, or a provider
// directly to diagnose them.

type doctorCheckView struct {
	ID     string `json:"id,omitempty"`
	Title  string `json:"title,omitempty"`
	Status string `json:"status,omitempty"`
	Detail string `json:"detail,omitempty"`
	Fix    string `json:"fix,omitempty"`
}

type doctorResultView struct {
	Version string            `json:"version,omitempty"`
	Checks  []doctorCheckView `json:"checks"`
}

type runtimePanelState struct {
	Doctor        *doctorResultView
	DoctorLoading bool
	DoctorErr     string
	DoctorStatus  string
	Seq           int64
}

func (a *nativeApp) doctorCapable() bool {
	return a.featureEnabled("doctor")
}

func (a *nativeApp) runDoctor() {
	if !a.doctorCapable() || a.runtime.DoctorLoading {
		return
	}
	client := a.client()
	if client == nil {
		a.runtime.DoctorErr = "尚未连接到 MothX ACP。"
		return
	}
	cwd := a.workspace
	if cwd == "" {
		cwd = a.draftCwd
	}
	params := map[string]any{}
	if strings.TrimSpace(cwd) != "" {
		params["cwd"] = cwd
	}
	seq := atomic.AddInt64(&a.runtime.Seq, 1)
	startReloadSeq := atomic.LoadInt64(&a.reloadSeq)
	a.runtime.DoctorLoading = true
	a.runtime.DoctorErr = ""
	a.runtime.DoctorStatus = "正在运行诊断…"
	go func() {
		raw, err := client.Call("mothx/doctor", params)
		a.dispatch(func() {
			r := &a.runtime
			if seq == atomic.LoadInt64(&r.Seq) {
				// Only one doctor run is in flight at a time, so the latest run
				// owns the loading flag even when its answer is stale because
				// the connection changed. Left set, the flag disabled the
				// button until the app restarted.
				r.DoctorLoading = false
			}
			if seq != atomic.LoadInt64(&r.Seq) || startReloadSeq != atomic.LoadInt64(&a.reloadSeq) {
				return
			}
			if err != nil {
				r.DoctorErr = "诊断失败：" + err.Error()
				r.DoctorStatus = ""
				return
			}
			var result doctorResultView
			if err := json.Unmarshal(raw, &result); err != nil {
				r.DoctorErr = "诊断响应无效：" + err.Error()
				r.DoctorStatus = ""
				return
			}
			r.Doctor = &result
			r.DoctorStatus = "诊断完成"
		})
	}()
}

func (a *nativeApp) reconnectACP() {
	if a.closing.Load() {
		return
	}
	old := a.client()
	a.setClient(nil)
	a.conn = connStarting
	a.connErr = ""
	a.stderr = nil
	// Reset the capability snapshot without publishing an empty one: the new
	// child has not advertised anything yet, and an "initialized" empty set
	// would make panels render their unsupported fallback.
	a.featuresMu.Lock()
	a.features = make(map[string]bool)
	a.featuresReady = false
	a.featuresMu.Unlock()
	a.sessions = nil
	a.sessionsLoaded = false
	a.sessionsErr = ""
	a.sessionStates = make(map[string]sessionSnapshot)
	a.projects = nil
	a.projectsLoaded = false
	a.projectsErr = ""
	atomic.AddInt64(&a.projectsSeq, 1)
	a.currentSession = ""
	a.loadingSession = ""
	a.currentTitle = ""
	a.running = false
	a.creatingSession = false
	a.status = "正在重新连接 ACP…"
	a.clearPendingWorktreeOpen()
	a.resetTranscript()
	a.invalidateHistoryPanel()
	a.invalidateKnowledgePanel()
	a.invalidateCronPanel()
	a.invalidateSkillsPanel()
	a.invalidateSkillHubPanel()
	a.invalidateSubagentPanel()
	a.subagentRosters = make(map[string][]subagentInfoView)
	a.closeArtifactPreview()
	a.closeWorktreePanel()
	a.invalidateMCPPanel()
	a.invalidateDoctorPanel()
	if old != nil {
		old.Close()
	}
	go a.connect()
}

// invalidateDoctorPanel drops the previous connection's diagnostics and makes
// an in-flight doctor run stale, so reconnecting never leaves the button busy.
func (a *nativeApp) invalidateDoctorPanel() {
	atomic.AddInt64(&a.runtime.Seq, 1)
	a.runtime = runtimePanelState{}
}

// rollbackRuntimeBinaryIfPending restores the previous runtime binary when
// a user-selected executable failed to start or initialize, mirroring
// Desktop's failed-switch rollback. It runs on the UI thread inside the
// connect failure dispatch and retries once with the restored preference so
// a bad switch cannot strand the shell. The pending flag is cleared first,
// so a second failure surfaces normally instead of looping.
func (a *nativeApp) rollbackRuntimeBinaryIfPending() {
	if !a.binaryRollbackPending {
		return
	}
	previous := a.binaryRollbackPrevious
	a.binaryRollbackPending = false
	a.binaryRollbackPrevious = ""
	setRuntimeBinaryPreference(previous, true)
	addDiagnostic("info", "runtime binary rolled back to: "+previous)
	a.showErrorToast("所选运行时无法启动，已回退到之前的二进制")
	go a.connect()
}

func doctorStatusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "ok", "pass", "passed":
		return "正常"
	case "warn", "warning":
		return "警告"
	case "error", "fail", "failed":
		return "失败"
	case "":
		return "未知"
	default:
		return status
	}
}
