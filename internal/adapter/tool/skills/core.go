package skills

import (
	"errors"
	"os"
	"path/filepath"

	"numen/internal/core/skill"
)

// Index returns active and disabled skill index entries.
func (m *Manager) Index() ([]skill.SkillIndexEntry, error) {
	names, err := m.list()
	if err != nil {
		return nil, err
	}
	reg, err := m.read()
	if err != nil {
		return nil, err
	}
	out := make([]skill.SkillIndexEntry, 0, len(names))
	for _, name := range names {
		status := skill.SkillDisabled
		if reg.Enabled[name] {
			status = skill.SkillActive
		}
		if s := reg.Status[name]; s != "" {
			status = skill.SkillStatus(s)
		}
		out = append(out, skill.SkillIndexEntry{
			SkillID: name,
			Name:    name,
			Status:  status,
			Enabled: status == skill.SkillActive,
		})
	}
	return out, nil
}

// Load returns the full SKILL.md document.
func (m *Manager) Load(skillID string) (skill.SkillDocument, error) {
	if !safeSkillName(skillID) {
		return skill.SkillDocument{}, skill.ErrNotFound
	}
	body, err := os.ReadFile(filepath.Join(m.Root, skillID, "SKILL.md"))
	if err != nil {
		return skill.SkillDocument{}, skill.ErrNotFound
	}
	reg, _ := m.read()
	status := skill.SkillDisabled
	if reg.Enabled[skillID] {
		status = skill.SkillActive
	}
	if s := reg.Status[skillID]; s != "" {
		status = skill.SkillStatus(s)
	}
	return skill.SkillDocument{
		SkillID:       skillID,
		Name:          skillID,
		Description:   "",
		Body:          string(body),
		Status:        status,
		SourceTraceID: reg.Trace[skillID],
	}, nil
}

// CreateDraft writes a review-produced skill in draft state.
func (m *Manager) CreateDraft(doc skill.SkillDocument) error {
	if !safeSkillName(doc.SkillID) {
		return skill.ErrNotFound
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
		if err := os.WriteFile(path, []byte(doc.Body), 0o644); err != nil {
			return err
		}
	}
	reg, err := m.read()
	if err != nil {
		return err
	}
	reg.Status[doc.SkillID] = string(skill.SkillDraft)
	reg.Enabled[doc.SkillID] = false
	if doc.SourceTraceID != "" {
		reg.Trace[doc.SkillID] = doc.SourceTraceID
	}
	return m.write(reg)
}

// Enable activates a draft or disabled skill.
func (m *Manager) Enable(skillID, sourceTraceID string) error {
	return m.setState(skillID, skill.SkillActive, true, sourceTraceID)
}

// Disable deactivates a skill.
func (m *Manager) Disable(skillID, sourceTraceID string) error {
	return m.setState(skillID, skill.SkillDisabled, false, sourceTraceID)
}

// Install installs a skill from a relative path inside the skills root.
func (m *Manager) Install(name, path string) error {
	if !safeSkillName(name) {
		return skill.ErrNotFound
	}
	if path == "" || filepath.IsAbs(path) {
		return skill.ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	resolved := filepath.Join(m.Root, filepath.FromSlash(path))
	rel, err := filepath.Rel(m.Root, resolved)
	if err != nil || rel == ".." || len(rel) > 2 && rel[:3] == ".."+string(filepath.Separator) {
		return skill.ErrNotFound
	}
	if _, err := os.Stat(filepath.Join(resolved, "SKILL.md")); err != nil {
		return skill.ErrNotFound
	}
	reg, err := m.read()
	if err != nil {
		return err
	}
	reg.Installed[name] = true
	reg.Enabled[name] = true
	reg.Status[name] = string(skill.SkillActive)
	return m.write(reg)
}

// Uninstall removes a skill from the registry.
func (m *Manager) Uninstall(name string) error {
	if !safeSkillName(name) {
		return skill.ErrNotFound
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	reg, err := m.read()
	if err != nil {
		return err
	}
	delete(reg.Installed, name)
	delete(reg.Enabled, name)
	reg.Status[name] = string(skill.SkillDisabled)
	return m.write(reg)
}

func (m *Manager) setState(skillID string, status skill.SkillStatus, enabled bool, sourceTraceID string) error {
	if !safeSkillName(skillID) {
		return skill.ErrNotFound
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
	return m.write(reg)
}
