package webui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndLookup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "webui.json")
	if err := os.WriteFile(path, []byte(`{
		"tokens": {
			"tok-a": {"userId":"alice","operator":false,"defaultRoleId":"default"}
		}
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	lt, ok, err := store.Lookup("tok-a")
	if err != nil || !ok || lt.UserID != "alice" {
		t.Fatalf("lookup failed ok=%v token=%+v err=%v", ok, lt, err)
	}
	if _, ok, _ := store.Lookup("missing"); ok {
		t.Fatal("missing token accepted")
	}
}

func TestLoadRejectsInvalidUser(t *testing.T) {
	path := filepath.Join(t.TempDir(), "webui.json")
	if err := os.WriteFile(path, []byte(`{"tokens":{"x":{"userId":"../alice"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("invalid user accepted")
	}
}
