package sandbox

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/oschina/mothx/internal/platform"
)

var sshTargetName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}@[a-z0-9][a-z0-9.-]{0,252}$`)
var sshWorkspace = regexp.MustCompile(`^/[A-Za-z0-9_./-]{1,999}$`)

func sshDeniedPathsSupported(paths []string) bool {
	return slices.Equal(paths, platform.DeniedPaths()) || slices.Equal(paths, []string{"/etc/shadow", "/etc/gshadow", "/etc/passwd", "/root"})
}

func (backend *runnerSandbox) sshBackend(target SSHTarget, residence *ExecResidence) (Sandbox, error) {
	if !sshTargetName.MatchString(target.Name) || strings.HasPrefix(target.Name, "root@") || strings.Contains(target.Name, "..") || !sshWorkspace.MatchString(target.Workspace) || filepath.Clean(target.Workspace) != target.Workspace || target.Workspace == "/tmp" {
		return nil, errors.New("expected non-root user@host and a fixed absolute Linux workspace")
	}
	options := backend.options
	if backend.filePolicy.err != nil || backend.level != LevelStandard || !options.ProtectGit || len(options.AllowedWrite) != 0 || !sshDeniedPathsSupported(options.DeniedPaths) {
		return nil, errors.New("SSH requires standard sandbox, Git protection, default denied paths and no extra write roots")
	}
	binary, root, err := execServerPaths("/usr/bin/ssh", backend.projectDir)
	if err != nil {
		return nil, err
	}
	file, err := os.Stat(binary)
	if err != nil || file.Mode().Perm()&0022 != 0 {
		return nil, ErrBackendUnavailable
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, ErrPolicyRejected
	}
	id, err := fileIdentity(binary, file)
	if err != nil {
		return nil, err
	}
	host := &execHost{runnerSandbox: backend, binary: binary, file: file, root: info, ssh: &target}
	host.identity = execDigest("ssh", binary, id, target.Name, target.Workspace, target.subsystem())
	if residence != nil {
		rootID, err := fileIdentity(root, info)
		if err != nil {
			return nil, err
		}
		host.residence = residence
		host.identity = execDigest(host.identity, rootID)
		if err := host.AvailabilityError(); err != nil {
			return nil, err
		}
	}
	return host, nil
}

func (host *execHost) remoteTarget() *SSHTarget {
	if host.ssh == nil {
		return nil
	}
	target := *host.ssh
	return &target
}

func (host *execHost) CommandShell() string {
	if host.ssh != nil {
		return "/bin/sh"
	}
	return host.runnerSandbox.CommandShell()
}

func (target SSHTarget) subsystem() string {
	if target.Resident {
		return "mothx-exec-resident-v1"
	}
	return "mothx-exec-v1"
}

func (target SSHTarget) arguments() []string {
	return []string{"-F", "/dev/null", "-T", "-a", "-x", "-oBatchMode=yes", "-oStrictHostKeyChecking=yes", "-oClearAllForwardings=yes", "-oControlMaster=no", "-oControlPath=none", "-oUpdateHostKeys=no", "-oConnectTimeout=5", "-oConnectionAttempts=1", "-s", "--", target.Name, target.subsystem()}
}

func (host *execHost) bindingData(binding execBinding) ([]byte, error) {
	if host.ssh == nil {
		return json.Marshal(binding)
	}
	return json.Marshal(struct {
		Version   int    `json:"version"`
		RunID     string `json:"runId"`
		Workspace string `json:"workspace"`
		Owner     string `json:"owner"`
		Target    string `json:"sshTarget"`
	}{binding.Version, binding.RunID, binding.Workspace, binding.Owner, host.ssh.Name})
}

func (host *execHost) accepts(hello execHello, runID, digest string) bool {
	if host.ssh == nil {
		return hello.Resident == (host.residence != nil) && hello.valid(host.projectDir, runID, digest, host.pty)
	}
	return hello.Resident == host.ssh.Resident && !hello.StdinPipe && hello.Target == "ssh" && hello.SSHTarget == host.ssh.Name && hello.matches(host.ssh.Workspace, runID, digest, false)
}
