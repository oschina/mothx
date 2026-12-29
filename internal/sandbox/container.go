package sandbox

import (
	"context"
	"errors"
)

var ErrContainerDenied = errors.New("access denied by the bound container engine")

// ContainerPlan binds the reviewed command, input snapshot and engine identity.
type ContainerPlan struct {
	Target          string
	Engine          string
	HostIdentity    string
	Digest          string
	ImageID         string
	ImageRef        string
	ClientOperation string
	ArgvJSON        string
	InputSummary    string
	Workspace       string
}

type ContainerResult struct {
	Output           string
	ExitCode         int
	CleanupConfirmed bool
}

type ContainerBackend interface {
	Sandbox
	ContainerPlan() ContainerPlan
	RunContainerTest(context.Context, ContainerPlan, string) (ContainerResult, error)
}

// ContainerPlanner freezes project inputs separately for each tool call. The
// returned backend owns that snapshot for the lifetime of the approval only.
type ContainerPlanner interface {
	ContainerBackend
	PrepareClient(context.Context, string, string, string) (ContainerBackend, error)
	PrepareContainer(context.Context, string, []string, []string) (ContainerBackend, error)
}
