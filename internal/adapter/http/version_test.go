package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVersionEndpoint(t *testing.T) {
	s := &Server{App: &App{Mode: "memory", Version: "test", Model: "fake-model"}}
	req := httptest.NewRequest(http.MethodGet, "/v1/version", nil)
	rec := httptest.NewRecorder()
	s.handleVersion(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Body.String(); !strings.Contains(got, `"version":"test"`) {
		t.Fatalf("unexpected body %s", got)
	}
	if got := rec.Body.String(); !strings.Contains(got, `"model":"fake-model"`) {
		t.Fatalf("model missing in body %s", got)
	}
}
