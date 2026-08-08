package postgres

import (
	"context"

	"numen/internal/core/approval"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// Stores aggregates the core shared persistence contracts.
type Stores struct {
	Runs       *RunStore
	Traces     *TraceStore
	Approvals  *ApprovalStore
	Executions *ExecutionStore
	Pool       *Pool
}

// NewShared builds all core shared stores over one PostgreSQL pool.
func NewShared(ctx context.Context, dsn string) (*Stores, error) {
	pool, err := Connect(ctx, dsn)
	if err != nil {
		return nil, err
	}
	return &Stores{
		Runs:       NewRunStore(pool),
		Traces:     NewTraceStore(pool),
		Approvals:  NewApprovalStore(pool),
		Executions: NewExecutionStore(pool),
		Pool:       pool,
	}, nil
}

// Compile-time contract assertions.
var (
	_ run.RunStore            = (*RunStore)(nil)
	_ run.TraceStore          = (*TraceStore)(nil)
	_ approval.Store          = (*ApprovalStore)(nil)
	_ tool.ToolExecutionStore = (*ExecutionStore)(nil)
)
