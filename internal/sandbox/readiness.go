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

type ManagedReadiness interface {
	Bind(Sandbox) ReadinessBackend
}

type ReadinessDiagnostic struct {
	Code       string   `json:"code"`
	Configured []string `json:"configured,omitempty"`
}

func InspectManagedReadiness(backend Sandbox) ReadinessDiagnostic {
	host, ok := backend.(interface{ inspectManagedReadiness() ReadinessDiagnostic })
	if !ok {
		return ReadinessDiagnostic{Code: "unsupported_host"}
	}
	return host.inspectManagedReadiness()
}

func NegotiateManagedReadiness(ctx context.Context, backend Sandbox) (ManagedReadiness, error) {
	host, ok := backend.(interface {
		negotiateManagedReadiness(context.Context) (ManagedReadiness, error)
	})
	if !ok {
		return nil, ErrPolicyRejected
	}
	return host.negotiateManagedReadiness(ctx)
}
