//go:build linux || darwin || windows

package sandbox

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/platform"
	"github.com/startvibecoding/mothx-runner/runner"
)

func TestRunnerPolicy(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	project := t.TempDir()
	secret := filepath.Join(project, "secret")
	extra := t.TempDir()
	manager := NewManagerWithOptions(project, Options{ProtectGit: true, DeniedPaths: []string{secret}, PassEnv: []string{"EXAMPLE"}})
	for _, level := range []Level{LevelStandard, LevelStrict} {
		backend := manager.sandboxes[level].(*runnerSandbox)
		for _, grant := range []bool{false, true, false} {
			ctx := t.Context()
			if grant {
				scope, err := backend.GitWriteScope()
				if level == LevelStrict {
					if err == nil {
						t.Fatal("legacy read-only policy granted write access")
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				ctx = ContextWithGitScope(ctx, scope)
			}
			policy, err := backend.policy(ctx, ExecOpts{WritablePaths: []string{extra}})
			if err != nil || policy.ProtectGit == grant || string(policy.Mode) != level.String() || policy.FailMode != "require" {
				t.Fatalf("policy: %+v %v", policy, err)
			}
			if !slices.Contains(policy.CredentialMask, filepath.Join(backend.projectDir, "secret")) || slices.Contains(policy.ExtraWritable, extra) == grant {
				t.Fatal("missing deny or write rule")
			}
			if runtime.GOOS == "linux" && (policy.EnvMode != "allowlist" || !slices.Contains(policy.EnvAllow, "EXAMPLE")) {
				t.Fatal("missing environment allowlist")
			}
		}
	}
}

func TestRunnerInputGrantBoundary(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux stdin pipes")
	}
	t.Setenv("MOTHX_DIR", t.TempDir())
	manager := NewManager(t.TempDir())
	for _, level := range []Level{LevelStandard, LevelStrict} {
		backend := manager.sandboxes[level].(*runnerSandbox)
		if err := backend.AvailabilityError(); err != nil {
			t.Skip(err)
		}
		if services := backend.ExecutionCapabilities().Services; services == nil || !slices.Equal(services.Diagnostics, []string{"docker", "podman"}) || services.Queries == nil || len(services.Queries) != 0 {
			t.Fatalf("unexpected service capabilities for %v: %+v", level, services)
		}
		if backend.ExecutionCapabilities().StdinPipe != (level == LevelStandard) {
			t.Fatalf("unexpected input capability for %v", level)
		}
		for _, opts := range []ExecOpts{{}, {ExternalRoot: true}, {ExternalGitScope: "git"}, {ExternalWritablePaths: []string{t.TempDir()}}} {
			ctx := t.Context()
			if level == LevelStandard && !opts.ExternalRoot && opts.ExternalGitScope == "" && len(opts.ExternalWritablePaths) == 0 {
				ctx = ContextWithGitAccess(ctx, true)
			}
			opts.Stdin = strings.NewReader("input")
			process, err := backend.StartCommand(ctx, "/bin/sh", "true", opts, nil, nil)
			if process != nil {
				_, _ = process.Wait()
			}
			if !errors.Is(err, ErrPolicyRejected) {
				t.Fatalf("stdin with restricted policy %v: %v", level, err)
			}
		}
	}
}

func TestExternalWritablePathsPolicy(t *testing.T) {
	project, configured, session := t.TempDir(), t.TempDir(), t.TempDir()
	additional, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManagerWithOptions(project, Options{AllowedWrite: []string{configured}})
	backend := manager.sandboxes[LevelStandard].(*runnerSandbox)
	opts := ExecOpts{WorkDir: project, WritablePaths: []string{session}, ExternalWritablePaths: []string{additional}}
	policy, err := backend.policy(t.Context(), opts)
	if err != nil || !policy.ProtectGit || !slices.Equal(policy.WorkspaceRoots, []string{backend.projectDir}) || !slices.Equal(policy.ExtraWritable, []string{backend.options.AllowedWrite[0], session, additional}) {
		t.Fatalf("unexpected multi-directory policy: %+v err=%v", policy, err)
	}
	if _, err := backend.policy(ContextWithGitScope(t.Context(), "grant"), opts); err == nil {
		t.Fatal("accepted combined Git and directory grants")
	}
	if _, err := manager.sandboxes[LevelStrict].(*runnerSandbox).policy(t.Context(), opts); err == nil {
		t.Fatal("read-only sandbox accepted writable paths")
	}
	policy, err = backend.policy(t.Context(), ExecOpts{})
	if err != nil || policy.ProtectGit || slices.Contains(policy.ExtraWritable, additional) {
		t.Fatalf("one-time policy persisted: %+v err=%v", policy, err)
	}
}

func TestProjectGitGrantIsolation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	project, configured, session := t.TempDir(), t.TempDir(), t.TempDir()
	for _, root := range []string{project, filepath.Join(project, "nested"), configured, session} {
		if err := os.MkdirAll(filepath.Join(root, ".git"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	backend := NewManagerWithOptions(project, Options{ProtectGit: true, AllowedWrite: []string{configured}}).sandboxes[LevelStandard].(*runnerSandbox)
	scope, err := backend.GitWriteScope()
	if err != nil {
		t.Fatal(err)
	}
	parent, stop := context.WithCancel(t.Context())
	defer stop()
	runCtx := ContextWithRunTasks(parent, "git-isolation")
	ctx := ContextWithGitScope(runCtx, scope)
	opts := ExecOpts{WritablePaths: []string{session}}
	policy, err := backend.policy(ctx, opts)
	if err != nil || policy.ProtectGit || len(policy.ExtraWritable) != 0 || !slices.Contains(policy.CredentialMask, filepath.Join(backend.projectDir, "nested", ".git")) {
		t.Fatalf("project Git policy: %+v err=%v", policy, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := backend.policy(cancelled, opts); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled grant: %v", err)
	}
	normal, err := backend.policy(t.Context(), opts)
	if err != nil || !normal.ProtectGit || len(normal.ExtraWritable) != 2 {
		t.Fatalf("normal policy: %+v err=%v", normal, err)
	}
	if runtime.GOOS != "linux" {
		return
	}
	if err := backend.AvailabilityError(); err != nil {
		t.Skip(err)
	}
	run := func(parent context.Context, command string) {
		t.Helper()
		var output, diagnostic bytes.Buffer
		process, err := backend.StartCommand(parent, "/bin/sh", command, opts, &output, &diagnostic)
		if err != nil {
			t.Fatal(err)
		}
		if code, err := process.Wait(); err != nil || code != 0 {
			t.Fatalf("status %d: %v %s", code, err, diagnostic.String())
		}
	}
	opts.Timeout = 10 * time.Second
	var output, diagnostic bytes.Buffer
	granted, err := backend.StartCommand(ctx, "/bin/sh", `touch nested/.git/other; touch "`+configured+`/.git/other"; touch "`+session+`/.git/other"; touch .git/approved && touch ready && while [ ! -f resume ]; do sleep 0.02; done`, opts, &output, &diagnostic)
	if err != nil {
		t.Fatal(err)
	}
	run(runCtx, `while [ ! -f ready ]; do sleep 0.02; done; ! touch .git/concurrent && touch resume`)
	if code, err := granted.Wait(); err != nil || code != 0 {
		t.Fatalf("Git grant status %d: %v %s", code, err, diagnostic.String())
	}
	run(runCtx, `! touch .git/later`)
	if _, err := os.Stat(filepath.Join(project, ".git", "approved")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(project, ".git", "concurrent"), filepath.Join(project, ".git", "later"), filepath.Join(project, "nested", ".git", "other"), filepath.Join(configured, ".git", "other"), filepath.Join(session, ".git", "other")} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected write to %s: %v", path, err)
		}
	}
}

func TestExternalGitPolicyIsScopedToOneRepository(t *testing.T) {
	project, extra := t.TempDir(), t.TempDir()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "sub", ".git")
	for _, path := range []string{nested, filepath.Join(root, ".git")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	backend := NewManagerWithOptions(project, Options{ProtectGit: true, AllowedWrite: []string{extra}}).sandboxes[LevelStandard].(*runnerSandbox)
	scope, err := backend.ExternalGitWriteScope(root)
	if err != nil {
		t.Fatal(err)
	}
	opts := ExecOpts{WorkDir: root, ExternalRoot: true, ExternalGitScope: scope}
	policy, err := backend.policy(t.Context(), opts)
	if err != nil || policy.ProtectGit || !slices.Equal(policy.WorkspaceRoots, []string{root}) || len(policy.ExtraWritable) != 0 || !slices.Contains(policy.CredentialMask, nested) {
		t.Fatalf("external Git policy: %+v err=%v", policy, err)
	}
	if _, err := backend.policy(ContextWithGitScope(t.Context(), scope), opts); err == nil {
		t.Fatal("combined original and external Git grants")
	}
	opts.ExternalGitScope = "other"
	if _, err := backend.policy(t.Context(), opts); err == nil {
		t.Fatal("accepted mismatched Git scope")
	}
	opts.ExternalGitScope = ""
	policy, err = backend.policy(t.Context(), opts)
	if err != nil || !policy.ProtectGit {
		t.Fatalf("Git protection not restored: %+v %v", policy, err)
	}
	policy, err = backend.policy(t.Context(), ExecOpts{})
	if err != nil || !policy.ProtectGit || slices.Contains(policy.WorkspaceRoots, root) || slices.Contains(policy.ExtraWritable, root) {
		t.Fatal("external grant leaked into later command")
	}
}

func TestGitGrantMustMatchScopeAndDenyRules(t *testing.T) {
	project := t.TempDir()
	backend := NewManagerWithOptions(project, Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	if _, err := backend.policy(ContextWithGitScope(t.Context(), "wrong scope"), ExecOpts{}); err == nil {
		t.Fatal("changed Git scope accepted")
	}
	for _, denied := range []string{".git", ".git/index"} {
		backend = NewManagerWithOptions(project, Options{ProtectGit: true, DeniedPaths: []string{denied}}).sandboxes[LevelStandard].(*runnerSandbox)
		if _, err := backend.GitWriteScope(); err == nil {
			t.Fatalf("Git grant bypassed %q", denied)
		}
	}
}

func TestGitGrantRejectsReplacedTargets(t *testing.T) {
	backend := NewManagerWithOptions(t.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	entry := filepath.Join(backend.projectDir, ".git")
	for _, name := range []string{"missing", "existing"} {
		scope, err := backend.GitWriteScope()
		if err != nil {
			t.Fatal(err)
		}
		if name == "existing" {
			if err := os.Rename(entry, entry+"-original"); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Mkdir(entry, 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := backend.policy(ContextWithGitScope(t.Context(), scope), ExecOpts{}); err == nil {
			t.Fatalf("accepted replaced %s target", name)
		}
	}
	for _, name := range []string{"modules", "worktrees", "private"} {
		if err := os.Mkdir(filepath.Join(entry, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	masks, err := nestedGitMasks(t.Context(), backend.projectDir)
	if err != nil || !slices.Contains(masks, filepath.Join(entry, "modules")) || !slices.Contains(masks, filepath.Join(entry, "worktrees")) {
		t.Fatalf("unprotected nested metadata: %v %v", masks, err)
	}
	nested := filepath.Join(backend.projectDir, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, ".git"), []byte("gitdir: ../.git/private"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := nestedGitMasks(t.Context(), backend.projectDir); err == nil {
		t.Fatal("unsupported nested gitdir was writable")
	}
}

func TestGitGrantChangedDuringLaunch(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires bwrap")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	backend := NewManagerWithOptions(t.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	if err := backend.AvailabilityError(); err != nil {
		t.Skip(err)
	}
	entry := filepath.Join(backend.projectDir, ".git")
	if err := os.Mkdir(entry, 0700); err != nil {
		t.Fatal(err)
	}
	scope, err := backend.GitWriteScope()
	if err != nil {
		t.Fatal(err)
	}
	ctx := ContextWithGitScope(t.Context(), scope)
	policy, err := backend.policy(ctx, ExecOpts{})
	if err != nil {
		t.Fatal(err)
	}
	task, release, err := backend.newRunTask(policy)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	job, err := startExternalLinuxCommand(ctx, task, runner.Request{Argv: []string{"/bin/sh", "-c", "touch executed"}}, func() error {
		if err := os.Rename(entry, entry+"-old"); err != nil {
			return err
		}
		if err := os.Mkdir(entry, 0700); err != nil {
			return err
		}
		_, err := backend.policy(ctx, ExecOpts{})
		return err
	})
	if job != nil {
		job.Wait()
	}
	if err == nil || !strings.Contains(err.Error(), "scope changed") {
		t.Fatalf("launch accepted a replaced target: %v", err)
	}
	if _, err := os.Stat(filepath.Join(backend.projectDir, "executed")); !os.IsNotExist(err) {
		t.Fatalf("command executed: %v", err)
	}
}

func TestLinkedGitSharedFilesReadOnly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	backend := NewManagerWithOptions(t.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	common := filepath.Join(t.TempDir(), ".git")
	metadata := filepath.Join(common, "worktrees", "linked")
	entry := filepath.Join(backend.projectDir, ".git")
	for _, path := range []string{metadata, filepath.Join(common, "objects"), filepath.Join(common, "refs")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, data := range map[string]string{
		entry:                                "gitdir: " + metadata,
		filepath.Join(metadata, "commondir"): "../..",
		filepath.Join(metadata, "gitdir"):    entry,
		filepath.Join(common, "config"):      "config",
		filepath.Join(common, "packed-refs"): "packed-refs",
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	scope, err := backend.GitWriteScope()
	if err != nil {
		t.Fatal(err)
	}
	ctx := ContextWithGitScope(t.Context(), scope)
	policy, err := backend.policy(ctx, ExecOpts{})
	if err != nil || !policy.ProtectGit || strings.Contains(scope, "packed-refs") || strings.Contains(scope, "config") {
		t.Fatalf("linked scope=%s policy=%+v err=%v", scope, policy, err)
	}
	if runtime.GOOS == "linux" {
		if err := backend.AvailabilityError(); err != nil {
			t.Skip(err)
		}
		var output bytes.Buffer
		command := `for name in config packed-refs; do file="` + common + `/$name"; test "$(cat "$file")" = "$name" && ! test -w "$file" || exit 1; done`
		process, err := backend.StartCommand(ctx, "/bin/sh", command, ExecOpts{}, nil, &output)
		if err != nil {
			t.Fatal(err)
		}
		if code, err := process.Wait(); code != 0 || err != nil {
			t.Fatalf("shared metadata: %d %v %s", code, err, output.String())
		}
	}
	if err := os.WriteFile(filepath.Join(metadata, "commondir"), []byte(".."), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.policy(ctx, ExecOpts{}); err == nil {
		t.Fatal("changed commondir accepted")
	}
}

func TestRunnerRunCache(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires bwrap")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	project := t.TempDir()
	sub := filepath.Join(project, "sub")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	backend := NewManagerWithOptions(project, Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	if err := backend.AvailabilityError(); err != nil {
		t.Skip(err)
	}
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx := ContextWithRunTasks(parent, "first")
	start := func(ctx context.Context, opts ExecOpts, command string) func() string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		process, err := backend.StartCommand(ctx, "/bin/sh", command, opts, &stdout, &stderr)
		if err != nil {
			t.Fatal(err)
		}
		return func() string {
			t.Helper()
			if code, err := process.Wait(); err != nil || code != 0 {
				t.Fatalf("%s: %d %v %s", command, code, err, stderr.String())
			}
			return stdout.String()
		}
	}
	const printCache = `printf %s "$XDG_CACHE_HOME"`
	cache := start(ctx, ExecOpts{WorkDir: sub}, `test "$(basename "$PWD")" = sub && mkdir -p "$GOCACHE" "$npm_config_cache" "$PIP_CACHE_DIR" && touch "$GOCACHE/probe" && `+printCache)()
	if cache == "" || pathContains(project, cache) {
		t.Fatalf("unexpected cache %q", cache)
	}
	first := start(ctx, ExecOpts{}, `test -d sub && test -f "$GOCACHE/probe" && `+printCache)
	second := start(ContextWithRunTasks(ctx, "first"), ExecOpts{WorkDir: project}, printCache)
	if first() != cache || second() != cache {
		t.Fatal("same-run commands lost their cache")
	}
	if err := os.WriteFile(filepath.Join(project, "go.mod"), []byte("module offline.example/build\ngo 1.22\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "local.go"), []byte("package local\nconst Value = 42\n"), 0600); err != nil {
		t.Fatal(err)
	}
	start(ctx, ExecOpts{}, `GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local go build -mod=readonly .`)()
	extra := t.TempDir()
	if start(ctx, ExecOpts{WritablePaths: []string{extra}}, printCache)() == cache || start(ContextWithRunTasks(ctx, "child"), ExecOpts{}, `test ! -e "$GOCACHE/probe" && `+printCache)() == cache {
		t.Fatal("cache crossed policy or run boundary")
	}
	scope, err := backend.GitWriteScope()
	if err != nil {
		t.Fatal(err)
	}
	for _, oneShot := range []string{
		start(ctx, ExecOpts{ExternalWritablePaths: []string{extra}}, printCache)(),
		start(ContextWithGitScope(ctx, scope), ExecOpts{}, printCache)(),
	} {
		if _, err := os.Stat(oneShot); oneShot == "" || oneShot == cache || !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("one-shot command retained cache %q: %v", oneShot, err)
		}
	}
	cancel()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(cache); errors.Is(err, os.ErrNotExist) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("cache survived cancellation: %s", cache)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRunnerCommands(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	project := t.TempDir()
	secret := filepath.Join(project, "secret")
	if err := os.WriteFile(secret, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"objects", "refs"} {
		if err := os.MkdirAll(filepath.Join(project, ".git", name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(project, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MOTHX_RUNNER_TEST_PRIVATE", "private")
	manager := NewManagerWithOptions(project, Options{
		AllowedRead: platform.SandboxPaths(), DeniedPaths: append(platform.DeniedPaths(), secret), ProtectGit: true,
	})
	for _, level := range []Level{LevelStandard, LevelStrict} {
		t.Run(level.String(), func(t *testing.T) {
			backend := manager.sandboxes[level].(*runnerSandbox)
			if err := backend.AvailabilityError(); err != nil {
				t.Skip(err)
			}
			shell := "/bin/sh"
			if runtime.GOOS == "windows" {
				selected := backend.CommandShell()
				if strings.Contains(strings.ToLower(selected), "powershell") || strings.EqualFold(filepath.Base(selected), "pwsh.exe") {
					var output, diagnostic bytes.Buffer
					command := `Write-Output $env:CHECK`
					if _, ok := platform.WindowsBusyboxPath(); ok {
						command = `busybox.exe echo $env:CHECK`
					}
					opts := ExecOpts{WorkDir: project, EnvVars: map[string]string{"CHECK": "hello"}, Timeout: 10 * time.Second}
					process, err := backend.StartCommand(t.Context(), selected, command, opts, &output, &diagnostic)
					if err != nil {
						t.Fatal(err)
					}
					if code, err := process.Wait(); err != nil || code != 0 || strings.TrimSpace(output.String()) != "hello" {
						t.Fatalf("PowerShell: %d %v %q %q", code, err, output.String(), diagnostic.String())
					}
				}
				var ok bool
				if shell, ok = platform.WindowsBusyboxPath(); !ok {
					t.Skip("no BusyBox")
				}
			}
			run := func(command string) (int, string) {
				t.Helper()
				var stdout, stderr bytes.Buffer
				opts := ExecOpts{WorkDir: project, EnvVars: map[string]string{"CHECK": "hello"}, Timeout: 10 * time.Second}
				process, err := backend.StartCommand(t.Context(), shell, command, opts, &stdout, &stderr)
				if err != nil {
					t.Fatal(err)
				}
				code, err := process.Wait()
				if err != nil {
					t.Fatalf("%s: %v %s", command, err, stderr.String())
				}
				return code, stdout.String()
			}
			if runtime.GOOS == "windows" {
				if code, output := run(`echo "$CHECK"`); code != 0 || strings.TrimSpace(output) != "hello" {
					t.Fatalf("environment: %d %q", code, output)
				}
			} else if code, output := run(`echo "$CHECK" | /usr/bin/wc -c && /usr/bin/git --version`); code != 0 || !strings.HasPrefix(strings.TrimSpace(output), "6\ngit version") {
				t.Fatalf("pipeline and git: %d %q", code, output)
			}
			if runtime.GOOS == "linux" {
				if code, _ := run(`git status --short && git diff --stat`); code != 0 {
					t.Fatalf("Git inspection with write protection failed: %d", code)
				}
				if code, _ := run(`test -r /proc/self/status && test -z "$MOTHX_RUNNER_TEST_PRIVATE" && test -d .git`); code != 0 {
					t.Fatal("proc, environment filtering or Git visibility failed")
				}
				if code, _ := run(`echo change > .git/index`); code == 0 {
					t.Fatal("protected Git metadata writable")
				}
			}
			if _, output := run("cat secret"); output != "" {
				t.Fatal("denied file readable")
			}
			run("echo changed > secret")
			if content, err := os.ReadFile(secret); err != nil || string(content) != "private" {
				t.Fatal("denied file modified")
			}
			if code, _ := run(`echo ok > "${TMPDIR:-$TEMP}/check"`); code != 0 {
				t.Fatalf("task temp write status %d", code)
			}
			if code, _ := run("echo ok > " + level.String()); (code == 0) != (level == LevelStandard) {
				t.Fatalf("write status %d", code)
			}
		})
	}
}
