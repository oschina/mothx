package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/oschina/mothx/internal/sandbox"
)

// KillTool stops a running background job.
type KillTool struct {
	registry *Registry
	bashTool *BashTool
}

// NewKillTool creates a new kill tool.
func NewKillTool(r *Registry, bashTool *BashTool) *KillTool {
	return &KillTool{registry: r, bashTool: bashTool}
}

func (t *KillTool) Name() string { return "kill" }

func (t *KillTool) Description() string {
	return "Stop a running bash job started with async or yieldTimeMs."
}

func (t *KillTool) PromptSnippet() string {
	return "Stop a running background job"
}

func (t *KillTool) PromptGuidelines() []string {
	return nil
}

func (t *KillTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"jobId": {
				"type": "integer",
				"description": "The job ID to kill"
			}
		},
		"required": ["jobId"]
	}`)
}

func (t *KillTool) Execute(ctx context.Context, params map[string]any) (ToolResult, error) {
	jobID, err := optionalPositiveInt(params, "jobId", 0)
	if err != nil {
		return ToolResult{}, err
	}
	if jobID == 0 {
		return ToolResult{}, fmt.Errorf("jobId is required")
	}

	jm := t.bashTool.GetJobManager()
	job := jm.GetJob(jobID)
	if !job.visible(ctx) {
		return ToolResult{}, fmt.Errorf("job %d not found", jobID)
	}

	if job.IsDone() && !job.exitUnconfirmed() {
		return NewTextToolResult(fmt.Sprintf("Job %d already finished.", jobID)), nil
	}

	if err := jm.KillJob(jobID); err != nil {
		if errors.Is(err, sandbox.ErrDeliveryUnknown) {
			return withDiagnostic(ToolResult{}, err, job.diagnostic)
		}
		return ToolResult{}, fmt.Errorf("failed to kill job %d: %w", jobID, err)
	}

	if job.owner.agentID != "" {
		return NewTextToolResult(fmt.Sprintf("Requested cancellation of job %d (%s). Check jobs for the exit status.", jobID, job.processLabel())), nil
	}
	return NewTextToolResult(fmt.Sprintf("Sent kill signal to job %d (%s).", jobID, job.processLabel())), nil
}
