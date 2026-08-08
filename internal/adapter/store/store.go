package store

import (
	"context"
	"fmt"

	"numen/internal/adapter/store/file"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/store/postgres"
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
	Pool       *postgres.Pool
}

// Option configures storage construction.
type Option func(*options)

type options struct {
	dbURL string
}

// WithDBURL sets the PostgreSQL DSN for shared storage.
func WithDBURL(dbURL string) Option {
	return func(o *options) { o.dbURL = dbURL }
}

// New builds memory, file, or shared storage.
func New(mode, dataDir string, opts ...Option) (*Stores, error) {
	o := options{}
	for _, opt := range opts {
		opt(&o)
	}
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
	case "shared":
		if o.dbURL == "" {
			return nil, fmt.Errorf("db-url is required for shared store")
		}
		p, err := postgres.NewShared(context.Background(), o.dbURL)
		if err != nil {
			return nil, err
		}
		return &Stores{
			Runs:       p.Runs,
			Traces:     p.Traces,
			Approvals:  p.Approvals,
			Executions: p.Executions,
			Mode:       "shared",
			Pool:       p.Pool,
		}, nil
	default:
		return nil, fmt.Errorf("unknown store mode %q", mode)
	}
}
