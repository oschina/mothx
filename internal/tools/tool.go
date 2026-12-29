package tools

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/imageproc"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/skills"
)

type operationIDContextKey struct{}

// ContextWithOperationID attaches the Runtime-owned stable operation ID to a
// tool invocation. External tools may pass it to an idempotency-aware target.
func ContextWithOperationID(ctx context.Context, operationID string) context.Context {
	if operationID == "" {
		return ctx
	}
	return context.WithValue(ctx, operationIDContextKey{}, operationID)
}

// OperationIDFromContext extracts the stable operation ID, when the Runtime
// was able to claim a durable tool execution record.
func OperationIDFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	value, ok := ctx.Value(operationIDContextKey{}).(string)
	return value, ok && value != ""
}

// writeFileAtomic writes data to path atomically using a temporary file and rename.
// It preserves the existing file's permissions if the file already exists.
func writeFileAtomic(path string, data []byte) error {
	// Determine target permissions: preserve existing or use default
	perm := os.FileMode(0644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}

	// Create temp file in the same directory for atomic rename
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Chmod(tmpPath, perm); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, path)
}

// ToolResult represents the result of a tool execution.
// It can contain plain text and optional rich content blocks (e.g. images).
type ToolResult struct {
	PermissionDenied bool
	Diagnostic       *sandbox.ExecutionDiagnostic
	Text             string                  // Plain text result (always populated for display/logging)
	Contents         []provider.ContentBlock // Rich content blocks (text + images) for the LLM
	Diff             *FileDiff               // Optional structured file diff for UI/reporting
	Plan             *TaskPlan               // Optional structured task plan for UI/reporting
	Insert           *InsertResult           // Optional structured result for the insert tool
}

// InsertResult describes a structural insertion independently of its human-readable text.
type InsertResult struct {
	Path          string
	Changed       bool
	DryRun        bool
	InsertedBytes int
	Position      string
	Line          int
	Offset        int64
	Deduped       bool
}

// FileDiff describes a file change produced by a write-like tool.
type FileDiff struct {
	Path         string
	Added        int
	Deleted      int
	AddedLines   []int
	DeletedLines []int
	Unified      string
	// OldText and NewText retain the complete file contents for protocol
	// projections that require a semantic diff rather than a display patch.
	// OldText is nil when the write created a previously absent file.
	OldText   *string
	NewText   string
	Truncated bool
}

// TaskPlan describes a structured task plan emitted by the plan tool.
type TaskPlan struct {
	Title string
	Steps []PlanStep
	Note  string
}

// PlanStep describes one step in a task plan.
type PlanStep struct {
	Title  string
	Status string
}

// NewTextToolResult creates a plain text tool result.
func NewTextToolResult(text string) ToolResult {
	return ToolResult{Text: text}
}

// NewDiffToolResult creates a text tool result with structured diff metadata.
func NewDiffToolResult(text string, diff *FileDiff) ToolResult {
	return ToolResult{Text: text, Diff: diff}
}

// NewInsertToolResult creates a tool result with insert metadata and optional diff.
func NewInsertToolResult(text string, diff *FileDiff, result *InsertResult) ToolResult {
	return ToolResult{Text: text, Diff: diff, Insert: result}
}

func NewPlanToolResult(text string, plan *TaskPlan) ToolResult {
	return ToolResult{Text: text, Plan: plan}
}

// NewImageToolResult creates a tool result that includes an image.
// text is the human-readable description, mimeType and base64Data are the image payload.
func NewImageToolResult(text, mimeType, base64Data string) ToolResult {
	return NewImageToolResultWithContent(text, provider.ImageContent{MimeType: mimeType, Data: base64Data})
}

// NewImageToolResultWithContent creates a tool result with a fully populated image payload.
func NewImageToolResultWithContent(text string, image provider.ImageContent) ToolResult {
	return ToolResult{
		Text: text,
		Contents: []provider.ContentBlock{
			{Type: "text", Text: text},
			{Type: "image", Image: &image},
		},
	}
}

