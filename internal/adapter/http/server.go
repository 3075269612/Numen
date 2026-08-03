package httpapi

import (
	"net/http"
	"time"

	"numen/internal/core/approval"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// App bundles the HTTP-facing contracts.
type App struct {
	Runs      *run.Service
	Traces    run.TraceStore
	Approvals approval.Store
	Mode      string
	Registry  *tool.Registry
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
	return &http.Server{Addr: addr, Handler: mux}
}
