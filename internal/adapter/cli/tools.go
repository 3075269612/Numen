package cli

import (
	"strings"

	"numen/internal/core/tool"
)

// ToolsList prints the model-visible tool definitions for a context.
func (a *App) ToolsList(user, session, runID string, runList []string) {
	if a.Registry == nil {
		Failure("tool_error", "REGISTRY_UNAVAILABLE", "tool registry not configured")
		return
	}
	defs := tool.ListAvailable(a.Registry.ListDefinitions(), user, session, runID, runList, a.Enablement)
	Success(map[string]any{"tools": defs})
}

// ToolsExecutions prints tool execution records for the given filters.
func (a *App) ToolsExecutions(runID, sessionID, toolName, callID string, page, pageSize int) {
	if a.Executions == nil {
		Failure("tool_error", "EXECUTIONS_UNAVAILABLE", "execution store not configured")
		return
	}
	var records []tool.ToolExecutionRecord
	var err error
	query := tool.ToolQuery{Page: page, PageSize: pageSize}
	switch {
	case callID != "":
		var r tool.ToolExecutionRecord
		r, err = a.Executions.FindByCall(callID)
		if err == nil {
			records = []tool.ToolExecutionRecord{r}
		}
	case runID != "":
		records, err = a.Executions.FindByRun(runID)
		if err == nil {
			records = filterExecutions(records, sessionID, toolName)
		}
	case sessionID != "":
		records, err = a.Executions.FindBySession(sessionID)
		if err == nil {
			records = filterExecutions(records, "", toolName)
		}
	case toolName != "":
		records, err = a.Executions.FindByTool(toolName)
	default:
		Failure("invalid", "FILTER_REQUIRED", "runId, sessionId, tool, or callId required")
		return
	}
	if err != nil {
		Failure("not_found", "EXECUTIONS_NOT_FOUND", err.Error())
		return
	}
	pageResult := tool.PageToolRecords(records, query)
	Success(map[string]any{"records": pageResult.Items, "page": pageResult.Page, "pageSize": pageResult.PageSize, "total": pageResult.Total})
}

func filterExecutions(records []tool.ToolExecutionRecord, sessionID, toolName string) []tool.ToolExecutionRecord {
	out := make([]tool.ToolExecutionRecord, 0, len(records))
	for _, r := range records {
		if sessionID != "" && r.SessionID != sessionID {
			continue
		}
		if toolName != "" && r.ToolName != toolName {
			continue
		}
		out = append(out, r)
	}
	return out
}

// ArtifactGet prints one externalized tool artifact.
func (a *App) ArtifactGet(id string) {
	if a.Artifacts == nil {
		Failure("tool_error", "ARTIFACTS_UNAVAILABLE", "artifact store not configured")
		return
	}
	id = strings.TrimPrefix(id, "artifact:")
	art, err := a.Artifacts.Get(id)
	if err != nil {
		Failure("not_found", "ARTIFACT_NOT_FOUND", err.Error())
		return
	}
	Success(art)
}
