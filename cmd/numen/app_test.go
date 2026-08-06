package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"numen/internal/adapter/store/memory"
	coremcp "numen/internal/core/mcp"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

func TestBuildAppToleratesMissingSemanticConfig(t *testing.T) {
	cfg := defaultAppConfig("memory", t.TempDir(), sandbox.DefaultPolicy("."))
	cfg.SemanticConfigPath = filepath.Join(t.TempDir(), "missing-semantic.json")
	if _, err := buildApp(cfg); err != nil {
		t.Fatalf("missing semantic config must not block startup: %v", err)
	}
}

func TestRegisterMcpServersWritesSuccessTrace(t *testing.T) {
	reg := tool.NewRegistry()
	st := memory.New()
	servers := []coremcp.ServerConfig{{
		ServerID:      "demo",
		Enabled:       true,
		TransportType: coremcp.TransportStdio,
		ToolRiskLevel: tool.RiskLow,
	}}
	descriptors := []coremcp.ToolDescriptor{{
		RemoteName:  "ping",
		Description: "ping tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   tool.RiskLow,
	}}
	if err := registerMcpServers(reg, st.Traces, servers, descriptors, func(tool.Definition) tool.Tool {
		return &mcpAppStubTool{}
	}); err != nil {
		t.Fatal(err)
	}
	traces, _ := st.Traces.ListByRun("")
	found := false
	for _, tr := range traces {
		if tr.EventType == run.EventMcpBridgeRegistered {
			found = true
		}
	}
	if !found {
		t.Fatalf("MCP registered trace missing: %+v", traces)
	}
}

func TestRegisterMcpServersWritesFailureTrace(t *testing.T) {
	reg := tool.NewRegistry()
	st := memory.New()
	servers := []coremcp.ServerConfig{{
		ServerID:      "demo",
		Enabled:       true,
		TransportType: coremcp.TransportStdio,
		ToolRiskLevel: tool.RiskLow,
	}}
	descriptors := []coremcp.ToolDescriptor{{
		RemoteName:  "bad",
		Description: "bad schema",
		InputSchema: map[string]any{"type": "array"},
		RiskLevel:   tool.RiskLow,
	}}
	err := registerMcpServers(reg, st.Traces, servers, descriptors, func(tool.Definition) tool.Tool {
		return &mcpAppStubTool{}
	})
	if err == nil {
		t.Fatal("expected registration failure")
	}
	traces, _ := st.Traces.ListByRun("")
	found := false
	for _, tr := range traces {
		if tr.EventType == run.EventMcpBridgeRegistrationFail {
			found = true
		}
	}
	if !found {
		t.Fatalf("MCP registration failure trace missing: %+v", traces)
	}
}

func TestRegisterMcpServersMissingFactoryWritesFailureTrace(t *testing.T) {
	reg := tool.NewRegistry()
	st := memory.New()
	servers := []coremcp.ServerConfig{{
		ServerID:      "demo",
		Enabled:       true,
		TransportType: coremcp.TransportStdio,
		ToolRiskLevel: tool.RiskLow,
	}}
	err := registerMcpServers(reg, st.Traces, servers, nil, nil)
	if err == nil {
		t.Fatal("expected missing factory failure")
	}
	traces, _ := st.Traces.ListByRun("")
	found := false
	for _, tr := range traces {
		if tr.EventType == run.EventMcpBridgeRegistrationFail {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing factory failure trace absent: %+v", traces)
	}
}

func TestNewModelClientDeterministic(t *testing.T) {
	c, err := newModelClient("deterministic", "")
	if err != nil {
		t.Fatal(err)
	}
	if c == nil {
		t.Fatal("expected deterministic client")
	}
}

func TestNewModelClientOpenAIRequiresConfig(t *testing.T) {
	if _, err := newModelClient("openai", ""); err == nil {
		t.Fatal("expected missing config error")
	}
	if _, err := newModelClient("unknown", ""); err == nil {
		t.Fatal("expected unsupported model error")
	}
}

func TestLoadOpenAIConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "model.json")
	if err := os.WriteFile(path, []byte(`{"baseURL":"https://example.com/v1","model":"m","timeout":"2s"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadOpenAIConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://example.com/v1" || cfg.Model != "m" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

type mcpAppStubTool struct{}

func (mcpAppStubTool) Name() string         { return "stub" }
func (mcpAppStubTool) Risk() tool.RiskLevel { return tool.RiskLow }
func (mcpAppStubTool) Definition() tool.Definition {
	return tool.Definition{Name: "stub", Description: "stub", InputSchema: map[string]any{"type": "object"}, RiskLevel: tool.RiskLow}
}
func (mcpAppStubTool) Run(context.Context, map[string]any) tool.Result {
	return tool.Success(map[string]any{})
}
