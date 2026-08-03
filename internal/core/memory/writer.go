package memory

// SerializedMemoryWriter serializes memory writes through one logical worker.
type SerializedMemoryWriter interface {
	Submit(MemoryWriteRequest) MemoryWriteResult
	SubmitAsync(MemoryWriteRequest) (<-chan MemoryWriteResult, error)
	Shutdown()
}
