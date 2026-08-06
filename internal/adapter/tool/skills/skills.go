package skills

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"numen/internal/core/memory"
	"numen/internal/core/run"
	coreskill "numen/internal/core/skill"
	"numen/internal/core/tool"
)

// Manager tracks installed/enabled skills under a local skills root.
type Manager struct {
	mu           sync.Mutex
	Root         string
	RegistryPath string
	Traces       run.TraceStore
	Embedder     memory.EmbeddingProvider
	Now          func() time.Time
}

type registryFile struct {
	Enabled   map[string]bool                    `json:"enabled,omitempty"`
	Installed map[string]bool                    `json:"installed,omitempty"`
	Status    map[string]string                  `json:"status,omitempty"`
	Trace     map[string]string                  `json:"trace,omitempty"`
	Pinned    map[string]bool                    `json:"pinned,omitempty"`
	Stats     map[string]coreskill.SkillStats    `json:"stats,omitempty"`
	Sources   map[string][]coreskill.SkillSource `json:"sources,omitempty"`
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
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
	reg := registryFile{
		Enabled:   map[string]bool{},
		Installed: map[string]bool{},
		Status:    map[string]string{},
		Trace:     map[string]string{},
		Pinned:    map[string]bool{},
		Stats:     map[string]coreskill.SkillStats{},
		Sources:   map[string][]coreskill.SkillSource{},
	}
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
	if reg.Pinned == nil {
		reg.Pinned = map[string]bool{}
	}
	if reg.Stats == nil {
		reg.Stats = map[string]coreskill.SkillStats{}
	}
	if reg.Sources == nil {
		reg.Sources = map[string][]coreskill.SkillSource{}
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
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, m.RegistryPath)
}

func (m *Manager) trace(action string, detail map[string]any, traceID string) {
	if m.Traces == nil {
		return
	}
	_ = m.Traces.Append(run.Trace{
		TraceID:   traceID,
		Kind:      "skill",
		Action:    action,
		Detail:    detail,
		Timestamp: m.now(),
	})
}

func (m *Manager) Index() ([]coreskill.SkillIndexEntry, error) {
	names, err := m.list()
	if err != nil {
		return nil, err
	}
	reg, err := m.read()
	if err != nil {
		return nil, err
	}
	out := make([]coreskill.SkillIndexEntry, 0, len(names))
	for _, name := range names {
		status := coreskill.SkillDisabled
		if reg.Enabled[name] {
			status = coreskill.SkillActive
		}
		if s := reg.Status[name]; s != "" {
			status = coreskill.SkillStatus(s)
		}
		meta := m.meta(name)
		stats := reg.Stats[name]
		out = append(out, coreskill.SkillIndexEntry{
			SkillID:       name,
			Name:          meta.Name,
			Description:   meta.Description,
			Status:        status,
			Enabled:       status == coreskill.SkillActive,
			Pinned:        reg.Pinned[name],
			SourceTraceID: reg.Trace[name],
			UseCount:      stats.UseCount,
			LastUsedAt:    stats.LastUsedAt,
		})
	}
	return out, nil
}

func (m *Manager) Load(skillID string) (coreskill.SkillDocument, error) {
	if !safeSkillName(skillID) {
		return coreskill.SkillDocument{}, coreskill.ErrNotFound
	}
	body, err := os.ReadFile(filepath.Join(m.Root, skillID, "SKILL.md"))
	if err != nil {
		return coreskill.SkillDocument{}, coreskill.ErrNotFound
	}
	reg, _ := m.read()
	status := coreskill.SkillDisabled
	if reg.Enabled[skillID] {
		status = coreskill.SkillActive
	}
	if s := reg.Status[skillID]; s != "" {
		status = coreskill.SkillStatus(s)
	}
	meta := parseSkillMeta(string(body), skillID)
	history := []string{}
	if reg.Trace[skillID] != "" {
		history = appendUnique(history, reg.Trace[skillID])
	}
	return coreskill.SkillDocument{
		SkillID:        skillID,
		Name:           meta.Name,
		Description:    meta.Description,
		Body:           string(body),
		Status:         status,
		Enabled:        status == coreskill.SkillActive,
		Pinned:         reg.Pinned[skillID],
		SourceTraceID:  reg.Trace[skillID],
		SourceTraceIDs: history,
	}, nil
}

