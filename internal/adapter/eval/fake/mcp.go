package fake

import (
	"context"

	"numen/internal/core/mcp"
)

// McpTransport is a deterministic fake MCP transport used to verify the
// bridge without any real stdio/HTTP connection.
type McpTransport struct {
	Tools       []mcp.ToolDescriptor
	CallResults map[string]map[string]any
	Err         error
	CallCount   int
}

// ListTools returns the configured descriptors.
func (t *McpTransport) ListTools(context.Context, mcp.ServerConfig) ([]mcp.ToolDescriptor, error) {
	return t.Tools, t.Err
}

// CallTool returns a configured result and records the invocation.
func (t *McpTransport) CallTool(_ context.Context, _ mcp.ServerConfig, name string, _ map[string]any) (map[string]any, error) {
	t.CallCount++
	if t.Err != nil {
		return nil, t.Err
	}
	return t.CallResults[name], nil
}
