package shared

import (
	"sync"
	"time"
)

// Checkpoint provides JES2-equivalent job coordination: register jobs,
// claim them atomically, and release them back for retry.
type Checkpoint struct {
	mu   sync.Mutex
	jobs map[string]*JobState
}

// NewCheckpoint creates an empty checkpoint.
func NewCheckpoint() *Checkpoint {
	return &Checkpoint{
		jobs: make(map[string]*JobState),
	}
}

// Register inserts a job into the checkpoint.
func (cp *Checkpoint) Register(job *JobState) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	if job.SubmittedAt.IsZero() {
		job.SubmittedAt = time.Now()
	}
	cp.jobs[job.ID] = job
}

// Get returns a job by ID, or nil if absent.
func (cp *Checkpoint) Get(jobID string) *JobState {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	job, ok := cp.jobs[jobID]
	if !ok {
		return nil
	}
	copyJob := *job
	return &copyJob
}

// Claim attempts to claim a job for the given agent. Returns true if successful.
func (cp *Checkpoint) Claim(jobID, agentLU string) bool {
	cp.mu.Lock()
	defer cp.mu.Unlock()

	job, ok := cp.jobs[jobID]
	if !ok {
		return false
	}
	if job.Status == "running" && job.ClaimedBy != "" {
		return false
	}
	job.Status = "running"
	job.ClaimedBy = agentLU
	return true
}

// Release unclaims a job so it can be picked up again.
func (cp *Checkpoint) Release(jobID string) bool {
	cp.mu.Lock()
	defer cp.mu.Unlock()

	job, ok := cp.jobs[jobID]
	if !ok {
		return false
	}
	if job.Status != "running" {
		return false
	}
	job.Status = "queued"
	job.ClaimedBy = ""
	return true
}

// Complete marks a job as done and records its result.
func (cp *Checkpoint) Complete(jobID, result string) bool {
	cp.mu.Lock()
	defer cp.mu.Unlock()

	job, ok := cp.jobs[jobID]
	if !ok {
		return false
	}
	job.Status = "done"
	job.Result = result
	job.CompletedAt = time.Now()
	return true
}

// List returns jobs filtered by status. Empty status returns all jobs.
func (cp *Checkpoint) List(status string) []*JobState {
	cp.mu.Lock()
	defer cp.mu.Unlock()

	var out []*JobState
	for _, job := range cp.jobs {
		if status == "" || job.Status == status {
			copyJob := *job
			out = append(out, &copyJob)
		}
	}
	return out
}
