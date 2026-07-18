package shared

import (
	"github.com/deeparchi-ai/macs-kernel-go/pkg/kernel"
)

// AdmitFunc is the function-pointer shape for the Kernel Arbiter.
type AdmitFunc func(kernel.AdmissionRequest) kernel.AdmissionResult

// AuditFunc is the function-pointer shape for the Kernel AuditHub.
type AuditFunc func(kernel.AuditEvent)

// DispatchTable is the SVC-equivalent function-pointer table.
// Subsystems register handlers and call them without importing each other.
type DispatchTable struct {
	Admit  AdmitFunc
	Emit   AuditFunc
	Status func() string
}

// NewDispatchTable creates an empty dispatch table.
func NewDispatchTable() *DispatchTable {
	return &DispatchTable{}
}

// SetAdmit wires the Arbiter admission function.
func (dt *DispatchTable) SetAdmit(fn AdmitFunc) {
	dt.Admit = fn
}

// SetStatus wires the status-reporting function.
func (dt *DispatchTable) SetStatus(fn func() string) {
	dt.Status = fn
}

// SetEmit wires the AuditHub emit function.
func (dt *DispatchTable) SetEmit(fn AuditFunc) {
	dt.Emit = fn
}