// Tool is the interface that all tools must implement.
type Tool interface {
	// Name returns the tool's name.
	Name() string

	// Description returns a description of what the tool does.
	Description() string

	// PromptSnippet returns a short one-line description for the system prompt's Available tools section.
	PromptSnippet() string

	// PromptGuidelines returns guideline bullets for the system prompt's Guidelines section.
	PromptGuidelines() []string

	// Parameters returns the JSON Schema for the tool's parameters.
	Parameters() json.RawMessage

	// Execute runs the tool with the given parameters.
	Execute(ctx context.Context, params map[string]any) (ToolResult, error)
}

// ExecutionTimeoutProvider lets a tool override the agent's default execution
// timeout. The bool reports whether an override is provided. A non-positive
// duration disables the agent-level deadline while preserving parent
// cancellation.
type ExecutionTimeoutProvider interface {
	ExecutionTimeout(params map[string]any) (time.Duration, bool)
}

// ToolDefinition converts a Tool to a provider.ToolDefinition.
func ToolDefinition(t Tool) provider.ToolDefinition {
	return provider.ToolDefinition{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters:  t.Parameters(),
	}
}

// Registry manages available tools.
type Registry struct {
	mu    sync.RWMutex
	tools map[string]Tool
	order []string
	// ownedTools maps a tool owner key to the tool names it registered. It lets
	// a resource owner (for example an MCP server) replace its whole tool set
	// atomically when the underlying configuration changes, without the
	// registry guessing which tools belong to whom.
	ownedTools     map[string][]string
	sandbox        sandbox.Sandbox
	workDir        string
	jobManager     *JobManager
	skillsMgr      *skills.Manager
	fileLocks      *FileLockManager
	imageHint      imageproc.Hint
	envVars        map[string]string
	additionalDirs []string
}

// NewRegistry creates a new tool registry.
func NewRegistry(workDir string, sb sandbox.Sandbox) *Registry {
	return &Registry{
		tools:      make(map[string]Tool),
		ownedTools: make(map[string][]string),
		workDir:    workDir,
		sandbox:    sb,
		jobManager: NewJobManager(),
		fileLocks:  DefaultFileLockManager(),
		envVars:    config.LoadEnv().List(),
	}
}

// RegistryConfig configures a Registry instance.
type RegistryConfig struct {
	WorkDir        string
	Sandbox        sandbox.Sandbox
	ToolFilter     []string          // optional: only register these tools (empty = all)
	SkillsMgr      *skills.Manager   // optional: skills manager for skill_ref tool
	EnablePlanTool *bool             // optional: defaults to true when nil
	FileLocks      *FileLockManager  // optional: defaults to process-wide manager
	ImageHint      imageproc.Hint    // optional: provider/model hint for image preprocessing
	EnvVars        map[string]string // extra environment variables for bash/skills
}

// NewRegistryWithConfig creates a Registry with the given config.
func NewRegistryWithConfig(cfg RegistryConfig) *Registry {
	fileLocks := cfg.FileLocks
	if fileLocks == nil {
		fileLocks = DefaultFileLockManager()
	}
	r := &Registry{
		tools:      make(map[string]Tool),
		ownedTools: make(map[string][]string),
		workDir:    cfg.WorkDir,
		sandbox:    cfg.Sandbox,
		jobManager: NewJobManager(),
		skillsMgr:  cfg.SkillsMgr,
		fileLocks:  fileLocks,
		imageHint:  cfg.ImageHint,
		envVars:    copyEnvVars(cfg.EnvVars),
	}
	enablePlanTool := true
	if cfg.EnablePlanTool != nil {
		enablePlanTool = *cfg.EnablePlanTool
	}
	if r.envVars == nil {
		r.envVars = config.LoadEnv().List()
	}
	if len(cfg.ToolFilter) == 0 {
		r.RegisterDefaultsWithPlanTool(enablePlanTool)
	} else {
		r.RegisterFiltered(cfg.ToolFilter)
	}
	return r
}

func copyEnvVars(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// EnvVars returns the extra environment variables for command execution.
func (r *Registry) EnvVars() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return copyEnvVars(r.envVars)
}

func (r *Registry) SetImageHint(h imageproc.Hint) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.imageHint = h
}

