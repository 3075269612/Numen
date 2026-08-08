package postgres

import (
	"testing"

	"numen/internal/core/approval"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

func TestStoreContractAssertions(t *testing.T) {
	var _ run.RunStore = (*RunStore)(nil)
	var _ run.TraceStore = (*TraceStore)(nil)
	var _ approval.Store = (*ApprovalStore)(nil)
	var _ tool.ToolExecutionStore = (*ExecutionStore)(nil)
}
