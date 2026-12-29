package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/platform"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/util"
)

// limitedBuffer wraps bytes.Buffer with a max size limit.
type limitedBuffer struct {
	buf     bytes.Buffer
	maxSize int
	dropped int
}

func newLimitedBuffer(maxSize int) *limitedBuffer {
	return &limitedBuffer{maxSize: maxSize}
}

func (lb *limitedBuffer) Write(p []byte) (n int, err error) {
	if lb.buf.Len()+len(p) > lb.maxSize {
		keep := lb.maxSize - lb.buf.Len()
		if keep > 0 {
			lb.buf.Write(p[:keep])
		}
		lb.dropped += len(p) - keep
		return len(p), nil
	}
	return lb.buf.Write(p)
}

func (lb *limitedBuffer) DropBytes(count int64) { lb.dropped += int(count) }

func (lb *limitedBuffer) Bytes() []byte {
	if lb.dropped > 0 {
		trail := fmt.Sprintf("\n... (truncated %d bytes)", lb.dropped)
		lb.buf.WriteString(trail)
		lb.dropped = 0
	}
	return lb.buf.Bytes()
}

// BashTool executes shell commands.
type BashTool struct {
	registry   *Registry
	jobManager *JobManager
}

// NewBashTool creates a new bash tool with a new JobManager.
func NewBashTool(r *Registry) *BashTool {
	return &BashTool{
		registry:   r,
		jobManager: NewJobManager(),
	}
}

// NewBashToolWithJM creates a new bash tool with an existing JobManager.
func NewBashToolWithJM(r *Registry, jm *JobManager) *BashTool {
	return &BashTool{
		registry:   r,
		jobManager: jm,
	}
}

// GetJobManager returns the job manager for background processes.
func (t *BashTool) GetJobManager() *JobManager {
	return t.jobManager
}

func (t *BashTool) Name() string { return "bash" }

func (t *BashTool) Description() string {
	if platform.IsWindows() {
		return "Execute a Windows shell command (PowerShell preferred, BusyBox sh fallback). Sync runs default to 45s, max 600s. For long-running services use async=true."
	}
	return "Execute a bash command. Use this for short commands, validation, and builds. The command runs in the current working directory. Sync runs default to 45s, max 600s. For long-running services like servers and watchers, use async=true."
}

func (t *BashTool) PromptSnippet() string {
	return "Execute shell commands when dedicated tools are insufficient"
}

func (t *BashTool) PromptGuidelines() []string {
	guidelines := []string{
		"Prefer read/ls/grep/find tools over bash for file inspection and exploration",
		"Use bash for short commands, validation, and builds; use async=true for long-running services like servers, watchers, and dev servers",
		"For network probes and commands that may hang, set timeout explicitly",
		"Examples that often need explicit timeout: curl, wget, npm install, go test, docker logs",
	}
	if platform.IsWindows() {
		guidelines = append(guidelines, "Use the reported Windows shell dialect. From PowerShell, use busybox.exe <applet> for POSIX utilities when available.")
	}
	return guidelines
}

func (t *BashTool) Parameters() json.RawMessage {
	return bashParameters("", true, false, false, false, false)
}

