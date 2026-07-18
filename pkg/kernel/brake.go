package kernel

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// CBState is the circuit breaker state.
type CBState int

const (
	CBClosed CBState = iota
	CBOpen
	CBHalfOpen
)

// CBOptions configures the circuit breaker.
type CBOptions struct {
	MaxFailures  int
	ResetTimeout time.Duration
	HalfOpenMax  int
}

// CircuitBreaker protects subsystem calls with a closed/open/half-open lifecycle.
type CircuitBreaker struct {
	name        string
	opts        CBOptions
	mu          sync.Mutex
	state       CBState
	failures    int
	successes   int
	lastFailure time.Time
	tripReason  string
}

// NewCircuitBreaker creates a circuit breaker with the given name and options.
func NewCircuitBreaker(name string, opts CBOptions) *CircuitBreaker {
	if opts.MaxFailures <= 0 {
		opts.MaxFailures = 5
	}
	if opts.ResetTimeout <= 0 {
		opts.ResetTimeout = 30 * time.Second
	}
	if opts.HalfOpenMax <= 0 {
		opts.HalfOpenMax = 1
	}
	return &CircuitBreaker{name: name, opts: opts, state: CBClosed}
}

// State returns the current CBState.
func (cb *CircuitBreaker) State() CBState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.maybeTransition()
	return cb.state
}

// Execute runs fn guarded by the circuit breaker.
func (cb *CircuitBreaker) Execute(fn func() error) error {
	cb.mu.Lock()
	cb.maybeTransition()

	if cb.state == CBOpen {
		cb.mu.Unlock()
		return errors.New("circuit breaker open: " + cb.tripReason)
	}

	// In half-open, allow a limited number of probes.
	if cb.state == CBHalfOpen && cb.successes+cb.failures >= cb.opts.HalfOpenMax {
		cb.mu.Unlock()
		return errors.New("circuit breaker half-open: too many probes")
	}
	cb.mu.Unlock()

	err := fn()

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if err != nil {
		cb.recordFailure()
	} else {
		cb.recordSuccess()
	}
	return err
}

// Success records a successful probe and transitions to closed if half-open.
func (cb *CircuitBreaker) Success() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.recordSuccess()
}

// Failure records a failed probe and transitions to open if half-open.
func (cb *CircuitBreaker) Failure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.recordFailure()
}

// TripReason returns the reason the breaker opened, or empty if closed.
func (cb *CircuitBreaker) TripReason() string {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.tripReason
}

func (cb *CircuitBreaker) maybeTransition() {
	if cb.state == CBOpen && time.Since(cb.lastFailure) >= cb.opts.ResetTimeout {
		cb.state = CBHalfOpen
		cb.failures = 0
		cb.successes = 0
	}
}

func (cb *CircuitBreaker) recordSuccess() {
	cb.state = CBClosed
	cb.failures = 0
	cb.successes = 0
	cb.tripReason = ""
}

func (cb *CircuitBreaker) recordFailure() {
	cb.failures++
	cb.lastFailure = time.Now()

	if cb.state == CBHalfOpen {
		cb.state = CBOpen
		cb.tripReason = fmt.Sprintf("failure in half-open (total %d)", cb.failures)
		return
	}

	if cb.failures >= cb.opts.MaxFailures {
		cb.state = CBOpen
		cb.tripReason = fmt.Sprintf("%d consecutive failures exceeded max %d", cb.failures, cb.opts.MaxFailures)
	}
}
