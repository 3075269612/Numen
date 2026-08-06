package index

import (
	"fmt"
	"sort"
	"strings"

	"numen/internal/core/skill"
)

// Injector renders the prompt-facing skill index only.
type Injector struct {
	Store          skill.SkillStore
	MaxSkills      int
	MaxDescription int
}

// New returns an injector with conservative defaults.
func New(store skill.SkillStore) *Injector {
	return &Injector{Store: store, MaxSkills: 50, MaxDescription: 200}
}

// Render returns the index text for stable prompt injection.
func (i *Injector) Render() (string, error) {
	if i.Store == nil {
		return "", nil
	}
	entries, err := i.Store.Index()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("以下是你可复用的技能索引。仅当当前任务确实匹配时才用 skills_view 加载完整步骤：\n")
	var active []skill.SkillIndexEntry
	for _, e := range entries {
		if e.Status != skill.SkillActive || !e.Enabled {
			continue
		}
		active = append(active, e)
	}
	sort.Slice(active, func(a, b int) bool {
		if active[a].Pinned != active[b].Pinned {
			return active[a].Pinned
		}
		return active[a].SkillID < active[b].SkillID
	})
	n := 0
	for _, e := range active {
		if i.MaxSkills > 0 && n >= i.MaxSkills {
			break
		}
		desc := e.Description
		if i.MaxDescription > 0 && len(desc) > i.MaxDescription {
			desc = desc[:i.MaxDescription] + "..."
		}
		fmt.Fprintf(&b, "- `%s` %s: %s\n", e.SkillID, e.Name, desc)
		n++
	}
	return strings.TrimSpace(b.String()), nil
}
