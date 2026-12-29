//go:build !linux || !mothx_runner_container

package agentruntime

import "github.com/oschina/mothx/internal/sandbox"

func registerContainerClient(*SessionRuntime) {}
func (*SessionRuntime) containerClientBackend(backend sandbox.Sandbox) sandbox.Sandbox {
	return backend
}
