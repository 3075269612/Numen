package tool

import (
	"fmt"
	"sort"
)

// Registry maps tool names to handlers and definitions.
type Registry struct {
	tools          map[string]Tool
	defs           map[string]Definition
	allowOverwrite bool
	onOverwrite    func(name string)
}

func NewRegistry() *Registry {
	return &Registry{
		tools: map[string]Tool{},
		defs:  map[string]Definition{},
	}
}

// SetAllowOverwrite controls duplicate-name registration policy (FR-018).
func (r *Registry) SetAllowOverwrite(v bool) { r.allowOverwrite = v }

// OnOverwrite registers an audit callback fired when an overwrite is allowed.
func (r *Registry) OnOverwrite(fn func(name string)) { r.onOverwrite = fn }

func (r *Registry) Register(t Tool) error {
	if t == nil {
		return fmt.Errorf("nil tool")
	}
	d, ok := t.(Descriptor)
	if !ok {
		return fmt.Errorf("tool registration requires Definition()")
	}
	def := d.Definition()
	if err := ValidateDefinition(def); err != nil {
		return err
	}
	if def.Source != SourceMCP && !def.EnabledByDefault {
		def.EnabledByDefault = true
	}
	if _, exists := r.tools[def.Name]; exists {
		if !r.allowOverwrite {
			return fmt.Errorf("tool %s already registered", def.Name)
		}
		if r.onOverwrite != nil {
			r.onOverwrite(def.Name)
		}
	}
	r.tools[def.Name] = t
	r.defs[def.Name] = def
	return nil
}

// RegisterAlias registers a backward-compatible alias for an existing handler.
func (r *Registry) RegisterAlias(handler Tool, def Definition) error {
	if handler == nil {
		return fmt.Errorf("nil alias handler")
	}
	if def.Source == "" {
		def.Source = SourceAlias
	}
	return r.Register(Alias{Handler: handler, Def: def})
}

func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

func (r *Registry) Definition(name string) (Definition, bool) {
	d, ok := r.defs[name]
	return d, ok
}

func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.tools))
	for n := range r.tools {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// ListDefinitions returns all registered definitions sorted by name.
func (r *Registry) ListDefinitions() []Definition {
	out := make([]Definition, 0, len(r.defs))
	for _, d := range r.defs {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// VisibleDefinitions returns definitions allowed by enablement intersection for
// the current user/session/run context, excluding aliases.
func (r *Registry) VisibleDefinitions(userID, sessionID, runID string, runList []string, enable *Enablement) []Definition {
	return ListAvailable(r.ListDefinitions(), userID, sessionID, runID, runList, enable)
}
