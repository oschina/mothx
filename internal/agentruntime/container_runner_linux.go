//go:build mothx_runner_container

package agentruntime

import (
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

// LocalContainerTest binds a trusted plan during Builder.Build. Changing the
// registry's sandbox drops the binding. A later Run cannot restore it by digest.
func LocalContainerTest(spec sandbox.LocalContainerInputs) RegistryHook {
	return func(r *SessionRuntime) error {
		if (r.Source != SourceCLI && r.Source != SourceTUI) || configuredHosting() != (hostingConfig{}) || r.Registry == nil || r.WorkDir != r.Registry.GetWorkDir() {
			return sandbox.ErrPolicyRejected
		}
		if _, exists := r.Registry.Get(tools.ContainerTestName); exists {
			return sandbox.ErrPolicyRejected
		}
		host, err := sandbox.WithLocalContainer(r.Registry.GetSandbox(), spec)
		if err != nil {
			return err
		}
		r.Registry.Register(&tools.ContainerTool{})
		if r.Registry.ResolveContainer(host, sandbox.Capabilities(host)) == nil {
			r.Registry.Remove(tools.ContainerTestName)
			return sandbox.ErrPolicyRejected
		}
		r.Registry.SetSandbox(host)
		return nil
	}
}

// Native metadata queries need a local standard sandbox, independent of the
// availability of a running daemon. Explicit test endpoints take precedence.
func registerContainerClient(r *SessionRuntime) {
	if r.Source != SourceCLI && r.Source != SourceTUI || configuredHosting() != (hostingConfig{}) {
		return
	}
	if _, exists := r.Registry.Get(tools.ContainerTestName); !exists {
		r.Registry.Register(&tools.ContainerTool{})
	}
}

func (r *SessionRuntime) containerClientBackend(backend sandbox.Sandbox) sandbox.Sandbox {
	if r.Registry == nil || (r.Source != SourceCLI && r.Source != SourceTUI) {
		return backend
	}
	if _, exists := r.Registry.Get(tools.ContainerTestName); !exists {
		return backend
	}
	if _, bound := backend.(sandbox.ContainerBackend); bound {
		return backend
	}
	client, err := sandbox.WithLocalContainer(backend, sandbox.LocalContainerInputs{})
	if err != nil {
		return backend
	}
	return client
}
