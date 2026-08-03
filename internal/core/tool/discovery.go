package tool

import "sort"

// Enablement holds user/session/run scoped enabled tool lists.
type Enablement struct {
	User    map[string][]string `json:"user,omitempty"`
	Session map[string][]string `json:"session,omitempty"`
	Run     map[string][]string `json:"run,omitempty"`
}

// IsEnabled applies intersection semantics: a tool must appear in every
// non-empty enablement layer for the current context.
func (e *Enablement) IsEnabled(name, userID, sessionID, runID string, runList []string) bool {
	sets := make([][]string, 0, 4)
	if e != nil {
		if e.User != nil {
			sets = append(sets, e.User[userID])
		}
		if e.Session != nil {
			sets = append(sets, e.Session[sessionID])
		}
		if e.Run != nil {
			sets = append(sets, e.Run[runID])
		}
	}
	if len(runList) > 0 {
		sets = append(sets, runList)
	}
	for _, set := range sets {
		if len(set) == 0 {
			continue
		}
		if !containsName(set, name) {
			return false
		}
	}
	return true
}

func containsName(set []string, name string) bool {
	for _, n := range set {
		if n == name {
			return true
		}
	}
	return false
}

// ListAvailable filters definitions by enablement layers and default visibility.
func ListAvailable(defs []Definition, userID, sessionID, runID string, runList []string, enable *Enablement) []Definition {
	out := make([]Definition, 0, len(defs))
	for _, d := range defs {
		if d.Source == SourceAlias {
			continue
		}
		if !d.EnabledByDefault && len(runList) == 0 && (enable == nil || (enable.User[userID] == nil && enable.Session[sessionID] == nil && enable.Run[runID] == nil)) {
			continue
		}
		if enable == nil || enable.IsEnabled(d.Name, userID, sessionID, runID, runList) {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
