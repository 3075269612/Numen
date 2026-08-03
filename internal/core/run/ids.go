package run

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(b))
}

// NewRunID returns a unique run identifier.
func NewRunID() ID { return ID(newID("run")) }

// NewTraceID returns a unique trace identifier.
func NewTraceID() string { return newID("trace") }
