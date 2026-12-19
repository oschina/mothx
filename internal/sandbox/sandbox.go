package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/oschina/mothx/internal/platform"
)

const MaxExternalWritablePaths = 8

// Level defines the sandbox restriction level.
type Level int

const (
	LevelStrict   Level = iota // Required sandbox: read-only project
	LevelStandard              // Best-effort sandbox: read-write project
	LevelNone                  // Direct execution
)

// String returns the string representation of a Level.
func (l Level) String() string {
	switch l {
	case LevelStrict:
		return "strict"
	case LevelStandard:
		return "standard"
	case LevelNone:
		return "none"
	default:
		return "unknown"
	}
}

// ParseLevel parses a string into a Level.
func ParseLevel(s string) (Level, error) {
	switch s {
	case "strict":
		return LevelStrict, nil
	case "standard":
		return LevelStandard, nil
	case "none":
		return LevelNone, nil
	default:
		return LevelNone, fmt.Errorf("unknown sandbox level: %s", s)
	}
}

// ExecOpts contains options for executing a command in a sandbox.
type ExecOpts struct {
	HostedInput           bool
	PTY                   bool
	Stdin                 io.Reader
	ExternalRoot          bool
	ExternalGitScope      string
	ExternalWritablePaths []string
	WritablePaths         []string          // Additional writable paths
	ReadOnlyPaths         []string          // Additional read-only paths (for standard mode)
	NetworkAccess         bool              // Deprecated: sandbox preserves host network access
	EnvVars               map[string]string // Additional environment variables
	WorkDir               string            // Working directory
	Timeout               time.Duration     // Command timeout
}

// Options controls sandbox backends. It deliberately uses primitive values so
// callers from every runtime can share the same policy without importing config.
type Options struct {
	BwrapPath    string
	AllowNetwork bool // Deprecated: sandbox always preserves host network access
	AllowedRead  []string
	AllowedWrite []string
	DeniedPaths  []string
	PassEnv      []string
	TmpSize      string
	ProtectGit   bool
}

func cloneOptions(opts Options) Options {
	opts.AllowedRead = cloneStrings(opts.AllowedRead)
	opts.AllowedWrite = cloneStrings(opts.AllowedWrite)
	opts.DeniedPaths = cloneStrings(opts.DeniedPaths)
	opts.PassEnv = cloneStrings(opts.PassEnv)
	return opts
}

func cloneStrings(values []string) []string {
	if values == nil {
		return nil
	}
	cloned := make([]string, len(values))
	copy(cloned, values)
	return cloned
}

type CommandWrapper interface {
	WrapCommand(ctx context.Context, shell, cmd string, opts ExecOpts) *exec.Cmd
}

type Process interface {
	PID() int
	Wait() (int, error)
}

const (
	ServiceDocker = "docker"
	ServicePodman = "podman"
)

type ServiceCapabilities struct {
	Diagnostics []string `json:"diagnostics"`
	Queries     []string `json:"queries"`
}

func RunnerServiceCapabilities() *ServiceCapabilities {
	return &ServiceCapabilities{Diagnostics: []string{ServiceDocker, ServicePodman}, Queries: []string{}}
}

type ExecutionCapabilities struct {
	Services     *ServiceCapabilities `json:"services,omitempty"`
	SSH          *SSHTarget           `json:"ssh,omitempty"`
	Hosting      string               `json:"hosting,omitempty"`
	HostIdentity string               `json:"hostIdentity,omitempty"`
	Target       string               `json:"target"`
	Platform     string               `json:"platform"`
	WriteScope   bool                 `json:"writeScope"`
	DenyEntries  bool                 `json:"denyEntries"`
	DenyExec     bool                 `json:"denyExec"`
	ProcessTree  bool                 `json:"processTree"`
	StreamOutput bool                 `json:"streamOutput"`
	StdinPipe    bool                 `json:"stdinPipe"`
	PTY          bool                 `json:"pty,omitempty"`
}

func Capabilities(backend Sandbox) *ExecutionCapabilities {
	if provider, ok := backend.(interface{ ExecutionCapabilities() *ExecutionCapabilities }); ok {
		reported := provider.ExecutionCapabilities()
		if reported == nil {
			return nil
		}
		caps := *reported
		if reported.SSH != nil {
			target := *reported.SSH
			caps.SSH = &target
		}
		if reported.Services != nil {
			caps.Services = &ServiceCapabilities{
				Diagnostics: cloneStrings(reported.Services.Diagnostics),
				Queries:     cloneStrings(reported.Services.Queries),
			}
		}
		return &caps
	}
	return nil
}

