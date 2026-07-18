package kernel

import (
	"sync"
	"time"
)

// CBState is the circuit breaker state.
type CBState int

const (
	CBClosed   CBState = iota // normal operation
	CBOpen                     // failing, reject all calls
	CBHalfOpen                 // testing recovery
)

func (s CBState) String() string {
	switch s {
	case CBClosed:
		return "closed"
	case CBOpen:
		return "open"
	case CBHalfOpen:
		return "half-open"
	default:
		return "unknown"
	}
}

// CBOptions configures the circuit breaker.
type CBOptions struct {
	MaxFailures  int           // trips after N consecutive failures
	ResetTimeout time.Duration // how long to stay open before half-open
	HalfOpenMax  int           // max calls in half-open before deciding
}

// CircuitBreaker protects a subsystem call with open/close/half-open states.
//
// z/OS lineage: BCP SVC Handler — the system-call gate that validates every
// request before it enters kernel space.
type CircuitBreaker struct {
	mu sync.Mutex

	name      string
	opts      CBOptions
	state     CBState
	failures  int
	successes int // successes in half-open state
	lastFail  time.Time
	tripReason string
}

// NewCircuitBreaker creates a circuit breaker.
func NewCircuitBreaker(name string, opts CBOptions) *CircuitBreaker {
	return &CircuitBreaker{
		name:  name,
		opts:  opts,
		state: CBClosed,
	}
}

// State returns the current circuit breaker state.
func (cb *CircuitBreaker) State() CBState {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	// Check if open → half-open transition is due
	if cb.state == CBOpen && time.Since(cb.lastFail) >= cb.opts.ResetTimeout {
		cb.state = CBHalfOpen
		cb.successes = 0
	}
	return cb.state
}

// Execute runs fn if the circuit is closed or half-open.
// Returns the error from fn, or an error if the circuit is open.
func (cb *CircuitBreaker) Execute(fn func() error) error {
	state := cb.State()

	switch state {
	case CBOpen:
		return &LockError{
			LUName: cb.name,
			Mode:   "circuit-breaker",
			Reason: "circuit open: " + cb.tripReason,
		}
	case CBHalfOpen:
		// Allow limited calls to test recovery
		cb.mu.Lock()
		if cb.successes >= cb.opts.HalfOpenMax {
			cb.mu.Unlock()
			return &LockError{
				LUName: cb.name,
				Mode:   "circuit-breaker",
				Reason: "half-open max calls reached",
			}
		}
		cb.mu.Unlock()
	}

	err := fn()
	if err != nil {
		cb.Failure()
	} else {
		cb.Success()
	}
	return err
}

// Success records a successful call.
func (cb *CircuitBreaker) Success() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failures = 0

	if cb.state == CBHalfOpen {
		cb.successes++
		if cb.successes >= cb.opts.HalfOpenMax {
			cb.state = CBClosed
		}
	}
}

// Failure records a failed call. May trip the circuit open.
func (cb *CircuitBreaker) Failure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failures++
	cb.lastFail = time.Now()

	if cb.state == CBHalfOpen {
		// Half-open failure → back to open
		cb.state = CBOpen
		cb.tripReason = "half-open test failed"
	} else if cb.failures >= cb.opts.MaxFailures {
		cb.state = CBOpen
		cb.tripReason = "max failures reached"
	}
}

// TripReason returns why the breaker tripped. Empty if not tripped.
func (cb *CircuitBreaker) TripReason() string {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.tripReason
}
