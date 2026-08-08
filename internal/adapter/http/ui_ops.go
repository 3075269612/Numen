package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	evaljson "numen/internal/adapter/eval/json"
	"numen/internal/core/tool"
)

func (s *Server) requireOperator(w http.ResponseWriter, r *http.Request) bool {
	lt, ok := uiIdentityFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "denied", "TOKEN_REQUIRED", "missing authenticated identity")
		return false
	}
	if !lt.Operator {
		writeError(w, http.StatusForbidden, "denied", "OPERATOR_REQUIRED", "operator permission required")
		return false
	}
	return true
}

func (s *Server) handleUIEvalReports(w http.ResponseWriter, r *http.Request) {
	if !s.requireOperator(w, r) {
		return
	}
	dir := s.App.ReportsDir
	if dir == "" {
		dir = "reports"
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "REPORTS_DIR_MISSING", err.Error())
		return
	}
	reports := make([]map[string]any, 0)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		rep, lerr := evaljson.LoadReport(filepath.Join(dir, e.Name()))
		if lerr != nil {
			continue
		}
		reports = append(reports, map[string]any{
			"name":        e.Name(),
			"generatedAt": rep.GeneratedAt,
		})
	}
	sort.Slice(reports, func(i, j int) bool {
		return reports[i]["name"].(string) < reports[j]["name"].(string)
	})
	writeSuccess(w, http.StatusOK, map[string]any{"reports": reports})
}

func (s *Server) handleUIEvalReportGet(w http.ResponseWriter, r *http.Request) {
	if !s.requireOperator(w, r) {
		return
	}
	name := filepath.Base(r.PathValue("name"))
	if name == "" || name == "." || name == string(filepath.Separator) {
		writeError(w, http.StatusBadRequest, "invalid", "REPORT_NAME_INVALID", "invalid report name")
		return
	}
	dir := s.App.ReportsDir
	if dir == "" {
		dir = "reports"
	}
	rep, err := evaljson.LoadReport(filepath.Join(dir, name))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "REPORT_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, rep)
}

func (s *Server) handleUIGovernance(w http.ResponseWriter, r *http.Request) {
	if !s.requireOperator(w, r) {
		return
	}
	gc := s.App.Governance
	writeSuccess(w, http.StatusOK, map[string]any{
		"maxRisk":         string(gc.MaxRisk),
		"approvalEnabled": gc.ApprovalEnabled,
		"approvalTimeout": gc.ApprovalTimeout,
		"approvers":       gc.Approvers,
		"operatorUsers":   gc.OperatorUsers,
		"sandbox": map[string]any{
			"baseDir":          gc.Sandbox.BaseDir,
			"maxReadBytes":     gc.Sandbox.MaxReadBytes,
			"maxWriteBytes":    gc.Sandbox.MaxWriteBytes,
			"allowedEncodings": gc.Sandbox.AllowedEncodings,
			"writeFormats":     gc.Sandbox.AllowedWriteFormats,
		},
	})
}

func (s *Server) handleUIToolExecutions(w http.ResponseWriter, r *http.Request) {
	if !s.requireOperator(w, r) {
		return
	}
	if s.App.Executions == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "EXECUTIONS_UNAVAILABLE", "execution store not configured")
		return
	}
	execQuery, err := toolExecQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "PAGINATION_INVALID", err.Error())
		return
	}
	records, err := s.App.Executions.ListAll(execQuery)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "tool_error", "EXECUTIONS_LIST_FAILED", err.Error())
		return
	}
	page := tool.PageToolRecords(records, execQuery)
	writeSuccess(w, http.StatusOK, map[string]any{"records": page.Items, "page": page.Page, "pageSize": page.PageSize, "total": page.Total})
}
