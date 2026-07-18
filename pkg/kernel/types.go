package kernel

import (
	"time"
)

// TokenBudget models the current token-budget state passed in by a Regulator subsystem.
type TokenBudget struct {
	Level string // "green", "yellow", "red", "black"
	Limit int
	Used  int
}

// AdmissionRequest is the single-entry payload for Arbiter admission decisions.
type AdmissionRequest struct {
	AgentLU       string
	TokenBudget   TokenBudget
	SecurityLevel int // 1=L1, 2=L2, 3=L3
	CallType      string
	Importance    int // 0=critical, 1=high, 2=standard
}

// AdmissionResult is the Arbiter decision.
type AdmissionResult struct {
	Allowed    bool
	Reason     string
	Importance int
	DegradeTo  string
}

// AuditEvent is broadcast to registered hooks.
type AuditEvent struct {
	Type      string
	AgentLU   string
	Timestamp time.Time
	Data      map[string]any
	TraceID   string
}

// SpanContext holds W3C traceparent fields.
type SpanContext struct {
	TraceID    string
	SpanID     string
	TraceFlags string
}
