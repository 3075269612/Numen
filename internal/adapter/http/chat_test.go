package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	defaultcompress "numen/internal/adapter/compression/default"
	imlocal "numen/internal/adapter/im/local"
	memmemory "numen/internal/adapter/memory/memory"
	deterministicmodel "numen/internal/adapter/model/deterministic"
	personamemory "numen/internal/adapter/persona/memory"
	defaultprompt "numen/internal/adapter/prompt/default"
	sessionmemory "numen/internal/adapter/session/memory"
	reviewadapter "numen/internal/adapter/skill/review"
	"numen/internal/adapter/store/memory"
	"numen/internal/adapter/tool/dispatcher"
	skillstool "numen/internal/adapter/tool/skills"
	webuiadapter "numen/internal/adapter/webui"
	"numen/internal/core/agent"
	corectx "numen/internal/core/context"
	"numen/internal/core/governance"
	"numen/internal/core/persona"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
	corewebui "numen/internal/core/webui"
)

func newChatTestServer(t *testing.T) (*httptest.Server, *memory.Stores) {
	t.Helper()
	st := memory.New()
	sessions := sessionmemory.New()
	if err := sessions.Create(corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	_ = sessions.Create(corectx.Session{SessionID: "admin", UserID: "admin", CreatedAt: time.Now()})
	_ = sessions.Create(corectx.Session{SessionID: "alice", UserID: "alice", CreatedAt: time.Now()})
	reg := tool.NewRegistry()
	if err := reg.Register(&fakeTool{name: "calculator"}); err != nil {
		t.Fatal(err)
	}
	d := dispatcher.New(reg, st.Approvals, st.Traces)
	d.PollInterval = time.Millisecond
	model := deterministicmodel.New()
	personaService := &persona.Service{Store: personamemory.New(), Traces: st.Traces}
	if _, err := personaService.ImportStyleEntry("u1", persona.StyleEntry{
		StyleID: "concise", Name: "精简", Format: "一行一句", Tone: "中性", Splitting: "分行",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := personaService.SetStyleEntryEnabled("u1", "concise", true); err != nil {
		t.Fatal(err)
	}
	if _, err := personaService.ImportRoleCard("u1", persona.RoleCard{
		RoleID: "professor", Name: "严谨教授", Setting: "语言学教授", WorldBackground: "东方学城", ReplyStyle: "先结论后理由",
		StyleIDs: []string{"concise"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := personaService.SetRoleCardEnabled("u1", "professor", true); err != nil {
		t.Fatal(err)
	}
	loop := &agent.ConversationLoop{
		Model:        model,
		Prompt:       defaultprompt.New(),
		Personas:     personaService,
		Dispatcher:   d,
		Tools:        reg,
		Sessions:     sessions,
		Runs:         st.Runs,
		Traces:       st.Traces,
		Executions:   st.Executions,
		Checkpoints:  defaultcompress.NewMemoryCheckpointStore(),
		Compressor:   defaultcompress.New(),
		Policy:       corectx.DefaultCompressionPolicy(),
		MemoryWriter: nil,
	}
	rt := &agent.DefaultRuntime{Loop: loop, Runs: st.Runs, Traces: st.Traces, Sessions: sessions}
	imStore := imlocal.New("")
	skills := &skillstool.Manager{
		Root: t.TempDir(), RegistryPath: filepath.Join(t.TempDir(), "registry.json"), Traces: st.Traces,
	}
	memories := memmemory.New()
	reportsDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(reportsDir, "eval-report.json"), []byte(`{
		"schemaVersion":"1",
		"generatedAt":"2026-08-07T00:00:00+08:00",
		"snapshot":{},
		"execution":{},
		"summary":{},
		"layerMatrix":{"layers":[]},
		"cases":[]
	}`), 0o644)
	webUI := webuiadapter.NewStore(map[string]corewebui.LocalToken{
		"tok-alice": {UserID: "alice", DefaultSessionID: "s-alice", DefaultRoleID: "default"},
		"tok-admin": {UserID: "admin", Operator: true, DefaultSessionID: "admin", DefaultRoleID: "default"},
	})
	srv := New("127.0.0.1:0", &App{
		Runtime:    rt,
		Runs:       run.NewService(st.Runs, st.Traces, st.Approvals, d),
		Traces:     st.Traces,
		Approvals:  st.Approvals,
		Executions: st.Executions,
		Policy:     sandbox.DefaultPolicy(t.TempDir()),
		Sessions:   sessions,
		Applier:    reviewadapter.New(nil, nil),
		Mode:       "memory",
		Personas:   personaService,
		Skills:     skills,
		Memories:   memories,
		WebUI:      webUI,
		IMBindings: imStore,
		IMMessages: imStore,
		ReportsDir: reportsDir,
		Governance: governance.DefaultConfig(t.TempDir()),
	})
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)
	return ts, st
}

func TestChatEndpointReturnsRun(t *testing.T) {
	ts, _ := newChatTestServer(t)
	body, _ := json.Marshal(map[string]any{
		"sessionId": "s1", "userId": "u1", "roleId": "default", "content": "hello",
		"maxModelCalls": 5, "maxToolCalls": 5,
	})
	resp, err := http.Post(ts.URL+"/v1/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("unexpected response: %d %+v", resp.StatusCode, out)
	}
	data := out["data"].(map[string]any)
	if data["status"] != "succeeded" || data["stage"] != "final_response" {
		t.Fatalf("unexpected run data: %+v", data)
	}
	if data["maxModelCalls"] != float64(5) || data["maxToolCalls"] != float64(5) {
		t.Fatalf("budget fields missing: %+v", data)
	}
	if data["finalMessage"] == nil {
		t.Fatalf("finalMessage missing: %+v", data)
	}
	if data["usage"] == nil || data["reliability"] == nil {
		t.Fatalf("usage/reliability missing: %+v", data)
	}
	if data["modelMetrics"] == nil {
		t.Fatalf("modelMetrics missing: %+v", data)
	}
	if _, ok := data["reliability"].(map[string]any)["runDuration"].(string); !ok {
		t.Fatalf("runDuration should be a string: %+v", data["reliability"])
	}
}

func TestChatMultipartAttachmentPersistsMetadataOnly(t *testing.T) {
	ts, _ := newChatTestServer(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("sessionId", "s1")
	_ = mw.WriteField("userId", "u1")
	_ = mw.WriteField("roleId", "default")
	_ = mw.WriteField("content", "describe")
	fw, err := mw.CreateFormFile("attachment", "vision.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte{0x89, 0x50, 0x4e, 0x47, 0x0d}); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(ts.URL+"/v1/chat", mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || out["ok"] != true {
		t.Fatalf("multipart chat failed: %d %+v", resp.StatusCode, out)
	}
	resp, err = http.Get(ts.URL + "/v1/sessions/s1/messages?userId=u1&roleId=default")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var messagesOut map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&messagesOut); err != nil {
		t.Fatal(err)
	}
	data := messagesOut["data"].(map[string]any)
	items := data["messages"].([]any)
	found := false
	for _, item := range items {
		m := item.(map[string]any)
		if atts, ok := m["attachments"].([]any); ok && len(atts) == 1 {
			found = true
			att := atts[0].(map[string]any)
			if att["mimeType"] != "image/png" {
				t.Fatalf("attachment mime missing: %+v", att)
			}
			if _, hasBody := m["imageParts"]; hasBody {
				t.Fatal("message must not contain imageParts")
			}
			if _, hasData := att["data"]; hasData {
				t.Fatal("attachment must not contain body data")
			}
		}
	}
	if !found {
		t.Fatal("attachment metadata not persisted")
	}
}

func TestChatMultipartRejectsBadMimeAndTraces(t *testing.T) {
	ts, st := newChatTestServer(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("sessionId", "s1")
	_ = mw.WriteField("userId", "u1")
	_ = mw.WriteField("roleId", "default")
	_ = mw.WriteField("content", "describe")
	fw, err := mw.CreateFormFile("attachment", "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(ts.URL+"/v1/chat", mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d %+v", resp.StatusCode, out)
	}
	if out["error"].(map[string]any)["code"] != "ATTACHMENT_FORMAT_DENIED" {
		t.Fatalf("unexpected error: %+v", out)
	}
	traces, _ := st.Traces.ListAll()
	for _, tr := range traces {
		if tr.EventType == run.EventAttachmentRejected {
			return
		}
	}
	t.Fatal("ATTACHMENT_REJECTED trace missing")
}

func TestChatStreamMultipartAcceptsImage(t *testing.T) {
	ts, st := newChatTestServer(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("sessionId", "s3")
	_ = mw.WriteField("userId", "u1")
	_ = mw.WriteField("roleId", "default")
	_ = mw.WriteField("content", "describe")
	fw, err := mw.CreateFormFile("attachment", "vision.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte{0x89, 0x50, 0x4e, 0x47, 0x0d}); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(ts.URL+"/v1/chat/stream", mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "CHAT_FAILED") || strings.Contains(string(raw), "error") {
		t.Fatalf("stream failed: %s", raw)
	}
	traces, _ := st.Traces.ListAll()
	for _, tr := range traces {
		if tr.EventType == run.EventAttachmentReceived && tr.SessionID == "s3" {
			return
		}
	}
	t.Fatal("stream ATTACHMENT_RECEIVED trace missing")
}

func TestChatAndStreamPersonaFinalMessageConsistent(t *testing.T) {
	ts, _ := newChatTestServer(t)
	body := `{"sessionId":"s1","userId":"u1","roleId":"professor","content":"你好","maxModelCalls":5,"maxToolCalls":5}`
	resp, err := http.Post(ts.URL+"/v1/chat", "application/json", bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	var chatOut map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&chatOut); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	restData := chatOut["data"].(map[string]any)
	finalMap, ok := restData["finalMessage"].(map[string]any)
	if !ok {
		t.Fatalf("REST finalMessage missing: %+v", chatOut)
	}
	restMessage, _ := finalMap["content"].(string)
	if restMessage == "" {
		t.Fatalf("REST finalMessage content missing: %+v", restData)
	}

	streamBody := `{"sessionId":"s2","userId":"u1","roleId":"professor","content":"你好","maxModelCalls":5,"maxToolCalls":5}`
	resp, err = http.Post(ts.URL+"/v1/chat/stream", "application/json", bytes.NewReader([]byte(streamBody)))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	streamMessage := collectStreamText(string(raw))
	if strings.TrimSpace(streamMessage) != strings.TrimSpace(restMessage) {
		t.Fatalf("REST/SSE final message mismatch:\nREST=%q\nSSE=%q", restMessage, streamMessage)
	}
}

func collectStreamText(raw string) string {
	var out strings.Builder
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &payload); err == nil {
			out.WriteString(payload.Text)
		}
	}
	return out.String()
}

func TestChatRejectsActiveSession(t *testing.T) {
	ts, st := newChatTestServer(t)
	_ = st.Runs.Create(run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted,
		CreatedAt: time.Now(), StartedAt: time.Now(), TraceID: run.NewTraceID(),
		MaxModelCalls: 10, MaxToolCalls: 20,
	})
	body, _ := json.Marshal(map[string]any{"sessionId": "s1", "userId": "u1", "roleId": "default", "content": "hello"})
	resp, err := http.Post(ts.URL+"/v1/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d %+v", resp.StatusCode, out)
	}
	errBody := out["error"].(map[string]any)
	if errBody["code"] != agent.CodeRunActiveConflict {
		t.Fatalf("unexpected error: %+v", errBody)
	}
}

func TestResumeEndpointCreatesRun(t *testing.T) {
	ts, st := newChatTestServer(t)
	original := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusInterrupted, Stage: run.StageInterrupted,
		CreatedAt: time.Now(), StartedAt: time.Now(), TraceID: run.NewTraceID(),
		MaxModelCalls: 10, MaxToolCalls: 20,
		ToolCalls: []tool.Call{{CallID: "call_unfinished", ToolName: "calculator", Status: tool.CallUnfinished}},
	}
	if err := st.Runs.Create(original); err != nil {
		t.Fatal(err)
	}
	assistant, _ := json.Marshal(corectx.Message{
		ID: "assistant-1", Role: corectx.RoleAssistant,
		ToolCalls: []corectx.ToolCall{{ID: "call_unfinished", Name: "calculator"}},
		CreatedAt: time.Now(),
	})
	resp, err := http.Post(ts.URL+"/v1/sessions/s1/messages?userId=u1", "application/json", bytes.NewReader(assistant))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	resp, err = http.Post(ts.URL+"/v1/runs/"+string(original.RunID)+"/resume?userId=u1&sessionId=s1&roleId=default", "application/json", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d %+v", resp.StatusCode, out)
	}
	data := out["data"].(map[string]any)
	if data["resumedFromRunId"] != string(original.RunID) {
		t.Fatalf("resumedFromRunId missing: %+v", data)
	}
}

