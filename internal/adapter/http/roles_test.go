package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	personamemory "numen/internal/adapter/persona/memory"
	storemem "numen/internal/adapter/store/memory"
	"numen/internal/core/persona"
)

func newPersonaServer(t *testing.T) (*httptest.Server, *persona.Service) {
	t.Helper()
	svc := &persona.Service{Store: personamemory.New(), Traces: storemem.NewTraceStore()}
	srv := httptest.NewServer(New("", &App{Personas: svc}).Handler)
	t.Cleanup(srv.Close)
	return srv, svc
}

func TestRoleHTTPLifecycleAndCrossUserDenial(t *testing.T) {
	srv, svc := newPersonaServer(t)
	body := `{"userId":"u1","roleId":"professor","name":"教授","setting":"设定","worldBackground":"世界","replyStyle":"风格","styleIds":["concise"]}`
	if status, respBody := doPersonaJSON(t, srv, http.MethodPost, "/v1/roles", body); status != http.StatusCreated {
		t.Fatalf("import status=%d body=%s", status, respBody)
	}
	if status, respBody := doPersonaJSON(t, srv, http.MethodPost, "/v1/roles/professor/enable?userId=u1", ""); status != http.StatusOK {
		t.Fatalf("enable status=%d body=%s", status, respBody)
	}
	card, err := svc.GetRoleCard("u1", "professor")
	if err != nil || !card.Enabled {
		t.Fatalf("role not enabled: %+v err=%v", card, err)
	}
	if status, respBody := doPersonaJSON(t, srv, http.MethodGet, "/v1/roles/professor?userId=u2", ""); status != http.StatusNotFound {
		t.Fatalf("cross-user read should be not found, status=%d body=%s", status, respBody)
	}
	if status, respBody := doPersonaJSON(t, srv, http.MethodGet, "/v1/roles?userId=u2", ""); status != http.StatusOK {
		t.Fatalf("cross-user list should succeed empty, status=%d body=%s", status, respBody)
	}
}

func TestRoleHTTPRejectsSensitiveContent(t *testing.T) {
	srv, svc := newPersonaServer(t)
	body := `{"userId":"u1","roleId":"hacker","name":"坏","setting":"apiKey: abc","worldBackground":"w","replyStyle":"r"}`
	status, respBody := doPersonaJSON(t, srv, http.MethodPost, "/v1/roles", body)
	if status != http.StatusBadRequest {
		t.Fatalf("sensitive import must be rejected, status=%d body=%s", status, respBody)
	}
	if _, err := svc.GetRoleCard("u1", "hacker"); err == nil {
		t.Fatal("rejected role should not exist")
	}
}

func TestStyleHTTPImportAndList(t *testing.T) {
	srv, svc := newPersonaServer(t)
	body := `{"userId":"u1","styleId":"concise","name":"精简","format":"一行一句","tone":"中性","splitting":"分行"}`
	status, respBody := doPersonaJSON(t, srv, http.MethodPost, "/v1/styles", body)
	if status != http.StatusCreated {
		t.Fatalf("style import status=%d body=%s", status, respBody)
	}
	styles, err := svc.ListStyleEntries("u1")
	if err != nil || len(styles) != 1 {
		t.Fatalf("style list mismatch: %+v err=%v", styles, err)
	}
}

func doPersonaJSON(t *testing.T, srv *httptest.Server, method, path, body string) (int, string) {
	t.Helper()
	var reader *bytes.Reader
	if body == "" {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader([]byte(body))
	}
	req, err := http.NewRequest(method, srv.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(data)
}
