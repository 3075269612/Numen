package agent

// Stable error codes shared by CLI, HTTP, and internal adapters.
const (
	CodeRunActiveConflict   = "RUN_ACTIVE_CONFLICT"
	CodeResumeInvalid       = "RESUME_INVALID"
	CodeModelCallFailed     = "MODEL_CALL_FAILED"
	CodeBudgetExceeded      = "BUDGET_EXCEEDED"
	CodeInterrupted         = "INTERRUPTED"
	CodeStreamDisconnected  = "STREAM_CLIENT_DISCONNECTED"
	CodeResumeInheritFailed = "RESUME_INHERIT_FAILED"
	CodeTraceWriteFailed    = "TRACE_WRITE_FAILED"
	CodePaginationInvalid   = "PAGINATION_INVALID"
)

// Error is a structured agent-domain error.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func newError(code, message string) error {
	return &Error{Code: code, Message: message}
}
