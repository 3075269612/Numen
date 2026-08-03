package store

import (
	"fmt"

	"numen/internal/adapter/store/file"
	"numen/internal/adapter/store/memory"
	"numen/internal/core/approval"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// Stores bundles all persistence contracts for one storage mode.
type Stores struct {
	Runs       run.RunStore
	Traces     run.TraceStore
	Approvals  approval.Store
	Executions tool.ToolExecutionStore
	Mode       string
}

// New builds memory or file storage; no database is ever required.
func New(mode, dataDir string) (*Stores, error) {
	switch mode {
	case "", "memory":
		m := memory.New()
		return &Stores{Runs: m.Runs, Traces: m.Traces, Approvals: m.Approvals, Executions: m.Executions, Mode: "memory"}, nil
	case "file":
		if dataDir == "" {
			return nil, fmt.Errorf("data-dir is required for file store")
		}
		f, err := file.New(dataDir)
		if err != nil {
			return nil, err
		}
		return &Stores{Runs: f.Runs, Traces: f.Traces, Approvals: f.Approvals, Executions: f.Executions, Mode: "file"}, nil
	default:
		return nil, fmt.Errorf("unknown store mode %q", mode)
	}
}
