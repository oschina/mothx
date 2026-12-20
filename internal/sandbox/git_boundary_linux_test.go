package sandbox

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func gitBoundaryFixture(test *testing.T) func(string, ...string) {
	test.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		test.Skip(err)
	}
	test.Setenv("HOME", test.TempDir())
	test.Setenv("MOTHX_DIR", test.TempDir())
	test.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_INDEX_FILE", "GIT_CONFIG_GLOBAL", "GIT_TEMPLATE_DIR"} {
		test.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			test.Fatal(err)
		}
	}
	return func(root string, options ...string) {
		test.Helper()
		args := append([]string{"init", "-q"}, options...)
		command := exec.CommandContext(test.Context(), git, append(args, root)...)
		if output, err := command.CombinedOutput(); err != nil {
			test.Fatalf("initialize fixture: %v: %s", err, output)
		}
		if err := os.WriteFile(filepath.Join(root, "sample"), []byte("content"), 0600); err != nil {
			test.Fatal(err)
		}
	}
}

func startGitProbe(test *testing.T, backend *runnerSandbox, root, command string) (*runnerProcess, *bytes.Buffer) {
	test.Helper()
	if err := backend.AvailabilityError(); err != nil {
		test.Skip(err)
	}
	ctx := test.Context()
	opts := ExecOpts{WorkDir: root, Timeout: 10 * time.Second}
	if root != backend.projectDir {
		scope, err := backend.ExternalGitWriteScope(ctx, root)
		if err != nil {
			test.Fatal(err)
		}
		opts.ExternalRoot, opts.ExternalGitScope = true, scope
	} else {
		scope, err := backend.GitWriteScope(ctx)
		if err != nil {
			test.Fatal(err)
		}
		ctx = ContextWithGitScope(ctx, scope)
	}
	var diagnostic bytes.Buffer
	ready := make(chan struct{})
	started, err := backend.StartCommand(ctx, "/bin/sh", `printf '\000'; `+command, opts, &launchOutput{ready: ready}, &diagnostic)
	if err != nil {
		test.Fatal(err)
	}
	process := started.(*runnerProcess)
	test.Cleanup(func() {
		process.Kill()
		process.Wait()
	})
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		test.Fatal("Git command did not start")
	}
	return process, &diagnostic
}

func requireGitGrantRevoked(test *testing.T, process *runnerProcess) {
	test.Helper()
	select {
	case <-process.Done():
	case <-time.After(5 * time.Second):
		test.Fatal("Git grant still active after metadata changed")
	}
	_, err := process.Wait()
	diagnostic := process.Diagnostic()
	if err == nil || diagnostic.Reason != "git-scope-changed" || diagnostic.RetrySafe || diagnostic.PermissionSignal {
		test.Fatalf("Git grant not revoked: %v %+v", err, diagnostic)
	}
}

const waitForGitProbe = `while [ ! -f release ]; do sleep 0.02; done
`

