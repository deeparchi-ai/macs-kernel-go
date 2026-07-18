package shared

import (
	"sync"
	"time"
)

// Subpool represents a per-agent resource group.
type Subpool struct {
	Name    string
	Owner   string
	Created time.Time
	Keys    []string
}

// SubpoolManager manages per-agent resource groups.
type SubpoolManager struct {
	mu       sync.RWMutex
	subpools map[string]*Subpool
}

// NewSubpoolManager creates an empty subpool manager.
func NewSubpoolManager() *SubpoolManager {
	return &SubpoolManager{
		subpools: make(map[string]*Subpool),
	}
}

// Create creates a subpool for owner. If one already exists, it is returned.
func (sm *SubpoolManager) Create(owner string) *Subpool {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sp, ok := sm.subpools[owner]; ok {
		return sp
	}
	sp := &Subpool{
		Name:    owner,
		Owner:   owner,
		Created: time.Now(),
		Keys:    []string{},
	}
	sm.subpools[owner] = sp
	return sp
}

// AddKey appends a registry key to the owner's subpool.
func (sm *SubpoolManager) AddKey(owner, key string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sp, ok := sm.subpools[owner]
	if !ok {
		sp = &Subpool{
			Name:    owner,
			Owner:   owner,
			Created: time.Now(),
			Keys:    []string{},
		}
		sm.subpools[owner] = sp
	}
	sp.Keys = append(sp.Keys, key)
}

// Release frees all keys owned by the owner and removes the subpool.
// Returns the freed keys.
func (sm *SubpoolManager) Release(owner string) []string {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	sp, ok := sm.subpools[owner]
	if !ok {
		return nil
	}
	keys := make([]string, len(sp.Keys))
	copy(keys, sp.Keys)
	delete(sm.subpools, owner)
	return keys
}

// Get returns the owner's subpool, or nil if absent.
func (sm *SubpoolManager) Get(owner string) *Subpool {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.subpools[owner]
}

// Count returns the number of active subpools.
func (sm *SubpoolManager) Count() int {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return len(sm.subpools)
}
