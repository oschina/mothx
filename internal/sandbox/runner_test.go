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
			if !slices.Contains(policy.CredentialMask, filepath.Join(backend.projectDir, "secret")) || !slices.Contains(policy.ExtraWritable, extra) {
				t.Fatal("missing deny or write rule")
			}
			if runtime.GOOS == "linux" && (policy.EnvMode != "allowlist" || !slices.Contains(policy.EnvAllow, "EXAMPLE")) {
				t.Fatal("missing environment allowlist")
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
	extra := t.TempDir()
	if start(ctx, ExecOpts{WritablePaths: []string{extra}}, printCache)() == cache || start(ContextWithRunTasks(ctx, "child"), ExecOpts{}, printCache)() == cache {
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
