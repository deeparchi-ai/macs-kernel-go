package kernel

import (
	"sync"
	"time"
)

// AgentLock provides per-agent read/write concurrency control.
// Multiple readers can hold the lock simultaneously; a writer is exclusive.
//
// z/OS lineage: BCP Lock Manager — protects shared resources from concurrent
// conflicting access across multiple address spaces.
type AgentLock struct {
	mu    sync.Mutex
	locks map[string]*agentLockEntry
}

type agentLockEntry struct {
	readers  int
	writer   bool
	waiters  []chan struct{} // goroutines waiting for lock release
}

// NewAgentLock creates an agent lock manager.
func NewAgentLock() *AgentLock {
	return &AgentLock{
		locks: make(map[string]*agentLockEntry),
	}
}

func (al *AgentLock) getOrCreate(luName string) *agentLockEntry {
	entry, ok := al.locks[luName]
	if !ok {
		entry = &agentLockEntry{}
		al.locks[luName] = entry
	}
	return entry
}

// AcquireRead acquires a read lock for the given agent.
// Times out after the specified duration. Duration 0 = no timeout (block forever).
func (al *AgentLock) AcquireRead(luName string, timeout time.Duration) error {
	al.mu.Lock()
	entry := al.getOrCreate(luName)

	for entry.writer {
		if timeout == 0 {
			// Block forever
			ch := make(chan struct{})
			entry.waiters = append(entry.waiters, ch)
			al.mu.Unlock()
			<-ch
			al.mu.Lock()
			entry = al.getOrCreate(luName)
		} else {
			ch := make(chan struct{})
			entry.waiters = append(entry.waiters, ch)
			al.mu.Unlock()
			select {
			case <-ch:
			case <-time.After(timeout):
				return &LockError{LUName: luName, Mode: "read", Reason: "timeout"}
			}
			al.mu.Lock()
			entry = al.getOrCreate(luName)
		}
	}

	entry.readers++
	al.mu.Unlock()
	return nil
}

// AcquireWrite acquires a write lock for the given agent.
func (al *AgentLock) AcquireWrite(luName string, timeout time.Duration) error {
	al.mu.Lock()
	entry := al.getOrCreate(luName)

	for entry.writer || entry.readers > 0 {
		if timeout == 0 {
			ch := make(chan struct{})
			entry.waiters = append(entry.waiters, ch)
			al.mu.Unlock()
			<-ch
			al.mu.Lock()
			entry = al.getOrCreate(luName)
		} else {
			ch := make(chan struct{})
			entry.waiters = append(entry.waiters, ch)
			al.mu.Unlock()
			select {
			case <-ch:
			case <-time.After(timeout):
				return &LockError{LUName: luName, Mode: "write", Reason: "timeout"}
			}
			al.mu.Lock()
			entry = al.getOrCreate(luName)
		}
	}

	entry.writer = true
	al.mu.Unlock()
	return nil
}

// ReleaseRead releases a read lock.
func (al *AgentLock) ReleaseRead(luName string) {
	al.mu.Lock()
	defer al.mu.Unlock()

	entry, ok := al.locks[luName]
	if !ok {
		return
	}
	entry.readers--
	if entry.readers == 0 && !entry.writer {
		al.notifyWaiters(entry)
	}
}

// ReleaseWrite releases a write lock.
func (al *AgentLock) ReleaseWrite(luName string) {
	al.mu.Lock()
	defer al.mu.Unlock()

	entry, ok := al.locks[luName]
	if !ok {
		return
	}
	entry.writer = false
	al.notifyWaiters(entry)
}

func (al *AgentLock) notifyWaiters(entry *agentLockEntry) {
	for _, ch := range entry.waiters {
		close(ch)
	}
	entry.waiters = nil
}

// HeldLocks returns all agent names with active locks (readers or writer).
func (al *AgentLock) HeldLocks() []string {
	al.mu.Lock()
	defer al.mu.Unlock()

	var held []string
	for name, entry := range al.locks {
		if entry.readers > 0 || entry.writer {
			held = append(held, name)
		}
	}
	return held
}

// IsWriteLocked returns true if the given agent has an active write lock.
func (al *AgentLock) IsWriteLocked(luName string) bool {
	al.mu.Lock()
	defer al.mu.Unlock()

	entry, ok := al.locks[luName]
	if !ok {
		return false
	}
	return entry.writer
}

// IsReadLocked returns true if the given agent has active readers.
func (al *AgentLock) IsReadLocked(luName string) bool {
	al.mu.Lock()
	defer al.mu.Unlock()

	entry, ok := al.locks[luName]
	if !ok {
		return false
	}
	return entry.readers > 0
}
