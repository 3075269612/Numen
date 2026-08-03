package writer

import "numen/internal/core/memory"

// Serialized serializes memory writes through a simple synchronous path.
type Serialized struct {
	Store memory.MemoryStore
}

// New creates a serialized writer.
func New(store memory.MemoryStore) *Serialized {
	return &Serialized{Store: store}
}

func (w *Serialized) Submit(req memory.MemoryWriteRequest) memory.MemoryWriteResult {
	if w.Store == nil {
		return memory.MemoryWriteResult{Error: "memory store not configured"}
	}
	res, err := w.Store.Write(req)
	if err != nil {
		return memory.MemoryWriteResult{Error: err.Error()}
	}
	return res
}

func (w *Serialized) SubmitAsync(req memory.MemoryWriteRequest) (<-chan memory.MemoryWriteResult, error) {
	if w.Store == nil {
		return nil, memory.ErrNotFound
	}
	ch := make(chan memory.MemoryWriteResult, 1)
	go func() {
		ch <- w.Submit(req)
		close(ch)
	}()
	return ch, nil
}

func (w *Serialized) Shutdown() {}