// ImagePolicy returns the image preprocessing policy for the current registry context.
func (r *Registry) ImagePolicy(mode imageproc.Mode) imageproc.Policy {
	r.mu.RLock()
	hint := r.imageHint
	r.mu.RUnlock()
	return imageproc.PolicyForHint(hint, mode)
}

// JobManager returns the registry's per-instance job manager.
func (r *Registry) JobManager() *JobManager {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.jobManager
}

// FileLocks returns the registry's in-memory file lock manager.
func (r *Registry) FileLocks() *FileLockManager {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.fileLocks
}

func (r *Registry) acquireFileLock(ctx context.Context, path, owner string) (func(), error) {
	mgr := r.FileLocks()
	if mgr == nil {
		return func() {}, nil
	}
	return mgr.Acquire(ctx, path, owner)
}

// Register adds a tool to the registry.
func (r *Registry) Register(t Tool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := t.Name()
	if _, exists := r.tools[name]; !exists {
		r.order = append(r.order, name)
	}
	r.tools[name] = t
}

func (r *Registry) WithMediaReader(media MediaReader) *Registry {
	if media == nil {
		return r
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	view := &Registry{
		tools: make(map[string]Tool), ownedTools: make(map[string][]string),
		workDir: r.workDir, sandbox: r.sandbox, jobManager: r.jobManager, skillsMgr: r.skillsMgr,
		fileLocks: r.fileLocks, imageHint: r.imageHint, envVars: copyEnvVars(r.envVars),
		additionalDirs: append([]string(nil), r.additionalDirs...),
	}
	for _, name := range r.order {
		if existing := r.tools[name]; existing != nil {
			if _, ok := existing.(*ReadTool); ok {
				view.Register(&ReadTool{registry: view, media: media})
				continue
			}
			view.Register(existing)
		}
	}
	return view
}

// Get returns a tool by name.
func (r *Registry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

// Remove removes a tool by name. No-op if not found.
func (r *Registry) Remove(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tools[name]; ok {
		delete(r.tools, name)
		// Also remove from order
		for i, n := range r.order {
			if n == name {
				r.order = append(r.order[:i], r.order[i+1:]...)
				break
			}
		}
	}
}

// RegisterOwned registers a tool on behalf of an owner key and records the
// ownership so ReplaceOwned can swap the owner's whole tool set later.
// Registering the same owner twice replaces the previously owned tools
// instead of accumulating them, so a resource owner can reconnect without
// leaving stale tools behind.
func (r *Registry) RegisterOwned(owner string, t Tool) {
	if t == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	name := t.Name()
	if _, exists := r.tools[name]; !exists {
		r.order = append(r.order, name)
	}
	r.tools[name] = t
	r.ownedTools[owner] = append(r.ownedTools[owner], name)
}

// ReplaceOwned atomically swaps every tool registered by owner for the given
// tool set. Tools previously owned by owner that are absent from the new set
// are removed, so a disabled or deleted server cannot leave a stale tool
// behind. The new tools keep the position of the replaced ones in the
// registration order when the names match, and are appended otherwise.
func (r *Registry) ReplaceOwned(owner string, tools []Tool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	previous := r.ownedTools[owner]
	previousSet := make(map[string]struct{}, len(previous))
	for _, name := range previous {
		previousSet[name] = struct{}{}
	}
	nextNames := make(map[string]struct{}, len(tools))
	newOrder := make([]string, 0, len(r.order))
	for _, t := range tools {
		if t == nil {
			continue
		}
		nextNames[t.Name()] = struct{}{}
	}
	// Drop tools the owner no longer exposes.
	for _, name := range previous {
		if _, keep := nextNames[name]; keep {
			continue
		}
		// Only remove the tool when no other owner still claims it.
		if r.toolOwnedByOther(owner, name) {
			continue
		}
		delete(r.tools, name)
	}
	// Rebuild the order so replaced tools keep their original position and
	// newly introduced tools are appended.
	for _, name := range r.order {
		if _, owned := previousSet[name]; owned {
			if _, keep := nextNames[name]; keep {
				newOrder = append(newOrder, name)
			}
			continue
		}
		newOrder = append(newOrder, name)
	}
	registered := make(map[string]struct{}, len(tools))
	for _, t := range tools {
		if t == nil {
			continue
		}
		name := t.Name()
		if _, exists := r.tools[name]; !exists {
			newOrder = append(newOrder, name)
		}
		r.tools[name] = t
		registered[name] = struct{}{}
	}
	r.order = newOrder
	names := make([]string, 0, len(registered))
	for name := range registered {
		names = append(names, name)
	}
	r.ownedTools[owner] = names
}

// toolOwnedByOther reports whether any owner other than the given one still
// claims the tool name. The caller must hold the registry lock.
func (r *Registry) toolOwnedByOther(owner, name string) bool {
	for key, names := range r.ownedTools {
		if key == owner {
			continue
		}
		for _, owned := range names {
			if owned == name {
				return true
			}
		}
	}
	return false
}

// OwnedToolNames returns the tool names registered for an owner. It is a
// read-only projection used to report what a resource owner currently
// contributes to the registry.
func (r *Registry) OwnedToolNames(owner string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]string(nil), r.ownedTools[owner]...)
}

