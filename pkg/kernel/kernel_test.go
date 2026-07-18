package kernel

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// ===================== AT-2: Arbiter =====================

func TestArbiter_GreenL1_Allows(t *testing.T) {
	a := NewArbiter(nil, nil)
	res := a.Admit(AdmissionRequest{TokenBudget: TokenBudget{Level: "green"}, SecurityLevel: 1, Importance: 2})
	if !res.Allowed {
		t.Fatalf("expected allowed, got %v", res)
	}
}

func TestArbiter_YellowL1_AllowsWithDegrade(t *testing.T) {
	a := NewArbiter(nil, nil)
	res := a.Admit(AdmissionRequest{TokenBudget: TokenBudget{Level: "yellow"}, SecurityLevel: 1, Importance: 2})
	if !res.Allowed || res.DegradeTo == "" {
		t.Fatalf("expected allowed with DegradeTo, got %v", res)
	}
}

func TestArbiter_RedL3_Denies(t *testing.T) {
	a := NewArbiter(nil, nil)
	res := a.Admit(AdmissionRequest{TokenBudget: TokenBudget{Level: "red"}, SecurityLevel: 3, Importance: 2})
	if res.Allowed {
		t.Fatalf("expected denied, got %v", res)
	}
}

func TestArbiter_RedL1_AllowsWithDegrade(t *testing.T) {
	a := NewArbiter(nil, nil)
	res := a.Admit(AdmissionRequest{TokenBudget: TokenBudget{Level: "red"}, SecurityLevel: 1, Importance: 2})
	if !res.Allowed || res.DegradeTo == "" {
		t.Fatalf("expected allowed with DegradeTo, got %v", res)
	}
}

func TestArbiter_BlackImportance1L1_Allows(t *testing.T) {
	a := NewArbiter(nil, nil)
	res := a.Admit(AdmissionRequest{TokenBudget: TokenBudget{Level: "black"}, SecurityLevel: 1, Importance: 1})
	if !res.Allowed {
		t.Fatalf("expected allowed, got %v", res)
	}
}

func TestArbiter_BlackImportance2L1_Denies(t *testing.T) {
	a := NewArbiter(nil, nil)
	res := a.Admit(AdmissionRequest{TokenBudget: TokenBudget{Level: "black"}, SecurityLevel: 1, Importance: 2})
	if res.Allowed {
		t.Fatalf("expected denied, got %v", res)
	}
}

// ===================== AT-3: Brake =====================

func TestBrake_SuccessStaysClosed(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 3, ResetTimeout: 100 * time.Millisecond, HalfOpenMax: 1})
	for i := 0; i < 5; i++ {
		if err := cb.Execute(func() error { return nil }); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if cb.State() != CBClosed {
		t.Fatalf("expected closed, got %v", cb.State())
	}
}

func TestBrake_FailuresOpen(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 3, ResetTimeout: 100 * time.Millisecond, HalfOpenMax: 1})
	for i := 0; i < 3; i++ {
		_ = cb.Execute(func() error { return errors.New("boom") })
	}
	if cb.State() != CBOpen {
		t.Fatalf("expected open, got %v", cb.State())
	}
	if cb.TripReason() == "" {
		t.Fatal("expected non-empty trip reason")
	}
}

func TestBrake_OpenToHalfOpen(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 2, ResetTimeout: 50 * time.Millisecond, HalfOpenMax: 1})
	_ = cb.Execute(func() error { return errors.New("boom") })
	_ = cb.Execute(func() error { return errors.New("boom") })
	time.Sleep(80 * time.Millisecond)
	if cb.State() != CBHalfOpen {
		t.Fatalf("expected half-open, got %v", cb.State())
	}
}

func TestBrake_HalfOpenSuccessCloses(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 2, ResetTimeout: 50 * time.Millisecond, HalfOpenMax: 1})
	_ = cb.Execute(func() error { return errors.New("boom") })
	_ = cb.Execute(func() error { return errors.New("boom") })
	time.Sleep(80 * time.Millisecond)
	if cb.State() != CBHalfOpen {
		t.Fatalf("expected half-open, got %v", cb.State())
	}
	if err := cb.Execute(func() error { return nil }); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cb.State() != CBClosed {
		t.Fatalf("expected closed, got %v", cb.State())
	}
}

func TestBrake_HalfOpenFailureOpens(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 2, ResetTimeout: 50 * time.Millisecond, HalfOpenMax: 1})
	_ = cb.Execute(func() error { return errors.New("boom") })
	_ = cb.Execute(func() error { return errors.New("boom") })
	time.Sleep(80 * time.Millisecond)
	if cb.State() != CBHalfOpen {
		t.Fatalf("expected half-open, got %v", cb.State())
	}
	_ = cb.Execute(func() error { return errors.New("boom") })
	if cb.State() != CBOpen {
		t.Fatalf("expected open, got %v", cb.State())
	}
}

func TestBrake_TripReasonNonEmpty(t *testing.T) {
	cb := NewCircuitBreaker("test", CBOptions{MaxFailures: 1, ResetTimeout: 100 * time.Millisecond, HalfOpenMax: 1})
	_ = cb.Execute(func() error { return errors.New("boom") })
	if cb.TripReason() == "" {
		t.Fatal("expected non-empty trip reason")
	}
}

// ===================== AT-4: Audit =====================

