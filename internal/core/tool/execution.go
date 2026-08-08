package tool

import (
	"time"

	"numen/internal/core/entry"
)

// ToolExecutionRecord is the persisted per-call execution record.
type ToolExecutionRecord struct {
	RecordID            string         `json:"recordId"`
	RunID               string         `json:"runId"`
	SessionID           string         `json:"sessionId"`
	UserID              string         `json:"userId"`
	RoleID              string         `json:"roleId,omitempty"`
	Entry               entry.Source   `json:"entry,omitempty"`
	CallID              string         `json:"callId"`
	ToolName            string         `json:"toolName"`
	Status              ResultStatus   `json:"status"`
	Code                string         `json:"code,omitempty"`
	Arguments           map[string]any `json:"arguments,omitempty"`
	ModelVisibleContent string         `json:"modelVisibleContent,omitempty"`
	ErrorMessage        string         `json:"errorMessage,omitempty"`
	ResultSummary       string         `json:"resultSummary,omitempty"`
	ArtifactRef         string         `json:"artifactRef,omitempty"`
	TraceID             string         `json:"traceId,omitempty"`
	StartedAt           time.Time      `json:"startedAt,omitempty"`
	FinishedAt          time.Time      `json:"finishedAt,omitempty"`
}

// ToolExecutionStore persists and queries tool execution records.
type ToolExecutionStore interface {
	Record(ToolExecutionRecord) error
	ListAll(query ...ToolQuery) ([]ToolExecutionRecord, error)
	FindByRun(runID string, query ...ToolQuery) ([]ToolExecutionRecord, error)
	FindBySession(sessionID string, query ...ToolQuery) ([]ToolExecutionRecord, error)
	FindByTool(toolName string, query ...ToolQuery) ([]ToolExecutionRecord, error)
	FindByCall(callID string) (ToolExecutionRecord, error)
}

// ToolQuery is the pagination contract for tool execution queries.
type ToolQuery struct {
	Page     int
	PageSize int
}

// Normalize returns safe page and pageSize values.
func (q ToolQuery) Normalize() (page, pageSize int) {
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

// ToolExecutionPage is the paginated tool execution response.
type ToolExecutionPage struct {
	Page     int                   `json:"page"`
	PageSize int                   `json:"pageSize"`
	Total    int                   `json:"total"`
	Items    []ToolExecutionRecord `json:"items"`
}

// PageToolRecords slices an ordered execution list using a ToolQuery.
func PageToolRecords(all []ToolExecutionRecord, query ToolQuery) ToolExecutionPage {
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
	return ToolExecutionPage{
		Page:     page,
		PageSize: pageSize,
		Total:    total,
		Items:    append([]ToolExecutionRecord(nil), all[start:end]...),
	}
}
