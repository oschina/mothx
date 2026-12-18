//go:build linux || darwin || windows

package sandbox

import (
	"bytes"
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
