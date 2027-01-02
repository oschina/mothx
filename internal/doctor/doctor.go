// Package doctor owns the machine-readable installation and runtime checks.
// CLI and ACP deliberately render this same result instead of maintaining
// separate diagnostic implementations.
package doctor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	database "github.com/oschina/mothx/internal/db"
	"github.com/oschina/mothx/internal/mcp"
	"github.com/oschina/mothx/internal/platform"
	providerfactory "github.com/oschina/mothx/internal/provider/factory"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/serve"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/skills"
	appversion "github.com/oschina/mothx/internal/version"
)

const (
	StatusOK    = "ok"
	StatusWarn  = "warn"
	StatusError = "error"
	StatusSkip  = "skip"
)

type Check struct {
	Services  *sandbox.ServiceCapabilities `json:"services,omitempty"`
	Readiness *sandbox.ReadinessDiagnostic `json:"readiness,omitempty"`
	ID        string                       `json:"id"`
	Status    string                       `json:"status"`
	Title     string                       `json:"title"`
	Detail    string                       `json:"detail,omitempty"`
	Fix       string                       `json:"fix,omitempty"`
}

type Response struct {
	OK      bool    `json:"ok"`
	Version string  `json:"version"`
	Summary string  `json:"summary"`
	Checks  []Check `json:"checks"`
	// Repairs is present only when the caller asked for a session-content repair.
	// It records what each attempt changed (or why it deferred/failed) so the
	// machine-readable output stays a faithful account of the side effects.
	Repairs []SessionContentRepair `json:"repairs,omitempty"`
}

// Options configures one diagnosis run.
type Options struct {
	// CWD scopes project-level checks. An empty value means the process cwd.
	CWD string
	// Version overrides the reported CLI version (tests and ACP pass it in).
	Version string
	// RepairSessionContent adopts split session content before the checks run.
	// "all" repairs every split session; any other value is treated as a session
	// ID. An empty value performs no writes.
	RepairSessionContent string
	CleanSandboxCache    bool
	ExecServer           string
	ProbeHosting         bool
	CheckReadiness       bool
}

// Run performs all doctor checks for cwd. An empty cwd means the process cwd.
// It does not print or mutate configuration, making it safe for ACP requests.
func Run(cwd, version string) Response {
	return RunWithOptions(Options{CWD: cwd, Version: version})
}

