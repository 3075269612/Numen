package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"numen/internal/adapter/tool/web"
)

func TestFetchSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("hello web"))
	}))
	defer srv.Close()
	h := &web.FetchToolHandler{}
	res := h.Run(context.Background(), map[string]any{"url": srv.URL})
	if res.Kind != "success" {
		t.Fatalf("fetch failed: %+v", res)
	}
	data := res.Data.(map[string]any)
	if data["content"] != "hello web" {
		t.Fatalf("unexpected body: %+v", data)
	}
}

func TestFetchRejectsNonHTTPURL(t *testing.T) {
	h := &web.FetchToolHandler{}
	res := h.Run(context.Background(), map[string]any{"url": "file:///etc/passwd"})
	if res.ErrorKind == "" || !strings.Contains(res.Message, "http://") {
		t.Fatalf("expected invalid url error: %+v", res)
	}
}

func TestFetchEnforcesMaxBytes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 100)))
	}))
	defer srv.Close()
	h := &web.FetchToolHandler{}
	res := h.Run(context.Background(), map[string]any{"url": srv.URL, "maxBytes": 10})
	if res.Code != "SIZE_LIMIT" {
		t.Fatalf("expected SIZE_LIMIT: %+v", res)
	}
}
