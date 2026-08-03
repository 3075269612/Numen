package mcp_test

import (
	"context"
	"testing"
	"time"

	artifactmemory "numen/internal/adapter/artifact/memory"
	adaptermcp "numen/internal/adapter/mcp"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	coremcp "numen/internal/core/mcp"
	"numen/internal/core/tool"
)

func TestConvertProducesUnifiedDefinitions(t *testing.T) {
	b := adaptermcp.Bridge{}
	server := coremcp.ServerConfig{
		ServerID:      "demo",
		Enabled:       true,
		TransportType: coremcp.TransportHTTP,
		Prefix:        "mcp_demo_",
		ToolRiskLevel: tool.RiskMedium,
	}
	defs, err := b.Convert(server, []coremcp.ToolDescriptor{{
		RemoteName:  "Weather.Get",
		Description: "weather tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   tool.RiskMedium,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(defs) != 1 || defs[0].Name != "mcp_demo_weather_get" {
		t.Fatalf("unexpected definitions: %+v", defs)
	}
	if defs[0].Source != tool.SourceMCP || defs[0].RiskLevel != tool.RiskMedium {
		t.Fatalf("source/risk not preserved: %+v", defs[0])
	}
}

func TestRegisterRunsThroughGovernancePipeline(t *testing.T) {
	m := memory.New()
	reg := tool.NewRegistry()
	arts := artifactmemory.NewStore()
	server := coremcp.ServerConfig{
		ServerID:      "demo",
		Enabled:       true,
		TransportType: coremcp.TransportStdio,
		Prefix:        "mcp_demo_",
		ToolRiskLevel: tool.RiskMedium,
	}
	descriptors := []coremcp.ToolDescriptor{{
		RemoteName:  "weather",
		Description: "weather tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   tool.RiskMedium,
	}}
	if err := adaptermcp.Register(reg, server, descriptors, func(def tool.Definition) tool.Tool {
		return &stubTool{def: def}
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Get("mcp_demo_weather"); !ok {
		t.Fatal("MCP tool not registered in unified registry")
	}
	d := dispatcher.New(reg, m.Approvals, m.Traces)
	d.Executions = m.Executions
	d.Artifacts = arts
	d.PollInterval = time.Millisecond
	resp := d.Dispatch(context.Background(), tool.Request{
		RunID:     "r1",
		SessionID: "s1",
		UserID:    "u1",
		Calls:     []tool.Call{{CallID: "c1", ToolName: "mcp_demo_weather"}},
	})
	if len(resp.Calls) != 1 || resp.Calls[0].Result.Status != tool.ResultSuccess {
		t.Fatalf("MCP tool should execute through dispatcher: %+v", resp.Calls)
	}
	records, err := m.Executions.FindByRun("r1")
	if err != nil || len(records) != 1 {
		t.Fatalf("MCP call missing execution record: %v %+v", err, records)
	}
	traces, _ := m.Traces.ListByRun("r1")
	if len(traces) < 2 {
		t.Fatalf("MCP call missing traces: %+v", traces)
	}
}

func TestDisabledServerRegistersNothing(t *testing.T) {
	reg := tool.NewRegistry()
	server := coremcp.ServerConfig{
		ServerID:      "demo",
		Enabled:       false,
		TransportType: coremcp.TransportStdio,
		Prefix:        "mcp_demo_",
		ToolRiskLevel: tool.RiskMedium,
	}
	if err := adaptermcp.Register(reg, server, []coremcp.ToolDescriptor{{
		RemoteName:  "weather",
		Description: "weather tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   tool.RiskMedium,
	}}, func(tool.Definition) tool.Tool { return &stubTool{} }); err != nil {
		t.Fatal(err)
	}
	if len(reg.Names()) != 0 {
		t.Fatalf("disabled server should register nothing: %+v", reg.Names())
	}
}

type stubTool struct {
	def tool.Definition
}

func (s *stubTool) Name() string {
	if s.def.Name == "" {
		return "stub"
	}
	return s.def.Name
}
func (s *stubTool) Risk() tool.RiskLevel { return tool.RiskMedium }
func (s *stubTool) Definition() tool.Definition {
	if s.def.Name == "" {
		return tool.Definition{
			Name:        "stub",
			Description: "stub",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			RiskLevel:   tool.RiskMedium,
		}
	}
	return s.def
}
func (s *stubTool) Run(context.Context, map[string]any) tool.Result {
	return tool.Success(map[string]any{"ok": true})
}
