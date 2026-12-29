package tools

import (
	"context"
	"fmt"
	"os/exec"
	"sync"
	"time"

	"github.com/oschina/mothx/internal/sandbox"
)

// BackgroundJob represents a running background process.
type BackgroundJob struct {
	ID         int
	Command    string
	PID        int
	StartTime  time.Time
	cmd        *exec.Cmd
	cancel     context.CancelFunc
	done       bool
	exitCode   int
	output     *jobOutput
	input      *jobInput
	scope      *sandbox.RunScope
	owner      inputOwner
	hostLabel  string
	finished   chan struct{}
	diagnostic *sandbox.ExecutionDiagnostic
	err        error
	mu         sync.Mutex
}

// JobManager manages background processes.
type JobManager struct {
	jobs   map[int]*BackgroundJob
	nextID int
	mu     sync.RWMutex
	lastGC time.Time // last time stale jobs were cleaned up
}

// NewJobManager creates a new job manager.
func NewJobManager() *JobManager {
	return &JobManager{
		jobs: make(map[int]*BackgroundJob),
	}
}

// AddJob adds a new background job.
func (jm *JobManager) AddJob(cmd *exec.Cmd, command string, cancel context.CancelFunc) *BackgroundJob {
	return jm.addJob(cmd, cmd.Process.Pid, command, cancel, newJobOutput(jobOutputLimit), nil, nil)
}

func (jm *JobManager) addJob(cmd *exec.Cmd, pid int, command string, cancel context.CancelFunc, output *jobOutput, scope *sandbox.RunScope, input *jobInput) *BackgroundJob {
	return jm.addOwnedJob(cmd, pid, command, cancel, output, scope, input, inputOwner{}, "")
}

func (jm *JobManager) addOwnedJob(cmd *exec.Cmd, pid int, command string, cancel context.CancelFunc, output *jobOutput, scope *sandbox.RunScope, input *jobInput, owner inputOwner, hostLabel string) *BackgroundJob {
	jm.mu.Lock()
	defer jm.mu.Unlock()

	jm.gcStaleJobsLocked()

	jm.nextID++
	job := &BackgroundJob{
		ID:        jm.nextID,
		Command:   command,
		PID:       pid,
		StartTime: time.Now(),
		cmd:       cmd,
		cancel:    cancel,
		output:    output,
		input:     input,
		scope:     scope,
		owner:     owner,
		hostLabel: hostLabel,
		finished:  make(chan struct{}),
	}
	jm.jobs[job.ID] = job
	return job
}

func (job *BackgroundJob) visible(ctx context.Context) bool {
	agentID, policy := sandbox.HostedOwner(ctx)
	if agentID != "" && (job == nil || job.owner.agentID == "") {
		return false
	}
	return job.visibleTo(ctx, inputOwner{agentID, policy})
}

func (job *BackgroundJob) visibleTo(ctx context.Context, owner inputOwner) bool {
	return job != nil && (job.owner.agentID == "" || job.owner == owner) && (job.scope == nil || job.scope == sandbox.RunScopeFromContext(ctx))
}

// GetJob returns a job by ID.
func (jm *JobManager) GetJob(id int) *BackgroundJob {
	jm.mu.RLock()
	defer jm.mu.RUnlock()
	return jm.jobs[id]
}

// ListJobs returns all jobs.
func (jm *JobManager) ListJobs() []*BackgroundJob {
	jm.mu.RLock()
	defer jm.mu.RUnlock()
	jobs := make([]*BackgroundJob, 0, len(jm.jobs))
	for _, j := range jm.jobs {
		jobs = append(jobs, j)
	}
	return jobs
}

// KillJob kills a running job.
func (jm *JobManager) KillJob(id int) error {
	jm.mu.RLock()
	job, ok := jm.jobs[id]
	jm.mu.RUnlock()
	if !ok {
		return fmt.Errorf("job %d not found", id)
	}

	job.mu.Lock()
	defer job.mu.Unlock()

	if job.done {
		if job.exitUnconfirmed() {
			return fmt.Errorf("job %d exit unconfirmed; no stop sent. Check the execution target: %w", id, sandbox.ErrDeliveryUnknown)
		}
		return fmt.Errorf("job %d already finished", id)
	}

	// Cancel the context to stop the process
	job.input.close()
	if job.cancel != nil {
		job.cancel()
	}

	if job.cmd != nil && job.cmd.Process != nil {
		return killCommandProcess(job.cmd)
	}
	return nil
}

// RemoveJob removes a finished job.
func (jm *JobManager) RemoveJob(id int) {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	delete(jm.jobs, id)
}

// MarkDone marks a job as finished and stores output.
func (job *BackgroundJob) MarkDone(stdout, stderr []byte, err error) {
	code := 0
	if job.cmd != nil && job.cmd.ProcessState != nil {
		code = job.cmd.ProcessState.ExitCode()
	}
	_, _ = job.output.writer(false).Write(stdout)
	_, _ = job.output.writer(true).Write(stderr)
	job.markDone(code, err, nil)
}

func (job *BackgroundJob) markDone(code int, err error, diagnostic *sandbox.ExecutionDiagnostic) {
	job.mu.Lock()
	defer job.mu.Unlock()
	if job.done {
		return
	}
	job.done = true
	job.input.close()
	job.cancel = nil
	if diagnostic != nil && diagnostic.Reason == "nonzero-exit" {
		classifyExecutionStderr(diagnostic, job.output.stderrTail())
	}
	job.diagnostic = diagnostic
	job.err = err
	job.exitCode = code
	job.output.finish()
	close(job.finished)
}

// IsDone returns whether the job is finished.
func (job *BackgroundJob) IsDone() bool {
	job.mu.Lock()
	defer job.mu.Unlock()
	return job.done
}

func (job *BackgroundJob) exitUnconfirmed() bool {
	return job.diagnostic != nil && job.diagnostic.ExitUnconfirmed
}

func (job *BackgroundJob) processLabel() string {
	if job.owner.agentID != "" {
		return job.hostLabel
	}
	return fmt.Sprintf("PID: %d", job.PID)
}

// Status returns a string representation of the job status.
func (job *BackgroundJob) Status() string {
	job.mu.Lock()
	defer job.mu.Unlock()

	elapsed := time.Since(job.StartTime).Round(time.Second)
	if job.done {
		status := "finished"
		if job.exitUnconfirmed() {
			status = "exit unconfirmed, do not retry"
		} else if job.exitCode != 0 {
			status = fmt.Sprintf("exited with code %d", job.exitCode)
		}
		return fmt.Sprintf("[%d] %s (%s, %s, elapsed: %s)", job.ID, status, job.processLabel(), job.Command, elapsed)
	}
	return fmt.Sprintf("[%d] running (%s, %s, elapsed: %s)", job.ID, job.processLabel(), job.Command, elapsed)
}

const staleJobTTL = 30 * time.Minute

// gcStaleJobsLocked removes finished jobs older than staleJobTTL.
// Caller must hold jm.mu.
func (jm *JobManager) gcStaleJobsLocked() {
	if time.Since(jm.lastGC) < 5*time.Minute {
		return
	}
	jm.lastGC = time.Now()
	for id, job := range jm.jobs {
		job.mu.Lock()
		stale := job.done && time.Since(job.StartTime) > staleJobTTL
		job.mu.Unlock()
		if stale {
			delete(jm.jobs, id)
		}
	}
}
