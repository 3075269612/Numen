package tool

import (
	"context"
	"fmt"
	"regexp"
)

var toolNameRe = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// Source identifies where a tool definition comes from.
type Source string

const (
	SourceBuiltin   Source = "builtin"
	SourceAlias     Source = "alias"
	SourceMCP       Source = "mcp"
	SourceExtension Source = "extension"
)

// Definition is the public contract shared by every tool.
type Definition struct {
	Name             string         `json:"name"`
	Description      string         `json:"description"`
	InputSchema      map[string]any `json:"inputSchema"`
	RiskLevel        RiskLevel      `json:"riskLevel"`
	Source           Source         `json:"source,omitempty"`
	EnabledByDefault bool           `json:"enabledByDefault,omitempty"`
}

// Descriptor is implemented by tools that expose their full definition.
type Descriptor interface {
	Definition() Definition
}

// ValidateDefinition checks name, description, schema, and risk level.
func ValidateDefinition(d Definition) error {
	if !toolNameRe.MatchString(d.Name) {
		return fmt.Errorf("invalid tool name %q (want ^[a-z0-9_]{1,64}$)", d.Name)
	}
	if d.Description == "" {
		return fmt.Errorf("tool %s: description required", d.Name)
	}
	if err := ValidateSchema(d.InputSchema); err != nil {
		return fmt.Errorf("tool %s: %w", d.Name, err)
	}
	if !IsKnownRisk(d.RiskLevel) {
		return fmt.Errorf("tool %s: invalid risk level %q", d.Name, d.RiskLevel)
	}
	return nil
}

// Alias wraps a handler with a compatible backward-compatible name.
type Alias struct {
	Handler Tool
	Def     Definition
}

func (a Alias) Name() string           { return a.Def.Name }
func (a Alias) Risk() RiskLevel        { return a.Def.RiskLevel }
func (a Alias) Definition() Definition { return a.Def }
func (a Alias) Run(ctx context.Context, input map[string]any) Result {
	return a.Handler.Run(ctx, input)
}