// RunWithOptions performs the checks and, when requested, repairs split session
// content first so the reported checks describe the post-repair state.
func RunWithOptions(opts Options) Response {
	cwd, version := opts.CWD, opts.Version
	if strings.TrimSpace(version) == "" {
		version = appversion.Current()
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if abs, err := filepath.Abs(cwd); err == nil {
		cwd = abs
	}

	checks := make([]Check, 0, 40)
	checks = append(checks, Check{ID: "cli", Status: StatusOK, Title: "mothx CLI", Detail: version})
	checks = append(checks, checkEnvironment(cwd)...)
	settings, settingsErr := config.LoadSettingsFor(cwd)
	checks = append(checks, checkSettingsFiles(cwd, settingsErr))
	checks = append(checks, checkConfigFiles(cwd, settingsErr)...)
	var repairs []SessionContentRepair
	if settingsErr != nil {
		checks = append(checks, Check{ID: "provider.default", Status: StatusError, Title: "Default provider", Detail: "settings unavailable", Fix: "Fix settings.json syntax"})
	} else {
		checks = append(checks, checkProvider(settings)...)
		checks = append(checks, checkConfiguredProviders(settings)...)
		checks = append(checks, checkEnvironmentOverrides()...)
		if strings.TrimSpace(opts.RepairSessionContent) != "" {
			repairs = RepairSessionContent(context.Background(), settings, opts.RepairSessionContent)
		}
	}
	checks = append(checks, checkSandbox(cwd, settings, opts.CleanSandboxCache)...)
	hostingSettings := settings
	if settingsErr != nil {
		hostingSettings = nil
	}
	hosting, err := agentruntime.InspectHostingWithOptions(context.Background(), cwd, hostingSettings, agentruntime.HostingInspection{
		Probe: opts.ProbeHosting, CheckReadiness: opts.CheckReadiness,
	})
	checks = append(checks, hostingCheck(hosting, err))
	if opts.CheckReadiness {
		checks = append(checks, readinessCheck(hosting.Readiness))
	}
	services := sandbox.RunnerServiceCapabilities()
	checks = append(checks, Check{
		ID: "sandbox.services", Title: "Runner service capabilities", Status: StatusSkip, Services: services,
		Detail: "stderr diagnostics: " + strings.Join(services.Diagnostics, ", ") + "; no service queries enabled; no service contacted",
	})
	if opts.ExecServer != "" && !opts.CheckReadiness {
		check := Check{ID: "sandbox.exec_server", Title: "Local exec-server", Status: StatusOK,
			Detail: "protocol=v1, platform=linux, backend=bwrap, mode=standard, network=not-isolated (handshake only)"}
		if err := sandbox.ProbeExecServer(context.Background(), opts.ExecServer, cwd); err != nil {
			check.Status, check.Detail = StatusError, err.Error()
		}
		checks = append(checks, check)
	}
	checks = append(checks, checkMCP(cwd)...)
	checks = append(checks, checkSessions(settings))
	checks = append(checks, checkSessionIntegrity(settings))
	checks = append(checks, checkSessionContentStore(settings))
	checks = append(checks, checkSessionTurnBoundaries(settings))
	checks = append(checks, checkSQLiteDriver())
	checks = append(checks, checkSkills(cwd, settings)...)
	checks = append(checks, checkContext(cwd, settings)...)

	result := Response{OK: true, Version: version, Checks: checks, Repairs: repairs}
	for _, check := range checks {
		if check.Status == StatusError {
			result.OK = false
			if result.Summary == "" {
				result.Summary = summaryFor(check)
			}
		}
	}
	if result.Summary == "" {
		for _, check := range checks {
			if check.Status == StatusWarn {
				result.Summary = summaryFor(check)
				break
			}
		}
	}
	if result.Summary == "" {
		result.Summary = "All checks passed"
	}
	return result
}

// checkSQLiteDriver reports the driver capabilities internal/db enables for
// every SQLite connection, so an operator can see whether the cross-process
// locking hardening is actually in effect.
func checkSQLiteDriver() Check {
	features := database.DriverFeatureStatus()
	detail := fmt.Sprintf("ofd_locks=%v, strict_pragmas=%v, defensive=%v, fdatasync=%v",
		features.OFDLocking, features.StrictPragmas, features.Defensive, features.Fdatasync)
	check := Check{ID: "sqlite.driver", Status: StatusOK, Title: "SQLite driver", Detail: detail}
	if runtime.GOOS == "linux" && !features.OFDLocking {
		check.Status = StatusWarn
		check.Detail = detail + " (POSIX record locks: closing any descriptor of the database file strips SQLite's writer lock)"
		check.Fix = "Set " + database.EnvOFDLocking + "=1, or check that the kernel and filesystem support OFD locks"
	}
	return check
}

func checkEnvironment(cwd string) []Check {
	checks := []Check{
		{ID: "environment.os", Status: StatusOK, Title: "OS / Arch", Detail: runtime.GOOS + "/" + runtime.GOARCH},
		{ID: "environment.go", Status: StatusOK, Title: "Go version", Detail: runtime.Version()},
	}
	shell := platform.DefaultShell()
	if _, err := os.Stat(shell); err != nil {
		checks = append(checks, Check{ID: "environment.shell", Status: StatusWarn, Title: "Shell", Detail: shell + " (not found)"})
	} else {
		checks = append(checks, Check{ID: "environment.shell", Status: StatusOK, Title: "Shell", Detail: shell})
	}
	home := platform.HomeDir()
	if _, err := os.Stat(home); err != nil {
		checks = append(checks, Check{ID: "environment.home", Status: StatusError, Title: "Home directory", Detail: home + " (not accessible)"})
	} else {
		checks = append(checks, Check{ID: "environment.home", Status: StatusOK, Title: "Home directory", Detail: home})
	}
	return append(checks, checkCWD(cwd))
}

func checkCWD(cwd string) Check {
	info, err := os.Stat(cwd)
	if err != nil || !info.IsDir() {
		detail := "working directory is unavailable"
		if err != nil {
			detail = err.Error()
		}
		return Check{ID: "cwd", Status: StatusError, Title: "Working directory", Detail: detail, Fix: "Start mothx from an existing directory"}
	}
	return Check{ID: "cwd", Status: StatusOK, Title: "Working directory", Detail: cwd}
}

func checkSettingsFiles(cwd string, settingsErr error) Check {
	path := config.GlobalSettingsPath()
	if info, err := os.Stat(path); err == nil {
		if info.IsDir() {
			return Check{ID: "config", Status: StatusError, Title: "settings", Detail: path + " is a directory", Fix: "Replace settings.json with a file"}
		}
		if settingsErr != nil {
			return Check{ID: "config", Status: StatusError, Title: "settings", Detail: path + ": " + settingsErr.Error(), Fix: "Fix settings.json syntax"}
		}
		return Check{ID: "config", Status: StatusOK, Title: "settings", Detail: path}
	} else if !os.IsNotExist(err) {
		return Check{ID: "config", Status: StatusError, Title: "settings", Detail: err.Error()}
	}
	projectPath := config.ProjectPathFor(cwd, "settings.json")
	if _, err := os.Stat(projectPath); err == nil && settingsErr == nil {
		return Check{ID: "config", Status: StatusOK, Title: "settings", Detail: projectPath}
	}
	if settingsErr != nil {
		return Check{ID: "config", Status: StatusError, Title: "settings", Detail: settingsErr.Error(), Fix: "Create or fix settings.json"}
	}
	return Check{ID: "config", Status: StatusSkip, Title: "settings", Detail: path + " (not found; defaults in use)"}
}

func checkConfigFiles(cwd string, settingsErr error) []Check {
	type configFile struct {
		id    string
		title string
		path  string
	}
	files := []configFile{
		{"config.project", "Project settings", config.ProjectPathFor(cwd, "settings.json")},
		{"serve.global", "Serve config (global)", serve.ConfigPath()},
		{"serve.project", "Serve config (project)", config.ProjectPathFor(cwd, "serve.json")},
		{"mcp.global", "MCP config (global)", config.GlobalMCPPath()},
		{"mcp.project", "MCP config (project)", config.ProjectPathFor(cwd, "mcp.json")},
	}
	checks := make([]Check, 0, len(files)+1)
	for _, file := range files {
		info, err := os.Stat(file.path)
		if os.IsNotExist(err) {
			checks = append(checks, Check{ID: file.id, Status: StatusSkip, Title: file.title, Detail: file.path + " (not found)"})
			continue
		}
		if err != nil {
			checks = append(checks, Check{ID: file.id, Status: StatusError, Title: file.title, Detail: err.Error()})
			continue
		}
		if info.IsDir() {
			checks = append(checks, Check{ID: file.id, Status: StatusError, Title: file.title, Detail: file.path + " is a directory"})
			continue
		}
		checks = append(checks, Check{ID: file.id, Status: StatusOK, Title: file.title, Detail: file.path})
	}
	status := StatusOK
	detail := "loaded successfully"
	if settingsErr != nil {
		status = StatusError
		detail = "failed to parse settings"
	}
	checks = append(checks, Check{ID: "config.parse", Status: status, Title: "Settings parse", Detail: detail})
	return checks
}

func checkProvider(settings *config.Settings) []Check {
	return ValidateProvider(settings, settings.DefaultProvider, settings.DefaultModel)
}

// ValidateProvider applies the same provider/model checks to an explicit ACP
// selection as the default-provider doctor check.
func ValidateProvider(settings *config.Settings, providerName, modelID string) []Check {
	if settings == nil {
		return []Check{{ID: "provider.default", Status: StatusError, Title: "Default provider", Detail: "settings unavailable", Fix: "Fix settings.json syntax"}}
	}
	name := strings.TrimSpace(providerName)
	model := strings.TrimSpace(modelID)
	if name == "" {
		return []Check{{ID: "provider.default", Status: StatusError, Title: "Default provider", Detail: "no default provider configured", Fix: "Set defaultProvider in settings.json"}}
	}
	if settings.GetProviderConfig(name) == nil && config.DefaultProviderConfig(name) == nil {
		return []Check{{ID: "provider.default", Status: StatusError, Title: "Default provider", Detail: name + ": unknown provider", Fix: "Add the provider to settings.json"}}
	}
	pc := config.ResolveProviderConfig(name, settings)
	if pc == nil || strings.TrimSpace(pc.BaseURL) == "" {
		return []Check{{ID: "provider.default", Status: StatusError, Title: "Default provider", Detail: name + ": missing base URL", Fix: "Set " + name + ".baseUrl"}}
	}
	apiKey := strings.TrimSpace(settings.ResolveKey(name))
	if pc.CredentialRef == "" && (apiKey == "" || strings.HasPrefix(apiKey, "${") || strings.HasPrefix(apiKey, "!")) {
		return []Check{{ID: "provider.default", Status: StatusError, Title: "Default provider", Detail: name + ": missing API key", Fix: "Set " + name + ".apiKey or " + apiKeyEnv(name, pc)}}
	}

	_, _, err := providerfactory.CreateWithOptions(settings, name, model, providerfactory.Options{RequireModel: true})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "model") && strings.Contains(strings.ToLower(err.Error()), "available") {
			detail := name + ": no usable model"
			if model != "" {
				detail = name + "/" + model + ": model is not available"
			}
			return []Check{
				{ID: "provider.default", Status: StatusOK, Title: "Default provider", Detail: name},
				{ID: "model.default", Status: StatusError, Title: "Default model", Detail: detail, Fix: "Choose a model listed for this provider"},
			}
		}
		return []Check{{ID: "provider.default", Status: StatusError, Title: "Default provider", Detail: name + ": configuration is unusable", Fix: "Check the provider base URL and configuration"}}
	}

	checks := []Check{{ID: "provider.default", Status: StatusOK, Title: "Default provider", Detail: name}}
	if model != "" {
		checks = append(checks, Check{ID: "model.default", Status: StatusOK, Title: "Default model", Detail: model})
	}
	return checks
}

