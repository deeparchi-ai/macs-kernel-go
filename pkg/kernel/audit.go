package kernel

import (
	"sync"
	"unsafe"
)

// AuditHook is a callback invoked for matching audit events.
type AuditHook func(AuditEvent)

// AuditHookID is a stable handle for unregistering a hook.
type AuditHookID int64

var hookIDGen int64

// AuditHub is a registry of event hooks.
type AuditHub struct {
	mu    sync.RWMutex
	hooks map[string][]registeredHook
}

type registeredHook struct {
	id   AuditHookID
	hook AuditHook
}

// NewAuditHub creates a new empty audit hub.
func NewAuditHub() *AuditHub {
	return &AuditHub{hooks: make(map[string][]registeredHook)}
}

// On registers a hook for the given event type and returns its ID.
func (h *AuditHub) On(eventType string, hook AuditHook) AuditHookID {
	h.mu.Lock()
	defer h.mu.Unlock()
	hookIDGen++
	id := AuditHookID(hookIDGen)
	h.hooks[eventType] = append(h.hooks[eventType], registeredHook{id: id, hook: hook})
	return id
}

// Emit broadcasts an event to all matching hooks and returns the number of hooks invoked.
func (h *AuditHub) Emit(event AuditEvent) int {
	h.mu.RLock()
	matched := append([]registeredHook(nil), h.hooks[event.Type]...)
	h.mu.RUnlock()

	for _, rh := range matched {
		rh.hook(event)
	}
	return len(matched)
}

// RemoveByID unregisters a hook by the ID returned from On.
func (h *AuditHub) RemoveByID(id AuditHookID) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for typ, list := range h.hooks {
		out := make([]registeredHook, 0, len(list))
		for _, rh := range list {
			if rh.id != id {
				out = append(out, rh)
			}
		}
		h.hooks[typ] = out
	}
}

// Remove unregisters a specific hook function reference for the given event type.
// Prefer RemoveByID for stable identity.
func (h *AuditHub) Remove(eventType string, hook AuditHook) {
	h.RemoveByID(h.idFor(eventType, hook))
}

func (h *AuditHub) idFor(eventType string, hook AuditHook) AuditHookID {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for _, rh := range h.hooks[eventType] {
		if rh.hook != nil && hook != nil && hookIDEqual(rh.hook, hook) {
			return rh.id
		}
	}
	return 0
}

func hookIDEqual(a, b AuditHook) bool {
	return *(*uintptr)(unsafe.Pointer(&a)) == *(*uintptr)(unsafe.Pointer(&b))
}
