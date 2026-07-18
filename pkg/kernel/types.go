package kernel

import "time"

// ── Arbiter types ──

// TokenBudget from Regulator (§2).
type TokenBudget struct {
	Level string // "green", "yellow", "red", "black"
	Limit int
	Used  int
}

// AdmissionRequest is the unified entry gate for all agent calls.
type AdmissionRequest struct {
	AgentLU       string
	TokenBudget   TokenBudget
	SecurityLevel int    // L1=highest, L2=high, L3=standard
	CallType      string // "llm_call", "tool_call", "agent_delegate"
	Importance    int    // 0=critical, 1=high, 2=standard
}

// AdmissionResult is the outcome of the admission check.
type AdmissionResult struct {
	Allowed    bool
	Reason     string // empty if allowed
	Importance int
	DegradeTo  string // model to downgrade to, empty if no degradation
}

// BudgetChecker returns the current token budget for an agent.
type BudgetChecker func(agent string) TokenBudget

// SecurityChecker returns the security level for an agent.
type SecurityChecker func(agent string) int

// ── Audit types ──

// AuditEvent is emitted by subsystems and consumed by Chronicle (§4).
type AuditEvent struct {
	Type      string
	AgentLU   string
	Timestamp time.Time
	Data      map[string]interface{}
	TraceID   string
}

// AuditHook is a callback registered to consume audit events.
type AuditHook func(AuditEvent)

// ── Trace types ──

// SpanContext holds W3C traceparent fields.
type SpanContext struct {
	TraceID    string // 32 hex chars
	SpanID     string // 16 hex chars
	TraceFlags string // "01" = sampled
}

// ── Lock types ──

// LockError indicates a lock acquisition failure (timeout or deadlock).
type LockError struct {
	LUName  string
	Mode    string // "read" or "write"
	Reason  string
}

func (e *LockError) Error() string {
	return "lock error: " + e.Mode + " on " + e.LUName + ": " + e.Reason
}