func checkConfiguredProviders(settings *config.Settings) []Check {
	if settings == nil {
		return nil
	}
	names := make([]string, 0, len(settings.Providers))
	for name := range settings.Providers {
		names = append(names, name)
	}
	sort.Strings(names)
	checks := make([]Check, 0, len(names)+1)
	configured := 0
	for _, name := range names {
		if strings.EqualFold(name, settings.DefaultProvider) {
			continue
		}
		pc := settings.Providers[name]
		if pc == nil {
			continue
		}
		if pc.CredentialRef != "" {
			configured++
			checks = append(checks, Check{ID: "provider." + stableID(name), Status: StatusOK, Title: "Provider", Detail: name})
			continue
		}
		key := strings.TrimSpace(settings.ResolveKey(name))
		if key == "" || strings.HasPrefix(key, "${") || strings.HasPrefix(key, "!") {
			continue
		}
		configured++
		checks = append(checks, Check{ID: "provider." + stableID(name), Status: StatusOK, Title: "Provider", Detail: name})
	}
	if configured == 0 && len(names) == 0 {
		checks = append(checks, Check{ID: "providers", Status: StatusWarn, Title: "Providers", Detail: "no providers configured"})
	}
	return checks
}

func checkEnvironmentOverrides() []Check {
	overrides := []struct {
		env  string
		name string
	}{
		{"VIBECODING_PROVIDER", "defaultProvider"},
		{"VIBECODING_MODEL", "defaultModel"},
		{"VIBECODING_MODE", "defaultMode"},
		{"VIBECODING_THINKING", "defaultThinkingLevel"},
		{"MOTHX_SQLITE_QUICK_CHECK", "startup integrity checks"},
	}
	checks := make([]Check, 0, len(overrides))
	for _, override := range overrides {
		if value := os.Getenv(override.env); value != "" {
			checks = append(checks, Check{ID: "environment." + stableID(override.env), Status: StatusWarn, Title: "Environment override", Detail: override.env + " overrides " + override.name})
		}
	}
	return checks
}

