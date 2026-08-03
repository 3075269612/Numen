package sse

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"numen/internal/core/agent"
)

// Emitter writes agent.StreamEvent values as Server-Sent Events.
type Emitter struct {
	w  io.Writer
	mu sync.Mutex
}

// New creates an emitter over the given writer.
func New(w io.Writer) *Emitter {
	return &Emitter{w: w}
}

// Emit implements agent.EventSink.
func (e *Emitter) Emit(ctx context.Context, ev agent.StreamEvent) error {
	b, err := json.Marshal(ev.Payload)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, err := fmt.Fprintf(e.w, "event: %s\ndata: %s\n\n", ev.Type, b); err != nil {
		return err
	}
	if flusher, ok := e.w.(interface{ Flush() }); ok {
		flusher.Flush()
	}
	return nil
}
