package agentruntime

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

// PolicySchemaVersion identifies the effective-policy snapshot semantics. Bump
// it when a field meaning changes so stored approvals and intents from an older
// rule set cannot silently authorize a new execution model.
const PolicySchemaVersion = "2026-12-19.2"

// PolicySandboxSnapshot is the resolved sandbox view for one run. It is a
// logical projection, not a persisted settings model.
type PolicySandboxSnapshot struct {
	Capabilities   *sandbox.ExecutionCapabilities `json:"capabilities,omitempty"`
	Level          string                         `json:"level"`
	Backend        string                         `json:"backend,omitempty"`
	Available      bool                           `json:"available"`
	WorkDir        string                         `json:"workDir,omitempty"`
	WritableRoots  []string                       `json:"writableRoots,omitempty"`
	ReadOnlyRoots  []string                       `json:"readOnlyRoots,omitempty"`
	ProtectedPaths []string                       `json:"protectedPaths,omitempty"`
	Network        bool                           `json:"network"`
	Error          string                         `json:"error,omitempty"`
}

// PolicyToolsSnapshot is the final mode-filtered tool surface for one run.
type PolicyToolsSnapshot struct {
	Container           *tools.ContainerTool `json:"container,omitempty"`
	WorkspaceMediaPaths []string             `json:"workspaceMediaPaths,omitempty"`
	MediaModes          []string             `json:"mediaModes,omitempty"`
	Effective           []string             `json:"effective"`
	Readiness           *tools.ReadinessTool `json:"readiness,omitempty"`
}

// PolicyApprovalSnapshot describes who decides approval requests for one run.
type PolicyApprovalSnapshot struct {
	Triggers    []string `json:"triggers,omitempty"`
	Reviewer    string   `json:"reviewer"`
	AutoReview  bool     `json:"autoReview"`
	CanTakeOver bool     `json:"canTakeOver"`
}

// PolicySnapshot is the single resolved execution policy consumed by agent
// construction, run records, approvals, and UI projections.
type PolicySnapshot struct {
	Source          RuntimeSource          `json:"source"`
	Mode            string                 `json:"mode"`
	ModeReason      string                 `json:"modeReason"`
	Planning        bool                   `json:"planning"`
	PlanningVersion string                 `json:"planningVersion,omitempty"`
	Sandbox         PolicySandboxSnapshot  `json:"sandbox"`
	Tools           PolicyToolsSnapshot    `json:"tools"`
	Approval        PolicyApprovalSnapshot `json:"approval"`
	CanAskUser      bool                   `json:"canAskUser"`
	PolicyVersion   string                 `json:"policyVersion"`
	Digest          string                 `json:"digest"`
	admission       *admittedPolicy
}

type admittedPolicy struct {
	mediaReader tools.MediaReader
	used        atomic.Bool
	runtime     *SessionRuntime
	session     *session.Manager
	registry    *tools.Registry
	runID       string
	directory   string
	mode        string
	settings    config.Settings
	allow       *config.AllowConfig
	backend     sandbox.Sandbox
	failure     error
}

func (snapshot PolicySnapshot) IntentFields() map[string]any {
	return map[string]any{
		"source":          string(snapshot.Source),
		"mode":            snapshot.Mode,
		"modeReason":      snapshot.ModeReason,
		"planning":        snapshot.Planning,
		"planningVersion": snapshot.PlanningVersion,
		"workDir":         snapshot.Sandbox.WorkDir,
		"tools":           snapshot.Tools.Effective,
		"effectiveTools":  snapshot.Tools.Effective,
		"approval":        snapshot.Approval,
		"reviewer":        snapshot.Approval.Reviewer,
		"canAskUser":      snapshot.CanAskUser,
		"policyVersion":   snapshot.PolicyVersion,
		"policyDigest":    snapshot.Digest,
		"approvalPolicy":  "runtime",
		"questionPolicy":  "runtime",
		"sandbox": struct {
			PolicySandboxSnapshot
			Enabled bool `json:"enabled"`
		}{snapshot.Sandbox, snapshot.Sandbox.Level != sandbox.LevelNone.String()},
	}
}

// PolicySnapshotOptions carries the per-run facts needed to expand the
// source/mode policy into a concrete snapshot.
type PolicySnapshotOptions struct {
	SessionMode     string
	RequestedMode   string
	DefaultMode     string
	WorkDir         string
	Settings        *config.Settings
	Registry        *tools.Registry
	Backend         sandbox.Sandbox
	SandboxErr      error
	Planning        bool
	PlanningVersion string
	Submission      *PolicySubmission
	admission       *admittedPolicy
}

type PolicySubmission struct {
	Input      InputSubmission
	Model      *provider.Model
	RunID      string
	Agent      *agent.Agent
	Text       string
	Runtime    *SessionRuntime
	Execution  *ExecutionRuntime
	Allow      *config.AllowConfig
	MultiAgent bool
	Workflows  bool
	Background bool
}