// All returns all registered tools in order.
func (r *Registry) All() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []Tool
	for _, name := range r.order {
		if t, ok := r.tools[name]; ok {
			result = append(result, t)
		}
	}
	return result
}

// Definitions returns tool definitions for all registered tools.
func (r *Registry) Definitions() []provider.ToolDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var defs []provider.ToolDefinition
	for _, name := range r.order {
		if t, ok := r.tools[name]; ok {
			defs = append(defs, ToolDefinition(t))
		}
	}
	return defs
}

// GetSandbox returns the registry's sandbox.
func (r *Registry) GetSandbox() sandbox.Sandbox {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.sandbox
}

// GetWorkDir returns the registry's working directory.
func (r *Registry) GetWorkDir() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.workDir
}

// SetAdditionalDirectories grants this session's canonical workspace roots to
// path resolution and command sandbox projection.
func (r *Registry) SetAdditionalDirectories(directories []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.additionalDirs = append([]string(nil), directories...)
}

func (r *Registry) GetAdditionalDirectories() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]string(nil), r.additionalDirs...)
}

// WorkspaceView builds a path/write projection rooted at workDir. It is used
// by Runtime-owned bridges that must operate inside an isolated worktree
// without widening the session registry's global roots. The view shares the
// file-lock manager so concurrent writers still serialize on the same target.
// It intentionally carries no tools: callers use only resolution, WriteFile,
// sandbox, and environment projection.
func (r *Registry) WorkspaceView(workDir string, sb sandbox.Sandbox, additional []string) *Registry {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	sandboxValue := sb
	if sandboxValue == nil {
		sandboxValue = r.sandbox
	}
	fileLocks := r.fileLocks
	envVars := copyEnvVars(r.envVars)
	imageHint := r.imageHint
	r.mu.RUnlock()
	return &Registry{
		tools:          make(map[string]Tool),
		workDir:        workDir,
		sandbox:        sandboxValue,
		jobManager:     NewJobManager(),
		fileLocks:      fileLocks,
		imageHint:      imageHint,
		envVars:        envVars,
		additionalDirs: append([]string(nil), additional...),
	}
}

type externalPathKey struct{}

type ExternalPath struct {
	Path                    string
	Write                   bool
	Directory               bool
	ArgsHash                string
	Async                   bool
	GitScope                string
	WorkspaceCwd            bool
	AdditionalWritablePaths []string
	directories             map[string]os.FileInfo
}

func externalDirectoryInfo(path string) (os.FileInfo, error) {
	entry, err := os.Lstat(path)
	if err != nil || !entry.IsDir() {
		return nil, fmt.Errorf("expected an external directory: %s", path)
	}
	directory, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	info, err := directory.Stat()
	if err != nil || !os.SameFile(entry, info) {
		return nil, fmt.Errorf("external directory is unavailable: %s", path)
	}
	return info, nil
}

func (grant *ExternalPath) Bind(backend sandbox.Sandbox) error {
	if grant.Directory {
		grant.directories = make(map[string]os.FileInfo)
	}
	return grant.check(backend, true)
}

