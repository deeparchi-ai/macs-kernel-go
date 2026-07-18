package kernel

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// NewSpanContext creates a new root span context with a fresh TraceID and SpanID.
func NewSpanContext() SpanContext {
	return SpanContext{
		TraceID:    hex.EncodeToString(randBytes(16)),
		SpanID:     hex.EncodeToString(randBytes(8)),
		TraceFlags: "01",
	}
}

// NewChildSpan creates a child span context sharing the parent's TraceID.
func NewChildSpan(parent SpanContext) SpanContext {
	return SpanContext{
		TraceID:    parent.TraceID,
		SpanID:     hex.EncodeToString(randBytes(8)),
		TraceFlags: parent.TraceFlags,
	}
}

// InjectTraceparent formats the span context as a W3C traceparent string.
func InjectTraceparent(ctx SpanContext) string {
	return fmt.Sprintf("00-%s-%s-%s", ctx.TraceID, ctx.SpanID, ctx.TraceFlags)
}

// ExtractTraceparent parses a W3C traceparent header into a SpanContext.
func ExtractTraceparent(header string) (SpanContext, error) {
	parts := strings.Split(header, "-")
	if len(parts) != 4 {
		return SpanContext{}, errors.New("invalid traceparent format")
	}
	if parts[0] != "00" {
		return SpanContext{}, errors.New("unsupported traceparent version")
	}
	if len(parts[1]) != 32 || len(parts[2]) != 16 {
		return SpanContext{}, errors.New("invalid traceparent length")
	}
	if _, err := hex.DecodeString(parts[1]); err != nil {
		return SpanContext{}, errors.New("invalid trace ID")
	}
	if _, err := hex.DecodeString(parts[2]); err != nil {
		return SpanContext{}, errors.New("invalid span ID")
	}
	return SpanContext{
		TraceID:    parts[1],
		SpanID:     parts[2],
		TraceFlags: parts[3],
	}, nil
}

func randBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}
