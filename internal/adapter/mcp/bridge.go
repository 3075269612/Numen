package mcp

import (
	"fmt"
	"regexp"
	"strings"

	coremcp "numen/internal/core/mcp"
	"numen/internal/core/tool"
)

var sanitizeRe = regexp.MustCompile(`[^a-z0-9_]`)

// Bridge converts remote tool descriptors into unified definitions.
// It intentionally contains no transport implementation this phase.
type Bridge struct{}

func (Bridge) Convert(c coremcp.ServerConfig, descriptors []coremcp.ToolDescriptor) ([]tool.Definition, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	out := make([]tool.Definition, 0, len(descriptors))
	for _, d := range descriptors {
		schema := d.InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		def := tool.Definition{
			Name:        sanitize(c.Prefix + d.RemoteName),
			Description: "[MCP:" + c.ServerID + "] " + d.Description,
			InputSchema: schema,
			RiskLevel:   c.ToolRiskLevel,
			Source:      tool.SourceMCP,
		}
		if err := tool.ValidateDefinition(def); err != nil {
			return nil, fmt.Errorf("mcp descriptor %s: %w", d.RemoteName, err)
		}
		out = append(out, def)
	}
	return out, nil
}

func sanitize(name string) string {
	s := sanitizeRe.ReplaceAllString(strings.ToLower(name), "_")
	s = strings.Trim(s, "_")
	if len(s) > 64 {
		s = s[:64]
	}
	if s == "" {
		return "mcp_tool"
	}
	return s
}
