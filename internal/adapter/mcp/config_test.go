package mcp_test

import (
	"os"
	"path/filepath"
	"testing"

	adaptermcp "numen/internal/adapter/mcp"
	coremcp "numen/internal/core/mcp"
	"numen/internal/core/tool"
)

func TestLoadMcpConfigValid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp.json")
	body := `{
		"servers": [{
			"serverId":"demo",
			"enabled":true,
			"transportType":"stdio",
			"command":"python3",
			"args":["testdata/mcp/echo_mcp_server.py"],
			"prefix":"mcp_demo_",
			"toolRiskLevel":"medium",
			"timeout":"10s"
		}]
	}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := adaptermcp.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Servers) != 1 || cfg.Servers[0].ServerID != "demo" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.Servers[0].TransportType != coremcp.TransportStdio || cfg.Servers[0].ToolRiskLevel != tool.RiskMedium {
		t.Fatalf("unexpected server: %+v", cfg.Servers[0])
	}
}

func TestLoadMcpConfigRejectsInvalidServer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp.json")
	body := `{
		"servers": [{
			"serverId":"demo",
			"enabled":true,
			"transportType":"stdio",
			"toolRiskLevel":"medium"
		}]
	}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := adaptermcp.Load(path); err == nil {
		t.Fatal("expected missing command error")
	}
}

func TestLoadMcpConfigRejectsInvalidTimeout(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp.json")
	body := `{
		"servers": [{
			"serverId":"demo",
			"enabled":true,
			"transportType":"stdio",
			"command":"python3",
			"toolRiskLevel":"medium",
			"timeout":"bogus"
		}]
	}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := adaptermcp.Load(path); err == nil {
		t.Fatal("expected invalid timeout error")
	}
}
