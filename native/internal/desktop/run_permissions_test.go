package desktop

import "testing"

func runPermissionsFixture(runID string) *runPermissions {
	return &runPermissions{
		RunID: runID, Mode: "yolo", SandboxLevel: "strict", Backend: "bwrap",
		Target: "ssh", Hosting: "exec-server-resident", Reviewer: "user",
		Restrictions: []string{"strict_read_only", "source_forced"},
	}
}

func TestRunPermissionsEventRequiresFeatureAndMatchingRun(test *testing.T) {
	app := testApp()
	app.currentSession = "s1"
	app.setFeatures(map[string]bool{"runPermissions": true})

	permissions := runPermissionsFixture("run-1")
	app.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "run_status", Status: "running", RunID: "run-1", RunPermissions: permissions})
	if app.runPermissions != permissions || !app.running {
		test.Fatalf("matching run_status projection = %+v running=%v", app.runPermissions, app.running)
	}

	app.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "run_status", Status: "running", RunID: "run-2", RunPermissions: permissions})
	if app.runPermissions != nil {
		test.Fatalf("mismatched runId projection was kept: %+v", app.runPermissions)
	}

	app.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "run_status", Status: "running", RunID: "run-3"})
	if app.runPermissions != nil {
		test.Fatalf("old endpoint without runPermissions leaked state: %+v", app.runPermissions)
	}
}

func TestRunPermissionsHideWithoutCapability(test *testing.T) {
	app := testApp()
	app.currentSession = "s1"
	permissions := runPermissionsFixture("run-1")
	app.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "run_status", Status: "running", RunID: "run-1", RunPermissions: permissions})
	if app.runPermissions != nil || app.activeRunPermissions() != nil {
		test.Fatalf("permissions rendered without the capability: %+v", app.runPermissions)
	}
}

func TestRunPermissionsSessionResultMatchesActiveRun(test *testing.T) {
	app := testApp()
	app.currentSession = "s1"
	app.setFeatures(map[string]bool{"runPermissions": true})
	permissions := runPermissionsFixture("run-1")

	app.applySessionResult(sessionResult{
		SessionID:      "s1",
		RunPermissions: permissions,
		Execution:      &executionState{Busy: true, ActiveRun: &executionActiveRun{RunID: "run-1"}},
	})
	app.running = true
	if app.runPermissions != permissions {
		test.Fatalf("session result projection = %+v", app.runPermissions)
	}

	app.applySessionResult(sessionResult{
		SessionID:      "s1",
		RunPermissions: permissions,
		Execution:      &executionState{Busy: true, ActiveRun: &executionActiveRun{RunID: "run-2"}},
	})
	if app.runPermissions != nil {
		test.Fatalf("session result with another active Run was kept: %+v", app.runPermissions)
	}

	app.applySessionResult(sessionResult{SessionID: "s1", Execution: &executionState{ActiveRun: &executionActiveRun{RunID: "run-1"}}})
	if app.runPermissions != nil {
		test.Fatalf("session result without runPermissions leaked state: %+v", app.runPermissions)
	}
}

func TestRunPermissionsClearOnTerminalAndSessionSwitch(test *testing.T) {
	app := testApp()
	app.sessionStates = make(map[string]sessionSnapshot)
	app.currentSession = "s1"
	app.running = true
	app.setFeatures(map[string]bool{"runPermissions": true})
	permissions := runPermissionsFixture("run-1")
	app.runPermissions = permissions

	app.handleSessionEvent(sessionEvent{SessionID: "s1", Event: "terminal", Status: "completed"})
	if app.runPermissions != nil || app.running {
		test.Fatalf("terminal did not clear permissions: %+v running=%v", app.runPermissions, app.running)
	}

	app.runPermissions = permissions
	app.running = true
	app.selectSessionState("s2")
	if app.runPermissions != nil || app.running {
		test.Fatalf("switching away kept another session's permissions: %+v running=%v", app.runPermissions, app.running)
	}
	app.selectSessionState("s1")
	if app.runPermissions != permissions || !app.running {
		test.Fatalf("switching back lost this session's permissions: %+v running=%v", app.runPermissions, app.running)
	}
}

