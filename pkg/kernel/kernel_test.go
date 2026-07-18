package kernel

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// ── Arbiter Tests ──

func stubBudget(level string) BudgetChecker {
	return func(string) TokenBudget { return TokenBudget{Level: level, Limit: 10000, Used: 5000} }
}
func stubSecurity(level int) SecurityChecker {
	return func(string) int { return level }
}

func TestArbiter_Green_AllLevelsAllowed(t *testing.T) {
	a := NewArbiter(stubBudget("green"), stubSecurity(3))
	result := a.Admit(AdmissionRequest{AgentLU: "x", TokenBudget: a.budgetChecker("x"), SecurityLevel: 3, Importance: 2})
	if !result.Allowed {
		t.Error("green budget should allow all security levels")
	}
}

func TestArbiter_Yellow_SuggestsDegrade(t *testing.T) {
	a := NewArbiter(stubBudget("yellow"), stubSecurity(1))
	result := a.Admit(AdmissionRequest{AgentLU: "x", TokenBudget: a.budgetChecker("x"), SecurityLevel: 1, CallType: "llm_call", Importance: 2})
	if !result.Allowed {
		t.Error("yellow should allow")
	}
	if result.DegradeTo == "" {
		t.Error("yellow should suggest degrade model")
	}
}

func TestArbiter_Red_L1Allowed(t *testing.T) {
	a := NewArbiter(stubBudget("red"), stubSecurity(1))
	result := a.Admit(AdmissionRequest{AgentLU: "x", TokenBudget: a.budgetChecker("x"), SecurityLevel: 1, Importance: 2})
	if !result.Allowed {
		t.Error("red+L1 should allow")
	}
}

func TestArbiter_Red_L3Denied(t *testing.T) {
	a := NewArbiter(stubBudget("red"), stubSecurity(3))
	result := a.Admit(AdmissionRequest{AgentLU: "x", TokenBudget: a.budgetChecker("x"), SecurityLevel: 3, Importance: 2})
	if result.Allowed {
		t.Error("red+L3 should deny")
	}
	if result.Reason == "" {
		t.Error("denial should have a reason")
	}
}

func TestArbiter_Black_Importance1Allowed(t *testing.T) {
	a := NewArbiter(stubBudget("black"), stubSecurity(1))
	result := a.Admit(AdmissionRequest{AgentLU: "x", TokenBudget: a.budgetChecker("x"), SecurityLevel: 1, Importance: 1})
	if !result.Allowed {
		t.Error("black+importance-1+L1 should allow")
	}
}

func TestArbiter_Black_Importance2Denied(t *testing.T) {
	a := NewArbiter(stubBudget("black"), stubSecurity(1))
	result := a.Admit(AdmissionRequest{AgentLU: "x", TokenBudget: a.budgetChecker("x"), SecurityLevel: 1, Importance: 2})
	if result.Allowed {
		t.Error("black+importance-2 should deny")
	}
}

// ── Brake Tests ──

func TestBrake_Closed(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 3, ResetTimeout: time.Minute, HalfOpenMax: 2})
	if cb.State() != CBClosed {
		t.Error("new breaker should be closed")
	}
}

func TestBrake_TripsOpen(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 2, ResetTimeout: time.Hour, HalfOpenMax: 2})
	failErr := errors.New("fail")

	cb.Execute(func() error { return nil })
	cb.Execute(func() error { return failErr })
	cb.Execute(func() error { return failErr })

	if cb.State() != CBOpen {
		t.Errorf("expected open after 2 failures, got %s", cb.State())
	}
	if cb.TripReason() == "" {
		t.Error("tripped breaker should have reason")
	}
}

func TestBrake_OpensAtExactMax(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 1, ResetTimeout: time.Hour, HalfOpenMax: 2})
	cb.Execute(func() error { return errors.New("fail") })
	if cb.State() != CBOpen {
		t.Error("should open after 1 failure with MaxFailures=1")
	}
}

func TestBrake_HalfOpen_ThenClosed(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 1, ResetTimeout: 10 * time.Millisecond, HalfOpenMax: 1})
	cb.Execute(func() error { return errors.New("fail") }) // trip open

	time.Sleep(20 * time.Millisecond) // wait for half-open transition

	err := cb.Execute(func() error { return nil }) // success
	if err != nil {
		t.Errorf("half-open success should work: %v", err)
	}
	if cb.State() != CBClosed {
		t.Errorf("expected closed after half-open success, got %s", cb.State())
	}
}