// ResolvePolicySnapshot resolves this Runtime's authoritative source and
// expands the shared execution policy into one concrete snapshot. Every
// adapter and run-record path should prefer this method over rebuilding the
// mode, sandbox, tools, and reviewer fields independently.
func (r *SessionRuntime) ResolvePolicySnapshot(opts PolicySnapshotOptions) (PolicySnapshot, error) {
	if r == nil {
		return PolicyForSource(SourceUnknown, opts.DefaultMode).BuildPolicySnapshot(opts)
	}
	policy, err := r.resolvedExecutionPolicy(opts.DefaultMode)
	if err != nil {
		return PolicySnapshot{}, err
	}
	return policy.BuildPolicySnapshot(opts)
}

// BuildPolicySnapshot expands the source/mode policy using the supplied run
// facts. Existing ResolveSource/ResolvePolicy signatures remain unchanged.
func (p ExecutionPolicy) BuildPolicySnapshot(opts PolicySnapshotOptions) (PolicySnapshot, error) {
	if p.DefaultMode == "" && strings.TrimSpace(opts.DefaultMode) != "" {
		p.DefaultMode = opts.DefaultMode
	}
	mode, reason, err := p.resolveMode(opts.SessionMode, opts.RequestedMode)
	if err != nil {
		return PolicySnapshot{}, err
	}
	turn, version := opts.submissionPlan(mode)
	if opts.admission != nil && !opts.Planning && !turn.ReadOnly && (mode == ModeAgent || mode == ModeYolo) {
		opts.admission.mediaReader = opts.admission.newMediaReader(opts.Submission.Input, opts.Submission.Model)
	}
	snapshot := PolicySnapshot{
		Source:          p.Source,
		Mode:            mode,
		ModeReason:      reason,
		Planning:        opts.Planning || turn.ReadOnly || mode == ModePlan,
		PlanningVersion: version,
		PolicyVersion:   PolicySchemaVersion,
		admission:       opts.admission,
	}
	snapshot.Sandbox = buildPolicySandboxSnapshot(mode, opts)
	noTools := opts.Submission != nil && !opts.Submission.Background && turn.ReadOnly && turn.Policy == ""
	snapshot.Approval, snapshot.CanAskUser = buildPolicyApprovalSnapshot(p.Source, mode, opts.Settings)
	var container *tools.ContainerTool
	var readiness *tools.ReadinessTool
	if snapshot.supportsExternalReview() && snapshot.Sandbox.Available && opts.Registry != nil && !noTools {
		container = opts.Registry.ResolveContainer(opts.Backend, snapshot.Sandbox.Capabilities)
		readiness = opts.Registry.ResolveReadiness(opts.Backend, snapshot.Sandbox.Capabilities)
	}
	snapshot.Tools = buildPolicyToolsSnapshot(mode, opts.Registry, opts.Backend, opts.Planning || turn.ReadOnly, noTools, readiness, container)
	if opts.admission != nil && opts.admission.mediaReader != nil {
		snapshot.Tools.MediaModes = opts.admission.mediaReader.Modes()
		snapshot.Tools.WorkspaceMediaPaths = slices.Clone(opts.Submission.Input.WorkspaceMediaPaths)
	}
	if container != nil {
		snapshot.Approval.Triggers = append(snapshot.Approval.Triggers, tools.ContainerTestName)
	}
	if readiness != nil {
		snapshot.Approval.Triggers = append(snapshot.Approval.Triggers, tools.ReadinessToolName)
	}
	if snapshot.Planning {
		snapshot.Approval = PolicyApprovalSnapshot{Reviewer: "none"}
		snapshot.Sandbox.WritableRoots = nil
	}
	if slices.Contains(snapshot.Tools.Effective, "write_stdin") {
		snapshot.Approval.Triggers = append(snapshot.Approval.Triggers, "write_stdin")
		sort.Strings(snapshot.Approval.Triggers)
	}
	if snapshot.supportsExternalReview() {
		snapshot.Approval.Triggers = append(snapshot.Approval.Triggers, "path_access")
		sort.Strings(snapshot.Approval.Triggers)
	}
	snapshot.Digest = policySnapshotDigest(snapshot)
	return snapshot, nil
}

func (snapshot PolicySnapshot) supportsExternalReview() bool {
	return snapshot.Mode == ModeAgent && !snapshot.Planning && snapshot.Sandbox.Level == sandbox.LevelStandard.String() &&
		(snapshot.CanAskUser || snapshot.Source == SourceCLI)
}

