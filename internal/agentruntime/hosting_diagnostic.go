package agentruntime

import (
	"context"
	"errors"
	"runtime"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
)

type HostingDiagnostic struct {
	Target   string
	Resident bool
	PTY      bool
	Verified bool
}

func InspectHosting(ctx context.Context, directory string, settings *config.Settings, probe bool) (HostingDiagnostic, error) {
	hosting := configuredHosting()
	if hosting == (hostingConfig{}) {
		if probe {
			return HostingDiagnostic{}, errors.New("no exec-server configured")
		}
		return HostingDiagnostic{}, nil
	}
	result := HostingDiagnostic{Target: "local", Resident: hosting.resident != "" || hosting.sshResident != ""}
	result.PTY = hosting.pty == "1"
	if hosting.ssh() {
		result.Target = "ssh"
	}
	if runtime.GOOS != "linux" {
		return result, errors.New("exec-server hosting requires a Linux client")
	}
	if settings == nil {
		return result, errors.New("sandbox settings unavailable")
	}
	session := &SessionRuntime{WorkDir: directory}
	defer session.Close()
	backend, err := session.resolveSandboxWithHosting(ModeAgent, directory, settings, nil, nil, true, hosting)
	if err != nil {
		return result, err
	}
	if probe {
		if err := sandbox.ProbeHosting(ctx, backend); err != nil {
			return result, err
		}
		result.Verified = true
	}
	return result, nil
}
