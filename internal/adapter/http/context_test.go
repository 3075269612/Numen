package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	sessionmemory "numen/internal/adapter/session/memory"
	corectx "numen/internal/core/context"
)

func TestSessionEndpoints(t *testing.T) {
	sessions := sessionmemory.New()
	if err := sessions.Create(corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	srv := New("", &App{Sessions: sessions})
	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()

	res, err := http.Get(ts.URL + "/v1/sessions/s1?userId=u1&roleId=default")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status: %d", res.StatusCode)
	}

	msg := corectx.Message{ID: "m1", Role: corectx.RoleUser, Content: "hello", CreatedAt: time.Now()}
	body, _ := json.Marshal(msg)
	res, err = http.Post(ts.URL+"/v1/sessions/s1/messages?userId=u1&roleId=default", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("append status: %d", res.StatusCode)
	}

	res, err = http.Get(ts.URL + "/v1/sessions/s1/messages?userId=u1&roleId=default")
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		OK   bool `json:"ok"`
		Data struct {
			Messages []corectx.Message `json:"messages"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if !payload.OK || len(payload.Data.Messages) != 1 || payload.Data.Messages[0].Content != "hello" {
		t.Fatalf("unexpected messages payload: %+v", payload)
	}
}

func TestSessionListByUser(t *testing.T) {
	sessions := sessionmemory.New()
	now := time.Now()
	if err := sessions.Create(corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: now, LastMessageAt: now.Add(time.Second)}); err != nil {
		t.Fatal(err)
	}
	if err := sessions.Create(corectx.Session{SessionID: "s2", UserID: "u2", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	srv := New("", &App{Sessions: sessions})
	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()
	res, err := http.Get(ts.URL + "/v1/sessions?userId=u1&roleId=default")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct {
		OK   bool `json:"ok"`
		Data struct {
			Sessions []corectx.Session `json:"sessions"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || len(out.Data.Sessions) != 1 || out.Data.Sessions[0].SessionID != "s1" {
		t.Fatalf("unexpected sessions: %+v", out)
	}
}
