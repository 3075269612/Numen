package skills

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"numen/internal/core/tool"
)

// Manager tracks installed/enabled skills under a local skills root.
type Manager struct {
	mu           sync.Mutex
	Root         string
	RegistryPath string
}

type registryFile struct {
	Enabled   map[string]bool   `json:"enabled,omitempty"`
	Installed map[string]bool   `json:"installed,omitempty"`
	Status    map[string]string `json:"status,omitempty"`
	Trace     map[string]string `json:"trace,omitempty"`
}

func (m *Manager) list() ([]string, error) {
	if _, err := os.Stat(m.Root); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	entries, err := os.ReadDir(m.Root)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(m.Root, e.Name(), "SKILL.md")); err == nil {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func (m *Manager) read() (registryFile, error) {
	reg := registryFile{Enabled: map[string]bool{}, Installed: map[string]bool{}, Status: map[string]string{}, Trace: map[string]string{}}
	if m.RegistryPath == "" {
		return reg, nil
	}
	b, err := os.ReadFile(m.RegistryPath)
	if err != nil {
		if os.IsNotExist(err) {
			return reg, nil
		}
		return reg, err
	}
	if len(b) == 0 {
		return reg, nil
	}
	if err := json.Unmarshal(b, &reg); err != nil {
		return reg, err
	}
	if reg.Enabled == nil {
		reg.Enabled = map[string]bool{}
	}
	if reg.Installed == nil {
		reg.Installed = map[string]bool{}
	}
	if reg.Status == nil {
		reg.Status = map[string]string{}
	}
	if reg.Trace == nil {
		reg.Trace = map[string]string{}
	}
	return reg, nil
}

func (m *Manager) write(reg registryFile) error {
	if m.RegistryPath == "" {
		return nil
	}
	b, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.RegistryPath), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(m.RegistryPath), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, m.RegistryPath)
}

// SkillsListToolHandler lists available skills.
type SkillsListToolHandler struct {
	Manager *Manager
}

func (h *SkillsListToolHandler) Name() string { return "skills_list" }

func (h *SkillsListToolHandler) Risk() tool.RiskLevel { return tool.RiskLow }

func (h *SkillsListToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "skills_list",
		Description: "List available local skills.",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		RiskLevel:        tool.RiskLow,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *SkillsListToolHandler) Run(_ context.Context, _ map[string]any) tool.Result {
	if h.Manager == nil {
		return tool.Error(tool.KindToolError, "SKILLS_UNAVAILABLE", "skills manager not configured")
	}
	names, err := h.Manager.list()
	if err != nil {
		return tool.Error(tool.KindToolError, "SKILLS_LIST_FAILED", err.Error())
	}
	reg, err := h.Manager.read()
	if err != nil {
		return tool.Error(tool.KindToolError, "SKILLS_LIST_FAILED", err.Error())
	}
	items := make([]map[string]any, 0, len(names))
	for _, n := range names {
		items = append(items, map[string]any{
			"name":    n,
			"enabled": reg.Enabled[n],
		})
	}
	return tool.Success(map[string]any{"skills": items})
}

// SkillViewToolHandler shows a skill's SKILL.md content.
type SkillViewToolHandler struct {
	Manager *Manager
}

func (h *SkillViewToolHandler) Name() string { return "skills_view" }

func (h *SkillViewToolHandler) Risk() tool.RiskLevel { return tool.RiskLow }

func (h *SkillViewToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "skills_view",
		Description: "View a skill's SKILL.md content.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name": map[string]any{"type": "string", "description": "Skill name"},
			},
			"required": []any{"name"},
		},
		RiskLevel:        tool.RiskLow,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *SkillViewToolHandler) Run(_ context.Context, input map[string]any) tool.Result {
	name, _ := input["name"].(string)
	if h.Manager == nil {
		return tool.Error(tool.KindToolError, "SKILLS_UNAVAILABLE", "skills manager not configured")
	}
	if !safeSkillName(name) {
		return tool.Error(tool.KindInvalid, "INVALID_SKILL_NAME", "invalid skill name")
	}
	content, err := os.ReadFile(filepath.Join(h.Manager.Root, name, "SKILL.md"))
	if err != nil {
		return tool.Error(tool.KindToolError, "SKILL_NOT_FOUND", err.Error())
	}
	return tool.Success(map[string]any{"name": name, "content": string(content)})
}

