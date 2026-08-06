package stdio_test

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"numen/internal/adapter/mcp/stdio"
	storememory "numen/internal/adapter/store/memory"
	coremcp "numen/internal/core/mcp"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

func testServer(t *testing.T, timeout string) coremcp.ServerConfig {
	t.Helper()
	python, err := findPython()
	if err != nil {
		t.Skipf("python not available: %v", err)
	}
	return coremcp.ServerConfig{
		ServerID:      "demo",
		Enabled:       true,
		TransportType: coremcp.TransportStdio,
		Command:       python,
		Args:          []string{fixturePath()},
		Env:           []string{"NUMEN_MCP_FAIL_ONCE_STATE=" + filepath.Join(t.TempDir(), "fail_once.marker")},
		Prefix:        "mcp_demo_",
		ToolRiskLevel: tool.RiskMedium,
		Timeout:       timeout,
	}
}

func findPython() (string, error) {
	for _, name := range []string{"python", "python3"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("python executable not found")
}

func fixturePath() string {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(file)))))
	return filepath.Join(root, "testdata", "mcp", "echo_mcp_server.py")
}

func TestStdioListToolsAndCall(t *testing.T) {
	server := testServer(t, "5s")
	tr, err := stdio.New(server, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	descriptors, err := tr.ListTools(context.Background(), server)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, d := range descriptors {
		names[d.RemoteName] = true
	}
	for _, want := range []string{"echo", "long_text", "fail_once", "crash", "slow"} {
		if !names[want] {
			t.Fatalf("missing discovered tool %q: %+v", want, descriptors)
		}
	}
	result, err := tr.CallTool(context.Background(), server, "echo", map[string]any{"message": "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if result["content"] != "echo: hi" {
		t.Fatalf("unexpected echo result: %+v", result)
	}
}

func TestFailOnceReconnectsAndRetries(t *testing.T) {
	traces := storememory.NewTraceStore()
	server := testServer(t, "5s")
	tr, err := stdio.New(server, traces)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	result, err := tr.CallTool(context.Background(), server, "fail_once", map[string]any{"message": "ok"})
	if err != nil {
		all, _ := traces.ListByRun("")
		t.Logf("retry traces: %+v", all)
		t.Fatal(err)
	}
	if result["content"] != "fail_once: ok" {
		t.Fatalf("unexpected retry result: %+v", result)
	}
	all, _ := traces.ListByRun("")
	var retried, reconnected bool
	for _, tr := range all {
		if tr.EventType == run.EventMcpCallRetried {
			retried = true
		}
		if tr.EventType == run.EventMcpReconnected {
			reconnected = true
		}
	}
	if !retried || !reconnected {
		t.Fatalf("retry/reconnect traces missing: %+v", all)
	}
}

func TestCrashRecoversOnNextCall(t *testing.T) {
	server := testServer(t, "5s")
	tr, err := stdio.New(server, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	if _, err := tr.CallTool(context.Background(), server, "crash", map[string]any{}); err == nil {
		t.Fatal("expected crash call to fail")
	}
	result, err := tr.CallTool(context.Background(), server, "echo", map[string]any{"message": "after crash"})
	if err != nil {
		t.Fatalf("expected reconnect recovery: %v", err)
	}
	if result["content"] != "echo: after crash" {
		t.Fatalf("unexpected recovered result: %+v", result)
	}
}

func TestCallTimeoutReturnsError(t *testing.T) {
	server := testServer(t, "200ms")
	tr, err := stdio.New(server, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	if _, err := tr.CallTool(context.Background(), server, "slow", map[string]any{"seconds": 2}); err == nil {
		t.Fatal("expected timeout error")
	}
}