func readinessCheck(result sandbox.ReadinessDiagnostic) Check {
	check := Check{ID: "sandbox.readiness", Title: "Managed readiness profile", Status: StatusError, Readiness: &result}
	switch result.Code {
	case "valid":
		check.Status = StatusOK
		check.Detail = "valid v2 profile for " + strings.Join(result.Configured, ", ") + "; no handshake or service contact; readiness unknown"
	case "unsupported_host":
		check.Detail = "requires local on-demand Linux hosting without PTY"
		check.Fix = "Set MOTHX_EXEC_SERVER to the real absolute executable path; disable SSH, resident hosting and PTY"
	case "hosting_unavailable":
		check.Detail = "local hosting configuration unavailable"
		check.Fix = "Resolve sandbox.hosting errors before checking the managed profile"
	case "unsafe_directory":
		check.Detail = "installation directory inaccessible or writable by group or others"
		check.Fix = "Use a trusted private installation directory outside the workspace"
	case "profile_missing":
		check.Detail = "managed profile missing"
		check.Fix = "Have the trusted supervisor publish a v2 profile at <executable>.readiness.json"
	case "unsafe_profile":
		check.Detail = "profile inaccessible, non-regular or not private"
		check.Fix = "Require a supervisor-managed regular file with mode 0600 and no symlinks"
	default:
		check.Detail = "Runner rejected the managed v2 profile or its target"
		check.Fix = "Verify the supervisor is alive, directory ownership and permissions, workspace and listener identity; never reuse stale profiles"
	}
	return check
}

