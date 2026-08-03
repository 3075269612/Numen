package skills

import (
	"context"

	"numen/internal/core/run"
	"numen/internal/core/skill"
	"numen/internal/core/tool"
)

// CoreSkillsListToolHandler returns the core skill index.
type CoreSkillsListToolHandler struct {
	Store skill.SkillStore
}

func (h *CoreSkillsListToolHandler) Name() string         { return "skills_list" }
func (h *CoreSkillsListToolHandler) Risk() tool.RiskLevel { return tool.RiskLow }
func (h *CoreSkillsListToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name: "skills_list", Description: "List available skill indexes.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   tool.RiskLow, Source: tool.SourceBuiltin, EnabledByDefault: true,
	}
}
func (h *CoreSkillsListToolHandler) Run(_ context.Context, _ map[string]any) tool.Result {
	if h.Store == nil {
		return tool.Error(tool.KindToolError, "SKILLS_UNAVAILABLE", "skill store not configured")
	}
	entries, err := h.Store.Index()
	if err != nil {
		return tool.Error(tool.KindToolError, "SKILLS_LIST_FAILED", err.Error())
	}
	return tool.Success(map[string]any{"skills": entries})
}

// CoreSkillViewToolHandler loads one full skill document.
type CoreSkillViewToolHandler struct {
	Store skill.SkillStore
}

func (h *CoreSkillViewToolHandler) Name() string         { return "skills_view" }
func (h *CoreSkillViewToolHandler) Risk() tool.RiskLevel { return tool.RiskLow }
func (h *CoreSkillViewToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name: "skills_view", Description: "View a skill's full SKILL.md content.",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"name": map[string]any{"type": "string"}},
			"required":   []any{"name"},
		},
		RiskLevel: tool.RiskLow, Source: tool.SourceBuiltin, EnabledByDefault: true,
	}
}
func (h *CoreSkillViewToolHandler) Run(_ context.Context, input map[string]any) tool.Result {
	if h.Store == nil {
		return tool.Error(tool.KindToolError, "SKILLS_UNAVAILABLE", "skill store not configured")
	}
	name, _ := input["name"].(string)
	doc, err := h.Store.Load(name)
	if err != nil {
		return tool.Error(tool.KindNotFound, "SKILL_NOT_FOUND", err.Error())
	}
	return tool.Success(map[string]any{"name": doc.Name, "content": doc.Body})
}

// CoreSkillManageToolHandler manages skill lifecycle through the core store.
type CoreSkillManageToolHandler struct {
	Store  skill.SkillStore
	Legacy *Manager
}

func (h *CoreSkillManageToolHandler) Name() string         { return "skills_manage" }
func (h *CoreSkillManageToolHandler) Risk() tool.RiskLevel { return tool.RiskMedium }
func (h *CoreSkillManageToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name: "skills_manage", Description: "Enable, disable, install, or uninstall a skill.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"op":   map[string]any{"type": "string", "enum": []any{"enable", "disable", "install", "uninstall"}},
				"name": map[string]any{"type": "string"},
				"path": map[string]any{"type": "string"},
			},
			"required": []any{"op", "name"},
		},
		RiskLevel: tool.RiskMedium, Source: tool.SourceBuiltin, EnabledByDefault: true,
	}
}
func (h *CoreSkillManageToolHandler) Run(_ context.Context, input map[string]any) tool.Result {
	if h.Store == nil {
		return tool.Error(tool.KindToolError, "SKILLS_UNAVAILABLE", "skill store not configured")
	}
	op, _ := input["op"].(string)
	name, _ := input["name"].(string)
	path, _ := input["path"].(string)
	traceID := run.NewTraceID()
	var err error
	switch op {
	case "enable":
		err = h.Store.Enable(name, traceID)
	case "disable":
		err = h.Store.Disable(name, traceID)
	case "install":
		if h.Legacy == nil {
			return tool.Error(tool.KindToolError, "SKILLS_UNAVAILABLE", "legacy manager not configured")
		}
		err = h.Legacy.Install(name, path)
	case "uninstall":
		if h.Legacy == nil {
			return tool.Error(tool.KindToolError, "SKILLS_UNAVAILABLE", "legacy manager not configured")
		}
		err = h.Legacy.Uninstall(name)
	default:
		return tool.Error(tool.KindInvalid, "INVALID_OP", "unknown op")
	}
	if err != nil {
		return tool.Error(tool.KindInvalid, "SKILLS_MANAGE_FAILED", err.Error())
	}
	return tool.Success(map[string]any{"op": op, "name": name})
}
