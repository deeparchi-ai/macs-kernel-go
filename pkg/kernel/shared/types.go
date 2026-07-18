package shared

import "time"

// TokenBudget mirrors kernel.TokenBudget but is kept here for in-process
// shared access without subsystem packages importing one another.
type TokenBudget struct {
	Level string // "green" | "yellow" | "red" | "black"
	Limit int
	Used  int
}

// HealthStatus encodes the overall health of an agent.
type HealthStatus int

const (
	StatusHealthy HealthStatus = iota
	StatusDegraded
	StatusImpaired
	StatusDown
)

func (h HealthStatus) String() string {
	switch h {
	case StatusHealthy:
		return "healthy"
	case StatusDegraded:
		return "degraded"
	case StatusImpaired:
		return "impaired"
	case StatusDown:
		return "down"
	default:
		return "unknown"
	}
}

// AgentState is the shared control block for a single agent.
type AgentState struct {
	LUName       string
	TokenBudget  TokenBudget
	TrustScore   float64
	Health       HealthStatus
	Heartbeat    time.Time
	CrashCount   int
	ForkPoint    string
	ContextHot   bool
	Identities   []IdentityRef
}

// IdentityRef represents a verifiable identity handle for an agent.
type IdentityRef struct {
	LUName        string
	Status        string // active | rotating | revoked
	PublicKeyHash string
}

// BrakeRef is a handle to a named circuit breaker.
type BrakeRef struct {
	Name  string
	State string // closed | open | half-open
}

// JobState tracks the lifecycle of a MACS job.
type JobState struct {
	ID          string
	Status      string // queued | running | done | failed
	ClaimedBy   string // Agent LUName
	SubmittedAt time.Time
	CompletedAt time.Time
	Result      string
}
