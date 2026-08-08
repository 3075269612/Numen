package httpapi

import (
	"fmt"
	"io/fs"
	"net/http"
	"sync"
	"time"

	adapterwebui "numen/internal/adapter/webui"
	"numen/internal/core/agent"
	"numen/internal/core/approval"
	"numen/internal/core/artifact"
	corectx "numen/internal/core/context"
	"numen/internal/core/governance"
	coreim "numen/internal/core/im"
	"numen/internal/core/memory"
	"numen/internal/core/persona"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/skill"
	"numen/internal/core/tool"
	corewebui "numen/internal/core/webui"

	reviewadapter "numen/internal/adapter/skill/review"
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
	Version    string
	Model      string
	Policy     sandbox.Policy

	Sessions        corectx.SessionStore
	Checkpoints     corectx.ContextCheckpointStore
	Memories        memory.MemoryStore
	HybridSearch    memory.HybridSearch
	MemoryWriter    memory.SerializedMemoryWriter
	Skills          skill.SkillStore
	Reviews         skill.ReviewStore
	Applier         skill.ExperienceApplier
	PromptBuilder   corectx.PromptBuilder
	Compressor      corectx.ContextCompressor
	ModelClient     corectx.ModelClient
	Personas        *persona.Service
	Runtime         agent.AgentRuntime
	ReviewScheduler *reviewadapter.Scheduler
	WebUI           corewebui.TokenStore
	IMBindings      coreim.BindingStore
	IMMessages      coreim.MessageStore
	ReportsDir      string
	Governance      governance.GovernanceConfig
}

type Server struct {
	App          *App
	Now          func() time.Time
	traceSinksMu sync.Mutex
	traceSinks   map[string]func(run.Trace)
	traceSinkSeq int
}

