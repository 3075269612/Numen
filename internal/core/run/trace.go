package run

import "time"

import "numen/internal/core/entry"

// EventType is the stable typed trace event taxonomy.
type EventType string

const (
	EventRunStarted                EventType = "RUN_STARTED"
	EventPromptBuilt               EventType = "PROMPT_BUILT"
	EventModelRequested            EventType = "MODEL_REQUESTED"
	EventModelResponded            EventType = "MODEL_RESPONDED"
	EventModelFailed               EventType = "MODEL_FAILED"
	EventToolCallParsed            EventType = "TOOL_CALL_PARSED"
	EventToolCallReceived          EventType = "TOOL_CALL_RECEIVED"
	EventToolExecutionStarted      EventType = "TOOL_EXECUTION_STARTED"
	EventToolExecutionFinished     EventType = "TOOL_EXECUTION_FINISHED"
	EventToolExecutionFailed       EventType = "TOOL_EXECUTION_FAILED"
	EventPermissionDenied          EventType = "PERMISSION_DENIED"
	EventContextCompressed         EventType = "CONTEXT_COMPRESSED"
	EventSessionPersisted          EventType = "SESSION_PERSISTED"
	EventBackgroundReviewStarted   EventType = "BACKGROUND_REVIEW_STARTED"
	EventBackgroundReviewFinished  EventType = "BACKGROUND_REVIEW_FINISHED"
	EventFinalResponse             EventType = "FINAL_RESPONSE"
	EventRunFailed                 EventType = "RUN_FAILED"
	EventRunInterrupted            EventType = "RUN_INTERRUPTED"
	EventBudgetExceeded            EventType = "BUDGET_EXCEEDED"
	EventStreamClientDisconnected  EventType = "STREAM_CLIENT_DISCONNECTED"
	EventMcpBridgeRegistered       EventType = "MCP_BRIDGE_REGISTERED"
	EventMcpBridgeRegistrationFail EventType = "MCP_BRIDGE_REGISTRATION_FAILED"
	EventMcpDiscoveryFailed        EventType = "MCP_DISCOVERY_FAILED"
	EventMcpReconnected            EventType = "MCP_RECONNECTED"
	EventMcpCallRetried            EventType = "MCP_CALL_RETRIED"
	EventApprovalRequested         EventType = "APPROVAL_REQUESTED"
	EventApprovalDecided           EventType = "APPROVAL_DECIDED"
	EventAutomationWriteStarted    EventType = "AUTOMATION_WRITE_STARTED"
	EventAutomationWriteFinished   EventType = "AUTOMATION_WRITE_FINISHED"
	EventAutomationWriteDenied     EventType = "AUTOMATION_WRITE_DENIED"
	EventDocumentParseFailed       EventType = "DOCUMENT_PARSE_FAILED"
	EventDocumentWriteCompleted    EventType = "DOCUMENT_WRITE_COMPLETED"
	EventAttachmentReceived        EventType = "ATTACHMENT_RECEIVED"
	EventAttachmentRejected        EventType = "ATTACHMENT_REJECTED"
	EventPersonaChanged            EventType = "PERSONA_CHANGED"
	EventPersonaDenied             EventType = "PERSONA_DENIED"
	EventPersonaResolved           EventType = "PERSONA_RESOLVED"
	EventIMConversationChanged     EventType = "IM_CONVERSATION_CHANGED"
)

// Memory trace action names for semantic recall, dedupe, and fallback.
const (
	MemorySemanticSearch   = "memory_semantic_search"
	MemoryRerank           = "memory_rerank"
	MemoryFusion           = "memory_fusion"
	MemorySemanticFallback = "memory_semantic_fallback"
	MemoryDedupe           = "memory_dedupe"
	MemoryDedupeFallback   = "memory_dedupe_fallback"
	MemoryWriteCreated     = "memory_write_created"
	MemoryWriteUpdated     = "memory_write_updated"
	MemoryWriteDuplicate   = "memory_write_duplicate"
)

// Skill and review trace action names.
const (
	SkillUse        = "skill_use"
	SkillEnable     = "skill_enable"
	SkillPatch      = "skill_patch"
	SkillArchive    = "skill_archive"
	SkillPin        = "skill_pin"
	SkillUnpin      = "skill_unpin"
	SkillStats      = "skill_stats"
	SkillSimilar    = "skill_similar"
	ReviewTriggered = "review_triggered"
	ReviewSkipped   = "review_skipped"
)

// Trace is the observable record for runs, tools, permissions, and approvals.
type Trace struct {
	TraceID   string         `json:"traceId"`
	RunID     string         `json:"runId"`
	SessionID string         `json:"sessionId"`
	UserID    string         `json:"userId"`
	RoleID    string         `json:"roleId,omitempty"`
	Entry     entry.Source   `json:"entry,omitempty"`
	Step      int            `json:"step"`
	EventType EventType      `json:"eventType"`
	Payload   map[string]any `json:"payload,omitempty"`
	Kind      string         `json:"kind,omitempty"`
	Action    string         `json:"action,omitempty"`
	Detail    map[string]any `json:"detail,omitempty"`
	Timestamp time.Time      `json:"timestamp"`
}

// TraceStore persists and queries traces.
type TraceStore interface {
	Append(Trace) error
	ListAll(query ...TraceQuery) ([]Trace, error)
	ListByRun(runID string, query ...TraceQuery) ([]Trace, error)
	ListBySession(sessionID string, query ...TraceQuery) ([]Trace, error)
	Get(traceID string) (Trace, error)
}

// TraceQuery is the pagination contract for trace queries.
type TraceQuery struct {
	Page     int
	PageSize int
}

// Normalize returns safe page and pageSize values.
func (q TraceQuery) Normalize() (page, pageSize int) {
	page = q.Page
	if page < 1 {
		page = 1
	}
	pageSize = q.PageSize
	if pageSize < 1 {
		pageSize = 100
	}
	if pageSize > 500 {
		pageSize = 500
	}
	return page, pageSize
}

// TracePage is the paginated trace response.
type TracePage struct {
	Page     int     `json:"page"`
	PageSize int     `json:"pageSize"`
	Total    int     `json:"total"`
	Items    []Trace `json:"items"`
}

// PageTraces slices a fully ordered trace list using a TraceQuery.
func PageTraces(all []Trace, query TraceQuery) TracePage {
	page, pageSize := query.Normalize()
	total := len(all)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return TracePage{
		Page:     page,
		PageSize: pageSize,
		Total:    total,
		Items:    append([]Trace(nil), all[start:end]...),
	}
}
