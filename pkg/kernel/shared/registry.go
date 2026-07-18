package shared

import (
	"sync"
	"time"
)

// Registry is the in-process Common Storage Area (CSA) for MACS subsystems.
// Subsystems coordinate by reading/writing AgentState, BrakeRef, and JobState
// without direct imports.
type Registry struct {
	mu     sync.RWMutex
	Agents map[string]*AgentState
	CBs    map[string]*BrakeRef
	Jobs   map[string]*JobState
}

// NewRegistry creates an empty shared registry.
func NewRegistry() *Registry {
	return &Registry{
		Agents: make(map[string]*AgentState),
		CBs:    make(map[string]*BrakeRef),
		Jobs:   make(map[string]*JobState),
	}
}

// GetAgent returns a snapshot copy of the agent state, or nil if absent.
func (r *Registry) GetAgent(luName string) *AgentState {
	r.mu.RLock()
	defer r.mu.RUnlock()

	state, ok := r.Agents[luName]
	if !ok {
		return nil
	}
	// Return a shallow copy so callers cannot mutate internal state directly.
	copyState := *state
	if len(state.Identities) > 0 {
		copyState.Identities = make([]IdentityRef, len(state.Identities))
		copy(copyState.Identities, state.Identities)
	}
	return &copyState
}

// UpdateAgent atomically modifies or creates an agent state.
func (r *Registry) UpdateAgent(luName string, fn func(*AgentState)) {
	r.mu.Lock()
	defer r.mu.Unlock()

	state, ok := r.Agents[luName]
	if !ok {
		state = &AgentState{LUName: luName, Health: StatusHealthy}
		r.Agents[luName] = state
	}
	fn(state)
	state.Heartbeat = time.Now()
}

// ListAgents returns all agents matching the filter.
// If filter is nil, returns all agents.
func (r *Registry) ListAgents(filter func(*AgentState) bool) []*AgentState {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var out []*AgentState
	for _, state := range r.Agents {
		if filter == nil || filter(state) {
			copyState := *state
			if len(state.Identities) > 0 {
				copyState.Identities = make([]IdentityRef, len(state.Identities))
				copy(copyState.Identities, state.Identities)
			}
			out = append(out, &copyState)
		}
	}
	return out
}

// AgentCount returns the number of registered agents.
func (r *Registry) AgentCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.Agents)
}

// RegisterCB registers a named circuit breaker handle.
func (r *Registry) RegisterCB(name string, state string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.CBs[name] = &BrakeRef{Name: name, State: state}
}

// UpdateCB updates the state of an existing circuit breaker handle.
func (r *Registry) UpdateCB(name string, state string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ref, ok := r.CBs[name]; ok {
		ref.State = state
	} else {
		r.CBs[name] = &BrakeRef{Name: name, State: state}
	}
}

// GetCB returns a circuit breaker handle, or nil if absent.
func (r *Registry) GetCB(name string) *BrakeRef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ref, ok := r.CBs[name]
	if !ok {
		return nil
	}
	copyRef := *ref
	return &copyRef
}

// RegisterJob registers a job state.
func (r *Registry) RegisterJob(job *JobState) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Jobs[job.ID] = job
}

// GetJob returns a job by ID, or nil if absent.
func (r *Registry) GetJob(jobID string) *JobState {
	r.mu.RLock()
	defer r.mu.RUnlock()
	job, ok := r.Jobs[jobID]
	if !ok {
		return nil
	}
	copyJob := *job
	return &copyJob
}

// ListJobs returns all jobs whose status matches the provided string.
// If status is empty, returns all jobs.
func (r *Registry) ListJobs(status string) []*JobState {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var out []*JobState
	for _, job := range r.Jobs {
		if status == "" || job.Status == status {
			copyJob := *job
			out = append(out, &copyJob)
		}
	}
	return out
}