func ExternalArgsHash(args map[string]any) string {
	data, err := json.Marshal(args)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func ContextWithExternalPath(ctx context.Context, grant ExternalPath) context.Context {
	return context.WithValue(ctx, externalPathKey{}, grant)
}

func (grant ExternalPath) Validate(backend sandbox.Sandbox) error {
	return grant.check(backend, false)
}

func (grant ExternalPath) check(backend sandbox.Sandbox, bind bool) error {
	policy, ok := backend.(interface {
		CheckExternalAccess(string, bool, bool) error
	})
	if !ok {
		return fmt.Errorf("sandbox cannot validate external access")
	}
	if grant.WorkspaceCwd && len(grant.AdditionalWritablePaths) == 0 || grant.GitScope != "" && len(grant.AdditionalWritablePaths) != 0 {
		return fmt.Errorf("invalid external directory grant")
	}
	check := func(path string, external bool) error {
		resolved, err := canonicalizePath(path)
		if err != nil || resolved != path {
			return fmt.Errorf("external path changed; request access to its canonical target")
		}
		if external {
			if err := policy.CheckExternalAccess(path, grant.Write, grant.Directory); err != nil {
				return err
			}
		}
		if grant.Directory {
			info, err := externalDirectoryInfo(path)
			if err != nil {
				return err
			}
			if bind {
				grant.directories[path] = info
			} else if !os.SameFile(grant.directories[path], info) {
				return fmt.Errorf("directory changed during approval: %s", path)
			}
		}
		return nil
	}
	if err := check(grant.Path, !grant.WorkspaceCwd); err != nil {
		return err
	}
	for _, path := range grant.AdditionalWritablePaths {
		if err := check(path, true); err != nil {
			return err
		}
	}
	if grant.GitScope != "" {
		return check(filepath.Join(grant.Path, ".git"), false)
	}
	return nil
}

func (r *Registry) ResolveToolPath(ctx context.Context, path string, write bool) (string, error) {
	if grant, ok := ctx.Value(externalPathKey{}).(ExternalPath); ok {
		if grant.Directory || grant.Path != path || grant.Write != write {
			return "", fmt.Errorf("path differs from the approved target")
		}
		backend, _ := ctx.Value(runSandboxKey{}).(sandbox.Sandbox)
		if err := grant.Validate(backend); err != nil {
			return "", err
		}
		return path, nil
	}
	resolved, err := r.ResolvePath(path)
	if err != nil {
		return "", err
	}
	if err := r.checkFileAccess(ctx, resolved, write); err != nil {
		return "", err
	}
	return resolved, nil
}

func (r *Registry) checkFileAccess(ctx context.Context, path string, write bool) error {
	backend, ok := ctx.Value(runSandboxKey{}).(sandbox.Sandbox)
	if !ok {
		backend = r.GetSandbox()
	}
	if policy, ok := backend.(interface{ CheckFileAccess(string, bool) error }); ok {
		return policy.CheckFileAccess(path, write)
	}
	return nil
}

type OutsideWorkspaceError struct {
	Path string
}

func (err *OutsideWorkspaceError) Error() string {
	return fmt.Sprintf("path %s escapes session workspace roots", err.Path)
}

// ResolvePath resolves a user-provided path to an absolute path constrained to the work directory.
func (r *Registry) ResolvePath(path string) (string, error) {
	r.mu.RLock()
	workDir := r.workDir
	additionalDirs := append([]string(nil), r.additionalDirs...)
	r.mu.RUnlock()

	// Expand ~ (only ~/ prefix, not arbitrary ~user)
	if path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		path = home
	} else if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		path = filepath.Join(home, path[2:])
	}

	// Convert relative paths to absolute within workDir
	if !filepath.IsAbs(path) {
		path = filepath.Join(workDir, path)
	}

	// Clean to resolve .. segments
	path = filepath.Clean(path)

	// Validate: path must stay within the base or a session-granted root.
	workDir = filepath.Clean(workDir)
	roots := append([]string{workDir}, additionalDirs...)
	if !pathWithinRoots(path, roots) {
		return "", &OutsideWorkspaceError{Path: path}
	}

	// Symlink fence: a lexical check alone can be defeated by a symlink inside
	// the workspace that points outside of it (e.g. one created by a sandboxed
	// shell command). Canonicalize the path and the roots, then re-check
	// containment so callers never operate through an escaping symlink.
	resolved, err := canonicalizePath(path)
	if err != nil {
		return "", fmt.Errorf("resolve symlinks for %s: %w", path, err)
	}
	resolvedRoots := make([]string, 0, len(roots))
	for _, root := range roots {
		resolvedRoot, rootErr := canonicalizePath(root)
		if rootErr != nil {
			continue
		}
		resolvedRoots = append(resolvedRoots, resolvedRoot)
	}
	if !pathWithinRoots(resolved, resolvedRoots) {
		return "", fmt.Errorf("path %s escapes session workspace roots", path)
	}
	return resolved, nil
}

