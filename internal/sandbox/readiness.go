package sandbox

import "context"

const ReadinessQuery = "readiness.v1"

type ReadinessStatus string

const (
	ServiceReady        ReadinessStatus = "ready"
	ServiceUnreachable  ReadinessStatus = "unreachable"
	ServiceAccessDenied ReadinessStatus = "access-denied"
	ServiceUnknown      ReadinessStatus = "unknown"
)

type ReadinessBackend interface {
	Sandbox
	CheckServiceReadiness(ctx context.Context, hostIdentity, service string) (ReadinessStatus, error)
}
