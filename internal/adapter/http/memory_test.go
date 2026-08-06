package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	memfusion "numen/internal/adapter/memory/fusion"
	memmemory "numen/internal/adapter/memory/memory"
	mempolicy "numen/internal/adapter/memory/policy"
	semanticindex "numen/internal/adapter/semantic/index"
	memstore "numen/internal/adapter/store/memory"
	"numen/internal/core/memory"
)

type httpFakeEmbedder struct{}

func (httpFakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, 0, len(texts))
	for _, text := range texts {
		if strings.Contains(strings.ToLower(text), "short") {
			out = append(out, []float32{1, 0})
		} else {
			out = append(out, []float32{0, 1})
		}
	}
	return out, nil
}

func TestMemoryCategoryDeniedByPolicy(t *testing.T) {
	st := memstore.New()
	base := memmemory.New()
	policy := memory.NewMapMemoryWritePolicy()
	policy.BanCategory("u1", memory.CategoryProfile)
	store := &mempolicy.PolicyStore{Store: base, Policy: policy, Traces: st.Traces}
	srv := New("127.0.0.1:0", &App{Memories: store, Traces: st.Traces})
	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()

	body, _ := json.Marshal(map[string]any{
		"userId": "u1", "roleId": "assistant", "category": "PROFILE",
		"content": "secret", "sourceSessionId": "s1", "sourceTraceId": "trace-1",
	})
	resp, err := http.Post(ts.URL+"/v1/memories", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("banned category write returned %d", resp.StatusCode)
	}

	body, _ = json.Marshal(map[string]any{
		"userId": "u1", "roleId": "assistant", "category": "EVENT",
		"content": "ok", "sourceSessionId": "s1", "sourceTraceId": "trace-1",
	})
	resp, err = http.Post(ts.URL+"/v1/memories", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("allowed category write returned %d", resp.StatusCode)
	}
}

func TestMemorySearchReturnsHitsWithHybrid(t *testing.T) {
	base := memmemory.New()
	if _, err := base.Write(memory.MemoryWriteRequest{
		UserID: "u1", RoleID: "r1", Category: memory.CategoryPreference,
		Content: "user prefers short answers", SourceTraceID: "t1", Confidence: 80,
	}); err != nil {
		t.Fatal(err)
	}
	idx := semanticindex.NewMemory()
	idx.Embedder = httpFakeEmbedder{}
	hybrid := &memfusion.Search{Keyword: base, Embedder: httpFakeEmbedder{}, Index: idx, TopK: 5}
	st := memstore.New()
	srv := New("127.0.0.1:0", &App{Memories: base, HybridSearch: hybrid, Traces: st.Traces})
	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/v1/memories?userId=u1&sessionId=s1&roleId=r1&query=short+answers")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected hybrid hits, got %+v", body)
	}
	hits, ok := data["hits"].([]any)
	entries, ok2 := data["entries"].([]any)
	if !ok || !ok2 || len(hits) == 0 || len(entries) == 0 {
		t.Fatalf("expected hybrid hits, got %+v", body)
	}
	first, ok := hits[0].(map[string]any)
	if !ok || first["source"] != "fused" {
		t.Fatalf("expected fused source, got %+v", hits[0])
	}
}