var ErrPolicyRejected = errors.New("sandbox policy rejected command")
var ErrBackendUnavailable = errors.New("sandbox backend unavailable")
var ErrDeliveryUnknown = errors.New("side effects unknown, do not retry")

type ExecutionDiagnostic struct {
	Reason             string   `json:"reason"`
	Backend            string   `json:"backend,omitempty"`
	Enforcement        string   `json:"enforcement,omitempty"`
	Gaps               []string `json:"gaps,omitempty"`
	PermissionSignal   bool     `json:"permissionSignal,omitempty"`
	Service            string   `json:"service,omitempty"`
	ServiceSignal      string   `json:"serviceSignal,omitempty"`
	RetrySafe          bool     `json:"retrySafe"`
	ReleaseUnconfirmed bool     `json:"releaseUnconfirmed,omitempty"`
}

type RunScope struct{ id string }

func (scope *RunScope) Matches(runID string) bool {
	return scope != nil && runID != "" && scope.id == runID
}

type hostedActionKey struct{}

type hostedAction struct {
	agentID, policy, callID string
}

func ContextWithHostedAction(ctx context.Context, agentID, policy, callID string) context.Context {
	return context.WithValue(ctx, hostedActionKey{}, hostedAction{agentID, policy, callID})
}

type HostedInput interface {
	WriteInput(context.Context, int, string, bool) (int, error)
}

func HostedOwner(ctx context.Context) (string, string) {
	action, _ := ctx.Value(hostedActionKey{}).(hostedAction)
	return action.agentID, action.policy
}

type SSHTarget struct {
	Name      string `json:"name"`
	Workspace string `json:"workspace"`
	Resident  bool   `json:"resident,omitempty"`
}

func (target SSHTarget) Description() string {
	label := "SSH "
	if target.Resident {
		label = "SSH (session resident) "
	}
	return label + target.Name + " | " + target.Workspace + " | standard, workspace writes, Git protected, network not isolated"
}

func RemoteTarget(backend Sandbox) *SSHTarget {
	if provider, ok := backend.(interface{ remoteTarget() *SSHTarget }); ok {
		return provider.remoteTarget()
	}
	return nil
}

func (manager *Manager) SSHBackend(target SSHTarget, residence *ExecResidence) (Sandbox, error) {
	if local, ok := manager.sandboxes[LevelStandard].(interface {
		sshBackend(SSHTarget, *ExecResidence) (Sandbox, error)
	}); ok && manager.initErr == nil {
		target.Resident = residence != nil
		return local.sshBackend(target, residence)
	}
	return nil, errors.New("SSH requires a Linux sandbox policy")
}

func Hosted(backend Sandbox) bool {
	_, ok := backend.(interface{ hosted() })
	return ok
}

func WithExecServer(backend Sandbox, path string, residence *ExecResidence) (Sandbox, error) {
	return WithConfiguredExecServer(backend, path, residence, false)
}

func WithConfiguredExecServer(backend Sandbox, path string, residence *ExecResidence, pty bool) (Sandbox, error) {
	if local, ok := backend.(interface {
		withExecServer(string, *ExecResidence, bool) (Sandbox, error)
	}); ok {
		return local.withExecServer(path, residence, pty)
	}
	return nil, errors.New("exec-server requires the Linux Runner backend")
}

type CommandStarter interface {
	StartCommand(ctx context.Context, shell, command string, opts ExecOpts, stdout, stderr io.Writer) (Process, error)
}

func CommandShell(backend Sandbox) string {
	if resolver, ok := backend.(interface{ CommandShell() string }); ok {
		return resolver.CommandShell()
	}
	return platform.CommandShell()
}

// Sandbox is the interface for sandbox implementations.
type Sandbox interface {
	// IsAvailable checks if the sandbox can be used on this system.
	IsAvailable() bool

	// Name returns the sandbox implementation name.
	Name() string

	// Level returns the sandbox level.
	Level() Level
}

// GitAccessSandbox is implemented by backends that can temporarily remove the
// protected Git deny rule for exactly one command.
type GitAccessSandbox interface {
	WrapCommandWithGitAccess(ctx context.Context, shell, cmd string, opts ExecOpts) *exec.Cmd
}

type CommandCleanupProvider interface {
	CleanupCommand(*exec.Cmd)
}

type AvailabilityErrorProvider interface {
	AvailabilityError() error
}

// Manager manages sandbox selection based on mode and availability.
type Manager struct {
	projectDir  string
	options     Options
	sandboxes   map[Level]Sandbox
	active      Sandbox
	initErr     error
	fallbackErr error
}

// NewManager creates a manager with the default sandbox policy.
func NewManager(projectDir string) *Manager {
	return NewManagerWithOptions(projectDir, Options{})
}

