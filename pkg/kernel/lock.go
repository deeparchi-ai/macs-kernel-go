package kernel

import (
	"context"
	"errors"
	"sync"
	"time"
)

// AgentLock provides per-agent-LU read/write concurrency control.
type AgentLock struct {
	mu       sync.RWMutex
	name     string
	deadline time.Time
}

// LockManager manages a map of named RWMutexes.
type LockManager struct {
	mu    sync.Mutex
	locks map[string]*AgentLock
}

// NewLockManager creates a new LockManager.
func NewLockManager() *LockManager {
	return &LockManager{locks: make(map[string]*AgentLock)}
}

// AcquireRead acquires a read lock on the named agent LU with the given timeout.
func (lm *LockManager) AcquireRead(name string, timeout time.Duration) error {
	al := lm.getOrCreate(name)

	if timeout == 0 {
		if !al.mu.TryRLock() {
			return errors.New("timeout acquiring read lock")
		}
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	done := make(chan struct{}, 1)
	go func() {
		al.mu.RLock()
		done <- struct{}{}
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return errors.New("timeout acquiring read lock")
	}
}

// ReleaseRead releases a read lock on the named agent LU.
func (lm *LockManager) ReleaseRead(name string) error {
	al := lm.getOrCreate(name)
	al.mu.RUnlock()
	return nil
}

// AcquireWrite acquires a write lock on the named agent LU with the given timeout.
func (lm *LockManager) AcquireWrite(name string, timeout time.Duration) error {
	al := lm.getOrCreate(name)

	if timeout == 0 {
		if !al.mu.TryLock() {
			return errors.New("timeout acquiring write lock")
		}
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	done := make(chan struct{}, 1)
	go func() {
		al.mu.Lock()
		done <- struct{}{}
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return errors.New("timeout acquiring write lock")
	}
}

// ReleaseWrite releases a write lock on the named agent LU.
func (lm *LockManager) ReleaseWrite(name string) error {
	al := lm.getOrCreate(name)
	al.mu.Unlock()
	return nil
}

// IsHeld reports whether the caller holds a lock on the named LU.
// Note: sync.RWMutex does not expose ownership; this is best-effort via try-lock.
func (lm *LockManager) IsHeld(name string) bool {
	al := lm.getOrCreate(name)
	if al.mu.TryLock() {
		al.mu.Unlock()
		return false
	}
	return true
}

// HeldLocks returns the names of all currently active locks.
func (lm *LockManager) HeldLocks() []string {
	lm.mu.Lock()
	defer lm.mu.Unlock()

	out := make([]string, 0, len(lm.locks))
	for name, al := range lm.locks {
		if lm.isHeldLocked(al) {
			out = append(out, name)
		}
	}
	return out
}

func (lm *LockManager) isHeldLocked(al *AgentLock) bool {
	if al.mu.TryLock() {
		al.mu.Unlock()
		return false
	}
	return true
}

func (lm *LockManager) getOrCreate(name string) *AgentLock {
	lm.mu.Lock()
	defer lm.mu.Unlock()
	al, ok := lm.locks[name]
	if !ok {
		al = &AgentLock{name: name}
		lm.locks[name] = al
	}
	return al
}