// pathWithinRoots reports whether path is lexically contained in any root.
func pathWithinRoots(path string, roots []string) bool {
	for _, root := range roots {
		rel, err := filepath.Rel(filepath.Clean(root), path)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// canonicalizePath resolves symlinks for path. When path (or its tail) does
// not exist yet, it canonicalizes the longest existing parent and re-appends
// the missing suffix, mirroring sandbox.canonicalSandboxPath.
func canonicalizePath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("empty path")
	}
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}

	var suffix []string
	parent := path
	for {
		if _, err := os.Lstat(parent); err == nil {
			resolved, err := filepath.EvalSymlinks(parent)
			if err != nil {
				return "", err
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved, nil
		}
		next := filepath.Dir(parent)
		if next == parent {
			return "", fmt.Errorf("no existing parent for %s", path)
		}
		suffix = append(suffix, filepath.Base(parent))
		parent = next
	}
}

// SetSandbox updates the sandbox used by tools.
func (r *Registry) SetSandbox(sb sandbox.Sandbox) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sandbox = sb
}

// builtinToolOrder lists the built-in tools in registration order. Full and
// filtered registration both derive from builtinToolFactories so adding a
// built-in tool changes exactly one list (ModeTools keeps its own mode policy).
var builtinToolOrder = []string{"read", "ls", "grep", "find", "plan", "write", "edit", "insert", "bash", "jobs", "kill", "write_stdin", "skill_ref"}

// builtinToolFactories maps canonical built-in names to constructors. bash,
// jobs, and kill share one bash tool instance per registry.
func (r *Registry) builtinToolFactories() map[string]func() Tool {
	bashTool := NewBashToolWithJM(r, r.jobManager)
	factories := map[string]func() Tool{
		"read":        func() Tool { return NewReadTool(r) },
		"ls":          func() Tool { return NewLsTool(r) },
		"grep":        func() Tool { return NewGrepTool(r) },
		"find":        func() Tool { return NewFindTool(r) },
		"plan":        func() Tool { return NewPlanTool(r) },
		"write":       func() Tool { return NewWriteTool(r) },
		"edit":        func() Tool { return NewEditTool(r) },
		"insert":      func() Tool { return NewInsertTool(r) },
		"bash":        func() Tool { return bashTool },
		"jobs":        func() Tool { return NewJobsTool(r, bashTool) },
		"kill":        func() Tool { return NewKillTool(r, bashTool) },
		"write_stdin": func() Tool { return &writeStdinTool{manager: r.jobManager} },
	}
	if r.skillsMgr != nil {
		factories["skill_ref"] = func() Tool { return NewSkillRefTool(r.skillsMgr) }
	}
	return factories
}

// RegisterDefaults registers all default tools.
func (r *Registry) RegisterDefaults() {
	r.RegisterDefaultsWithPlanTool(true)
}

// RegisterDefaultsWithPlanTool registers all default tools, optionally including the plan tool.
func (r *Registry) RegisterDefaultsWithPlanTool(enablePlanTool bool) {
	factories := r.builtinToolFactories()
	for _, name := range builtinToolOrder {
		if name == "plan" && !enablePlanTool {
			continue
		}
		if factory, ok := factories[name]; ok {
			r.Register(factory())
		}
	}
}

// RegisterFiltered registers only the specified tools by name.
func (r *Registry) RegisterFiltered(toolNames []string) {
	factories := r.builtinToolFactories()
	for _, name := range toolNames {
		if factory, ok := factories[name]; ok {
			r.Register(factory())
		}
	}
}

