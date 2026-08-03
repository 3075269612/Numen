package agent

import (
	"sync"
	"sync/atomic"
)

// InterruptMode distinguishes a resumable interrupt from a permanent cancel.
type InterruptMode string

const (
	InterruptModeInterrupt InterruptMode = "interrupt"
	InterruptModeCancel    InterruptMode = "cancel"
)

// InterruptSignal is checked by ConversationLoop at safe points.
type InterruptSignal struct {
	mu   sync.RWMutex
	set  atomic.Bool
	mode InterruptMode
}

func NewInterruptSignal() *InterruptSignal {
	return &InterruptSignal{mode: InterruptModeInterrupt}
}

// Interrupt requests a resumable stop.
func (s *InterruptSignal) Interrupt() {
	s.mu.Lock()
	s.mode = InterruptModeInterrupt
	s.mu.Unlock()
	s.set.Store(true)
}

// Cancel requests a permanent stop.
func (s *InterruptSignal) Cancel() {
	s.mu.Lock()
	s.mode = InterruptModeCancel
	s.mu.Unlock()
	s.set.Store(true)
}

func (s *InterruptSignal) IsInterrupted() bool {
	return s.set.Load()
}

func (s *InterruptSignal) Mode() InterruptMode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mode
}
