package mcp

import (
	"context"
	"fmt"

	coremcp "numen/internal/core/mcp"
	"numen/internal/core/tool"
)

// RegisterFromTransport lists tools from a transport, converts descriptors
// through the bridge, and registers handlers backed by the same transport.
// Real transports are not implemented this phase; fake transports use this
// path for bridge verification.
func RegisterFromTransport(ctx context.Context, reg *tool.Registry, transport coremcp.Transport, server coremcp.ServerConfig, newHandler func(tool.Definition) tool.Tool) error {
	if !server.Enabled {
		return nil
	}
	if transport == nil {
		return fmt.Errorf("mcp transport required")
	}
	if newHandler == nil {
		return fmt.Errorf("mcp handler factory required")
	}
	descriptors, err := transport.ListTools(ctx, server)
	if err != nil {
		return fmt.Errorf("mcp list tools: %w", err)
	}
	defs, err := Bridge{}.Convert(server, descriptors)
	if err != nil {
		return err
	}
	for _, def := range defs {
		if err := reg.Register(&transportTool{transport: transport, server: server, def: def}); err != nil {
			return err
		}
	}
	return nil
}

type transportTool struct {
	transport coremcp.Transport
	server    coremcp.ServerConfig
	def       tool.Definition
}

func (t *transportTool) Name() string                { return t.def.Name }
func (t *transportTool) Risk() tool.RiskLevel        { return t.def.RiskLevel }
func (t *transportTool) Definition() tool.Definition { return t.def }

func (t *transportTool) Run(ctx context.Context, input map[string]any) tool.Result {
	out, err := t.transport.CallTool(ctx, t.server, t.def.Name, input)
	if err != nil {
		return tool.Error(tool.KindToolError, "MCP_CALL_FAILED", err.Error())
	}
	return tool.Success(out)
}
