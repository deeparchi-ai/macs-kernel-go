package kernel

// Arbiter is the unified admission gate. It merges Regulator's token budget
// check with Sanctum's security clearance into a single allow/deny decision.
//
// z/OS lineage: BCP Dispatcher — the single point through which all work
// units pass before being assigned a TCB.
type Arbiter struct {
	budgetChecker   BudgetChecker
	securityChecker SecurityChecker
}

// NewArbiter creates an admission arbiter with the given checkers.
func NewArbiter(bc BudgetChecker, sc SecurityChecker) *Arbiter {
	return &Arbiter{
		budgetChecker:   bc,
		securityChecker: sc,
	}
}

// Admit runs the unified admission check.
//
// Admission matrix (from governance spec):
//
//	Budget | L1 | L2 | L3 | Result
//	green  | ✓  | ✓  | ✓  | Allow
//	yellow | ✓  | ✓  | ✓  | Allow + suggest smaller model
//	red    | ✓  | ✓  | ✗  | Allow L1/L2 only + degrade model
//	red    | ✗  | ✗  | ✗  | Deny
//	black  | ✓  | —  | —  | Allow importance-1 only
//	black  | ✗  | —  | —  | Deny
func (a *Arbiter) Admit(req AdmissionRequest) AdmissionResult {
	result := AdmissionResult{
		Allowed:    false,
		Importance: req.Importance,
	}

	budgetLevel := req.TokenBudget.Level
	secLevel := req.SecurityLevel

	switch budgetLevel {
	case "green":
		// All security levels allowed under green budget
		result.Allowed = true

	case "yellow":
		// All security levels allowed, but suggest smaller model
		result.Allowed = true
		result.DegradeTo = suggestSmallerModel(req.CallType)

	case "red":
		// Only L1 (highest) and L2 (high) security allowed
		if secLevel <= 2 { // L1 or L2
			result.Allowed = true
			result.DegradeTo = suggestSmallerModel(req.CallType)
		} else {
			result.Allowed = false
			result.Reason = "budget red: L3 agents denied"
		}

	case "black":
		// Only importance-1 (critical) agents allowed, and only L1/L2 security
		if req.Importance <= 1 && secLevel <= 2 {
			result.Allowed = true
		} else if req.Importance > 1 {
			result.Allowed = false
			result.Reason = "budget black: only importance-1 agents allowed"
		} else {
			result.Allowed = false
			result.Reason = "budget black: security level insufficient"
		}

	default:
		result.Allowed = true // unknown level → allow by default
	}

	return result
}

// suggestSmallerModel returns a model downgrade suggestion based on call type.
func suggestSmallerModel(callType string) string {
	switch callType {
	case "llm_call":
		return "smaller-model"
	case "agent_delegate":
		return "lighter-agent"
	default:
		return ""
	}
}
