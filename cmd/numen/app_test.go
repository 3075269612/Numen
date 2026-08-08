package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"numen/internal/core/agent"
	corectx "numen/internal/core/context"
	coremcp "numen/internal/core/mcp"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

func testMcpServer(t *testing.T, command string) coremcp.ServerConfig {
	t.Helper()
	return coremcp.ServerConfig{
		ServerID:      "demo",
		Enabled:       true,
		TransportType: coremcp.TransportStdio,
		Command:       command,
		Args:          []string{filepath.Join("..", "..", "testdata", "mcp", "echo_mcp_server.py")},
		Env:           []string{"NUMEN_MCP_FAIL_ONCE_STATE=" + filepath.Join(t.TempDir(), "fail_once.marker")},
		Prefix:        "mcp_demo_",
		ToolRiskLevel: tool.RiskMedium,
		Timeout:       "10s",
	}
}

func findPython() (string, error) {
	for _, name := range []string{"python", "python3"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", exec.ErrNotFound
}

func TestBuildAppRegistersMcpServerAndTraces(t *testing.T) {
	python, err := findPython()
	if err != nil {
		t.Skipf("python not available: %v", err)
	}
	cfg := defaultAppConfig("memory", t.TempDir(), sandbox.DefaultPolicy("."))
	cfg.McpServers = []coremcp.ServerConfig{testMcpServer(t, python)}
	a, err := buildApp(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	toolObj, ok := a.registry.Get("mcp_demo_echo")
	if !ok {
		t.Fatalf("MCP tool not registered: %+v", a.registry.Names())
	}
	res := toolObj.Run(context.Background(), map[string]any{"message": "hi"})
	if res.Status != tool.ResultSuccess {
		t.Fatalf("MCP call failed: %+v", res)
	}
	traces, _ := a.stores.Traces.ListByRun("")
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

func TestBuildAppDiscoveryFailureIsolatesServer(t *testing.T) {
	python, err := findPython()
	if err != nil {
		t.Skipf("python not available: %v", err)
	}
	cfg := defaultAppConfig("memory", t.TempDir(), sandbox.DefaultPolicy("."))
	good := testMcpServer(t, python)
	good.ServerID = "good"
	good.Prefix = "mcp_good_"
	bad := testMcpServer(t, "definitely-missing-numen-mcp-binary")
	bad.ServerID = "bad"
	bad.Prefix = "mcp_bad_"
	cfg.McpServers = []coremcp.ServerConfig{bad, good}
	a, err := buildApp(cfg)
	if err != nil {
		t.Fatalf("discovery failure must not block startup: %v", err)
	}
	defer a.Close()
	if _, ok := a.registry.Get("mcp_good_echo"); !ok {
		t.Fatalf("good server not registered: %+v", a.registry.Names())
	}
	traces, _ := a.stores.Traces.ListByRun("")
	var failed, registered bool
	for _, tr := range traces {
		if tr.EventType == run.EventMcpDiscoveryFailed && tr.Payload["serverId"] == "bad" {
			failed = true
		}
		if tr.EventType == run.EventMcpBridgeRegistered && tr.Payload["serverId"] == "good" {
			registered = true
		}
	}
	if !failed || !registered {
		t.Fatalf("expected bad discovery trace and good registration trace: %+v", traces)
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

func TestBuildAppSharedRequiresDBURL(t *testing.T) {
	cfg := defaultAppConfig("shared", t.TempDir(), sandbox.DefaultPolicy("."))
	cfg.DBURL = ""
	if _, err := buildApp(cfg); err == nil {
		t.Fatal("expected shared mode to reject missing db-url")
	}
}

func TestBuildAppSharedRejectsInvalidDSN(t *testing.T) {
	cfg := defaultAppConfig("shared", t.TempDir(), sandbox.DefaultPolicy("."))
	cfg.DBURL = "postgres://%zz"
	if _, err := buildApp(cfg); err == nil {
		t.Fatal("expected shared mode to reject invalid db-url")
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

func TestFileSessionStoresAttachmentMetadataOnly(t *testing.T) {
	dataDir := t.TempDir()
	cfg := defaultAppConfig("file", dataDir, sandbox.DefaultPolicy(dataDir))
	a, err := buildApp(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	_, err = a.runtime.Chat(context.Background(), agent.ChatInput{
		SessionID: "s1", UserID: "u1", RoleID: "default", Content: "describe",
		Attachments: []corectx.AttachmentInput{{
			ID: "a1", Kind: "image", Ref: "vision.png", MimeType: "image/png", SizeBytes: 4, Data: []byte("body"),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, "sessions", "s1.messages.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "imageParts") || strings.Contains(string(raw), `"data":"body"`) {
		t.Fatalf("session file must not contain attachment body: %s", raw)
	}
	if !strings.Contains(string(raw), `"mimeType":"image/png"`) {
		t.Fatalf("session file missing attachment metadata: %s", raw)
	}
}
