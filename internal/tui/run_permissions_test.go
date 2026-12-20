package tui

import (
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tui/i18n"
	"github.com/rivo/uniseg"
)

func runPermissionsFooterApp() *App {
	return &App{
		width:      160,
		mode:       "yolo",
		model:      &provider.Model{Name: "test-model"},
		translator: i18n.New(i18n.LanguageEN),
	}
}

func attachRunPermissions(app *App, permissions *agentruntime.RunPermissions) {
	run := &tuiRun{id: permissions.RunID, mode: permissions.Mode}
	run.permissions.Store(permissions)
	app.run = run
}

func TestRunPermissionsFooterSummary(test *testing.T) {
	app := runPermissionsFooterApp()
	permissions := &agentruntime.RunPermissions{
		RunID:        "run-1",
		Mode:         "plan",
		SandboxLevel: "strict",
		Backend:      "bwrap",
		Target:       "ssh",
		Hosting:      "exec-server-resident",
		Reviewer:     "user",
		Restrictions: []string{"strict_read_only", "source_forced"},
	}
	attachRunPermissions(app, permissions)
	app.mode = "plan"

	footer := stripANSI(app.renderBuiltinFooter())
	for _, want := range []string{
		"Permissions · ",
		"default approver user",
		"target SSH",
		"hosting resident",
		"strict read-only, source-forced",
	} {
		if !strings.Contains(footer, want) {
			test.Fatalf("footer = %q, want %q", footer, want)
		}
	}
	if strings.Contains(footer, "next mode") {
		test.Fatalf("footer marked a matching selection as next mode: %q", footer)
	}
}

func TestRunPermissionsFooterMarksNextMode(test *testing.T) {
	app := runPermissionsFooterApp()
	permissions := &agentruntime.RunPermissions{RunID: "run-1", Mode: "plan", SandboxLevel: "standard", Reviewer: "ai"}
	attachRunPermissions(app, permissions)
	app.mode = "agent"

	footer := stripANSI(app.renderBuiltinFooter())
	if !strings.Contains(footer, "next mode") || !strings.Contains(footer, "🔧 AGENT") {
		test.Fatalf("footer did not mark the differing selection as next mode: %q", footer)
	}
	if !strings.Contains(footer, "🗒 PLAN") {
		test.Fatalf("footer lost the Run's current mode: %q", footer)
	}
}

func TestRunPermissionsFooterSandboxFromSnapshot(test *testing.T) {
	app := runPermissionsFooterApp()
	app.sandboxInfo = "🔓 No sandbox"
	app.mode = "plan"
	permissions := &agentruntime.RunPermissions{
		RunID: "run-1", Mode: "plan", SandboxLevel: "strict", Backend: "bwrap", Reviewer: "user",
	}
	attachRunPermissions(app, permissions)

	footer := stripANSI(app.renderBuiltinFooter())
	for _, want := range []string{"🗒 PLAN", "sandbox Strict [bwrap]", "default approver user"} {
		if !strings.Contains(footer, want) {
			test.Fatalf("footer = %q, want snapshot sandbox %q", footer, want)
		}
	}
	if strings.Contains(footer, "No sandbox") {
		test.Fatalf("footer kept the stale sandbox info: %q", footer)
	}
}

func TestRunPermissionsFooterSandboxUnavailableFromSnapshot(test *testing.T) {
	app := runPermissionsFooterApp()
	app.sandboxInfo = "🔓 No sandbox"
	permissions := &agentruntime.RunPermissions{
		RunID: "run-1", Mode: "yolo", SandboxLevel: "strict", Backend: "bwrap", Reviewer: "ai",
		Restrictions: []string{"sandbox_unavailable"},
	}
	attachRunPermissions(app, permissions)

	footer := stripANSI(app.renderBuiltinFooter())
	if !strings.Contains(footer, app.translator.Text(i18n.MsgPermSandboxUnavailable)) {
		test.Fatalf("footer did not surface the snapshot sandbox unavailable state: %q", footer)
	}
	if strings.Contains(footer, "No sandbox") {
		test.Fatalf("footer kept the stale sandbox info: %q", footer)
	}
}

func TestRunPermissionsFooterHiddenWithoutSnapshot(test *testing.T) {
	app := runPermissionsFooterApp()
	app.run = &tuiRun{id: "run-1", mode: "agent"}
	footer := stripANSI(app.renderBuiltinFooter())
	if strings.Contains(footer, "Permissions") || strings.Contains(footer, "default approver") {
		test.Fatalf("footer invented permissions without a snapshot: %q", footer)
	}
}

func TestRunPermissionsFooterIgnoresStaleRunID(test *testing.T) {
	app := runPermissionsFooterApp()
	permissions := &agentruntime.RunPermissions{RunID: "run-old", Mode: "agent", SandboxLevel: "standard", Reviewer: "ai"}
	run := &tuiRun{id: "run-new", mode: "agent"}
	run.permissions.Store(permissions)
	app.run = run

	footer := stripANSI(app.renderBuiltinFooter())
	if strings.Contains(footer, "Permissions") {
		test.Fatalf("footer displayed another Run's permissions: %q", footer)
	}
}

func TestRunPermissionsFooterStaysInsideNarrowWidth(test *testing.T) {
	app := runPermissionsFooterApp()
	app.width = 48
	app.waitingForApproval = true
	permissions := &agentruntime.RunPermissions{
		RunID: "run-1", Mode: "yolo", SandboxLevel: "strict", Target: "ssh",
		Hosting: "exec-server-resident", Reviewer: "none",
		Restrictions: []string{"sandbox_unavailable", "strict_read_only", "planning", "source_forced"},
	}
	attachRunPermissions(app, permissions)

	footer := stripANSI(app.renderBuiltinFooter())
	for index, line := range strings.Split(footer, "\n") {
		if width := uniseg.StringWidth(line); width > app.width {
			test.Fatalf("footer line %d width = %d, want <= %d: %q", index, width, app.width, line)
		}
	}
	if !strings.Contains(footer, "APPROVAL REQUIRED") {
		test.Fatalf("permissions summary squeezed the approval alert: %q", footer)
	}
}
