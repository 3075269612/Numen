package tool

// Stable tool error codes shared by CLI, HTTP, and dispatcher results.
const (
	CodeUnknownTool                = "UNKNOWN_TOOL"
	CodeInvalidArgs                = "INVALID_ARGS"
	CodeSchemaViolation            = "SCHEMA_VIOLATION"
	CodeToolDisabled               = "TOOL_DISABLED"
	CodePermissionDenied           = "PERMISSION_DENIED"
	CodeToolCrash                  = "TOOL_CRASH"
	CodeToolTimeout                = "TOOL_TIMEOUT"
	CodeArtifactNotFound           = "ARTIFACT_NOT_FOUND"
	CodeExecutionRecordWriteFailed = "EXECUTION_RECORD_WRITE_FAILED"
)
