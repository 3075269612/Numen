package mcp

import "context"

// Transport is the minimal remote MCP boundary. The stdio adapter provides a
// real implementation; HTTP remains reserved for a later phase.
type Transport interface {
	ListTools(context.Context, ServerConfig) ([]ToolDescriptor, error)
	CallTool(context.Context, ServerConfig, string, map[string]any) (map[string]any, error)
}
