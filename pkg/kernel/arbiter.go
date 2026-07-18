package kernel

import "fmt"

// BudgetChecker resolves the current token budget for an agent LU.
type BudgetChecker func(agent string) TokenBudget

// SecurityChecker resolves the security level for an agent LU.
type SecurityChecker func(agent string) int

// Arbiter unifies Regulator budget and Sanctum security checks into one admission gate.
type Arbiter struct {
	budget BudgetChecker
	secure SecurityChecker
}

// NewArbiter creates an Arbiter with the given budget and security checkers.
func NewArbiter(bc BudgetChecker, sc SecurityChecker) *Arbiter {
	return &Arbiter{budget: bc, secure: sc}
}

// Admit evaluates a request and returns an AdmissionResult.
func (a *Arbiter) Admit(req AdmissionRequest) AdmissionResult {
	// Importance defaults to standard (2) if unset.
	importance := req.Importance
	if importance == 0 {
		importance = 2
	}

	budget := req.TokenBudget
	if budget.Level == "" && a.budget != nil {
		budget = a.budget(req.AgentLU)
	}

	security := req.SecurityLevel
	if security == 0 && a.secure != nil {
		security = a.secure(req.AgentLU)
	}

	switch budget.Level {
	case "green":
		return allow("budget green", "", importance)
	case "yellow":
		return allow("budget yellow", "smaller_model", importance)
	case "red":
		if security == 1 || security == 2 {
			return allow("budget red, L1/L2 allowed", "degraded_model", importance)
		}
		return deny("budget red, security insufficient")
	case "black":
		if security == 1 && importance == 1 {
			return allow("budget black, high importance only", "minimal_model", importance)
		}
		return deny(fmt.Sprintf("budget black, importance %d not allowed", importance))
	default:
		return deny("unknown budget level")
	}
}

func allow(reason, degrade string, importance int) AdmissionResult {
	return AdmissionResult{Allowed: true, Reason: reason, DegradeTo: degrade, Importance: importance}
}

func deny(reason string) AdmissionResult {
	return AdmissionResult{Allowed: false, Reason: reason}
}
