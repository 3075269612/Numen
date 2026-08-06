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
		CallResults: map[string]map[string]any{"add": {"sum": 42}},
	}
	server := coremcp.ServerConfig{
		ServerID: "demo", Enabled: true, TransportType: coremcp.TransportHTTP, Prefix: "mcp__demo__",
		ToolRiskLevel: tool.RiskLow,
	}
	reg := tool.NewRegistry()
	if err := RegisterFromTransport(context.Background(), reg, transport, server); err != nil {
		t.Fatal(err)
	}
	def, ok := reg.Definition("mcp__demo__add")
	if !ok {
		t.Fatal("expected registered definition")
	}
	_ = def
	toolObj, ok := reg.Get("mcp__demo__add")
	if !ok {
		t.Fatal("expected registered MCP tool")
	}
	res := toolObj.Run(context.Background(), map[string]any{"a": 1, "b": 2})
	if res.Status != tool.ResultSuccess || transport.CallCount != 1 {
		t.Fatalf("registered tool should call remote name: result=%+v callCount=%d", res, transport.CallCount)
	}
}