// NewManagerWithOptions creates a manager using the supplied sandbox policy.
func NewManagerWithOptions(projectDir string, opts Options) *Manager {
	opts = cloneOptions(opts)
	normalized, normalizeErr := NormalizeOptions(projectDir, opts)
	if normalizeErr == nil {
		opts = normalized
	}
	m := &Manager{
		projectDir: projectDir,
		options:    opts,
		initErr:    normalizeErr,
		sandboxes:  make(map[Level]Sandbox),
	}

	// Register sandbox implementations
	m.sandboxes[LevelNone] = NewNoneSandbox()
	m.sandboxes[LevelStandard] = newPlatformSandboxWithOptions(projectDir, LevelStandard, opts)
	m.sandboxes[LevelStrict] = newPlatformSandboxWithOptions(projectDir, LevelStrict, opts)

	return m
}

// ProjectDir returns the project directory this manager is bound to.
func (m *Manager) ProjectDir() string {
	if m == nil {
		return ""
	}
	return m.projectDir
}

// Options returns a copy of the manager's sandbox policy.
func (m *Manager) Options() Options {
	if m == nil {
		return Options{}
	}
	return cloneOptions(m.options)
}

func (m *Manager) FilePolicy(level Level) Sandbox {
	policy := newFilePolicy(m.projectDir, level, m.options)
	if m.initErr != nil {
		policy.err = m.initErr
	}
	return policy
}

// SetLevel activates the requested execution policy. Standard sandboxing is
// best-effort and falls back to direct execution when the platform backend is
// unavailable. Strict sandboxing is required and never silently degrades.
func (m *Manager) SetLevel(level Level) error {
	m.fallbackErr = nil
	if m.initErr != nil && level != LevelNone {
		if level == LevelStandard {
			m.active = m.sandboxes[LevelNone]
			m.fallbackErr = fmt.Errorf("invalid sandbox policy: %w", m.initErr)
			return nil
		}
		return fmt.Errorf("invalid sandbox policy: %w", m.initErr)
	}
	sb, ok := m.sandboxes[level]
	if !ok {
		return fmt.Errorf("no sandbox for level %s", level)
	}
	if !sb.IsAvailable() {
		reason := fmt.Errorf("sandbox %s not available", level)
		if diagnostic, ok := sb.(AvailabilityErrorProvider); ok && diagnostic.AvailabilityError() != nil {
			reason = fmt.Errorf("sandbox %s not available: %w", level, diagnostic.AvailabilityError())
		}
		if level == LevelStandard {
			m.active = m.sandboxes[LevelNone]
			m.fallbackErr = reason
			return nil
		}
		return reason
	}
	m.active = sb
	return nil
}

// FallbackError reports why a best-effort sandbox fell back to direct execution.
func (m *Manager) FallbackError() error {
	return m.fallbackErr
}

// GetActive returns the active sandbox.
func (m *Manager) GetActive() Sandbox {
	if m.active == nil {
		return m.sandboxes[LevelNone]
	}
	return m.active
}

// GetForLevel returns the sandbox for a specific level, checking availability.
func (m *Manager) GetForLevel(level Level) (Sandbox, error) {
	if m.initErr != nil && level != LevelNone {
		return nil, fmt.Errorf("invalid sandbox policy: %w", m.initErr)
	}
	sb, ok := m.sandboxes[level]
	if !ok {
		return nil, fmt.Errorf("no sandbox for level %s", level)
	}
	if !sb.IsAvailable() {
		return nil, fmt.Errorf("sandbox %s not available", level)
	}
	return sb, nil
}

type CacheReport struct {
	Tasks   int
	Bytes   int64
	Removed int
}

func (m *Manager) InspectCache(clean bool) (CacheReport, error) {
	backend, ok := m.sandboxes[LevelStandard].(interface {
		inspectCache(bool) (CacheReport, error)
	})
	if !ok {
		return CacheReport{}, fmt.Errorf("runner cache unavailable")
	}
	return backend.inspectCache(clean)
}

// FormatSandboxInfo returns a human-readable description of the sandbox state.
func FormatSandboxInfo(s Sandbox) string {
	if s == nil || s.Level() == LevelNone {
		return "🔓 No sandbox"
	}

	available := "✓"
	if !s.IsAvailable() {
		available = "✗"
	}

	name := s.Name()
	switch s.Level() {
	case LevelStrict:
		return fmt.Sprintf("🔒 Strict sandbox [%s: %s] - read-only project, host network", name, available)
	case LevelStandard:
		return fmt.Sprintf("🔒 Standard sandbox [%s: %s] - read-write project, host network", name, available)
	default:
		return "🔓 No sandbox"
	}
}