// SkillManageToolHandler enables/disables/installs/uninstalls skills.
type SkillManageToolHandler struct {
	Manager *Manager
}

func (h *SkillManageToolHandler) Name() string { return "skills_manage" }

func (h *SkillManageToolHandler) Risk() tool.RiskLevel { return tool.RiskMedium }

func (h *SkillManageToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "skills_manage",
		Description: "Enable, disable, install, or uninstall a local skill.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"op":   map[string]any{"type": "string", "enum": []any{"enable", "disable", "install", "uninstall"}},
				"name": map[string]any{"type": "string", "description": "Skill name"},
				"path": map[string]any{"type": "string", "description": "Relative skill directory for install"},
			},
			"required": []any{"op", "name"},
		},
		RiskLevel:        tool.RiskMedium,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *SkillManageToolHandler) Run(_ context.Context, input map[string]any) tool.Result {
	op, _ := input["op"].(string)
	name, _ := input["name"].(string)
	if h.Manager == nil {
		return tool.Error(tool.KindToolError, "SKILLS_UNAVAILABLE", "skills manager not configured")
	}
	if !safeSkillName(name) {
		return tool.Error(tool.KindInvalid, "INVALID_SKILL_NAME", "invalid skill name")
	}
	h.Manager.mu.Lock()
	defer h.Manager.mu.Unlock()
	reg, err := h.Manager.read()
	if err != nil {
		return tool.Error(tool.KindToolError, "SKILLS_MANAGE_FAILED", err.Error())
	}
	switch op {
	case "enable", "disable":
		names, err := h.Manager.list()
		if err != nil {
			return tool.Error(tool.KindToolError, "SKILLS_MANAGE_FAILED", err.Error())
		}
		if !contains(names, name) {
			return tool.Error(tool.KindInvalid, "SKILL_NOT_FOUND", "skill not found")
		}
		reg.Enabled[name] = op == "enable"
	case "install":
		path, _ := input["path"].(string)
		if path == "" || filepath.IsAbs(path) {
			return tool.Error(tool.KindInvalid, "INVALID_SKILL_PATH", "path required for install")
		}
		resolved := filepath.Join(h.Manager.Root, filepath.FromSlash(path))
		rel, err := filepath.Rel(h.Manager.Root, resolved)
		if err != nil || strings.HasPrefix(rel, "..") {
			return tool.Error(tool.KindDenied, "SKILL_PATH_ESCAPE", "skill path escapes skills root")
		}
		if _, err := os.Stat(filepath.Join(resolved, "SKILL.md")); err != nil {
			return tool.Error(tool.KindInvalid, "SKILL_NOT_FOUND", "SKILL.md not found at path")
		}
		reg.Installed[rel] = true
		reg.Enabled[name] = true
	case "uninstall":
		if !reg.Installed[name] {
			return tool.Error(tool.KindInvalid, "SKILL_NOT_INSTALLED", "skill is not installed")
		}
		delete(reg.Installed, name)
		delete(reg.Enabled, name)
	default:
		return tool.Error(tool.KindInvalid, "INVALID_OP", "unknown op")
	}
	if err := h.Manager.write(reg); err != nil {
		return tool.Error(tool.KindToolError, "SKILLS_MANAGE_FAILED", err.Error())
	}
	return tool.Success(map[string]any{"op": op, "name": name})
}

func safeSkillName(name string) bool {
	if name == "" || strings.ContainsAny(name, "/\\.") {
		return false
	}
	return true
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
