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

func seedGitMetadata(test *testing.T, root string) {
	test.Helper()
	for _, name := range []string{"objects", "refs"} {
		if err := os.MkdirAll(filepath.Join(root, ".git", name), 0700); err != nil {
			test.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0600); err != nil {
		test.Fatal(err)
	}
}

func checkStandaloneGitPolicy(test *testing.T, policy runner.Policy, root string) {
	test.Helper()
	if runtime.GOOS == "linux" {
		if policy.Mode != runner.ModeStrict || !policy.ProtectGit || !slices.Equal(policy.ExtraWritable, []string{filepath.Join(root, ".git")}) {
			test.Fatalf("expected only the approved Git directory to be writable: %+v", policy)
		}
	} else if policy.Mode != runner.ModeStandard || policy.ProtectGit || len(policy.ExtraWritable) != 0 {
		test.Fatalf("unexpected standalone Git policy: %+v", policy)
	}
}

func TestRunnerPolicy(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	project := t.TempDir()
	seedGitMetadata(t, project)
	secret := filepath.Join(project, "secret")
	extra := t.TempDir()
	manager := NewManagerWithOptions(project, Options{ProtectGit: true, DeniedPaths: []string{secret}, PassEnv: []string{"EXAMPLE"}})
	for _, level := range []Level{LevelStandard, LevelStrict} {
		backend := manager.sandboxes[level].(*runnerSandbox)
		for _, grant := range []bool{false, true, false} {
			ctx := t.Context()
			if grant {
				scope, err := backend.GitWriteScope(t.Context())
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
			if err != nil || policy.FailMode != "require" {
				t.Fatalf("policy: %+v %v", policy, err)
			}
			if grant {
				checkStandaloneGitPolicy(t, policy, backend.projectDir)
			} else if !policy.ProtectGit || string(policy.Mode) != level.String() {
				t.Fatalf("unexpected base policy: %+v", policy)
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
		seedGitMetadata(t, root)
	}
	backend := NewManagerWithOptions(project, Options{ProtectGit: true, AllowedWrite: []string{configured}}).sandboxes[LevelStandard].(*runnerSandbox)
	scope, err := backend.GitWriteScope(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	parent, stop := context.WithCancel(t.Context())
	defer stop()
	runCtx := ContextWithRunTasks(parent, "git-isolation")
	ctx := ContextWithGitScope(runCtx, scope)
	opts := ExecOpts{WritablePaths: []string{session}}
	policy, err := backend.policy(ctx, opts)
	if err != nil || !slices.Contains(policy.CredentialMask, filepath.Join(backend.projectDir, "nested", ".git")) {
		t.Fatalf("project Git policy: %+v err=%v", policy, err)
	}
	checkStandaloneGitPolicy(t, policy, backend.projectDir)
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
	granted, err := backend.StartCommand(ctx, "/bin/sh", `touch nested/.git/other; touch "`+configured+`/.git/other"; touch "`+session+`/.git/other"; ! touch unrelated && touch .git/approved && while [ ! -f resume ]; do sleep 0.02; done`, opts, &output, &diagnostic)
	if err != nil {
		t.Fatal(err)
	}
	run(runCtx, `while [ ! -f .git/approved ]; do sleep 0.02; done; ! touch .git/concurrent && touch resume`)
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
	seedGitMetadata(t, root)
	seedGitMetadata(t, filepath.Dir(nested))
	backend := NewManagerWithOptions(project, Options{ProtectGit: true, AllowedWrite: []string{extra}}).sandboxes[LevelStandard].(*runnerSandbox)
	scope, err := backend.ExternalGitWriteScope(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	opts := ExecOpts{WorkDir: root, ExternalRoot: true, ExternalGitScope: scope}
	policy, err := backend.policy(t.Context(), opts)
	if err != nil || !slices.Equal(policy.WorkspaceRoots, []string{root}) || !slices.Contains(policy.CredentialMask, nested) {
		t.Fatalf("external Git policy: %+v err=%v", policy, err)
	}
	checkStandaloneGitPolicy(t, policy, root)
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
	seedGitMetadata(t, project)
	backend := NewManagerWithOptions(project, Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	if _, err := backend.policy(ContextWithGitScope(t.Context(), "wrong scope"), ExecOpts{}); err == nil {
		t.Fatal("changed Git scope accepted")
	}
	for _, denied := range []string{".git", ".git/index"} {
		backend = NewManagerWithOptions(project, Options{ProtectGit: true, DeniedPaths: []string{denied}}).sandboxes[LevelStandard].(*runnerSandbox)
		if _, err := backend.GitWriteScope(t.Context()); err == nil {
			t.Fatalf("Git grant bypassed %q", denied)
		}
	}
}

func TestGitGrantRejectsReplacedTargets(t *testing.T) {
	backend := NewManagerWithOptions(t.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	entry := filepath.Join(backend.projectDir, ".git")
	if _, err := backend.GitWriteScope(t.Context()); err == nil {
		t.Fatal("granted a missing target")
	}
	if err := os.Mkdir(entry, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.GitWriteScope(t.Context()); err == nil {
		t.Fatal("granted an empty metadata directory")
	}
	seedGitMetadata(t, backend.projectDir)
	scope, err := backend.GitWriteScope(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(entry, entry+"-original"); err != nil {
		t.Fatal(err)
	}
	seedGitMetadata(t, backend.projectDir)
	if _, err := backend.policy(ContextWithGitScope(t.Context(), scope), ExecOpts{}); err == nil {
		t.Fatal("accepted replaced target")
	}
	for _, name := range []string{"modules", "worktrees", "private"} {
		if err := os.Mkdir(filepath.Join(entry, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	grant, _, err := backend.gitGrant(t.Context(), backend.projectDir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(grant.masks, filepath.Join(entry, "modules")) || !slices.Contains(grant.masks, filepath.Join(entry, "worktrees")) {
		t.Fatalf("unprotected nested metadata: %v", grant.masks)
	}
	nested := filepath.Join(backend.projectDir, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, ".git"), []byte("gitdir: ../.git/private"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.GitWriteScope(t.Context()); err == nil {
		t.Fatal("unsupported nested gitdir was writable")
	}
}

func TestGitGrantChangedDuringLaunch(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires bwrap")
	}
	for _, name := range []string{".git", ".git/objects", ".git/refs", ".git/modules", ".git/worktrees", "nested/.git"} {
		t.Run(name, func(t *testing.T) {
			testGitGrantChangedDuringLaunch(t, filepath.FromSlash(name))
		})
	}
}

func testGitGrantChangedDuringLaunch(t *testing.T, name string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	backend := NewManagerWithOptions(t.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	if err := backend.AvailabilityError(); err != nil {
		t.Skip(err)
	}
	entry := filepath.Join(backend.projectDir, name)
	seedGitMetadata(t, backend.projectDir)
	if err := os.MkdirAll(entry, 0700); err != nil {
		t.Fatal(err)
	}
	scope, err := backend.GitWriteScope(t.Context())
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
	var output bytes.Buffer
	job, err := startExternalLinuxCommand(ctx, task, runner.Request{Argv: []string{"/bin/sh", "-c", "printf executed"}, Stdout: &output}, func() error {
		if err := os.Rename(entry, entry+"-old"); err != nil {
			return err
		}
		if err := os.Mkdir(entry, 0700); err != nil {
			return err
		}
		if name == ".git" {
			seedGitMetadata(t, backend.projectDir)
		}
		_, err := backend.policy(ctx, ExecOpts{})
		return err
	})
	if job != nil {
		job.Wait()
	}
	if err == nil || !strings.Contains(err.Error(), "scope changed") {
		t.Errorf("launch accepted a replaced target: %v", err)
	}
	if output.Len() != 0 {
		t.Fatalf("command executed: %q", output.String())
	}
}

func TestExternalGitGrantBindsNestedMasks(t *testing.T) {
	backend := NewManagerWithOptions(t.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	seedGitMetadata(t, root)
	metadata := filepath.Join(root, ".git", "modules", "sub")
	nested := filepath.Join(root, "sub", ".git")
	for _, path := range []string{metadata, filepath.Dir(nested)} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	data := []byte("gitdir: ../.git/modules/sub\n")
	if err := os.WriteFile(nested, data, 0600); err != nil {
		t.Fatal(err)
	}
	scope, err := backend.ExternalGitWriteScope(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	opts := ExecOpts{WorkDir: root, ExternalRoot: true, ExternalGitScope: scope}
	policy, err := backend.policy(t.Context(), opts)
	if err != nil || !slices.Contains(policy.CredentialMask, nested) || !slices.Contains(policy.CredentialMask, filepath.Dir(metadata)) {
		t.Fatalf("missing submodule masks: %v %v", policy.CredentialMask, err)
	}
	if err := os.Rename(nested, nested+"-original"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.policy(t.Context(), opts); err == nil {
		t.Fatal("external grant survived a replaced nested gitfile")
	}
}

func TestGitGrantRejectsRedirectedDirectory(t *testing.T) {
	for _, name := range []string{"commondir", "gitdir"} {
		t.Run(name, func(t *testing.T) {
			backend := NewManagerWithOptions(t.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
			external, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			for _, root := range []string{backend.projectDir, external} {
				entry := filepath.Join(root, ".git")
				seedGitMetadata(t, root)
				if err := os.WriteFile(filepath.Join(entry, name), []byte("../other\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := backend.GitWriteScope(t.Context()); err == nil {
				t.Error("project accepted redirected metadata as a normal repository")
			}
			if _, err := backend.ExternalGitWriteScope(t.Context(), external); err == nil {
				t.Error("external grant accepted redirected metadata as a normal repository")
			}
		})
	}
}

func linkedGitFixture(t *testing.T) (*runnerSandbox, string, string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	backend := NewManagerWithOptions(t.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	main, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	common := filepath.Join(main, "main repo", ".git")
	metadata := filepath.Join(common, "worktrees", "linked")
	entry := filepath.Join(backend.projectDir, ".git")
	for _, path := range []string{metadata, filepath.Join(common, "objects"), filepath.Join(common, "refs")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, data := range map[string]string{
		entry:                                "gitdir: " + metadata,
		filepath.Join(metadata, "HEAD"):      "ref: refs/heads/linked\n",
		filepath.Join(metadata, "commondir"): "../..",
		filepath.Join(metadata, "gitdir"):    entry,
		filepath.Join(common, "config"):      "config",
		filepath.Join(common, "packed-refs"): "packed-refs",
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return backend, common, metadata
}

func TestLinkedGitGrantBindsRegistration(t *testing.T) {
	for _, name := range []string{".git", "commondir", "gitdir"} {
		t.Run(name, func(t *testing.T) {
			backend, _, metadata := linkedGitFixture(t)
			entry := filepath.Join(backend.projectDir, ".git")
			forward, err := filepath.Rel(backend.projectDir, metadata)
			if err != nil {
				t.Fatal(err)
			}
			reverse, err := filepath.Rel(metadata, entry)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(entry, []byte("gitdir: "+forward+"\r\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(metadata, "gitdir"), []byte(reverse+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			scope, err := backend.GitWriteScope(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			ctx := ContextWithGitScope(t.Context(), scope)
			if _, err := backend.policy(ctx, ExecOpts{}); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(metadata, name)
			if name == ".git" {
				path = entry
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path, path+"-original"); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := backend.policy(ctx, ExecOpts{}); err == nil {
				t.Fatal("old grant survived an identical replacement")
			}
			if _, err := backend.GitWriteScope(t.Context()); err != nil {
				t.Fatalf("new scope rejected after replacement: %v", err)
			}
		})
	}
}

func TestLinkedGitSharedFilesReadOnly(t *testing.T) {
	backend, common, metadata := linkedGitFixture(t)
	scope, err := backend.GitWriteScope(t.Context())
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
		command += `; for name in commondir gitdir; do file="` + metadata + `/$name"; test -s "$file" && ! test -w "$file" || exit 2; done`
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

func TestLinkedGitGrantBindsPointerContents(t *testing.T) {
	backend, common, metadata := linkedGitFixture(t)
	scope, err := backend.GitWriteScope(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(metadata, "commondir"), []byte(common+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.policy(ContextWithGitScope(t.Context(), scope), ExecOpts{}); err == nil {
		t.Fatal("old grant survived in-place pointer rewrite")
	}
	if _, err := backend.GitWriteScope(t.Context()); err != nil {
		t.Fatalf("new scope rejected after pointer rewrite: %v", err)
	}
}

func TestLinkedGitGrantRejectsAliasedTarget(t *testing.T) {
	backend, _, metadata := linkedGitFixture(t)
	alias := filepath.Join(backend.projectDir, "metadata")
	if err := os.Symlink(metadata, alias); err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(filepath.Join(backend.projectDir, ".git"), []byte("gitdir: metadata\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.GitWriteScope(t.Context()); err == nil {
		t.Fatal("aliased registration accepted")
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
	seedGitMetadata(t, project)
	scope, err := backend.GitWriteScope(t.Context())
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

func TestRunnerWorkspaceDirectoryPolicy(test *testing.T) {
	if runtime.GOOS != "linux" {
		test.Skip("Linux runner integration")
	}
	test.Setenv("HOME", test.TempDir())
	test.Setenv("MOTHX_DIR", test.TempDir())
	project, output := test.TempDir(), test.TempDir()
	seedGitMetadata(test, project)
	for _, name := range []string{".mothx", ".agents", ".codex"} {
		if err := os.Mkdir(filepath.Join(project, name), 0700); err != nil {
			test.Fatal(err)
		}
	}
	for _, name := range []string{"input", "private"} {
		if err := os.WriteFile(filepath.Join(project, name), []byte(name), 0600); err != nil {
			test.Fatal(err)
		}
	}
	options := Options{
		ProtectGit: true, AllowedRead: []string{project}, AllowedWrite: []string{output},
		DeniedPaths: append(platform.DeniedPaths(), "private"),
	}
	manager := NewManagerWithOptions(project, options)
	if manager.initErr != nil {
		test.Fatal(manager.initErr)
	}
	active, err := manager.GetForLevel(LevelStandard)
	if err != nil {
		test.Skip(err)
	}
	backend := active.(*runnerSandbox)
	if backend.CheckFileAccess(filepath.Join(project, "private"), false) == nil || backend.CheckFileAccess(filepath.Join(project, "input"), false) != nil {
		test.Fatal("file policy did not isolate just the denied path")
	}
	const command = `set -eu
test -r /bin/sh
test ! -w /bin/sh
test ! -s private
for dir in .git .mothx .agents .codex; do
    test -d "$dir"
    test ! -w "$dir"
done
cp input built
cp built "$OUTPUT/result"`
	var diagnostic bytes.Buffer
	opts := ExecOpts{WorkDir: project, EnvVars: map[string]string{"OUTPUT": output}, Timeout: 5 * time.Second}
	process, err := backend.StartCommand(test.Context(), "/bin/sh", command, opts, nil, &diagnostic)
	if err != nil {
		test.Fatal(err)
	}
	if code, err := process.Wait(); err != nil || code != 0 {
		test.Fatalf("workspace command: %d %v %s", code, err, diagnostic.String())
	}
	if result, err := os.ReadFile(filepath.Join(output, "result")); err != nil || string(result) != "input" {
		test.Fatalf("approved write failed: %v", err)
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
	if manager.initErr != nil {
		t.Fatal(manager.initErr)
	}
	for _, level := range []Level{LevelStandard, LevelStrict} {
		t.Run(level.String(), func(t *testing.T) {
			active, err := manager.GetForLevel(level)
			if err != nil {
				t.Skip(err)
			}
			backend := active.(*runnerSandbox)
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
