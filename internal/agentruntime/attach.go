package agentruntime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/expert"
	"github.com/oschina/mothx/internal/mcp"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/skills"
	"github.com/oschina/mothx/internal/tools"
)

// AttachedResources are adapter-policy-selected resources attached to the
// common runtime. Use this only when protocol-specific registry or MCP policy
// cannot yet be represented by Builder; Runtime retains all lifecycle ownership.
type AttachedResources struct {
	ID                    string
	Source                RuntimeSource
	EntrySource           RuntimeSource
	WorkDir               string
	Manager               *session.Manager
	Registry              *tools.Registry
	SandboxMgr            *sandbox.Manager
	SandboxFromSettings   bool
	SkillsMgr             *skills.Manager
	MCPClients            []*mcp.Client
	Providers             ProviderCatalog
	ExtraContext          string
	RuleContent           string
	AdditionalDirectories []string
	// Settings and capability flags describe the shared resource assembly policy
	// for this compatibility bridge. When present, AttachSessionResources uses
	// them to reload context/skills with the persisted expert package included.
	Settings        *config.Settings
	Workflows       bool
	Browser         bool
	ArtifactEnabled bool
}

func sameSandboxProjectDir(left, right string) bool {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	if left == "" || right == "" {
		return left == right
	}
	if leftInfo, err := os.Stat(left); err == nil {
		if rightInfo, err := os.Stat(right); err == nil && os.SameFile(leftInfo, rightInfo) {
			return true
		}
	}
	return filepath.Clean(left) == filepath.Clean(right)
}

func bindSandboxManagerForWorkDir(manager *sandbox.Manager, workDir string, settings *config.Settings) (*sandbox.Manager, error) {
	if manager == nil || sameSandboxProjectDir(manager.ProjectDir(), workDir) {
		return manager, nil
	}
	options := manager.Options()
	if settings != nil {
		options = settings.Sandbox.Options()
	}
	bound := sandbox.NewManagerWithOptions(workDir, options)
	level := sandbox.LevelNone
	if active := manager.GetActive(); active != nil {
		level = active.Level()
	}
	if err := bound.SetLevel(level); err != nil {
		return nil, fmt.Errorf("bind sandbox to work directory %q: %w", workDir, err)
	}
	return bound, nil
}

// AttachSessionResources creates a SessionRuntime around already-selected
// resources. It validates the session ownership boundary and is the sole
// compatibility bridge for adapters with protocol-specific Registry/MCP policy.
func AttachSessionResources(resources AttachedResources) (*SessionRuntime, error) {
	if resources.WorkDir == "" || resources.Manager == nil || resources.Registry == nil {
		return nil, fmt.Errorf("runtime work directory, session manager, and registry are required")
	}
	if resources.ID == "" && resources.Manager.GetHeader() != nil {
		resources.ID = resources.Manager.GetHeader().ID
	}
	if resources.ID == "" {
		return nil, fmt.Errorf("runtime session ID is required")
	}
	if resources.Manager.GetHeader() == nil {
		return nil, fmt.Errorf("initialized session manager is required")
	}
	// BindSession, AttachSessionResources, and Builder.Build all adopt the
	// canonical content store through the same single migration entry point: an
	// adapter that attaches resources directly (ACP/Desktop, channels, and
	// knowledge runs) migrates an existing legacy session and flips a new one
	// instead of silently leaving it on the legacy SQLite transcript.
	if err := resources.Manager.MigrateToEventStore(context.Background()); err != nil {
		return nil, fmt.Errorf("migrate session content to EventStore: %w", err)
	}
	additionalDirectories, err := NormalizeAdditionalDirectories(resources.AdditionalDirectories)
	if err != nil {
		return nil, err
	}
	resolved, err := resolveManagerSource(resources.Manager, SourceResolutionInput{Requested: resources.Source})
	if err != nil {
		return nil, err
	}
	entrySource := resources.EntrySource
	if entrySource == SourceUnknown {
		entrySource = resources.Source
	}
	replayedMode, err := replayPersistedMode(resources.Manager, resolved, entrySource)
	if err != nil {
		return nil, err
	}
	attachments, err := NewAttachmentService(resources.Manager.GetSessionDir(), DefaultAttachmentPolicy())
	if err != nil {
		return nil, err
	}
	inputs, err := NewInputMaterializer(resources.Manager.GetSessionDir(), resources.WorkDir, DefaultInputPolicy())
	if err != nil {
		return nil, err
	}
	sandboxMgr := resources.SandboxMgr
	if resources.SandboxFromSettings && resources.Settings != nil {
		sandboxMgr = sandbox.NewManagerWithOptions(resources.WorkDir, resources.Settings.Sandbox.Options())
		err = sandboxMgr.SetLevel(resources.Settings.Sandbox.EffectiveLevel())
	} else {
		sandboxMgr, err = bindSandboxManagerForWorkDir(sandboxMgr, resources.WorkDir, resources.Settings)
	}
	if err != nil {
		return nil, err
	}
	if sandboxMgr != resources.SandboxMgr && sandboxMgr != nil {
		resources.Registry.SetSandbox(sandboxMgr.GetActive())
	}
	runtime := &SessionRuntime{
		ID: resources.ID, Source: resolved.Source, EntrySource: entrySource,
		Policy: PolicyForSource(resolved.Source, ""), WorkDir: resources.WorkDir, Mode: replayedMode,
		Manager: resources.Manager, Inputs: inputs, Attachments: attachments, Registry: resources.Registry, SandboxMgr: sandboxMgr,
		SkillsMgr: resources.SkillsMgr, MCPClients: resources.MCPClients,
		Providers:    resources.Providers,
		ExtraContext: resources.ExtraContext, baseExtraContext: resources.ExtraContext,
		RuleContent: resources.RuleContent, AdditionalDirectories: additionalDirectories, LastUsed: time.Now(),
		ArtifactEnabled:     resources.ArtifactEnabled,
		BrowserEnabled:      resources.Browser,
		WebSearchEnabled:    resources.Settings.IsWebSearchEnabled(),
		imageGenerationTool: registryExposesImageGeneration(resources.Registry),
		resourceSettings:    resources.Settings,
		resourceWorkflows:   resources.Workflows,
		resourceBrowser:     resources.Browser,
	}
	if resources.SandboxFromSettings {
		floor := sandbox.LevelNone
		runtime.sandboxFloor = &floor
	}
	runtime.Mailbox = agent.NewMemberMailbox()
	runtime.ExpertCenter = &expert.Center{ProjectDir: resources.WorkDir}
	if err := runtime.rehydrateBoundResources(); err != nil {
		return nil, err
	}
	if err := runtime.ReloadAdditionalDirectories(resources.Manager); err != nil {
		return nil, err
	}
	return runtime, nil
}