func TestGitGrantDuringExecution(test *testing.T) {
	for _, layout := range []string{"project", "external", "linked", "replace-project", "replace-external"} {
		test.Run(layout, func(test *testing.T) {
			initRepo := gitBoundaryFixture(test)
			backend := NewManagerWithOptions(test.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
			root := backend.projectDir
			switch layout {
			case "linked":
				backend, _, _ = linkedGitFixture(test)
				root = backend.projectDir
			case "external", "replace-external":
				root = test.TempDir()
				initRepo(root)
			default:
				initRepo(root)
			}
			target := filepath.Join(root, "nested")
			command := `git -C nested rev-parse --is-inside-work-tree >/dev/null || exit 2
if git -C nested add sample; then exit 3; fi
test ! -w . || exit 4`
			replace := layout == "replace-project" || layout == "replace-external"
			if replace {
				target = root
				command = "git add sample"
			} else if layout != "linked" {
				command += "\ngit add sample"
			}
			process, diagnostic := startGitProbe(test, backend, root, waitForGitProbe+command)
			if replace {
				if err := os.Rename(filepath.Join(root, ".git"), filepath.Join(root, "prior")); err != nil {
					test.Fatal(err)
				}
			}
			initRepo(target)
			if err := os.WriteFile(filepath.Join(root, "release"), nil, 0600); err != nil {
				test.Fatal(err)
			}
			if replace {
				requireGitGrantRevoked(test, process)
			} else if code, err := process.Wait(); err != nil || code != 0 {
				test.Fatalf("Git probe %d: %v %s", code, err, diagnostic.String())
			} else if layout != "linked" {
				if _, err := os.Stat(filepath.Join(root, ".git", "index")); err != nil {
					test.Fatalf("approved index not written: %v", err)
				}
			}
			if _, err := os.Stat(filepath.Join(target, ".git", "index")); !os.IsNotExist(err) {
				test.Errorf("unapproved repository received an index: %s (%v)", target, err)
			}
		})
	}
}

func TestGitGrantRevokedDuringExecution(test *testing.T) {
	for _, name := range []string{"objects", "refs", "logs", "hooks", "config", "modules", "worktrees", "objects/info", "new-alternates", "new-modules", "linked-registration"} {
		test.Run(name, func(test *testing.T) {
			initRepo := gitBoundaryFixture(test)
			backend := NewManagerWithOptions(test.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
			metadata := filepath.Join(backend.projectDir, ".git")
			if name == "linked-registration" {
				backend, _, metadata = linkedGitFixture(test)
			} else {
				initRepo(backend.projectDir)
			}
			path := filepath.Join(metadata, name)
			switch name {
			case "modules", "worktrees", "logs", "hooks", "objects/info":
				if err := os.MkdirAll(path, 0700); err != nil {
					test.Fatal(err)
				}
			}
			process, _ := startGitProbe(test, backend, backend.projectDir, waitForGitProbe+`touch .git/objects/approved .git/refs/approved .git/logs/approved`)
			switch name {
			case "linked-registration":
				if err := os.WriteFile(filepath.Join(metadata, "gitdir"), []byte("other\n"), 0600); err != nil {
					test.Fatal(err)
				}
			case "new-alternates":
				if err := os.WriteFile(filepath.Join(metadata, "objects", "info", "alternates"), nil, 0600); err != nil {
					test.Fatal(err)
				}
			case "new-modules":
				if err := os.Mkdir(filepath.Join(metadata, "modules"), 0700); err != nil {
					test.Fatal(err)
				}
			default:
				if err := os.Rename(path, path+"-original"); err != nil {
					test.Fatal(err)
				}
				if name == "config" {
					if err := os.WriteFile(path, nil, 0600); err != nil {
						test.Fatal(err)
					}
				} else if err := os.Mkdir(path, 0700); err != nil {
					test.Fatal(err)
				}
			}
			requireGitGrantRevoked(test, process)
			for _, dir := range []string{"objects", "refs", "logs"} {
				if _, err := os.Stat(filepath.Join(metadata, dir, "approved")); !os.IsNotExist(err) {
					test.Errorf("unexpected write under %s: %v", dir, err)
				}
			}
		})
	}
}

func TestGitGrantProtectsMetadataDuringExecution(test *testing.T) {
	initRepo := gitBoundaryFixture(test)
	backend := NewManagerWithOptions(test.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	initRepo(backend.projectDir)
	metadata := filepath.Join(backend.projectDir, ".git")
	if err := os.WriteFile(filepath.Join(metadata, "config.worktree"), nil, 0600); err != nil {
		test.Fatal(err)
	}
	process, diagnostic := startGitProbe(test, backend, backend.projectDir, `for name in config config.worktree hooks objects/info; do
  test -r ".git/$name" && ! test -w ".git/$name" || exit 1
done
git add sample && git -c user.name=Probe -c user.email=probe@example.invalid commit -qm first`)
	if code, err := process.Wait(); code != 0 || err != nil {
		test.Fatalf("Git metadata protection: %d %v %s", code, err, diagnostic.String())
	}
	for _, name := range []string{"index", "logs/HEAD"} {
		if _, err := os.Stat(filepath.Join(metadata, name)); err != nil {
			test.Fatal(err)
		}
	}
}

func TestGitGrantAtExit(test *testing.T) {
	initRepo := gitBoundaryFixture(test)
	backend := NewManagerWithOptions(test.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
	initRepo(backend.projectDir)
	process, _ := startGitProbe(test, backend, backend.projectDir, waitForGitProbe+"exit 0")
	process.Kill()
	if _, err := process.Wait(); err == nil || process.Diagnostic().Reason != "canceled" {
		test.Fatalf("normal cancellation: %v %+v", err, process.Diagnostic())
	}
	process, _ = startGitProbe(test, backend, backend.projectDir, "mkdir .git/reftable")
	requireGitGrantRevoked(test, process)
	if _, err := os.Stat(filepath.Join(backend.projectDir, ".git", "reftable")); err != nil {
		test.Fatalf("expected side effect before exit: %v", err)
	}
}

func TestGitRejectsUnverifiedLayouts(test *testing.T) {
	for _, layout := range []string{
		"bare", "separate", "reftable", "alternates", "http-alternates",
		"objects", "objects/info", "objects/pack", "refs", "refs/heads", "refs/tags", "logs", "logs/refs",
		"HEAD", "hooks", "config", "config.worktree", "packed-refs", "modules", "worktrees",
	} {
		test.Run(layout, func(test *testing.T) {
			initRepo := gitBoundaryFixture(test)
			backend := NewManagerWithOptions(test.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
			root := backend.projectDir
			switch layout {
			case "bare":
				initRepo(root, "--bare")
			case "separate":
				initRepo(root, "--separate-git-dir="+filepath.Join(test.TempDir(), "meta"))
			case "reftable":
				initRepo(root)
				if err := os.MkdirAll(filepath.Join(root, ".git", layout), 0700); err != nil {
					test.Fatal(err)
				}
			case "alternates", "http-alternates":
				initRepo(root)
				if err := os.WriteFile(filepath.Join(root, ".git", "objects", "info", layout), []byte(test.TempDir()+"\n"), 0600); err != nil {
					test.Fatal(err)
				}
			default:
				initRepo(root)
				path := filepath.Join(root, ".git", layout)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					test.Fatal(err)
				}
				if err := os.Rename(path, path+"-old"); err != nil && !os.IsNotExist(err) {
					test.Fatal(err)
				}
				if err := os.Symlink(test.TempDir(), path); err != nil {
					test.Fatal(err)
				}
			}
			if _, err := backend.GitWriteScope(test.Context()); err == nil {
				test.Error("project granted an unverified layout")
			}
			other := NewManagerWithOptions(test.TempDir(), Options{ProtectGit: true}).sandboxes[LevelStandard].(*runnerSandbox)
			if _, err := other.ExternalGitWriteScope(test.Context(), root); err == nil {
				test.Error("external scope granted an unverified layout")
			}
		})
	}
}
