package mcp

import (
	"fmt"
	"regexp"
	"time"

	"numen/internal/core/tool"
)

// TransportType identifies the configured MCP transport.
type TransportType string

const (
	TransportStdio TransportType = "stdio"
	TransportHTTP  TransportType = "http"

	DefaultTimeout = 10 * time.Second
)

var prefixRe = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// ServerConfig describes a future MCP server bridge.
type ServerConfig struct {
	ServerID      string         `json:"serverId"`
	Enabled       bool           `json:"enabled"`
	TransportType TransportType  `json:"transportType"`
	Command       string         `json:"command,omitempty"`
	Args          []string       `json:"args,omitempty"`
	Env           []string       `json:"env,omitempty"`
	Prefix        string         `json:"prefix,omitempty"`
	ToolRiskLevel tool.RiskLevel `json:"toolRiskLevel,omitempty"`
	Timeout       string         `json:"timeout,omitempty"`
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
	if c.TransportType == TransportStdio && c.Command == "" {
		return fmt.Errorf("stdio server command required")
	}
	if c.Timeout != "" {
		if _, err := time.ParseDuration(c.Timeout); err != nil {
			return fmt.Errorf("invalid timeout %q: %w", c.Timeout, err)
		}
	}
	if c.Prefix != "" && !prefixRe.MatchString(c.Prefix) {
		return fmt.Errorf("invalid prefix %q", c.Prefix)
	}
	if !tool.IsKnownRisk(c.ToolRiskLevel) {
		return fmt.Errorf("invalid toolRiskLevel %q", c.ToolRiskLevel)
	}
	return nil
}

// StdTimeout returns the per-call timeout with the default applied.
func (c ServerConfig) StdTimeout() time.Duration {
	if c.Timeout == "" {
		return DefaultTimeout
	}
	d, err := time.ParseDuration(c.Timeout)
	if err != nil {
		return DefaultTimeout
	}
	return d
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
