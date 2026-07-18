// Package kernel — MACS infrastructure layer (BCP-equivalent).
//
// Kernel is NOT a subsystem. It is the shared 0-layer foundation that all 14
// MACS subsystems import. Components:
//
//	Arbiter — unified admission (Dispatcher)
//	Brake   — circuit breaker (SVC Handler)
//	Audit   — hook registry (SRB)
//	Trace   — W3C traceparent propagation
//	Lock    — agent context concurrency control (Lock Manager)
package kernel