func (m *Manager) CreateDraft(doc coreskill.SkillDocument) error {
	if !safeSkillName(doc.SkillID) {
		return coreskill.ErrNotFound
	}
	if doc.SourceTraceID == "" {
		return errors.New("sourceTraceId required for skill draft")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	dir := filepath.Join(m.Root, doc.SkillID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "SKILL.md")
	if _, err := os.Stat(path); err != nil {
		if err := writeSkillFile(path, doc.Body); err != nil {
			return err
		}
	}
	reg, err := m.read()
	if err != nil {
		return err
	}
	reg.Status[doc.SkillID] = string(coreskill.SkillDraft)
	reg.Enabled[doc.SkillID] = false
	if doc.SourceTraceID != "" {
		reg.Trace[doc.SkillID] = doc.SourceTraceID
	}
	reg.Sources[doc.SkillID] = append(reg.Sources[doc.SkillID], coreskill.SkillSource{
		TraceID:    doc.SourceTraceID,
		Action:     coreskill.SkillActionDraft,
		RecordedAt: m.now(),
	})
	return m.write(reg)
}

func (m *Manager) Enable(skillID, sourceTraceID string) error {
	return m.setState(skillID, coreskill.SkillActive, true, sourceTraceID, coreskill.SkillActionEnable)
}

func (m *Manager) Disable(skillID, sourceTraceID string) error {
	return m.setState(skillID, coreskill.SkillDisabled, false, sourceTraceID, coreskill.SkillActionDisable)
}

func (m *Manager) setState(skillID string, status coreskill.SkillStatus, enabled bool, sourceTraceID string, action coreskill.SkillSourceAction) error {
	if !safeSkillName(skillID) {
		return coreskill.ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	reg, err := m.read()
	if err != nil {
		return err
	}
	reg.Status[skillID] = string(status)
	reg.Enabled[skillID] = enabled
	if sourceTraceID != "" {
		reg.Trace[skillID] = sourceTraceID
	}
	if err := m.recordEventLocked(reg, skillID, action, sourceTraceID, ""); err != nil {
		return err
	}
	return m.write(reg)
}

func (m *Manager) Patch(doc coreskill.SkillDocument, sourceTraceID string) error {
	if !safeSkillName(doc.SkillID) {
		return coreskill.ErrNotFound
	}
	if sourceTraceID == "" {
		return errors.New("sourceTraceId required for skill patch")
	}
	if strings.TrimSpace(doc.Body) == "" {
		return errors.New("skill body required for patch")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	path := filepath.Join(m.Root, doc.SkillID, "SKILL.md")
	if _, err := os.Stat(path); err != nil {
		return coreskill.ErrNotFound
	}
	if err := writeSkillFile(path, doc.Body); err != nil {
		return err
	}
	reg, err := m.read()
	if err != nil {
		return err
	}
	if err := m.recordEventLocked(reg, doc.SkillID, coreskill.SkillActionPatch, sourceTraceID, ""); err != nil {
		return err
	}
	return m.write(reg)
}

func (m *Manager) Archive(skillID, sourceTraceID string) error {
	if !safeSkillName(skillID) {
		return coreskill.ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	reg, err := m.read()
	if err != nil {
		return err
	}
	if reg.Status[skillID] == string(coreskill.SkillArchived) {
		return nil
	}
	reg.Status[skillID] = string(coreskill.SkillArchived)
	reg.Enabled[skillID] = false
	if err := m.recordEventLocked(reg, skillID, coreskill.SkillActionArchive, sourceTraceID, ""); err != nil {
		return err
	}
	return m.write(reg)
}

func (m *Manager) Pin(skillID, sourceTraceID string) error {
	return m.setPinned(skillID, true, sourceTraceID, coreskill.SkillActionPin)
}

func (m *Manager) Unpin(skillID, sourceTraceID string) error {
	return m.setPinned(skillID, false, sourceTraceID, coreskill.SkillActionUnpin)
}

func (m *Manager) setPinned(skillID string, pinned bool, sourceTraceID string, action coreskill.SkillSourceAction) error {
	if !safeSkillName(skillID) {
		return coreskill.ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	reg, err := m.read()
	if err != nil {
		return err
	}
	if reg.Status[skillID] == string(coreskill.SkillArchived) {
		return errors.New("archived skill cannot be pinned")
	}
	reg.Pinned[skillID] = pinned
	if err := m.recordEventLocked(reg, skillID, action, sourceTraceID, ""); err != nil {
		return err
	}
	return m.write(reg)
}

func (m *Manager) Stats(skillID string) (coreskill.SkillStats, error) {
	if !safeSkillName(skillID) {
		return coreskill.SkillStats{}, coreskill.ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	reg, err := m.read()
	if err != nil {
		return coreskill.SkillStats{}, err
	}
	if _, err := os.Stat(filepath.Join(m.Root, skillID, "SKILL.md")); err != nil {
		return coreskill.SkillStats{}, coreskill.ErrNotFound
	}
	stats := reg.Stats[skillID]
	stats.SkillID = skillID
	stats.Pinned = reg.Pinned[skillID]
	stats.Sources = append([]coreskill.SkillSource(nil), reg.Sources[skillID]...)
	m.trace(run.SkillStats, map[string]any{"skillId": skillID}, run.NewTraceID())
	return stats, nil
}

func (m *Manager) RecordUse(skillID string, source coreskill.SkillSource) error {
	if !safeSkillName(skillID) {
		return coreskill.ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	reg, err := m.read()
	if err != nil {
		return err
	}
	if reg.Status[skillID] == string(coreskill.SkillArchived) {
		return nil
	}
	if _, err := os.Stat(filepath.Join(m.Root, skillID, "SKILL.md")); err != nil {
		return coreskill.ErrNotFound
	}
	if source.Action == "" {
		source.Action = coreskill.SkillActionUse
	}
	if source.TraceID == "" {
		source.TraceID = run.NewTraceID()
	}
	source.RecordedAt = m.now()
	stats := reg.Stats[skillID]
	stats.SkillID = skillID
	stats.UseCount++
	stats.LastUsedAt = source.RecordedAt
	stats.Pinned = reg.Pinned[skillID]
	reg.Stats[skillID] = stats
	reg.Sources[skillID] = append(reg.Sources[skillID], source)
	m.trace(run.SkillUse, map[string]any{"skillId": skillID, "action": source.Action}, source.TraceID)
	return m.write(reg)
}

func (m *Manager) Similar(threshold float64) ([]coreskill.SkillSimilaritySuggestion, error) {
	docs, err := m.documents()
	if err != nil {
		return nil, err
	}
	suggestions := SuggestSimilar(context.Background(), docs, threshold, m.Embedder)
	m.trace(run.SkillSimilar, map[string]any{"threshold": threshold, "count": len(suggestions)}, run.NewTraceID())
	return suggestions, nil
}

func (m *Manager) documents() ([]coreskill.SkillDocument, error) {
	names, err := m.list()
	if err != nil {
		return nil, err
	}
	reg, err := m.read()
	if err != nil {
		return nil, err
	}
	out := make([]coreskill.SkillDocument, 0, len(names))
	for _, name := range names {
		if reg.Status[name] == string(coreskill.SkillArchived) {
			continue
		}
		body, err := os.ReadFile(filepath.Join(m.Root, name, "SKILL.md"))
		if err != nil {
			continue
		}
		meta := parseSkillMeta(string(body), name)
		out = append(out, coreskill.SkillDocument{
			SkillID:     name,
			Name:        meta.Name,
			Description: meta.Description,
			Body:        string(body),
		})
	}
	return out, nil
}

func (m *Manager) meta(name string) skillMeta {
	body, err := os.ReadFile(filepath.Join(m.Root, name, "SKILL.md"))
	if err != nil {
		return skillMeta{Name: name}
	}
	return parseSkillMeta(string(body), name)
}

func (m *Manager) recordEventLocked(reg registryFile, skillID string, action coreskill.SkillSourceAction, sourceTraceID, userID string) error {
	eventID := run.NewTraceID()
	event := coreskill.SkillSource{
		UserID:     userID,
		TraceID:    eventID,
		Action:     action,
		RecordedAt: m.now(),
	}
	reg.Sources[skillID] = append(reg.Sources[skillID], event)
	stats := reg.Stats[skillID]
	stats.SkillID = skillID
	switch action {
	case coreskill.SkillActionEnable:
		stats.EnableCount++
	case coreskill.SkillActionPatch:
		stats.PatchCount++
	case coreskill.SkillActionArchive:
		stats.ArchiveCount++
	case coreskill.SkillActionPin, coreskill.SkillActionUnpin:
		stats.PinCount++
	}
	reg.Stats[skillID] = stats
	m.trace(runAction(action), map[string]any{"skillId": skillID, "action": action}, eventID)
	return nil
}

func runAction(action coreskill.SkillSourceAction) string {
	switch action {
	case coreskill.SkillActionEnable:
		return run.SkillEnable
	case coreskill.SkillActionPatch:
		return run.SkillPatch
	case coreskill.SkillActionArchive:
		return run.SkillArchive
	case coreskill.SkillActionPin:
		return run.SkillPin
	case coreskill.SkillActionUnpin:
		return run.SkillUnpin
	default:
		return string(action)
	}
}

func (m *Manager) Install(name, path string) error {
	if !safeSkillName(name) {
		return coreskill.ErrNotFound
	}
	if path == "" || filepath.IsAbs(path) {
		return coreskill.ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	resolved := filepath.Join(m.Root, filepath.FromSlash(path))
	rel, err := filepath.Rel(m.Root, resolved)
	if err != nil || rel == ".." || len(rel) > 2 && rel[:3] == ".."+string(filepath.Separator) {
		return coreskill.ErrNotFound
	}
	if _, err := os.Stat(filepath.Join(resolved, "SKILL.md")); err != nil {
		return coreskill.ErrNotFound
	}
	reg, err := m.read()
	if err != nil {
		return err
	}
	reg.Installed[name] = true
	reg.Enabled[name] = true
	reg.Status[name] = string(coreskill.SkillActive)
	return m.write(reg)
}

func (m *Manager) Uninstall(name string) error {
	if !safeSkillName(name) {
		return coreskill.ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	reg, err := m.read()
	if err != nil {
		return err
	}
	delete(reg.Installed, name)
	delete(reg.Enabled, name)
	reg.Status[name] = string(coreskill.SkillDisabled)
	return m.write(reg)
}

type skillMeta struct {
	Name        string
	Description string
}

func parseSkillMeta(content, fallbackID string) skillMeta {
	meta := skillMeta{Name: fallbackID}
	lines := strings.Split(content, "\n")
	if len(lines) >= 2 && strings.TrimSpace(lines[0]) == "---" {
		end := -1
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				end = i
				break
			}
		}
		if end > 0 {
			for _, line := range lines[1:end] {
				key, value, ok := strings.Cut(line, ":")
				if !ok {
					continue
				}
				value = strings.TrimSpace(value)
				switch strings.TrimSpace(key) {
				case "name":
					meta.Name = value
				case "description":
					meta.Description = value
				}
			}
		}
	}
	if meta.Name == "" {
		meta.Name = fallbackID
	}
	if meta.Description == "" {
		meta.Description = summarizeSkill(content)
	}
	return meta
}

func summarizeSkill(content string) string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		line = strings.TrimPrefix(line, "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) > 200 {
			return line[:200] + "..."
		}
		return line
	}
	return ""
}

func writeSkillFile(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(body); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func sourceTraceIDs(sources []coreskill.SkillSource) []string {
	out := make([]string, 0, len(sources))
	for _, s := range sources {
		if s.TraceID != "" {
			out = append(out, s.TraceID)
		}
	}
	return out
}

func appendUnique(list []string, value string) []string {
	for _, v := range list {
		if v == value {
			return list
		}
	}
	return append(list, value)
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
			"pinned":  reg.Pinned[n],
			"status":  reg.Status[n],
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

func (h *SkillViewToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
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
	source := coreskill.SkillSource{Action: coreskill.SkillActionUse}
	if rc, ok := run.RunContextFrom(ctx); ok {
		source.UserID = rc.UserID
		source.SessionID = rc.SessionID
		source.RoleID = rc.RoleID
	}
	_ = h.Manager.RecordUse(name, source)
	return tool.Success(map[string]any{"name": name, "content": string(content)})
}

// SkillManageToolHandler denies lifecycle writes; they require ExperienceApplier source traces.
type SkillManageToolHandler struct {
	Manager *Manager
}

func (h *SkillManageToolHandler) Name() string { return "skills_manage" }

func (h *SkillManageToolHandler) Risk() tool.RiskLevel { return tool.RiskMedium }

func (h *SkillManageToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "skills_manage",
		Description: "Skill lifecycle writes require an authorized source trace.",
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
	_, _ = input["op"].(string)
	return tool.Denied("SKILL_WRITE_UNTRUSTED", "skill lifecycle writes only via ExperienceApplier")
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
