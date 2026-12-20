package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/platform"
)

// JobsTool lists and manages background jobs.
type JobsTool struct {
	registry *Registry
	bashTool *BashTool
}

// NewJobsTool creates a new jobs tool.
func NewJobsTool(r *Registry, bashTool *BashTool) *JobsTool {
	return &JobsTool{registry: r, bashTool: bashTool}
}

func (t *JobsTool) Name() string { return "jobs" }

func (t *JobsTool) Description() string {
	return "List bash jobs or read live output by jobId. Pass the returned cursor for the next page. Continue while running or more=true."
}

func (t *JobsTool) PromptSnippet() string {
	return "List and manage background jobs"
}

func (t *JobsTool) PromptGuidelines() []string {
	return []string{"Use bash yieldTimeMs to return control during a build or test. Continue with jobs and its next cursor, not another bash call. The process ends with its run."}
}

func (t *JobsTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"jobId": {
				"type": "integer",
				"description": "Optional: get detailed status of a specific job by ID"
			},
			"cursor": {
				"type": "integer", "minimum": 0,
				"description": "Byte cursor returned by the previous read for this job. Defaults to 0; dropped_bytes reports expired output."
			},
			"yieldTimeMs": {
				"type": "integer", "minimum": 0, "maximum": 30000,
				"description": "Wait for new output or completion, without stopping the job. Defaults to 0."
			},
			"cleanup": {
				"type": "boolean",
				"description": "Remove finished jobs from the list"
			}
		}
	}`)
}

func (t *JobsTool) Execute(ctx context.Context, params map[string]any) (ToolResult, error) {
	manager := t.bashTool.GetJobManager()
	jobID, err := optionalPositiveInt(params, "jobId", 0)
	if err != nil {
		return ToolResult{}, err
	}
	_, hasCursor := params["cursor"]
	_, hasWait := params["yieldTimeMs"]
	cleanup, _ := params["cleanup"].(bool)
	if cleanup && jobID != 0 || jobID == 0 && (hasCursor || hasWait) {
		return ToolResult{}, fmt.Errorf("cursor and yieldTimeMs require jobId; cleanup must be used alone")
	}
	if jobID != 0 {
		job := manager.GetJob(jobID)
		if !job.visible(ctx) {
			return ToolResult{}, fmt.Errorf("job %d not found", jobID)
		}
		cursor, err := optionalNonNegativeInt(params, "cursor", 0, int(^uint(0)>>1))
		if err != nil {
			return ToolResult{}, err
		}
		wait, err := jobWait(params)
		if err != nil {
			return ToolResult{}, err
		}
		page, err := job.output.read(ctx, int64(cursor), jobPageSize, wait)
		if err != nil {
			return ToolResult{}, err
		}
		return formatJobDetail(job, page), nil
	}
	jobs := manager.ListJobs()
	sort.Slice(jobs, func(left, right int) bool { return jobs[left].ID < jobs[right].ID })
	var result strings.Builder
	for _, job := range jobs {
		if !job.visible(ctx) {
			continue
		}
		if cleanup {
			if job.IsDone() {
				manager.RemoveJob(job.ID)
			}
		} else {
			result.WriteString(job.Status() + "\n")
		}
	}
	if cleanup {
		return NewTextToolResult("Cleaned up finished jobs."), nil
	}
	if result.Len() == 0 {
		return NewTextToolResult("No background jobs."), nil
	}
	return NewTextToolResult(result.String()), nil
}

func formatJobDetail(job *BackgroundJob, page jobPage) ToolResult {
	var result strings.Builder
	fmt.Fprintf(&result, "[jobId]\n%d\n[cursor]\n%d\n[more]\n%t\n", job.ID, page.Next, page.More)
	if page.Dropped != 0 {
		fmt.Fprintf(&result, "[dropped_bytes]\n%d\n", page.Dropped)
	}
	process := fmt.Sprintf("PID:       %d", job.PID)
	if job.owner.agentID != "" {
		process = "Host:      " + job.processLabel()
	}
	fmt.Fprintf(&result, "Job ID:    %d\nCommand:   %s\n%s\nStarted:   %s\nElapsed:   %s\nStatus:    ", job.ID, job.Command, process, job.StartTime.Format("2006-01-02 15:04:05"), time.Since(job.StartTime).Round(time.Second))
	if !page.Done {
		result.WriteString("running\n")
		if index := job.input.nextIndex(); index > 0 {
			fmt.Fprintf(&result, "[inputIndex]\n%d\n", index)
		}
	} else if job.exitUnconfirmed() {
		result.WriteString("exit unconfirmed; output may be incomplete. Check the execution target and do not retry.\n")
	} else if job.exitCode == 0 && job.err == nil {
		result.WriteString("finished (success)\n")
	} else {
		fmt.Fprintf(&result, "finished (exit code %d)\n", job.exitCode)
	}
	if len(page.Stdout) > 0 {
		fmt.Fprintf(&result, "STDOUT:\n%s\n", platform.DecodeProcessOutput(page.Stdout))
	}
	if len(page.Stderr) > 0 {
		fmt.Fprintf(&result, "STDERR:\n%s\n", platform.DecodeProcessOutput(page.Stderr))
	}
	if page.Done {
		if job.err != nil && !job.exitUnconfirmed() {
			fmt.Fprintf(&result, "Error: %s\n", job.err)
		}
		terminal, _ := withDiagnostic(NewTextToolResult(result.String()), nil, job.diagnostic)
		return terminal
	}
	return NewTextToolResult(result.String())
}
