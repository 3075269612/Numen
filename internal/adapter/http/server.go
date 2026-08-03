package httpapi

import (
	"net/http"
	"time"

	"numen/internal/core/agent"
	"numen/internal/core/approval"
	"numen/internal/core/artifact"
	corectx "numen/internal/core/context"
	"numen/internal/core/memory"
	"numen/internal/core/run"
	"numen/internal/core/skill"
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

	Sessions      corectx.SessionStore
	Checkpoints   corectx.ContextCheckpointStore
	Memories      memory.MemoryStore
	MemoryWriter  memory.SerializedMemoryWriter
	Skills        skill.SkillStore
	Reviews       skill.ReviewStore
	PromptBuilder corectx.PromptBuilder
	Compressor    corectx.ContextCompressor
	ModelClient   corectx.ModelClient
	Runtime       agent.AgentRuntime
}

type Server struct {
	App *App
	Now func() time.Time
}

func (s *Server) trace(kind, action string, detail map[string]any) {
	if s.App.Traces == nil {
		return
	}
	_ = s.App.Traces.Append(run.Trace{
		TraceID: run.NewTraceID(), Kind: kind, Action: action,
		Detail: detail, Timestamp: time.Now(),
	})
}

func New(addr string, app *App) *http.Server {
	s := &Server{App: app, Now: time.Now}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat", s.handleChat)
	mux.HandleFunc("POST /v1/chat/stream", s.handleChatStream)
	mux.HandleFunc("POST /v1/runs", s.handleStart)
	mux.HandleFunc("GET /v1/runs/{runId}", s.handleStatus)
	mux.HandleFunc("POST /v1/runs/{runId}/interrupt", s.handleInterrupt)
	mux.HandleFunc("POST /v1/runs/{runId}/cancel", s.handleCancel)
	mux.HandleFunc("POST /v1/runs/{runId}/resume", s.handleResume)
	mux.HandleFunc("GET /v1/runs/{runId}/traces", s.handleRunTraces)
	mux.HandleFunc("GET /v1/traces/{traceId}", s.handleTrace)
	mux.HandleFunc("GET /v1/approvals", s.handleApprovals)
	mux.HandleFunc("POST /v1/approvals/{approvalId}/approve", s.handleApprove)
	mux.HandleFunc("POST /v1/approvals/{approvalId}/reject", s.handleReject)
	mux.HandleFunc("GET /v1/tools", s.handleTools)
	mux.HandleFunc("GET /v1/tool-executions", s.handleToolExecutions)
	mux.HandleFunc("GET /v1/artifacts/{artifactId}", s.handleArtifact)
	mux.HandleFunc("GET /v1/sessions", s.handleSessionList)
	mux.HandleFunc("GET /v1/sessions/{sessionId}", s.handleSessionGet)
	mux.HandleFunc("GET /v1/sessions/{sessionId}/messages", s.handleSessionMessages)
	mux.HandleFunc("POST /v1/sessions/{sessionId}/messages", s.handleSessionAppend)
	mux.HandleFunc("GET /v1/sessions/{sessionId}/checkpoints", s.handleSessionCheckpoints)
	mux.HandleFunc("GET /v1/checkpoints/{checkpointId}", s.handleCheckpointGet)
	mux.HandleFunc("GET /v1/memories", s.handleMemoriesSearch)
	mux.HandleFunc("POST /v1/memories", s.handleMemoryWrite)
	mux.HandleFunc("POST /v1/memories/{memoryId}/archive", s.handleMemoryArchive)
	mux.HandleFunc("GET /v1/skills", s.handleSkillsIndex)
	mux.HandleFunc("GET /v1/skills/{skillId}", s.handleSkillGet)
	mux.HandleFunc("POST /v1/skills/{skillId}/enable", s.handleSkillEnable)
	mux.HandleFunc("GET /v1/reviews", s.handleReviewsList)
	return &http.Server{Addr: addr, Handler: mux}
}