func TestStatusShowsStageAndBudget(t *testing.T) {
	ts, _ := newChatTestServer(t)
	body, _ := json.Marshal(map[string]any{
		"sessionId": "s1", "userId": "u1", "roleId": "default", "content": "hello",
		"maxModelCalls": 5, "maxToolCalls": 7,
	})
	resp, err := http.Post(ts.URL+"/v1/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var chatOut map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&chatOut); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	runID := chatOut["data"].(map[string]any)["runId"].(string)
	resp, err = http.Get(ts.URL + "/v1/runs/" + runID + "?userId=u1&sessionId=s1&roleId=default")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	data := out["data"].(map[string]any)
	if data["stage"] != "final_response" || data["maxModelCalls"] != float64(5) || data["maxToolCalls"] != float64(7) {
		t.Fatalf("stage/budget missing: %+v", data)
	}
	if data["modelMetrics"] == nil {
		t.Fatalf("run status modelMetrics missing: %+v", data)
	}
}

func TestInterruptEndpointMarksRunInterrupted(t *testing.T) {
	ts, st := newChatTestServer(t)
	active := run.Run{
		RunID: run.NewRunID(), SessionID: "s1", UserID: "u1",
		Status: run.StatusRunning, Stage: run.StageStarted,
		CreatedAt: time.Now(), StartedAt: time.Now(), TraceID: run.NewTraceID(),
		MaxModelCalls: 10, MaxToolCalls: 20,
	}
	if err := st.Runs.Create(active); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(ts.URL+"/v1/runs/"+string(active.RunID)+"/interrupt?userId=u1&sessionId=s1&roleId=default", "application/json", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d %+v", resp.StatusCode, out)
	}
	data := out["data"].(map[string]any)
	if data["status"] != "interrupted" {
		t.Fatalf("expected interrupted, got %+v", data)
	}
}

type fakeTool struct {
	name string
}

func (f *fakeTool) Name() string { return f.name }
func (f *fakeTool) Risk() tool.RiskLevel {
	return tool.RiskLow
}
func (f *fakeTool) Definition() tool.Definition {
	return tool.Definition{Name: f.name, Description: "fake", InputSchema: map[string]any{"type": "object"}, RiskLevel: tool.RiskLow}
}
func (f *fakeTool) Run(context.Context, map[string]any) tool.Result {
	return tool.Success(map[string]any{"value": 3})
}