func TestRunPermissionsSessionResultRejectsDifferentExecutionSession(test *testing.T) {
	app := testApp()
	app.currentSession = "s1"
	app.setFeatures(map[string]bool{"runPermissions": true})
	permissions := runPermissionsFixture("run-1")

	app.applySessionResult(sessionResult{
		SessionID:      "s1",
		RunPermissions: permissions,
		Execution:      &executionState{SessionID: "s2", ActiveRun: &executionActiveRun{RunID: "run-1"}},
	})
	if app.runPermissions != nil {
		test.Fatalf("permissions from another execution session were kept: %+v", app.runPermissions)
	}
}

func TestRunPermissionsRequireKnownMode(test *testing.T) {
	for _, mode := range []string{"agent", "yolo", "os", "plan"} {
		perms := runPermissionsFixture("run-1")
		perms.Mode = mode
		if !validRunPermissions(perms) {
			test.Fatalf("known mode %q was rejected", mode)
		}
	}
	for _, mode := range []string{"", "auto", "invalid", " yolo"} {
		perms := runPermissionsFixture("run-1")
		perms.Mode = mode
		if validRunPermissions(perms) {
			test.Fatalf("unknown mode %q was accepted", mode)
		}
	}
}

func TestRunPermissionsRowsShowSnapshotFields(test *testing.T) {
	app := testApp()
	app.setFeatures(map[string]bool{"runPermissions": true})
	app.running = true
	app.runPermissions = runPermissionsFixture("run-1")
	app.runPermissions.Restrictions = []string{"sandbox_unavailable", "strict_read_only"}

	rows := app.runPermissionRows()
	for _, want := range []string{"沙箱 · 严格", "后端 · bwrap", "限制 · 沙箱不可用, 严格只读"} {
		found := false
		for _, row := range rows {
			if row == want {
				found = true
			}
		}
		if !found {
			test.Fatalf("permission rows = %q, want %q", rows, want)
		}
	}
}

func TestRunPermissionsTaskMonitorEnglishLabels(test *testing.T) {
	app := taskMonitorTestApp(test)
	SetLocale("en")
	test.Cleanup(func() { SetLocale("zh") })
	app.setFeatures(map[string]bool{"runPermissions": true, "subagentPanel": true, "manageSkills": true, "manageMcp": true})
	app.running = true
	app.mode = "agent"
	app.runPermissions = runPermissionsFixture("run-1")

	tester := newTestWindow(test, func() {
		themePalette := app.applyTheme()
		app.taskMonitorView(themePalette)
	}, float32(nativeTaskMonitorWidth), 760)
	for _, want := range []string{
		"Mode · Yolo", "Default approver · User", "Target · SSH", "Hosting · Resident",
		"Restrictions · Strict read-only, Source-forced", "Next mode · Agent",
	} {
		if !textPresent(tester, want) {
			test.Fatalf("English task monitor missing %q: %q", want, tester.Texts())
		}
	}
}

func TestRunPermissionsTaskMonitorProjectsRunModeAndNextMode(test *testing.T) {
	app := taskMonitorTestApp(test)
	app.setFeatures(map[string]bool{"runPermissions": true, "subagentPanel": true, "manageSkills": true, "manageMcp": true})
	app.running = true
	app.mode = "agent"
	app.runPermissions = runPermissionsFixture("run-1")

	tester := newTestWindow(test, func() {
		themePalette := app.applyTheme()
		app.taskMonitorView(themePalette)
	}, float32(nativeTaskMonitorWidth), 760)
	for _, want := range []string{
		"模式 · Yolo", "默认审批者 · 用户", "目标 · SSH", "托管 · 常驻",
		"限制 · 严格只读, 来源强制", "下次模式 · Agent",
	} {
		if !textPresent(tester, want) {
			test.Fatalf("task monitor missing %q: %q", want, tester.Texts())
		}
	}

	app.setFeatures(map[string]bool{"subagentPanel": true, "manageSkills": true, "manageMcp": true})
	tester.Close()
	tester = newTestWindow(test, func() {
		themePalette := app.applyTheme()
		app.taskMonitorView(themePalette)
	}, float32(nativeTaskMonitorWidth), 760)
	if textPresent(tester, "默认审批者 · 用户") || textPresent(tester, "下次模式 · Agent") {
		test.Fatalf("permissions rendered without the capability: %q", tester.Texts())
	}
}