func hostingCheck(result agentruntime.HostingDiagnostic, err error) Check {
	check := Check{ID: "sandbox.hosting", Title: "Agent command hosting", Status: StatusOK}
	if result.Target == "" {
		check.Detail = "in-process SDK (default)"
	} else {
		check.Detail = fmt.Sprintf("target=%s, resident=%t", result.Target, result.Resident)
		if result.PTY {
			check.Detail += ", pty=line"
		}
	}
	switch {
	case err != nil:
		check.Status = StatusError
		check.Detail += ": " + err.Error()
		check.Fix = "Check MOTHX_EXEC_SERVER, the trusted Runner installation and local bwrap support"
		if result.Target == "ssh" {
			check.Fix = "Check MOTHX_SSH_TARGET, MOTHX_SSH_WORKSPACE, known host key, noninteractive authentication, SSH subsystem and remote bwrap"
		} else if result.Target == "" {
			check.Fix = "Configure local or SSH hosting before using --probe-hosting"
		}
	case result.Verified:
		check.Detail += ", bound v1 handshake verified, linux/bwrap, standard, network=not-isolated (no command sent)"
	case result.Target != "":
		check.Detail += ", configuration only; run doctor --probe-hosting to verify the handshake"
	}
	return check
}

func checkSandbox(cwd string, settings *config.Settings, clean bool) []Check {
	var options sandbox.Options
	if settings != nil {
		options = settings.Sandbox.Options()
	}
	manager := sandbox.NewManagerWithOptions(cwd, options)
	check := Check{ID: "sandbox", Status: StatusWarn, Title: "Sandbox", Detail: "No sandbox backend for this platform"}
	if backend, err := manager.GetForLevel(sandbox.LevelStandard); err != nil {
		check.Detail = err.Error()
	} else {
		check.Status = StatusOK
		check.Detail = "mothx-runner / " + backend.Name()
	}
	report, err := manager.InspectCache(clean)
	cache := Check{ID: "sandbox.cache", Status: StatusOK, Title: "Runner cache", Detail: fmt.Sprintf("tasks=%d, bytes=%d", report.Tasks, report.Bytes)}
	if clean {
		cache.Detail = fmt.Sprintf("before cleanup: %s, removed=%d", cache.Detail, report.Removed)
	}
	if err != nil {
		cache.Status = StatusWarn
		if clean {
			cache.Status = StatusError
		}
		cache.Detail += ": " + err.Error()
	}
	return appendSandboxConfig([]Check{check, cache}, settings)
}

func appendSandboxConfig(checks []Check, settings *config.Settings) []Check {
	if settings == nil {
		return checks
	}
	return append(checks, Check{ID: "sandbox.config", Status: StatusOK, Title: "Sandbox config", Detail: fmt.Sprintf("enabled=%v, level=%s", settings.Sandbox.Enabled, valueOr(settings.Sandbox.Level, "none"))})
}

