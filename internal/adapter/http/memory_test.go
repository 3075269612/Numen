package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	memmemory "numen/internal/adapter/memory/memory"
	mempolicy "numen/internal/adapter/memory/policy"
	memstore "numen/internal/adapter/store/memory"
	"numen/internal/core/memory"
)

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