func bashParameters(mode string, withJobs, withInput, hosted, remote, withPTY bool) json.RawMessage {
	required := `["command"]`
	var extraOptions string
	if mode == "agent" {
		required = `["command", "description"]`
		extraOptions = `			"description": {
				"type": "string", "minLength": 1, "maxLength": 300,
				"description": "In the user's language, briefly state the goal, target and effects of each step. Mention relevant external writes, uploads or job lifetime. Omit secrets and approval claims."
			},
`
	}
	if withJobs {
		extraOptions += `			"yieldTimeMs": {
				"type": "integer", "minimum": 0, "maximum": 30000,
				"description": "Wait up to this many milliseconds before returning a run-bound job ID. Does not change timeout. Not for async or temporary grants."
			},
`
	}
	if withPTY {
		extraOptions += `			"pty": {
				"type": "boolean",
				"description": "Use a fresh 80x24 PTY. Requires stdin=true and yieldTimeMs. Merged output, possible echo. Each write_stdin must be one reviewed printable line ending in LF. No EOF or control keys."
			},
`
	}
	if withInput {
		extraOptions += `			"stdin": {
				"type": "boolean",
				"description": "Open input for write_stdin. Requires yieldTimeMs and separate review for each input. No temporary grants."
			},
`
	}
	options := `			"workDir": {
				"type": "string",
				"description": "Existing working directory. In Agent mode, use the exact absolute directory for necessary work outside the workspace. External write access requires one-time approval for this command."
			},
			"additionalWritablePaths": {
				"type": "array",
				"items": {"type": "string"},
				"maxItems": 8,
				"description": "Agent only: smallest existing absolute directories needed for additional writes outside the working project, e.g. copy build output. Reviewed together for this command only. No Git metadata writes."
			},
			"timeout": {
				"type": "integer",
				"description": "Seconds (default 45, max 600). 0 disables the tool deadline except for external jobs, limited to the current run and 600s."
			},
			"async": {
				"type": "boolean",
				"description": "Run command in background (for long-running services like servers). Returns immediately with a job ID. Use 'jobs' tool to check status."
			}`
	if hosted {
		options = `			"workDir": {
				"type": "string", "description": "An existing directory inside this workspace."
			},
			"timeout": {
				"type": "integer", "minimum": 1, "maximum": 600, "default": 45
			}`
	}
	if remote {
		options = `"timeout":{"type":"integer","minimum":1,"maximum":600,"default":45}`
	}
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"command": {
				"type": "string",
				"description": "The shell command to execute"
			},
` + extraOptions + options + `
		},
		"required": ` + required + `
	}`)
}

type runSandboxKey struct{}

func ContextWithRunSandbox(ctx context.Context, backend sandbox.Sandbox) context.Context {
	return context.WithValue(ctx, runSandboxKey{}, backend)
}

func BashWritablePaths(params map[string]any) ([]string, error) {
	raw, present := params["additionalWritablePaths"]
	if !present {
		return nil, nil
	}
	var paths []any
	switch values := raw.(type) {
	case []any:
		paths = values
	case []string:
		for _, path := range values {
			paths = append(paths, path)
		}
	default:
		return nil, fmt.Errorf("additionalWritablePaths must be an array of directories")
	}
	if len(paths) > sandbox.MaxExternalWritablePaths {
		return nil, fmt.Errorf("additionalWritablePaths accepts at most %d directories", sandbox.MaxExternalWritablePaths)
	}
	var unique []string
	for _, value := range paths {
		path, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("additionalWritablePaths entries must be strings")
		}
		path = strings.TrimRight(filepath.FromSlash(path), string(filepath.Separator))
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsAny(path, "\r\n\x00") {
			return nil, fmt.Errorf("additionalWritablePaths requires clean absolute directory paths")
		}
		if !slices.Contains(unique, path) {
			unique = append(unique, path)
		}
	}
	return unique, nil
}

func BashInvocation(params map[string]any) (string, bool) {
	command, _ := params["command"].(string)
	async, _ := params["async"].(bool)
	command = strings.TrimSpace(command)
	if strings.HasSuffix(command, "&") && !strings.HasSuffix(command, "&&") {
		async = true
		command = strings.TrimSpace(strings.TrimSuffix(command, "&"))
	}
	return command, async
}

func ExternalJobTimeout(params map[string]any) time.Duration {
	if seconds, ok := timeoutSecondsParam(params); ok && seconds >= 1 {
		return clampTimeout(seconds)
	}
	return 600 * time.Second
}

func (t *BashTool) Execute(ctx context.Context, params map[string]any) (ToolResult, error) {
	command, async := BashInvocation(params)
	if command == "" {
		return ToolResult{}, fmt.Errorf("command is required")
	}
	grant, external := ctx.Value(externalPathKey{}).(ExternalPath)
	if async && sandbox.GitAccessFromContext(ctx) {
		return ToolResult{}, fmt.Errorf("one-time Git metadata access requires a synchronous command")
	}
	launch := jobLaunch{ctx: ctx, async: async}
	if raw, present := params["pty"]; present {
		requested, valid := raw.(bool)
		if !valid || requested && params["stdin"] != true {
			return ToolResult{}, fmt.Errorf("pty must be a boolean and requires stdin=true when enabled")
		}
		launch.pty = requested
	}
	if raw, present := params["stdin"]; present {
		open, valid := raw.(bool)
		if !valid {
			return ToolResult{}, fmt.Errorf("stdin must be a boolean")
		}
		if open {
			action, _ := ctx.Value(inputActionKey{}).(inputAction)
			if _, yield := params["yieldTimeMs"]; !yield || action.owner.agentID == "" || action.owner.policy == "" || action.job != nil {
				return ToolResult{}, fmt.Errorf("stdin requires an approved run-bound command with yieldTimeMs")
			}
			launch.inputOwner = action.owner
		}
	}
	if _, requested := params["yieldTimeMs"]; requested {
		if async || external || sandbox.GitAccessFromContext(ctx) {
			return ToolResult{}, fmt.Errorf("yieldTimeMs cannot be combined with async or temporary grants")
		}
		wait, err := jobWait(params)
		if err != nil {
			return ToolResult{}, err
		}
		launch.scope = sandbox.RunScopeFromContext(ctx)
		if launch.scope == nil || ctx.Done() == nil || ctx.Err() != nil {
			return ToolResult{}, fmt.Errorf("yieldTimeMs requires a live cancellable run")
		}
		launch.yield, launch.wait = true, wait
	} else if async && external {
		launch.scope = sandbox.RunScopeFromContext(ctx)
	}
	paths, err := BashWritablePaths(params)
	if err != nil {
		return ToolResult{}, err
	}
	if !slices.Equal(paths, grant.AdditionalWritablePaths) {
		return ToolResult{}, fmt.Errorf("additionalWritablePaths requires a matching one-time sandbox approval")
	}

	timeout := t.defaultTimeout(params)

	var cmdCtx context.Context
	var cancel context.CancelFunc
	if async && external {
		if ctx.Done() == nil || ctx.Err() != nil {
			return ToolResult{}, fmt.Errorf("external background job requires a live cancellable run")
		}
		timeout = ExternalJobTimeout(params)
		cmdCtx, cancel = context.WithTimeout(ctx, timeout)
	} else if launch.yield {
		if timeout > 0 {
			cmdCtx, cancel = context.WithTimeout(ctx, timeout)
		} else {
			cmdCtx, cancel = context.WithCancel(ctx)
		}
	} else if async {
		cmdCtx, cancel = context.WithCancel(context.Background())
	} else {
		if timeout > 0 {
			cmdCtx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		} else {
			cmdCtx, cancel = ctx, func() {}
		}
	}

	sb, ok := ctx.Value(runSandboxKey{}).(sandbox.Sandbox)
	if !ok {
		sb = t.registry.GetSandbox()
	}
	shell := executionShell(sb)
	if expected, ok := ctx.Value(interpreterKey{}).(ShellInterpreter); ok && expected.Path != shell {
		cancel()
		return commandStartError(sandbox.ErrPolicyRejected)
	}
	var envVars map[string]string
	if sandbox.Hosted(sb) {
		environment, _ := ctx.Value(hostedCommandEnvKey{}).(*HostedCommandEnv)
		if environment == nil || async || external {
			cancel()
			return commandStartError(sandbox.ErrPolicyRejected)
		}
		shell, envVars = environment.Shell, environment.Vars
	} else {
		envVars = t.registry.commandEnvVars(config.LoadEnv())
	}
	starter, usesRunner := sb.(sandbox.CommandStarter)
	if launch.pty && !JobPTYAvailable(sb) {
		cancel()
		return ToolResult{}, fmt.Errorf("PTY requires a local exec-server with PTY enabled")
	}
	if launch.inputOwner.agentID != "" && !jobInputAvailable(sb) {
		cancel()
		return ToolResult{}, fmt.Errorf("sandbox does not support run-bound stdin")
	}
	workDir := t.registry.GetWorkDir()
	if remote := sandbox.RemoteTarget(sb); remote != nil {
		if _, supplied := params["workDir"]; supplied {
			cancel()
			return commandStartError(sandbox.ErrPolicyRejected)
		}
		workDir = remote.Workspace
	}
	if external && params["workDir"] == nil {
		cancel()
		return ToolResult{}, fmt.Errorf("external command requires workDir")
	}
	if raw, present := params["workDir"]; present {
		directory, valid := raw.(string)
		if !valid || directory == "" {
			cancel()
			return ToolResult{}, fmt.Errorf("workDir must be a non-empty directory")
		}
		if external {
			if !usesRunner || !grant.Directory || !grant.Write || directory != grant.Path || async != grant.Async ||
				async && grant.GitScope != "" || sandbox.GitAccessFromContext(ctx) || grant.ArgsHash != ExternalArgsHash(params) {
				cancel()
				return ToolResult{}, fmt.Errorf("invalid external command grant")
			}
			if err := grant.Validate(sb); err != nil {
				cancel()
				return ToolResult{}, err
			}
			if grant.WorkspaceCwd {
				resolved, err := t.registry.ResolvePath(directory)
				if err != nil || resolved != directory {
					cancel()
					return ToolResult{}, fmt.Errorf("working directory no longer belongs to the approved workspace")
				}
			}
			workDir = grant.Path
		} else {
			resolved, err := t.registry.ResolveToolPath(ctx, directory, false)
			if err != nil {
				cancel()
				return ToolResult{}, err
			}
			workDir = resolved
		}
	}
	if sb != nil && sb.Level() != sandbox.LevelNone && !usesRunner && !sb.IsAvailable() {
		cancel()
		return commandStartError(fmt.Errorf("%w: required sandbox %s is unavailable", sandbox.ErrBackendUnavailable, sb.Level()))
	}
	if platform.IsWindows() {
		if !usesRunner {
			envVars = platform.WindowsCommandEnv(envVars)
		}
	}

	var cmd *exec.Cmd
	var cleanup func()
	if usesRunner || (sb != nil && sb.IsAvailable()) {
		opts := sandbox.ExecOpts{WorkDir: workDir, Timeout: timeout, EnvVars: envVars}
		additionalDirs := t.registry.GetAdditionalDirectories()
		if sb.Level() == sandbox.LevelStrict {
			opts.ReadOnlyPaths = additionalDirs
		} else {
			opts.WritablePaths = additionalDirs
		}
		if external {
			opts.ExternalRoot = !grant.WorkspaceCwd
			opts.ExternalGitScope = grant.GitScope
			opts.ExternalWritablePaths = paths
			if opts.ExternalRoot {
				opts.WritablePaths = nil
			}
		}
		if usesRunner {
			if !sandbox.Hosted(sb) {
				applyNonInteractiveDefaults(opts.EnvVars)
			}
			if sandbox.GitAccessFromContext(ctx) {
				cmdCtx = sandbox.ContextWithGitScope(cmdCtx, sandbox.GitScope(ctx))
			}
			return t.runSandboxCommand(cmdCtx, starter, shell, command, opts, launch, cancel)
		}
		if sandbox.GitAccessFromContext(ctx) {
			gitSB, supported := sb.(sandbox.GitAccessSandbox)
			if !supported {
				return ToolResult{}, fmt.Errorf("sandbox backend cannot grant one-shot Git access")
			}
			cmd = gitSB.WrapCommandWithGitAccess(cmdCtx, shell, command, opts)
		} else if wrapper, ok := sb.(sandbox.CommandWrapper); ok {
			cmd = wrapper.WrapCommand(cmdCtx, shell, command, opts)
		} else {
			cancel()
			return ToolResult{}, fmt.Errorf("unsupported sandbox backend %s", sb.Name())
		}
		t.configureCommand(cmd)
		if cleaner, ok := sb.(sandbox.CommandCleanupProvider); ok {
			cleanup = func() { cleaner.CleanupCommand(cmd) }
		}
	} else {
		env := os.Environ()
		for key, value := range envVars {
			env = appendEnvValue(env, key, value)
		}
		cmd = t.buildCommand(cmdCtx, shell, command, workDir, env)
	}
	return t.runCommand(cmd, command, workDir, launch, cancel, runtimeForShell(shell), cleanup)
}

type hostedCommandEnvKey struct{}

type HostedCommandEnv struct {
	Shell string
	Vars  map[string]string
}

func (env *HostedCommandEnv) Bind(ctx context.Context) context.Context {
	return context.WithValue(ctx, hostedCommandEnvKey{}, env)
}

func (registry *Registry) HostedCommandEnv(backend sandbox.Sandbox) (*HostedCommandEnv, error) {
	return registry.HostedToolEnv(backend, "bash")
}

func (registry *Registry) HostedToolEnv(backend sandbox.Sandbox, toolName string) (*HostedCommandEnv, error) {
	if registry == nil || !sandbox.Hosted(backend) {
		return nil, sandbox.ErrPolicyRejected
	}
	if remote := sandbox.RemoteTarget(backend); remote != nil {
		status, ok := backend.(sandbox.AvailabilityErrorProvider)
		if !ok {
			return nil, sandbox.ErrBackendUnavailable
		}
		if err := status.AvailabilityError(); err != nil && !(toolName == "jobs" && remote.Resident && errors.Is(err, sandbox.ErrBackendUnavailable)) {
			return nil, err
		}
		return &HostedCommandEnv{Shell: sandbox.CommandShell(backend)}, nil
	}
	env, err := config.LoadEnvWithError()
	if err != nil {
		return nil, err
	}
	vars := registry.commandEnvVars(env)
	applyNonInteractiveDefaults(vars)
	return &HostedCommandEnv{Shell: sandbox.CommandShell(backend), Vars: vars}, nil
}

func applyNonInteractiveDefaults(vars map[string]string) {
	for _, entry := range nonInteractiveEnv(nil) {
		key, value, _ := strings.Cut(entry, "=")
		_, configured := vars[key]
		if _, inherited := os.LookupEnv(key); !configured && !inherited {
			vars[key] = value
		}
	}
}

func (registry *Registry) commandEnvVars(env *config.EnvConfig) map[string]string {
	vars := registry.EnvVars()
	if vars == nil {
		vars = make(map[string]string)
	}
	maps.Copy(vars, env.List())
	return vars
}

func appendEnvValue(env []string, key, value string) []string {
	prefix := key + "="
	for i, item := range env {
		if strings.HasPrefix(item, prefix) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}

func (t *BashTool) buildCommand(ctx context.Context, shell, command, workDir string, env []string) *exec.Cmd {
	args := platform.ShellArgs(shell, command)
	cmd := exec.CommandContext(ctx, shell, args...)
	cmd.Dir = workDir
	cmd.Env = env
	t.configureCommand(cmd)
	return cmd
}

func (t *BashTool) configureCommand(cmd *exec.Cmd) {
	ConfigureCommandProcess(cmd)
}

func (t *BashTool) runSandboxCommand(ctx context.Context, starter sandbox.CommandStarter, shell, command string, opts sandbox.ExecOpts, launch jobLaunch, cancel context.CancelFunc) (ToolResult, error) {
	runtimeLabel := runtimeForShell(shell)
	backend, _ := ctx.Value(runSandboxKey{}).(sandbox.Sandbox)
	hostLabel := "local exec-server"
	if remote := sandbox.RemoteTarget(backend); remote != nil {
		hostLabel = remote.Description()
		runtimeLabel = hostLabel + " /bin/sh"
	}
	if launch.async || launch.yield {
		output := newJobOutput(jobOutputLimit)
		var input *jobInput
		var stdin *os.File
		agentID, policy := sandbox.HostedOwner(ctx)
		if launch.inputOwner.agentID != "" && agentID != "" {
			if launch.inputOwner != (inputOwner{agentID, policy}) {
				cancel()
				return commandStartError(sandbox.ErrPolicyRejected)
			}
			opts.HostedInput = true
			opts.PTY = launch.pty
			if launch.pty {
				hostLabel += " PTY (merged output, possible echo)"
				runtimeLabel = hostLabel
			}
		} else if launch.pty {
			cancel()
			return commandStartError(sandbox.ErrPolicyRejected)
		} else if launch.inputOwner.agentID != "" {
			reader, writer, err := os.Pipe()
			if err != nil {
				cancel()
				return commandStartError(err)
			}
			stdin, opts.Stdin = reader, reader
			input = &jobInput{owner: launch.inputOwner, workDir: opts.WorkDir, pipe: writer, index: 1}
		}
		process, err := starter.StartCommand(ctx, shell, command, opts, output.writer(false), output.writer(true))
		if stdin != nil {
			_ = stdin.Close()
		}
		if err != nil {
			input.close()
			cancel()
			return commandStartError(err)
		}
		if opts.HostedInput {
			remote, ok := process.(sandbox.HostedInput)
			if !ok {
				cancel()
				_, _ = process.Wait()
				return commandStartError(sandbox.ErrPolicyRejected)
			}
			input = &jobInput{owner: launch.inputOwner, workDir: opts.WorkDir, host: remote, index: 1, pty: launch.pty}
		}
		job := t.jobManager.addOwnedJob(nil, process.PID(), command, cancel, output, launch.scope, input, inputOwner{agentID, policy}, hostLabel)
		go func() {
			defer cancel()
			code, err := process.Wait()
			job.markDone(code, err, processDiagnostic(process))
		}()
		return launch.result(t.jobManager, job, runtimeLabel, opts.WorkDir)
	}
	stdout, stderr := newLimitedBuffer(1<<20), newLimitedBuffer(1<<20)
	captured := &diagnosticStderr{limitedBuffer: stderr}
	process, err := starter.StartCommand(ctx, shell, command, opts, stdout, captured)
	if err != nil {
		cancel()
		return commandStartError(err)
	}
	code, err := process.Wait()
	diagnostic := processDiagnostic(process)
	classifyExecutionStderr(diagnostic, captured.tail.bytes())
	result, err := formatCommandResult(command, opts.WorkDir, runtimeLabel, stdout, stderr, code, err)
	if err == nil && diagnostic != nil && diagnostic.Reason == "nonzero-exit" && (sandbox.GitAccessFromContext(ctx) || opts.ExternalGitScope != "") {
		if hint := gitSSHFailureHint(stderr.buf.Bytes()); hint != "" {
			result.Text += "\n[git_ssh_hint]\n" + hint + " Do not change security settings or retry automatically."
		}
	}
	return withDiagnostic(result, err, diagnostic)
}

func backgroundResult(runtimeLabel, command string, jobID int) ToolResult {
	return NewTextToolResult(fmt.Sprintf("[runtime]\n%s\n[command]\n%s\n[jobId]\n%d\nUse 'jobs' tool to check status or 'kill' to stop.", runtimeLabel, command, jobID))
}

func (t *BashTool) runCommand(cmd *exec.Cmd, command, workDir string, launch jobLaunch, cancel context.CancelFunc, runtimeLabel string, cleanup func()) (ToolResult, error) {
	if launch.async || launch.yield {
		output := newJobOutput(jobOutputLimit)
		cmd.Stdout = output.writer(false)
		cmd.Stderr = output.writer(true)

		if err := cmd.Start(); err != nil {
			if cleanup != nil {
				cleanup()
			}
			if cancel != nil {
				cancel()
			}
			return commandStartError(err)
		}

		job := t.jobManager.addJob(cmd, cmd.Process.Pid, command, cancel, output, launch.scope, nil)
		go func() {
			defer cancel()
			defer func() {
				if cleanup != nil {
					cleanup()
				}
			}()
			err := cmd.Wait()
			if errors.Is(err, exec.ErrWaitDelay) {
				err = nil
			}
			job.MarkDone(nil, nil, err)
		}()
		return launch.result(t.jobManager, job, runtimeLabel, workDir)
	}

	const maxSyncOutput = 1 << 20 // 1 MB per stream
	stdout := newLimitedBuffer(maxSyncOutput)
	stderr := newLimitedBuffer(maxSyncOutput)
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	err := cmd.Run()
	if cleanup != nil {
		cleanup()
	}
	if err != nil && isLaunchError(err) {
		return commandStartError(err)
	}

	exitCode := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		exitCode = exitErr.ExitCode()
	}
	return formatCommandResult(command, workDir, runtimeLabel, stdout, stderr, exitCode, err)
}

func formatCommandResult(command, workDir, runtimeLabel string, stdout, stderr *limitedBuffer, exitCode int, err error) (ToolResult, error) {
	stdoutStr := strings.TrimRight(platform.DecodeProcessOutput(stdout.Bytes()), "\n")
	stderrStr := platform.DecodeProcessOutput(stderr.Bytes())
	stderrStr = strings.TrimRight(stderrStr, "\n")
	if stdoutStr == "" {
		stdoutStr = "(no output)"
	}
	if stderrStr == "" {
		stderrStr = "(no output)"
	}

	var result strings.Builder
	result.WriteString("[runtime]\n")
	result.WriteString(runtimeLabel)
	result.WriteString("\n")
	result.WriteString("[command]\n")
	result.WriteString(command)
	result.WriteString("\n[cwd]\n")
	result.WriteString(workDir)
	result.WriteString("\n[stdout]\n")
	result.WriteString(stdoutStr)
	result.WriteString("\n[stderr]\n")
	result.WriteString(stderrStr)
	result.WriteString("\n[exit_code]\n")
	if errors.Is(err, sandbox.ErrDeliveryUnknown) {
		result.WriteString("unknown")
	} else {
		fmt.Fprintf(&result, "%d", exitCode)
	}

	const maxOutput = 50000
	resultStr := result.String()
	if len(resultStr) > maxOutput {
		prefix := util.TruncateString(resultStr, maxOutput)
		truncated := len(resultStr) - len(prefix)
		resultStr = prefix + fmt.Sprintf("\n... (truncated %d bytes)", truncated)
	}

	if err != nil {
		if errors.Is(err, sandbox.ErrDeliveryUnknown) {
			return ToolResult{}, fmt.Errorf("command started, exit unconfirmed; output may be incomplete. Check the execution target: %w\n%s", err, resultStr)
		}
		if errors.Is(err, exec.ErrWaitDelay) {
			return NewTextToolResult(resultStr), nil
		}
		if _, ok := err.(*exec.ExitError); ok {
			return NewTextToolResult(resultStr), nil
		}
		return ToolResult{}, fmt.Errorf("command failed: %w\n%s", err, resultStr)
	}

	return NewTextToolResult(resultStr), nil
}

func (t *BashTool) defaultTimeout(params map[string]any) time.Duration {
	if async, _ := params["async"].(bool); async {
		if v, ok := timeoutSecondsParam(params); ok {
			return clampTimeout(v)
		}
		return 0
	}
	if v, ok := timeoutSecondsParam(params); ok {
		return clampTimeout(v)
	}
	return 45 * time.Second
}

func timeoutSecondsParam(params map[string]any) (float64, bool) {
	v, ok := params["timeout"]
	if !ok {
		return 0, false
	}
	seconds, ok := v.(float64)
	if !ok {
		return 0, false
	}
	return seconds, true
}

func clampTimeout(seconds float64) time.Duration {
	if seconds < 0 {
		return 45 * time.Second
	}
	if seconds > 600 {
		seconds = 600
	}
	return time.Duration(seconds) * time.Second
}

// ExecutionTimeout lets bash align the agent-level tool deadline with the
// runtime behavior exposed by Execute.
func (t *BashTool) ExecutionTimeout(params map[string]any) (time.Duration, bool) {
	if _, requested := params["yieldTimeMs"]; requested {
		return 0, true
	}
	timeout := t.defaultTimeout(params)
	return timeout, true
}

func nonInteractiveEnv(env []string) []string {
	env = setEnvDefault(env, "GIT_TERMINAL_PROMPT", "0")
	env = setEnvDefault(env, "GIT_ASKPASS", "true")
	env = setEnvDefault(env, "SSH_ASKPASS", "true")
	env = setEnvDefault(env, "SSH_ASKPASS_REQUIRE", "never")
	env = setEnvDefault(env, "SUDO_ASKPASS", "true")
	return env
}

func setEnvDefault(env []string, key, value string) []string {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return env
		}
	}
	return append(env, prefix+value)
}

func runtimeForShell(shell string) string {
	switch {
	case strings.Contains(strings.ToLower(shell), "busybox"):
		return "busybox"
	case strings.Contains(strings.ToLower(shell), "powershell"), strings.EqualFold(filepath.Base(shell), "pwsh.exe"):
		return "powershell"
	case strings.Contains(strings.ToLower(shell), "cmd"):
		return "cmd"
	default:
		return filepath.Base(shell)
	}
}

func isLaunchError(err error) bool {
	var execErr *exec.Error
	if errors.As(err, &execErr) {
		return true
	}
	var pathErr *os.PathError
	return errors.As(err, &pathErr)
}

// SetTool is an interface for tools that need sandbox updates.
type SetTool interface {
	SetSandbox(sb sandbox.Sandbox)
}

// validShellNames is the allowlist of known shell binaries.
var validShellNames = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true, "ksh": true,
}

// isValidShell checks whether the given path is a known shell binary.
func isValidShell(path string) bool {
	name := filepath.Base(path)
	if !validShellNames[name] {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// executionShell selects the interpreter for both review and launch.
func executionShell(backend sandbox.Sandbox) string {
	if sandbox.Hosted(backend) || platform.IsWindows() {
		return sandbox.CommandShell(backend)
	}
	if shell := os.Getenv("SHELL"); shell != "" && isValidShell(shell) {
		return shell
	}
	return platform.DefaultShell()
}

type ShellInterpreter struct{ Path, Dialect string }
type interpreterKey struct{}

func (s ShellInterpreter) Bind(ctx context.Context) context.Context {
	return context.WithValue(ctx, interpreterKey{}, s)
}
func ResolveShell(backend sandbox.Sandbox) ShellInterpreter {
	path := executionShell(backend)
	return ShellInterpreter{Path: path, Dialect: shellDialect(path)}
}

// ShellDialect only exposes a known parser name, never a host path.
func ShellDialect(backend sandbox.Sandbox) string {
	return ResolveShell(backend).Dialect
}
func shellDialect(path string) string {
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(path)), ".exe")
	switch name {
	case "bash", "zsh", "sh", "ash", "fish", "powershell", "ksh":
		return name
	case "dash":
		return "sh"
	case "pwsh":
		return "powershell"
	case "busybox":
		return "ash"
	default:
		return "unknown"
	}
}