func TestBrake_HalfOpen_FailsBackToOpen(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 1, ResetTimeout: 10 * time.Millisecond, HalfOpenMax: 1})
	cb.Execute(func() error { return errors.New("fail") }) // trip open

	time.Sleep(20 * time.Millisecond)

	cb.Execute(func() error { return errors.New("fail again") }) // fail in half-open
	if cb.State() != CBOpen {
		t.Errorf("expected open after half-open failure, got %s", cb.State())
	}
}

func TestBrake_OpenRejectsCalls(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 1, ResetTimeout: time.Hour, HalfOpenMax: 1})
	cb.Execute(func() error { return errors.New("fail") })

	err := cb.Execute(func() error { return nil })
	if err == nil {
		t.Error("open breaker should reject calls")
	}
	if lerr, ok := err.(*LockError); ok {
		if lerr.Mode != "circuit-breaker" {
			t.Errorf("expected circuit-breaker error mode, got %s", lerr.Mode)
		}
	}
}

func TestBrake_String(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 10, ResetTimeout: time.Hour, HalfOpenMax: 1})
	if cb.State().String() != "closed" {
		t.Errorf("state string = %q", cb.State().String())
	}
}

// ── Audit Tests ──

func TestAuditHub_EmitCallsHooks(t *testing.T) {
	hub := NewAuditHub()
	called := false
	hub.On("agent.call", func(e AuditEvent) { called = true })

	count := hub.Emit(AuditEvent{Type: "agent.call", AgentLU: "test", TraceID: "abc"})
	if count != 1 {
		t.Errorf("expected 1 hook called, got %d", count)
	}
	if !called {
		t.Error("hook should have been called")
	}
}

func TestAuditHub_MultipleHooks(t *testing.T) {
	hub := NewAuditHub()
	count := 0
	hub.On("event", func(e AuditEvent) { count++ })
	hub.On("event", func(e AuditEvent) { count++ })
	hub.On("event", func(e AuditEvent) { count++ })

	emitted := hub.Emit(AuditEvent{Type: "event"})
	if emitted != 3 {
		t.Errorf("expected 3 emitted, got %d", emitted)
	}
	if count != 3 {
		t.Errorf("expected 3 calls, got %d", count)
	}
}

func TestAuditHub_DifferentEventTypes(t *testing.T) {
	hub := NewAuditHub()
	typeA := false
	typeB := false
	hub.On("A", func(e AuditEvent) { typeA = true })
	hub.On("B", func(e AuditEvent) { typeB = true })

	hub.Emit(AuditEvent{Type: "A"})
	if !typeA {
		t.Error("type A hook should fire")
	}
	if typeB {
		t.Error("type B hook should NOT fire for event A")
	}
}

// ── Trace Tests ──

func TestTrace_NewSpanContext(t *testing.T) {
	ctx := NewSpanContext()
	if len(ctx.TraceID) != 32 {
		t.Errorf("TraceID length = %d, want 32", len(ctx.TraceID))
	}
	if len(ctx.SpanID) != 16 {
		t.Errorf("SpanID length = %d, want 16", len(ctx.SpanID))
	}
	if ctx.TraceFlags != "01" {
		t.Errorf("TraceFlags = %q, want 01", ctx.TraceFlags)
	}
}

func TestTrace_NewChildSpan(t *testing.T) {
	parent := NewSpanContext()
	child := NewChildSpan(parent)

	if child.TraceID != parent.TraceID {
		t.Error("child should inherit parent TraceID")
	}
	if child.SpanID == parent.SpanID {
		t.Error("child should have different SpanID")
	}
	if child.TraceFlags != parent.TraceFlags {
		t.Error("child should inherit parent TraceFlags")
	}
}

func TestTrace_RoundTrip(t *testing.T) {
	original := NewSpanContext()
	header := InjectTraceparent(original)

	extracted, err := ExtractTraceparent(header)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if extracted.TraceID != original.TraceID {
		t.Error("TraceID mismatch after round-trip")
	}
	if extracted.SpanID != original.SpanID {
		t.Error("SpanID mismatch after round-trip")
	}
}

func TestTrace_ExtractInvalid(t *testing.T) {
	_, err := ExtractTraceparent("bad-header")
	if err == nil {
		t.Error("expected error for invalid header")
	}

	_, err = ExtractTraceparent("01-too-short-short-01")
	if err == nil {
		t.Error("expected error for wrong version")
	}

	_, err = ExtractTraceparent("00-aa-00f067aa0ba902b7-01")
	if err == nil {
		t.Error("expected error for short trace_id")
	}
}

