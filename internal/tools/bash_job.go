package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/sandbox"
)

type jobLaunch struct {
	ctx        context.Context
	async      bool
	yield      bool
	wait       time.Duration
	scope      *sandbox.RunScope
	inputOwner inputOwner
	pty        bool
}

func jobWait(params map[string]any) (time.Duration, error) {
	milliseconds, err := optionalNonNegativeInt(params, "yieldTimeMs", 0, 30000)
	return time.Duration(milliseconds) * time.Millisecond, err
}

func (launch jobLaunch) result(manager *JobManager, job *BackgroundJob, runtimeLabel, workDir string) (ToolResult, error) {
	if !launch.yield {
		return backgroundResult(runtimeLabel, job.Command, job.ID), nil
	}
	timer := time.NewTimer(launch.wait)
	defer timer.Stop()
	select {
	case <-launch.ctx.Done():
		return ToolResult{}, launch.ctx.Err()
	case <-timer.C:
	case <-job.finished:
	}
	page, err := job.output.read(launch.ctx, 0, jobPageSize, 0)
	if err != nil {
		return ToolResult{}, err
	}
	if page.Done && job.exitUnconfirmed() {
		result := formatJobDetail(job, page)
		return result, fmt.Errorf("%w\n%s", job.err, result.Text)
	}
	if !page.Done || page.More || page.Dropped != 0 {
		return formatJobDetail(job, page), nil
	}
	manager.RemoveJob(job.ID)
	stdout, stderr := newLimitedBuffer(jobPageSize), newLimitedBuffer(jobPageSize)
	_, _ = stdout.Write(page.Stdout)
	_, _ = stderr.Write(page.Stderr)
	result, err := formatCommandResult(job.Command, workDir, runtimeLabel, stdout, stderr, job.exitCode, job.err)
	return withDiagnostic(result, err, job.diagnostic)
}

func processDiagnostic(process sandbox.Process) *sandbox.ExecutionDiagnostic {
	if source, ok := process.(interface {
		Diagnostic() sandbox.ExecutionDiagnostic
	}); ok {
		diagnostic := source.Diagnostic()
		return &diagnostic
	}
	return nil
}

func addServiceSignal(diagnostic *sandbox.ExecutionDiagnostic, stderr []byte) {
	if diagnostic == nil || diagnostic.Reason != "nonzero-exit" {
		return
	}
	tail := stderr[max(0, len(stderr)-jobPageSize):]
	for line := range strings.SplitSeq(strings.ToLower(string(tail)), "\n") {
		service := ""
		switch {
		case strings.Contains(line, "connect to the docker daemon"), strings.Contains(line, "connect to the docker api"), strings.Contains(line, "dial unix ") && strings.Contains(line, "/docker.sock:"):
			service = sandbox.ServiceDocker
		case strings.Contains(line, "connect to podman"), strings.Contains(line, "dial unix ") && strings.Contains(line, "/podman.sock:"):
			service = sandbox.ServicePodman
		default:
			continue
		}
		switch {
		case strings.Contains(line, "permission denied"), strings.Contains(line, "operation not permitted"), strings.Contains(line, "access is denied"):
			diagnostic.Service, diagnostic.ServiceSignal = service, "access-denied"
			return
		case strings.Contains(line, "connection refused"), strings.Contains(line, "no such file or directory"), strings.Contains(line, "cannot connect"), strings.Contains(line, "unable to connect"), strings.Contains(line, "failed to connect"):
			diagnostic.Service, diagnostic.ServiceSignal = service, "unreachable"
		}
	}
}

func gitSSHFailureHint(stderr []byte) string {
	tail := stderr[max(0, len(stderr)-jobPageSize):]
	for line := range strings.SplitSeq(string(tail), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "No user exists for uid "):
			return "SSH could not resolve the local user before authentication. Ask the user to check whether sandbox.deniedPaths masks /etc/passwd."
		case strings.Contains(line, "Permission denied (publickey"):
			return "SSH public key authentication failed. Git approval does not forward ssh-agent. Ask the user to verify non-interactive authentication; never read private keys."
		case line == "Host key verification failed.":
			return "SSH could not verify the server identity. Ask the user to verify the host fingerprint on the execution target."
		}
	}
	return ""
}

func commandStartError(err error) (ToolResult, error) {
	reason := "launch-failed"
	switch {
	case errors.Is(err, sandbox.ErrDeliveryUnknown):
		return withDiagnostic(ToolResult{}, err, &sandbox.ExecutionDiagnostic{Reason: "delivery-unknown", Backend: "exec-server"})
	case errors.Is(err, context.Canceled):
		reason = "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		reason = "timeout"
	case errors.Is(err, sandbox.ErrPolicyRejected):
		reason = "policy-rejected"
	case errors.Is(err, sandbox.ErrBackendUnavailable):
		reason = "backend-unavailable"
	}
	return withDiagnostic(ToolResult{}, err, &sandbox.ExecutionDiagnostic{Reason: reason})
}

func withDiagnostic(result ToolResult, err error, diagnostic *sandbox.ExecutionDiagnostic) (ToolResult, error) {
	if diagnostic == nil {
		return result, err
	}
	result.Diagnostic = diagnostic
	result.PermissionDenied = diagnostic.PermissionSignal
	if diagnostic.Reason != "exited" || diagnostic.ReleaseUnconfirmed || err != nil {
		encoded, _ := json.Marshal(diagnostic)
		if hint := containerHint(diagnostic.ContainerSignal); hint != "" {
			encoded = append(encoded, "\n[container_hint]\n"+hint+" Continue independent checks. Do not request directory access or replay the command based on this hint."...)
		}
		if err != nil {
			err = fmt.Errorf("%w\n[execution_diagnostic]\n%s", err, encoded)
		} else {
			result.Text += "\n[execution_diagnostic]\n" + string(encoded)
			if diagnostic.ServiceSignal != "" {
				result.Text += "\n[service_hint]\nCheck the service endpoint, availability and access on the execution target. This signal does not prove a sandbox denial. Do not request directory access to a management socket or retry automatically."
			}
		}
	}
	return result, err
}
