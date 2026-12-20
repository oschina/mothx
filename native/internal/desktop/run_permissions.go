package desktop

import "strings"

func (app *nativeApp) applyRunPermissionsFromResult(res sessionResult) {
	if !app.featureEnabled("runPermissions") || !validRunPermissions(res.RunPermissions) {
		app.runPermissions = nil
		return
	}
	if res.Execution == nil || res.Execution.ActiveRun == nil || res.Execution.ActiveRun.RunID == "" {
		app.runPermissions = nil
		return
	}
	if res.Execution.SessionID != "" && res.Execution.SessionID != res.SessionID {
		app.runPermissions = nil
		return
	}
	if res.Execution.ActiveRun.RunID != res.RunPermissions.RunID {
		app.runPermissions = nil
		return
	}
	app.runPermissions = res.RunPermissions
}

func (app *nativeApp) projectRunPermissionsEvent(ev sessionEvent) {
	if !app.featureEnabled("runPermissions") || ev.Status != "running" || ev.RunID == "" || !validRunPermissions(ev.RunPermissions) || ev.RunPermissions.RunID != ev.RunID {
		app.runPermissions = nil
		return
	}
	app.runPermissions = ev.RunPermissions
}

func (app *nativeApp) activeRunPermissions() *runPermissions {
	if !app.featureEnabled("runPermissions") || !app.running || !validRunPermissions(app.runPermissions) {
		return nil
	}
	return app.runPermissions
}

func validRunPermissions(perms *runPermissions) bool {
	if perms == nil || strings.TrimSpace(perms.RunID) == "" || strings.TrimSpace(perms.Mode) == "" {
		return false
	}
	switch perms.Mode {
	case "agent", "yolo", "os", "plan":
	default:
		return false
	}
	if perms.Mode != strings.TrimSpace(perms.Mode) {
		return false
	}
	switch perms.Reviewer {
	case "ai", "user", "none":
	default:
		return false
	}
	switch perms.SandboxLevel {
	case "standard", "strict", "none":
	default:
		return false
	}
	return true
}

func (app *nativeApp) runPermissionNextModeLabel() string {
	perms := app.activeRunPermissions()
	if perms == nil || app.mode == "" || app.mode == perms.Mode {
		return ""
	}
	return app.modeValueLabel(app.mode)
}

func runPermissionReviewerLabel(value string) string {
	switch value {
	case "ai":
		return T("AI")
	case "user":
		return T("用户")
	case "none":
		return T("无")
	}
	return ""
}

func runPermissionSandboxLabel(value string) string {
	switch value {
	case "standard":
		return T("标准")
	case "strict":
		return T("严格")
	case "none":
		return T("无")
	}
	return ""
}

func runPermissionBackendLabel(value string) string {
	switch value {
	case "bwrap", "sandbox-exec":
		return value
	case "windows-token":
		return T("Windows 令牌")
	case "none":
		return T("无")
	}
	return ""
}

func runPermissionTargetLabel(value string) string {
	switch value {
	case "local":
		return T("本地")
	case "ssh":
		return "SSH"
	}
	return ""
}

func runPermissionHostingLabel(value string) string {
	switch value {
	case "exec-server":
		return T("按需")
	case "exec-server-resident":
		return T("常驻")
	}
	return ""
}

func runPermissionRestrictionLabels(values []string) []string {
	labels := make([]string, 0, len(values))
	for _, value := range values {
		switch value {
		case "sandbox_unavailable":
			labels = append(labels, T("沙箱不可用"))
		case "strict_read_only":
			labels = append(labels, T("严格只读"))
		case "planning":
			labels = append(labels, T("规划"))
		case "source_forced":
			labels = append(labels, T("来源强制"))
		}
	}
	return labels
}

func (app *nativeApp) runPermissionRows() []string {
	perms := app.activeRunPermissions()
	if perms == nil {
		return nil
	}
	rows := []string{Tf("模式 · %s", app.modeValueLabel(perms.Mode))}
	if label := runPermissionSandboxLabel(perms.SandboxLevel); label != "" {
		rows = append(rows, Tf("沙箱 · %s", label))
	}
	if label := runPermissionBackendLabel(perms.Backend); label != "" {
		rows = append(rows, Tf("后端 · %s", label))
	}
	if label := runPermissionTargetLabel(perms.Target); label != "" {
		rows = append(rows, Tf("目标 · %s", label))
	}
	if label := runPermissionHostingLabel(perms.Hosting); label != "" {
		rows = append(rows, Tf("托管 · %s", label))
	}
	if label := runPermissionReviewerLabel(perms.Reviewer); label != "" {
		rows = append(rows, Tf("默认审批者 · %s", label))
	}
	if labels := runPermissionRestrictionLabels(perms.Restrictions); len(labels) > 0 {
		rows = append(rows, Tf("限制 · %s", strings.Join(labels, ", ")))
	}
	if label := app.runPermissionNextModeLabel(); label != "" {
		rows = append(rows, Tf("下次模式 · %s", label))
	}
	return rows
}
