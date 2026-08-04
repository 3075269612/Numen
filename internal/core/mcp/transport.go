package mcp

import "context"

// Transport is the minimal remote MCP boundary. Real stdio/HTTP transports
// are not implemented this phase; adapters provide fake implementations for
// bridge verification.
type Transport interface {
	ListTools(context.Context, ServerConfig) ([]ToolDescriptor, error)
	CallTool(context.Context, ServerConfig, string, map[string]any) (map[string]any, error)
}