func checkMCP(cwd string) []Check {
	servers, err := mcp.LoadConfiguredServers(cwd)
	if err != nil {
		return []Check{{ID: "mcp", Status: StatusError, Title: "MCP", Detail: "MCP configuration could not be loaded", Fix: "Fix mcp.json syntax"}}
	}
	if len(servers) == 0 {
		return []Check{{ID: "mcp", Status: StatusSkip, Title: "MCP", Detail: "none configured"}}
	}
	checks := make([]Check, 0, len(servers))
	for _, server := range servers {
		checks = append(checks, Check{ID: "mcp." + stableID(server.Name), Status: StatusOK, Title: "MCP server", Detail: server.Name})
	}
	return checks
}

func checkSessions(settings *config.Settings) Check {
	if settings == nil {
		return Check{ID: "sessions", Status: StatusSkip, Title: "Sessions", Detail: "settings unavailable"}
	}
	path := settings.GetSessionDir()
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return Check{ID: "sessions", Status: StatusSkip, Title: "Sessions", Detail: path + " (not created yet)"}
	}
	if err != nil {
		return Check{ID: "sessions", Status: StatusError, Title: "Sessions", Detail: err.Error()}
	}
	if !info.IsDir() {
		return Check{ID: "sessions", Status: StatusError, Title: "Sessions", Detail: path + " is not a directory"}
	}
	return Check{ID: "sessions", Status: StatusOK, Title: "Sessions", Detail: path}
}

// checkSessionIntegrity performs the on-demand counterpart to the startup
// quick_check. It is read-only, so doctor remains safe to run while another
// MothX process is serving the same database.
func checkSessionIntegrity(settings *config.Settings) Check {
	if settings == nil {
		return Check{ID: "sessions.integrity", Status: StatusSkip, Title: "Session database integrity", Detail: "settings unavailable"}
	}
	path := session.RootDatabasePath(settings.GetSessionDir())
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Check{ID: "sessions.integrity", Status: StatusSkip, Title: "Session database integrity", Detail: path + " (not created yet)"}
	} else if err != nil {
		return Check{ID: "sessions.integrity", Status: StatusError, Title: "Session database integrity", Detail: err.Error()}
	}
	if err := database.VerifyIntegrity(path); err != nil {
		return Check{
			ID: "sessions.integrity", Status: StatusError, Title: "Session database integrity",
			Detail: err.Error(),
			Fix:    sessionIntegrityFix(err),
		}
	}
	return Check{ID: "sessions.integrity", Status: StatusOK, Title: "Session database integrity", Detail: path}
}

// sessionIntegrityFix describes only actions that can actually help. Startup can
// repair stale secondary indexes, but not arbitrary table damage; if startup
// checks are disabled, restarting alone will not repair anything.
func sessionIntegrityFix(err error) string {
	if !database.IsIndexOnlyIntegrityError(err) {
		return "Back up sessions.db and restore a known-good backup; do not delete the database"
	}
	if database.StartupQuickCheckEnabled() {
		return "Back up sessions.db, then restart MothX so startup can repair stale indexes; do not delete the database"
	}
	return "Back up sessions.db, unset MOTHX_SQLITE_QUICK_CHECK, then restart MothX so startup can repair stale indexes; do not delete the database"
}

// checkSessionContentStore reports sessions whose canonical EventStore is missing
// content that only the legacy SQLite transcript still holds. This is the state a
// mixed-build migration leaves behind; the repair adopts the delta instead of
// deleting it. The check is strictly read-only.
func checkSessionContentStore(settings *config.Settings) Check {
	if settings == nil {
		return Check{ID: "sessions.content_store", Status: StatusSkip, Title: "Session content store", Detail: "settings unavailable"}
	}
	dir := settings.GetSessionDir()
	path := session.RootDatabasePath(dir)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Check{ID: "sessions.content_store", Status: StatusSkip, Title: "Session content store", Detail: path + " (not created yet)"}
	} else if err != nil {
		return Check{ID: "sessions.content_store", Status: StatusError, Title: "Session content store", Detail: err.Error()}
	}
	splits, err := session.ListSplitContentStoreSessions(dir)
	if err != nil {
		return Check{
			ID: "sessions.content_store", Status: StatusWarn, Title: "Session content store",
			Detail: "could not inspect session content stores: " + err.Error(),
			Fix:    "Back up the session directory and retry; do not delete sessions.db or the event-store directory",
		}
	}
	if len(splits) == 0 {
		return Check{ID: "sessions.content_store", Status: StatusOK, Title: "Session content store", Detail: "every migrated session is fully covered by the event log"}
	}
	var uncovered int64
	ids := make([]string, 0, len(splits))
	for i, split := range splits {
		uncovered += split.UncoveredRows
		if i < 5 {
			ids = append(ids, split.SessionID)
		}
	}
	detail := fmt.Sprintf("%d session(s), %d legacy row(s) not covered by the event log: %s", len(splits), uncovered, strings.Join(ids, ", "))
	if len(splits) > len(ids) {
		detail += fmt.Sprintf(" (+%d more)", len(splits)-len(ids))
	}
	return Check{
		ID: "sessions.content_store", Status: StatusWarn, Title: "Session content store", Detail: detail,
		Fix: "Quit every MothX process, back up the session directory, then run `mothx doctor --repair-session-content all` (the delta is adopted into the event log before anything is retired)",
	}
}

