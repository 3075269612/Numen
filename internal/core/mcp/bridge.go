package mcp

import (
	"fmt"
	"regexp"

	"numen/internal/core/tool"
)

// TransportType is a placeholder; transports are not implemented this phase.
type TransportType string

const (
	TransportStdio TransportType = "stdio"
	TransportHTTP  TransportType = "http"
)

var prefixRe = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// ServerConfig describes a future MCP server bridge.
type ServerConfig struct {
	ServerID      string         `json:"serverId"`
	Enabled       bool           `json:"enabled"`
	TransportType TransportType  `json:"transportType"`
	Prefix        string         `json:"prefix,omitempty"`
	ToolRiskLevel tool.RiskLevel `json:"toolRiskLevel,omitempty"`
}

// Validate checks the config without connecting to any transport.
func (c ServerConfig) Validate() error {
	if c.ServerID == "" {
		return fmt.Errorf("serverId required")
	}
	switch c.TransportType {
	case TransportStdio, TransportHTTP:
	default:
		return fmt.Errorf("unsupported transportType %q", c.TransportType)
	}
	if c.Prefix != "" && !prefixRe.MatchString(c.Prefix) {
		return fmt.Errorf("invalid prefix %q", c.Prefix)
	}
	if !tool.IsKnownRisk(c.ToolRiskLevel) {
		return fmt.Errorf("invalid toolRiskLevel %q", c.ToolRiskLevel)
	}
	return nil
}

// ToolDescriptor is a remote tool description from a future MCP server.
type ToolDescriptor struct {
	RemoteName  string
	Description string
	InputSchema map[string]any
	RiskLevel   tool.RiskLevel
}

// Bridge converts remote descriptors into unified tool definitions.
type Bridge interface {
	Convert(c ServerConfig, descriptors []ToolDescriptor) ([]tool.Definition, error)
}
