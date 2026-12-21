package sandbox

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/platform"
)

func TestRunnerPreservesHostNetwork(test *testing.T) {
	test.Setenv("HOME", test.TempDir())
	test.Setenv("MOTHX_DIR", test.TempDir())
	project := test.TempDir()
	seedGitMetadata(test, project)
	hostNetwork, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		test.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	defer listener.Close()
	command := fmt.Sprintf("readlink /proc/self/ns/net && : >/dev/tcp/127.0.0.1/%d", listener.Addr().(*net.TCPAddr).Port)
	for _, sample := range []struct {
		name          string
		level         Level
		legacyNetwork bool
		gitGrant      bool
	}{
		{"standard", LevelStandard, false, false},
		{"legacy-enabled", LevelStandard, true, false},
		{"read-only", LevelStrict, false, false},
		{"one-shot-git", LevelStandard, false, true},
	} {
		test.Run(sample.name, func(test *testing.T) {
			manager := NewManagerWithOptions(project, Options{ProtectGit: true, DeniedPaths: platform.DeniedPaths(), AllowNetwork: sample.legacyNetwork})
			backend := manager.sandboxes[sample.level].(*runnerSandbox)
			if err := backend.AvailabilityError(); err != nil {
				test.Skip(err)
			}
			ctx := test.Context()
			if sample.gitGrant {
				scope, err := backend.GitWriteScope(ctx)
				if err != nil {
					test.Fatal(err)
				}
				ctx = ContextWithGitScope(ctx, scope)
			}
			var stdout, stderr bytes.Buffer
			opts := ExecOpts{WorkDir: project, Timeout: 5 * time.Second, NetworkAccess: sample.legacyNetwork}
			process, err := backend.StartCommand(ctx, "/bin/bash", command, opts, &stdout, &stderr)
			if err != nil {
				test.Fatal(err)
			}
			if code, err := process.Wait(); err != nil || code != 0 || strings.TrimSpace(stdout.String()) != hostNetwork {
				test.Fatalf("host network unavailable: code=%d err=%v stdout=%q stderr=%q", code, err, stdout.String(), stderr.String())
			}
		})
	}
}