// checkSessionTurnBoundaries reports sessions whose canonical EventStore owns the
// transcript but whose conversation-turn control rows address no matching turn
// marker. These turns can be read but not forked: the boundary is the only fork
// point, and inferring one would fabricate history. The check is read-only and
// reports only sessions already on the event store, because a legacy session is
// bounded by `entries.seq` and has no projection marker to match.
func checkSessionTurnBoundaries(settings *config.Settings) Check {
	check := Check{ID: "sessions.turn_boundaries", Status: StatusSkip, Title: "Session turn boundaries", Detail: "settings unavailable"}
	if settings == nil {
		return check
	}
	dir := settings.GetSessionDir()
	path := session.RootDatabasePath(dir)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		check.Detail = path + " (not created yet)"
		return check
	} else if err != nil {
		check.Status, check.Detail = StatusError, err.Error()
		return check
	}
	sessions, err := session.ListUnmappedTurnBoundarySessions(dir)
	if err != nil {
		check.Status = StatusWarn
		check.Detail = "could not inspect session turn boundaries: " + err.Error()
		check.Fix = "Back up the session directory and retry; do not delete sessions.db or the event-store directory"
		return check
	}
	if len(sessions) == 0 {
		check.Status, check.Detail = StatusOK, "every migrated turn boundary addresses its own marker"
		return check
	}
	var turns int64
	ids := make([]string, 0, 5)
	for i, item := range sessions {
		turns += item.UnmappedTurns
		if i < 5 {
			ids = append(ids, item.SessionID)
		}
	}
	detail := fmt.Sprintf("%d session(s), %d turn(s) with no matching marker: %s", len(sessions), turns, strings.Join(ids, ", "))
	if len(sessions) > len(ids) {
		detail += fmt.Sprintf(" (+%d more)", len(sessions)-len(ids))
	}
	return Check{
		ID: "sessions.turn_boundaries", Status: StatusWarn, Title: "Session turn boundaries",
		Detail: detail,
		Fix:    "Content was lost before the event log owned it and cannot be reconstructed. These turns still read normally but cannot be forked; keep the sessions.db backup and do not delete the event-store directory",
	}
}

// SessionContentRepair is the outcome of one split-store repair attempt.
type SessionContentRepair struct {
	SessionID      string `json:"sessionId"`
	CWD            string `json:"cwd,omitempty"`
	AdoptedEntries int    `json:"adoptedEntries"`
	RetiredEntries int64  `json:"retiredEntries"`
	Deferred       bool   `json:"deferred,omitempty"`
	Error          string `json:"error,omitempty"`
}

// sessionContentRepairTimeout bounds one attempt. Adoption only appends a bounded
// delta, so a wedged database must not hang the command forever.
const sessionContentRepairTimeout = 5 * time.Minute