// ── Lock Tests ──

func TestLock_ReadThenRelease(t *testing.T) {
	al := NewAgentLock()
	if err := al.AcquireRead("agent-a", time.Second); err != nil {
		t.Fatalf("acquire read: %v", err)
	}
	if !al.IsReadLocked("agent-a") {
		t.Error("should be read-locked")
	}
	if len(al.HeldLocks()) != 1 {
		t.Errorf("expected 1 held lock, got %d", len(al.HeldLocks()))
	}

	al.ReleaseRead("agent-a")
	if al.IsReadLocked("agent-a") {
		t.Error("should not be read-locked after release")
	}
}

func TestLock_ConcurrentReads(t *testing.T) {
	al := NewAgentLock()
	var wg sync.WaitGroup

	results := make([]bool, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx] = al.AcquireRead("shared", time.Second) == nil
			time.Sleep(10 * time.Millisecond)
			al.ReleaseRead("shared")
		}(i)
	}
	wg.Wait()

	for i, ok := range results {
		if !ok {
			t.Errorf("goroutine %d: concurrent read should succeed", i)
		}
	}
}

func TestLock_WriteBlocksRead(t *testing.T) {
	al := NewAgentLock()

	if err := al.AcquireWrite("agent-x", time.Second); err != nil {
		t.Fatalf("acquire write: %v", err)
	}

	// Read should timeout because write is held
	err := al.AcquireRead("agent-x", 50*time.Millisecond)
	if err == nil {
		t.Error("read should timeout when write held")
	}

	al.ReleaseWrite("agent-x")

	// Now read should succeed
	if err := al.AcquireRead("agent-x", time.Second); err != nil {
		t.Errorf("read should succeed after write released: %v", err)
	}
	al.ReleaseRead("agent-x")
}

func TestLock_WriteBlocksWrite(t *testing.T) {
	al := NewAgentLock()

	al.AcquireWrite("agent-y", time.Second)
	err := al.AcquireWrite("agent-y", 50*time.Millisecond)
	if err == nil {
		t.Error("second write should timeout")
	}
	al.ReleaseWrite("agent-y")
}

func TestLock_Timeout(t *testing.T) {
	al := NewAgentLock()
	al.AcquireWrite("locked", time.Second)

	err := al.AcquireRead("locked", time.Millisecond)
	if err == nil {
		t.Error("should timeout")
	}
	if lerr, ok := err.(*LockError); ok {
		if lerr.Reason != "timeout" {
			t.Errorf("expected timeout reason, got %q", lerr.Reason)
		}
	}
	al.ReleaseWrite("locked")
}

func TestLock_HeldLocks(t *testing.T) {
	al := NewAgentLock()
	al.AcquireRead("a", time.Second)
	al.AcquireWrite("b", time.Second)

	held := al.HeldLocks()
	if len(held) != 2 {
		t.Errorf("expected 2 held locks, got %d", len(held))
	}
}

func TestLock_WriteThenReleaseThenRead(t *testing.T) {
	al := NewAgentLock()
	al.AcquireWrite("seq", time.Second)
	al.ReleaseWrite("seq")

	err := al.AcquireRead("seq", time.Second)
	if err != nil {
		t.Errorf("read after write release: %v", err)
	}
	al.ReleaseRead("seq")
}

func TestLock_IsWriteLocked(t *testing.T) {
	al := NewAgentLock()
	if al.IsWriteLocked("x") {
		t.Error("should not be write-locked initially")
	}
	al.AcquireWrite("x", time.Second)
	if !al.IsWriteLocked("x") {
		t.Error("should be write-locked")
	}
	al.ReleaseWrite("x")
}

func TestLockError_Error(t *testing.T) {
	le := &LockError{LUName: "test", Mode: "read", Reason: "timeout"}
	if le.Error() == "" {
		t.Error("LockError.Error() should be non-empty")
	}
}

func TestCBState_String_All(t *testing.T) {
	if CBClosed.String() != "closed" {
		t.Errorf("Closed = %q", CBClosed.String())
	}
	if CBOpen.String() != "open" {
		t.Errorf("Open = %q", CBOpen.String())
	}
	if CBHalfOpen.String() != "half-open" {
		t.Errorf("HalfOpen = %q", CBHalfOpen.String())
	}
}