func TestAudit_HookCalled(t *testing.T) {
	hub := NewAuditHub()
	var got string
	hub.On("agent.call", func(e AuditEvent) { got = e.Type })
	hub.Emit(AuditEvent{Type: "agent.call"})
	if got != "agent.call" {
		t.Fatalf("expected hook called, got %q", got)
	}
}

func TestAudit_HookCount(t *testing.T) {
	hub := NewAuditHub()
	hub.On("agent.call", func(e AuditEvent) {})
	hub.On("agent.call", func(e AuditEvent) {})
	n := hub.Emit(AuditEvent{Type: "agent.call"})
	if n != 2 {
		t.Fatalf("expected 2 hooks, got %d", n)
	}
}

func TestAudit_HookRemoved(t *testing.T) {
	hub := NewAuditHub()
	called := false
	hook := func(e AuditEvent) { called = true }
	hub.On("agent.call", hook)
	hub.Remove("agent.call", hook)
	hub.Emit(AuditEvent{Type: "agent.call"})
	if called {
		t.Fatal("expected hook not to be called")
	}
}

// ===================== AT-5: Trace =====================

func TestTrace_RoundTrip(t *testing.T) {
	ctx := NewSpanContext()
	tp := InjectTraceparent(ctx)
	out, err := ExtractTraceparent(tp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.TraceID != ctx.TraceID {
		t.Fatalf("trace ID mismatch: %s vs %s", out.TraceID, ctx.TraceID)
	}
	if out.SpanID != ctx.SpanID {
		t.Fatalf("span ID mismatch: %s vs %s", out.SpanID, ctx.SpanID)
	}
}

func TestTrace_ChildPreservesTraceID(t *testing.T) {
	parent := NewSpanContext()
	child := NewChildSpan(parent)
	if child.TraceID != parent.TraceID {
		t.Fatalf("expected same trace ID, got %s vs %s", child.TraceID, parent.TraceID)
	}
}

func TestTrace_ChildNewSpanID(t *testing.T) {
	parent := NewSpanContext()
	child := NewChildSpan(parent)
	if child.SpanID == parent.SpanID {
		t.Fatal("expected child span ID to differ from parent")
	}
}

func TestTrace_ExtractMalformed(t *testing.T) {
	_, err := ExtractTraceparent("not-a-traceparent")
	if err == nil {
		t.Fatal("expected error for malformed traceparent")
	}
}

// ===================== AT-6: Lock =====================

func TestLock_ReadAcquireRelease(t *testing.T) {
	lm := NewLockManager()
	if err := lm.AcquireRead("a", time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !lm.IsHeld("a") {
		t.Fatal("expected lock held")
	}
	lm.ReleaseRead("a")
	if lm.IsHeld("a") {
		t.Fatal("expected lock not held")
	}
}

func TestLock_WriteBlocksRead(t *testing.T) {
	lm := NewLockManager()
	if err := lm.AcquireWrite("a", time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	var got error
	go func() {
		defer wg.Done()
		got = lm.AcquireRead("a", 50*time.Millisecond)
	}()
	wg.Wait()

	if got == nil {
		t.Fatal("expected read to block while write held")
	}
	lm.ReleaseWrite("a")
}

func TestLock_WriteBlocksWrite(t *testing.T) {
	lm := NewLockManager()
	if err := lm.AcquireWrite("a", time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	var got error
	go func() {
		defer wg.Done()
		got = lm.AcquireWrite("a", 50*time.Millisecond)
	}()
	wg.Wait()

	if got == nil {
		t.Fatal("expected second write to block")
	}
	lm.ReleaseWrite("a")
}

func TestLock_ReadAllowsRead(t *testing.T) {
	lm := NewLockManager()
	if err := lm.AcquireRead("a", time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	var got error
	go func() {
		defer wg.Done()
		got = lm.AcquireRead("a", time.Second)
	}()
	wg.Wait()

	if got != nil {
		t.Fatalf("expected second read to succeed, got %v", got)
	}
	lm.ReleaseRead("a")
	lm.ReleaseRead("a")
}

func TestLock_WriteReleaseThenRead(t *testing.T) {
	lm := NewLockManager()
	if err := lm.AcquireWrite("a", time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	lm.ReleaseWrite("a")
	if err := lm.AcquireRead("a", time.Second); err != nil {
		t.Fatalf("expected read after write release to succeed, got %v", err)
	}
	lm.ReleaseRead("a")
}

func TestLock_ReadTimeoutZeroOnLocked(t *testing.T) {
	lm := NewLockManager()
	if err := lm.AcquireWrite("a", time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := lm.AcquireRead("a", 0); err == nil {
		t.Fatal("expected timeout error")
	}
	lm.ReleaseWrite("a")
}

func TestLock_HeldLocks(t *testing.T) {
	lm := NewLockManager()
	if err := lm.AcquireWrite("a", time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := lm.AcquireRead("b", time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	held := lm.HeldLocks()
	found := map[string]bool{}
	for _, n := range held {
		found[n] = true
	}
	if !found["a"] || !found["b"] {
		t.Fatalf("expected both a and b in held locks, got %v", held)
	}
	lm.ReleaseWrite("a")
	lm.ReleaseRead("b")
}

// ===================== AT-1: Build & Lint =====================

// TestBuild is a trivial smoke check that the package compiles and initialises.
func TestBuild(t *testing.T) {
	_ = NewAuditHub()
	_ = NewCircuitBreaker("build", CBOptions{})
	_ = NewLockManager()
	_ = NewArbiter(nil, nil)
	_ = NewSpanContext()
}
