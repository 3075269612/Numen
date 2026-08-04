package mcp

import (
	"context"
	"testing"

	"numen/internal/adapter/eval/fake"
	coremcp "numen/internal/core/mcp"
	"numen/internal/core/tool"
)

func TestRegisterFromTransportFake(t *testing.T) {
	transport := &fake.McpTransport{
		Tools: []coremcp.ToolDescriptor{
			{RemoteName: "add", Description: "add numbers", InputSchema: map[string]any{"type": "object"}, RiskLevel: tool.RiskLow},
		},
		CallResults: map[string]map[string]any{"mcp__demo__add": {"sum": 42}},
	}
	server := coremcp.ServerConfig{
		ServerID: "demo", Enabled: true, TransportType: coremcp.TransportHTTP, Prefix: "mcp__demo__",
		ToolRiskLevel: tool.RiskLow,
	}
	reg := tool.NewRegistry()
	if err := RegisterFromTransport(context.Background(), reg, transport, server, func(tool.Definition) tool.Tool { return nil }); err != nil {
		t.Fatal(err)
	}
	def, ok := reg.Definition("mcp__demo__add")
	if !ok {
		t.Fatal("expected registered definition")
	}
	_ = def
}