// ModeTools returns tool definitions appropriate for the given mode.
func (r *Registry) ModeTools(mode string) []provider.ToolDefinition {
	return r.RunTools(mode, r.GetSandbox())
}

func (r *Registry) RunTools(mode string, backend sandbox.Sandbox) []provider.ToolDefinition {
	return r.RunToolsWithReadiness(mode, backend, nil)
}

func (r *Registry) RunToolsWithReadiness(mode string, backend sandbox.Sandbox, readiness *ReadinessTool) []provider.ToolDefinition {
	return r.RunToolsWithServices(mode, backend, readiness, nil)
}

func (r *Registry) RunToolsWithServices(mode string, backend sandbox.Sandbox, readiness *ReadinessTool, container *ContainerTool) []provider.ToolDefinition {
	_, hasJobs := r.Get("jobs")
	_, hasBash := r.Get("bash")
	_, hasInput := r.Get("write_stdin")
	allowInput := mode == "agent" && hasJobs && hasBash && hasInput && jobInputAvailable(backend)
	definition := func(tool Tool) provider.ToolDefinition {
		def := ToolDefinition(tool)
		if _, builtin := tool.(*BashTool); builtin {
			hosted := sandbox.Hosted(backend)
			remote := sandbox.RemoteTarget(backend)
			def.Parameters = bashParameters(mode, mode != "os" && hasJobs, allowInput, hosted, remote != nil, allowInput && JobPTYAvailable(backend))
			if remote != nil {
				def.Description = remote.Description() + ". Only shell commands run remotely. File tools remain local; no synchronization. One-time review required. No stdin, extra roots or detached services."
			} else if hosted {
				def.Description = "Execute a command on the local exec-server in this workspace only. No detached services, temporary grants or Git metadata writes."
			}
		}
		return def
	}
	switch mode {
	case "plan":
		// Plan mode: read-only tools + any extras like question
		var defs []provider.ToolDefinition
		for _, t := range r.All() {
			switch t.Name() {
			case "read", "grep", "find", "ls", "plan", "web_search", "web_fetch":
				defs = append(defs, ToolDefinition(t))
			case "question":
				defs = append(defs, ToolDefinition(t))
			}
		}
		return defs
	case "agent":
		// Agent mode: all tools, including the interactive question tool.
		var defs []provider.ToolDefinition
		for _, t := range r.All() {
			if t.Name() == ContainerTestName {
				if container != nil {
					defs = append(defs, ToolDefinition(container))
				}
				continue
			}
			if t.Name() == ReadinessToolName {
				if readiness != nil {
					defs = append(defs, ToolDefinition(readiness))
				}
				continue
			}
			if t.Name() == "write_stdin" && !allowInput {
				continue
			}
			defs = append(defs, definition(t))
		}
		return defs
	case "os":
		// OS mode has YOLO execution permissions but exposes only bash.
		for _, t := range r.All() {
			if t.Name() == "bash" {
				return []provider.ToolDefinition{definition(t)}
			}
		}
		return nil
	default:
		// YOLO (and unattended modes): all tools except question (interactive only)
		var defs []provider.ToolDefinition
		for _, t := range r.All() {
			if t.Name() == "question" || t.Name() == "write_stdin" || IsBoundService(t.Name()) {
				continue
			}
			defs = append(defs, definition(t))
		}
		return defs
	}
}

// ToolSnippets returns prompt snippets for the given tool names.
func (r *Registry) ToolSnippets(toolNames []string) map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	snippets := make(map[string]string)
	for _, name := range toolNames {
		if t, ok := r.tools[name]; ok {
			if snippet := t.PromptSnippet(); snippet != "" {
				snippets[name] = snippet
			}
		}
	}
	return snippets
}

// ToolGuidelines returns prompt guidelines for the given tool names.
func (r *Registry) ToolGuidelines(toolNames []string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var guidelines []string
	seen := make(map[string]bool)
	for _, name := range toolNames {
		if t, ok := r.tools[name]; ok {
			for _, g := range t.PromptGuidelines() {
				if !seen[g] {
					seen[g] = true
					guidelines = append(guidelines, g)
				}
			}
		}
	}
	return guidelines
}
