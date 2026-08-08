package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func TestUILoginAndBearer(t *testing.T) {
	ts, _ := newChatTestServer(t)
	body, _ := json.Marshal(map[string]string{"token": "tok-alice"})
	resp, err := http.Post(ts.URL+"/v1/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status %d", resp.StatusCode)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["data"].(map[string]any)["userId"] != "alice" {
		t.Fatalf("unexpected login profile %+v", out)
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/ui/me", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token status %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/v1/ui/me", nil)
	req.Header.Set("Authorization", "Bearer tok-alice")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid token status %d", resp.StatusCode)
	}
}

func TestUITokenOverridesUserID(t *testing.T) {
	ts, _ := newChatTestServer(t)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/ui/sessions?userId=admin", nil)
	req.Header.Set("Authorization", "Bearer tok-alice")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	sessions := out["data"].(map[string]any)["sessions"].([]any)
	for _, raw := range sessions {
		if raw.(map[string]any)["userId"] != "alice" {
			t.Fatalf("token identity not authoritative: %+v", sessions)
		}
	}
}
