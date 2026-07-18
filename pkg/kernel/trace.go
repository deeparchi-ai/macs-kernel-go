package kernel

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

// ── W3C Trace Context (traceparent) ──
//
// Format: version-trace_id-span_id-trace_flags
// Example: 00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01

// NewSpanContext generates a new root trace context.
func NewSpanContext() SpanContext {
	return SpanContext{
		TraceID:    randomHex(32),
		SpanID:     randomHex(16),
		TraceFlags: "01", // sampled
	}
}

// NewChildSpan creates a child span from a parent context.
// Preserves the parent's TraceID, generates a new SpanID.
func NewChildSpan(parent SpanContext) SpanContext {
	if parent.TraceID == "" {
		return NewSpanContext()
	}
	return SpanContext{
		TraceID:    parent.TraceID,
		SpanID:     randomHex(16),
		TraceFlags: parent.TraceFlags,
	}
}

// InjectTraceparent serializes a SpanContext to W3C traceparent header format.
func InjectTraceparent(ctx SpanContext) string {
	if ctx.TraceFlags == "" {
		ctx.TraceFlags = "01"
	}
	return fmt.Sprintf("00-%s-%s-%s", ctx.TraceID, ctx.SpanID, ctx.TraceFlags)
}

// ExtractTraceparent parses a W3C traceparent header into a SpanContext.
func ExtractTraceparent(header string) (SpanContext, error) {
	parts := strings.Split(header, "-")
	if len(parts) != 4 {
		return SpanContext{}, fmt.Errorf("invalid traceparent: expected 4 parts, got %d", len(parts))
	}
	if parts[0] != "00" {
		return SpanContext{}, fmt.Errorf("unsupported traceparent version: %s", parts[0])
	}
	if len(parts[1]) != 32 {
		return SpanContext{}, fmt.Errorf("invalid trace_id length: %d", len(parts[1]))
	}
	if len(parts[2]) != 16 {
		return SpanContext{}, fmt.Errorf("invalid span_id length: %d", len(parts[2]))
	}

	return SpanContext{
		TraceID:    parts[1],
		SpanID:     parts[2],
		TraceFlags: parts[3],
	}, nil
}

func randomHex(n int) string {
	bytes := make([]byte, n/2)
	if _, err := rand.Read(bytes); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(bytes)
}
