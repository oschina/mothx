package agentruntime

import (
	"context"
	"errors"
	"runtime"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
)

type HostingDiagnostic struct {
	Target    string
	Resident  bool
	PTY       bool
	Verified  bool
	Readiness sandbox.ReadinessDiagnostic
}

type HostingInspection struct {
	Probe          bool
	CheckReadiness bool
}

func InspectHosting(ctx context.Context, directory string, settings *config.Settings, probe bool) (HostingDiagnostic, error) {
	return InspectHostingWithOptions(ctx, directory, settings, HostingInspection{Probe: probe})
}

func InspectHostingWithOptions(ctx context.Context, directory string, settings *config.Settings, opts HostingInspection) (HostingDiagnostic, error) {
	hosting := configuredHosting()
	result := HostingDiagnostic{}
	if opts.CheckReadiness {
		result.Readiness.Code = "unsupported_host"
		if opts.Probe {
			return result, errors.New("cannot probe hosting during a passive readiness check")
		}
	}
	if hosting == (hostingConfig{}) {
		if opts.Probe {
			return HostingDiagnostic{}, errors.New("no exec-server configured")
		}
		return result, nil
	}
	result.Target = "local"
	result.Resident = hosting.resident != "" || hosting.sshResident != ""
	result.PTY = hosting.pty == "1"
	if hosting.ssh() {
		result.Target = "ssh"
	}
	if runtime.GOOS != "linux" {
		return result, errors.New("exec-server hosting requires a Linux client")
	}
	if opts.CheckReadiness && hosting.supportsReadiness() {
		result.Readiness.Code = "hosting_unavailable"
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
	if opts.CheckReadiness && hosting.supportsReadiness() {
		result.Readiness = sandbox.InspectManagedReadiness(backend)
	}
	if opts.Probe {
		if err := sandbox.ProbeHosting(ctx, backend); err != nil {
			return result, err
		}
		result.Verified = true
	}
	return result, nil
}