// RepairSessionContent adopts the split-store delta of one session, or of every
// split session when target is "all". It never deletes content: adoption appends
// the uncovered rows to the canonical event log and only then retires the covered
// duplicate. A session another process is running is reported as deferred, and a
// failure in one session does not stop the rest.
func RepairSessionContent(ctx context.Context, settings *config.Settings, target string) []SessionContentRepair {
	if settings == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	sessionDir := settings.GetSessionDir()
	path := session.RootDatabasePath(sessionDir)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []SessionContentRepair{{Error: err.Error()}}
	}
	target = strings.TrimSpace(target)
	var candidates []session.SplitStoreSession
	if target == "" || strings.EqualFold(target, "all") {
		splits, err := session.ListSplitContentStoreSessions(sessionDir)
		if err != nil {
			return []SessionContentRepair{{Error: err.Error()}}
		}
		candidates = splits
	} else {
		candidates = []session.SplitStoreSession{{SessionID: target}}
	}
	repairs := make([]SessionContentRepair, 0, len(candidates))
	for _, candidate := range candidates {
		attemptCtx, cancel := context.WithTimeout(ctx, sessionContentRepairTimeout)
		result, err := session.AdoptLegacyContentByID(attemptCtx, sessionDir, candidate.SessionID)
		cancel()
		repair := SessionContentRepair{
			SessionID: candidate.SessionID, CWD: candidate.CWD,
			AdoptedEntries: result.AdoptedEntries, RetiredEntries: result.RetiredEntries, Deferred: result.Deferred,
		}
		if err != nil {
			repair.Error = err.Error()
			repair.Deferred = false
		}
		repairs = append(repairs, repair)
	}
	return repairs
}

func checkSkills(cwd string, settings *config.Settings) []Check {
	if settings == nil {
		return []Check{{ID: "skills", Status: StatusSkip, Title: "Skills", Detail: "settings unavailable"}}
	}
	path := settings.GetGlobalSkillsDir()
	if _, err := os.Stat(path); err == nil {
		return []Check{{ID: "skills", Status: StatusOK, Title: "Skills", Detail: path}}
	} else if !os.IsNotExist(err) {
		return []Check{{ID: "skills", Status: StatusError, Title: "Skills", Detail: err.Error()}}
	}
	for _, projectPath := range skills.ProjectSkillDirs(cwd) {
		if _, err := os.Stat(projectPath); err == nil {
			return []Check{{ID: "skills", Status: StatusOK, Title: "Skills", Detail: projectPath}}
		}
	}
	return []Check{{ID: "skills", Status: StatusSkip, Title: "Skills", Detail: path + " (not created)"}}
}

func checkContext(cwd string, settings *config.Settings) []Check {
	checks := make([]Check, 0, 2)
	if settings != nil {
		status := StatusSkip
		if settings.ContextFiles.Enabled {
			status = StatusOK
		}
		checks = append(checks, Check{ID: "context.files", Status: status, Title: "Context files", Detail: fmt.Sprintf("enabled=%v", settings.ContextFiles.Enabled)})
	}
	known := []string{"AGENTS.md", "CLAUDE.md", "CURSOR.md", ".cursorrules", "CONVENTIONS.md"}
	for _, name := range known {
		path := filepath.Join(cwd, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			checks = append(checks, Check{ID: "context.project", Status: StatusOK, Title: "Project context", Detail: name})
			break
		}
	}
	if len(checks) == 0 || checks[len(checks)-1].ID != "context.project" {
		checks = append(checks, Check{ID: "context.project", Status: StatusSkip, Title: "Project context", Detail: "none found"})
	}
	globalFiles := []string{"AGENTS.md", "CLAUDE.md"}
	for _, name := range globalFiles {
		if _, err := os.Stat(filepath.Join(config.ConfigDir(), name)); err == nil {
			checks = append(checks, Check{ID: "context.global", Status: StatusOK, Title: "Global context", Detail: name})
			return checks
		}
	}
	checks = append(checks, Check{ID: "context.global", Status: StatusSkip, Title: "Global context", Detail: "none found"})
	return checks
}

func apiKeyEnv(name string, pc *config.ProviderConfig) string {
	if pc != nil {
		if match := regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*)\}$`).FindStringSubmatch(strings.TrimSpace(pc.APIKey)); len(match) == 2 {
			return match[1]
		}
	}
	var b strings.Builder
	for _, r := range strings.ToUpper(name) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_") + "_API_KEY"
}

func summaryFor(check Check) string {
	if check.ID == "provider.default" && strings.Contains(check.Detail, "missing API key") {
		return "Default provider " + strings.TrimSuffix(strings.TrimSpace(strings.SplitN(check.Detail, ":", 2)[0]), ":") + " has no API key"
	}
	if check.Detail != "" {
		return check.Title + ": " + check.Detail
	}
	return check.Title + " check failed"
}

func stableID(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
