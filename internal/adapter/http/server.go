package httpapi

import (
	"net/http"
	"time"

	"numen/internal/core/approval"
	"numen/internal/core/artifact"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// App bundles the HTTP-facing contracts.
type App struct {
	Runs       *run.Service
	Traces     run.TraceStore
	Approvals  approval.Store
	Executions tool.ToolExecutionStore
	Artifacts  artifact.Store
	Registry   *tool.Registry
	Enablement *tool.Enablement
	Mode       string
}

type Server struct {
	App *App
	Now func() time.Time
}

func New(addr string, app *App) *http.Server {
	s := &Server{App: app, Now: time.Now}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/runs", s.handleStart)
	mux.HandleFunc("GET /v1/runs/{runId}", s.handleStatus)
	mux.HandleFunc("POST /v1/runs/{runId}/cancel", s.handleCancel)
	mux.HandleFunc("GET /v1/runs/{runId}/traces", s.handleRunTraces)
	mux.HandleFunc("GET /v1/traces/{traceId}", s.handleTrace)
	mux.HandleFunc("GET /v1/approvals", s.handleApprovals)
	mux.HandleFunc("POST /v1/approvals/{approvalId}/approve", s.handleApprove)
	mux.HandleFunc("POST /v1/approvals/{approvalId}/reject", s.handleReject)
	mux.HandleFunc("GET /v1/tools", s.handleTools)
	mux.HandleFunc("GET /v1/tool-executions", s.handleToolExecutions)
	mux.HandleFunc("GET /v1/artifacts/{artifactId}", s.handleArtifact)
	return &http.Server{Addr: addr, Handler: mux}
}
