package tui

import (
	"strings"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tui/i18n"
)

func (app *App) runPermissionsSnapshot() *agentruntime.RunPermissions {
	if app == nil || app.run == nil {
		return nil
	}
	permissions := app.run.permissions.Load()
	if permissions == nil || permissions.RunID == "" || permissions.RunID != app.run.id {
		return nil
	}
	if !agentruntime.IsValidMode(permissions.Mode) {
		return nil
	}
	switch permissions.SandboxLevel {
	case sandbox.LevelStandard.String(), sandbox.LevelStrict.String(), sandbox.LevelNone.String():
	default:
		return nil
	}
	switch permissions.Reviewer {
	case "ai", "user", "none":
	default:
		return nil
	}
	return permissions
}

func (app *App) footerRunPermissionsSummary(permissions *agentruntime.RunPermissions) string {
	if permissions == nil {
		return ""
	}
	parts := make([]string, 0, 5)
	if label := app.footerReviewerLabel(permissions.Reviewer); label != "" {
		parts = append(parts, app.translator.Text(i18n.MsgFooterPermReviewer, label))
	}
	if label := app.footerTargetLabel(permissions.Target); label != "" {
		parts = append(parts, app.translator.Text(i18n.MsgFooterPermTarget, label))
	}
	if label := app.footerHostingLabel(permissions.Hosting); label != "" {
		parts = append(parts, app.translator.Text(i18n.MsgFooterPermHosting, label))
	}
	if labels := app.footerRestrictionLabels(permissions.Restrictions); len(labels) > 0 {
		parts = append(parts, app.translator.Text(i18n.MsgFooterPermRestrictions, strings.Join(labels, ", ")))
	}
	if app.mode != "" && app.mode != permissions.Mode {
		parts = append(parts, app.translator.Text(i18n.MsgFooterPermNextMode, footerModeLabel(app.mode)))
	}
	return strings.Join(parts, " · ")
}

func (app *App) footerSandboxInfo(permissions *agentruntime.RunPermissions) string {
	if permissions == nil {
		return ""
	}
	for _, restriction := range permissions.Restrictions {
		if restriction == "sandbox_unavailable" {
			return app.translator.Text(i18n.MsgPermSandboxUnavailable)
		}
	}
	level := app.footerSandboxLevelLabel(permissions.SandboxLevel)
	if level == "" {
		return ""
	}
	backend := app.footerBackendLabel(permissions.Backend)
	if backend == "" {
		return app.translator.Text(i18n.MsgFooterPermSandbox, level)
	}
	return app.translator.Text(i18n.MsgFooterPermSandbox, level+" ["+backend+"]")
}

func (app *App) footerSandboxLevelLabel(value string) string {
	switch value {
	case sandbox.LevelStandard.String():
		return app.translator.Text(i18n.MsgPermValueStandard)
	case sandbox.LevelStrict.String():
		return app.translator.Text(i18n.MsgPermValueStrict)
	case sandbox.LevelNone.String():
		return app.translator.Text(i18n.MsgPermValueOff)
	}
	return ""
}

func (app *App) footerBackendLabel(value string) string {
	switch value {
	case "bwrap", "sandbox-exec":
		return value
	case "windows-token":
		return app.translator.Text(i18n.MsgPermValueWindowsToken)
	case "none":
		return app.translator.Text(i18n.MsgPermValueOff)
	}
	return ""
}

func (app *App) footerReviewerLabel(value string) string {
	switch value {
	case "ai":
		return app.translator.Text(i18n.MsgPermValueAI)
	case "user":
		return app.translator.Text(i18n.MsgPermValueUser)
	case "none":
		return app.translator.Text(i18n.MsgPermValueNone)
	}
	return ""
}

func (app *App) footerTargetLabel(value string) string {
	switch value {
	case "local":
		return app.translator.Text(i18n.MsgPermValueLocal)
	case "ssh":
		return "SSH"
	}
	return ""
}

func (app *App) footerHostingLabel(value string) string {
	switch value {
	case "exec-server":
		return app.translator.Text(i18n.MsgPermValueOnDemand)
	case "exec-server-resident":
		return app.translator.Text(i18n.MsgPermValueResident)
	}
	return ""
}

func (app *App) footerRestrictionLabels(values []string) []string {
	labels := make([]string, 0, len(values))
	for _, value := range values {
		switch value {
		case "sandbox_unavailable":
			labels = append(labels, app.translator.Text(i18n.MsgPermSandboxUnavailable))
		case "strict_read_only":
			labels = append(labels, app.translator.Text(i18n.MsgPermStrictReadOnly))
		case "planning":
			labels = append(labels, app.translator.Text(i18n.MsgPermPlanning))
		case "source_forced":
			labels = append(labels, app.translator.Text(i18n.MsgPermSourceForced))
		}
	}
	return labels
}