var webAssets = func() fs.FS {
	sub, _ := fs.Sub(adapterwebui.Assets, "assets")
	return sub
}()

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
	s := &Server{App: app, Now: time.Now, traceSinks: map[string]func(run.Trace){}}
	if app.ReviewScheduler != nil {
		app.ReviewScheduler.OnTrace = s.dispatchTrace
	}
	mux := http.NewServeMux()
	mux.Handle("GET /assets/", noStore(http.StripPrefix("/assets/", http.FileServer(http.FS(webAssets)))))
	mux.HandleFunc("GET /im-test", noStoreHandler(s.handleIMTestPage))
	mux.HandleFunc("GET /", noStoreHandler(s.handleWebIndex))
	mux.HandleFunc("POST /v1/auth/login", s.handleUILogin)
	mux.Handle("GET /v1/ui/me", s.ui(s.handleUIMe))
	mux.Handle("POST /v1/ui/sessions", s.ui(s.handleUISessionCreate))
	mux.Handle("GET /v1/ui/sessions", s.ui(s.handleSessionList))
	mux.Handle("GET /v1/ui/sessions/{sessionId}", s.ui(s.handleSessionGet))
	mux.Handle("GET /v1/ui/sessions/{sessionId}/messages", s.ui(s.handleSessionMessages))
	mux.Handle("GET /v1/ui/roles", s.ui(s.handleUIRoles))
	mux.Handle("GET /v1/ui/memories", s.ui(s.handleMemoriesSearch))
	mux.Handle("POST /v1/ui/memories", s.ui(s.handleMemoryWrite))
	mux.Handle("GET /v1/ui/skills", s.ui(s.handleSkillsIndex))
	mux.Handle("GET /v1/ui/skills/{skillId}", s.ui(s.handleSkillGet))
	mux.Handle("POST /v1/ui/chat/stream", s.ui(s.handleChatStream))
	mux.Handle("GET /v1/ui/runs/{runId}/traces", s.ui(s.handleRunTraces))
	mux.Handle("GET /v1/ui/sessions/{sessionId}/traces", s.ui(s.handleSessionTraces))
	mux.Handle("GET /v1/ui/approvals", s.ui(s.handleUIApprovals))
	mux.Handle("POST /v1/ui/approvals/{approvalId}/approve", s.ui(s.handleUIApprove))
	mux.Handle("POST /v1/ui/approvals/{approvalId}/reject", s.ui(s.handleUIReject))
	mux.Handle("GET /v1/ui/tool-executions", s.ui(s.handleUIToolExecutions))
	mux.Handle("GET /v1/ui/eval-reports", s.ui(s.handleUIEvalReports))
	mux.Handle("GET /v1/ui/eval-reports/{name}", s.ui(s.handleUIEvalReportGet))
	mux.Handle("GET /v1/ui/governance", s.ui(s.handleUIGovernance))
	mux.HandleFunc("POST /im/v1/bind/start", s.handleIMBindStart)
	mux.HandleFunc("POST /im/v1/bind/confirm", s.handleIMBindConfirm)
	mux.HandleFunc("GET /im/v1/bind/status", s.handleIMBindingStatus)
	mux.HandleFunc("POST /im/v1/send", s.handleIMSend)
	mux.HandleFunc("GET /im/v1/messages", s.handleIMMessages)
	mux.HandleFunc("GET /im/v1/stream", s.handleIMStream)
	mux.HandleFunc("POST /v1/chat", s.handleChat)
	mux.HandleFunc("POST /v1/chat/stream", s.handleChatStream)
	mux.HandleFunc("POST /v1/runs", s.handleStart)
	mux.HandleFunc("GET /v1/runs/{runId}", s.handleStatus)
	mux.HandleFunc("POST /v1/runs/{runId}/interrupt", s.handleInterrupt)
	mux.HandleFunc("POST /v1/runs/{runId}/cancel", s.handleCancel)
	mux.HandleFunc("POST /v1/runs/{runId}/resume", s.handleResume)
	mux.HandleFunc("GET /v1/runs/{runId}/traces", s.handleRunTraces)
	mux.HandleFunc("GET /v1/sessions/{sessionId}/traces", s.handleSessionTraces)
	mux.HandleFunc("GET /v1/traces/{traceId}", s.handleTrace)
	mux.HandleFunc("GET /v1/approvals", s.handleApprovals)
	mux.HandleFunc("POST /v1/approvals/{approvalId}/approve", s.handleApprove)
	mux.HandleFunc("POST /v1/approvals/{approvalId}/reject", s.handleReject)
	mux.HandleFunc("GET /v1/tools", s.handleTools)
	mux.HandleFunc("GET /v1/version", s.handleVersion)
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
	mux.HandleFunc("GET /v1/skills/similar", s.handleSkillSimilar)
	mux.HandleFunc("GET /v1/skills/{skillId}/stats", s.handleSkillStats)
	mux.HandleFunc("POST /v1/skills/{skillId}/enable", s.handleSkillEnable)
	mux.HandleFunc("POST /v1/skills/{skillId}/patch", s.handleSkillPatch)
	mux.HandleFunc("POST /v1/skills/{skillId}/archive", s.handleSkillArchive)
	mux.HandleFunc("POST /v1/skills/{skillId}/pin", s.handleSkillPin)
	mux.HandleFunc("POST /v1/skills/{skillId}/unpin", s.handleSkillUnpin)
	mux.HandleFunc("GET /v1/reviews", s.handleReviewsList)
	mux.HandleFunc("POST /v1/automation/writes", s.handleAutomationWrite)
	mux.HandleFunc("GET /v1/roles", s.handleRoleList)
	mux.HandleFunc("POST /v1/roles", s.handleRoleImport)
	mux.HandleFunc("GET /v1/roles/{roleId}", s.handleRoleGet)
	mux.HandleFunc("POST /v1/roles/{roleId}/enable", s.handleRoleEnable)
	mux.HandleFunc("POST /v1/roles/{roleId}/disable", s.handleRoleDisable)
	mux.HandleFunc("GET /v1/styles", s.handleStyleList)
	mux.HandleFunc("POST /v1/styles", s.handleStyleImport)
	mux.HandleFunc("GET /v1/styles/{styleId}", s.handleStyleGet)
	mux.HandleFunc("POST /v1/styles/{styleId}/enable", s.handleStyleEnable)
	mux.HandleFunc("POST /v1/styles/{styleId}/disable", s.handleStyleDisable)
	return &http.Server{Addr: addr, Handler: mux}
}

func noStore(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

func noStoreHandler(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h(w, r)
	}
}

func (s *Server) handleWebIndex(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, webAssets, "index.html")
}

func (s *Server) handleIMTestPage(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, webAssets, "im-test.html")
}

func (s *Server) addTraceSink(fn func(run.Trace)) (remove func()) {
	s.traceSinksMu.Lock()
	defer s.traceSinksMu.Unlock()
	s.traceSinkSeq++
	id := fmt.Sprintf("sink-%d", s.traceSinkSeq)
	s.traceSinks[id] = fn
	return func() {
		s.traceSinksMu.Lock()
		delete(s.traceSinks, id)
		s.traceSinksMu.Unlock()
	}
}

func (s *Server) dispatchTrace(tr run.Trace) {
	s.traceSinksMu.Lock()
	defer s.traceSinksMu.Unlock()
	for _, fn := range s.traceSinks {
		fn(tr)
	}
}
