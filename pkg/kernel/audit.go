package kernel

import (
	"sync"
	"time"
)

// AuditHub is the central hook registry. Subsystems register callback hooks.
// When an event is emitted, all registered hooks for that event type are called.
//
// z/OS lineage: BCP SRB (Service Request Block) — asynchronous scheduling
// primitive that dispatches work without blocking the caller.
type AuditHub struct {
	mu    sync.RWMutex
	hooks map[string][]AuditHook
}

// NewAuditHub creates an empty hook registry.
func NewAuditHub() *AuditHub {
	return &AuditHub{
		hooks: make(map[string][]AuditHook),
	}
}

// On registers a hook for a specific event type.
func (h *AuditHub) On(eventType string, hook AuditHook) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hooks[eventType] = append(h.hooks[eventType], hook)
}

// Emit fires an event to all registered hooks for its type.
// Returns the number of hooks called.
func (h *AuditHub) Emit(event AuditEvent) int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now()
	}

	hooks := h.hooks[event.Type]
	for _, hook := range hooks {
		hook(event)
	}
	return len(hooks)
}

// Remove unregisters a specific hook for an event type.
// Hook identity is matched by pointer comparison — the exact same function
// reference must be passed as was used during registration.
func (h *AuditHub) Remove(eventType string, hook AuditHook) {
	h.mu.Lock()
	defer h.mu.Unlock()

	hooks := h.hooks[eventType]
	for i, hk := range hooks {
		if &hk == &hook {
			h.hooks[eventType] = append(hooks[:i], hooks[i+1:]...)
			return
		}
	}
}

// HookCount returns the number of hooks registered for an event type.
func (h *AuditHub) HookCount(eventType string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.hooks[eventType])
}
