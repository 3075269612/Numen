package mcp

import (
	"context"
	"fmt"

	coremcp "numen/internal/core/mcp"
	"numen/internal/core/tool"
)

// Register registers converted MCP definitions with a handler factory so
// future transports enter the same registry and governance pipeline.
func Register(reg *tool.Registry, server coremcp.ServerConfig, descriptors []coremcp.ToolDescriptor, newHandler func(tool.Definition) tool.Tool) error {
	if !server.Enabled {
		return nil
	}
	if newHandler == nil {
		return fmt.Errorf("mcp handler factory required")
	}
	bridge := Bridge{}
	defs, err := bridge.Convert(server, descriptors)
	if err != nil {
		return err
	}
	for _, def := range defs {
		if err := reg.Register(&registeredTool{def: def, handler: newHandler(def)}); err != nil {
			return err
		}
	}
	return nil
}

type registeredTool struct {
	def     tool.Definition
	handler tool.Tool
}

func (t *registeredTool) Name() string                { return t.def.Name }
func (t *registeredTool) Risk() tool.RiskLevel        { return t.def.RiskLevel }
func (t *registeredTool) Definition() tool.Definition { return t.def }
func (t *registeredTool) Run(ctx context.Context, input map[string]any) tool.Result {
	return t.handler.Run(ctx, input)
}