func buildPolicySandboxSnapshot(mode string, opts PolicySnapshotOptions) PolicySandboxSnapshot {
	workDir := strings.TrimSpace(opts.WorkDir)
	if workDir == "" && opts.Registry != nil {
		workDir = opts.Registry.GetWorkDir()
	}
	var settings config.SandboxSettings
	if opts.Settings != nil {
		settings = opts.Settings.Sandbox
	}
	level := settings.EffectiveLevel()
	if opts.Backend != nil {
		level = opts.Backend.Level()
	} else if mode == ModeAgent && level == sandbox.LevelNone {
		level = sandbox.LevelStandard
	}
	snapshot := PolicySandboxSnapshot{
		Level:     level.String(),
		WorkDir:   workDir,
		Network:   true,
		Available: level == sandbox.LevelNone,
	}
	if opts.Backend != nil {
		snapshot.Backend = opts.Backend.Name()
		snapshot.Available = opts.Backend.IsAvailable()
	}
	if opts.SandboxErr != nil {
		snapshot.Error = opts.SandboxErr.Error()
		snapshot.Available = false
	}
	if snapshot.Available && level != sandbox.LevelNone {
		snapshot.Capabilities = sandbox.Capabilities(opts.Backend)
	}
	writable := make([]string, 0, 1+len(settings.AllowedWrite))
	if level != sandbox.LevelNone && level != sandbox.LevelStrict && workDir != "" {
		writable = append(writable, workDir)
	}
	if level != sandbox.LevelNone {
		for _, path := range settings.AllowedWrite {
			writable = append(writable, resolvePolicyPath(workDir, path))
		}
	}
	snapshot.WritableRoots = sortedUniquePolicyPaths(writable)
	snapshot.ReadOnlyRoots = sortedUniquePolicyPaths(resolvePolicyPaths(workDir, settings.AllowedRead))
	protected := append([]string(nil), settings.DeniedPaths...)
	if settings.ProtectGit && workDir != "" {
		protected = append(protected, filepath.Join(workDir, ".git"))
	}
	snapshot.ProtectedPaths = sortedUniquePolicyPaths(resolvePolicyPaths(workDir, protected))
	return snapshot
}

func resolvePolicyPaths(workDir string, paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		out = append(out, resolvePolicyPath(workDir, path))
	}
	return out
}

func resolvePolicyPath(workDir, path string) string {
	path = strings.TrimSpace(path)
	if path == "" || filepath.IsAbs(path) || workDir == "" {
		return filepath.Clean(path)
	}
	return filepath.Clean(filepath.Join(workDir, path))
}

func sortedUniquePolicyPaths(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" || path == "." {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	sort.Strings(out)
	return out
}

func buildPolicyToolsSnapshot(mode string, registry *tools.Registry, backend sandbox.Sandbox, planning, noTools bool, readiness *tools.ReadinessTool, container *tools.ContainerTool) PolicyToolsSnapshot {
	if registry == nil || noTools {
		return PolicyToolsSnapshot{Effective: []string{}}
	}
	definitions := registry.RunToolsWithServices(mode, backend, readiness, container)
	if planning {
		definitions = agent.PlanningSurface(definitions)
	}
	names := make([]string, 0, len(definitions))
	for _, definition := range definitions {
		if definition.Name != "" {
			names = append(names, definition.Name)
		}
	}
	sort.Strings(names)
	return PolicyToolsSnapshot{Effective: names, Readiness: readiness, Container: container}
}

func buildPolicyApprovalSnapshot(source RuntimeSource, mode string, settings *config.Settings) (PolicyApprovalSnapshot, bool) {
	snapshot := PolicyApprovalSnapshot{Reviewer: "none"}
	canAskUser := source == SourceTUI || source == SourceWebUI || source == SourceACP
	switch mode {
	case ModeAgent:
		autoReview := true
		if settings != nil {
			autoReview = settings.Approval.AIAutoReview
		}
		snapshot.AutoReview = autoReview
		snapshot.CanTakeOver = autoReview && canAskUser
		snapshot.Reviewer = "user"
		if autoReview {
			snapshot.Reviewer = "ai"
		}
		snapshot.Triggers = []string{"bash_blacklist", "bash_risk", "external_tool", "git_access"}
		if settings != nil && settings.Approval.ConfirmBeforeWrite != nil && *settings.Approval.ConfirmBeforeWrite {
			snapshot.Triggers = append(snapshot.Triggers, "write_confirmation")
		}
		if settings == nil || len(settings.Approval.BashBlacklist) == 0 {
			snapshot.Triggers = removePolicyTrigger(snapshot.Triggers, "bash_blacklist")
		}
	case ModeYolo, ModeOS:
		if settings != nil && len(settings.Approval.BashBlacklist) > 0 {
			snapshot.Reviewer = "user"
			snapshot.Triggers = []string{"bash_blacklist"}
		}
	}
	sort.Strings(snapshot.Triggers)
	return snapshot, canAskUser
}

func removePolicyTrigger(triggers []string, value string) []string {
	out := triggers[:0]
	for _, trigger := range triggers {
		if trigger != value {
			out = append(out, trigger)
		}
	}
	return out
}

func policySnapshotDigest(snapshot PolicySnapshot) string {
	snapshot.Digest = ""
	data, err := json.Marshal(snapshot)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
