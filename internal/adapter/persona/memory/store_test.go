package memory_test

import (
	"errors"
	"testing"

	personamemory "numen/internal/adapter/persona/memory"
	"numen/internal/core/persona"
)

func TestMemoryStoreSeparatesUsers(t *testing.T) {
	store := personamemory.New()
	style := persona.StyleEntry{UserID: "u1", StyleID: "concise", Name: "精简", Format: "f", Tone: "t", Splitting: "s"}
	if err := store.SaveStyleEntry(style); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetStyleEntry("u2", "concise"); !errors.Is(err, persona.ErrNotFound) {
		t.Fatalf("cross-user style read should fail: %v", err)
	}
	styles, err := store.ListStyleEntries("u1")
	if err != nil || len(styles) != 1 || styles[0].StyleID != "concise" {
		t.Fatalf("style list mismatch: %+v err=%v", styles, err)
	}
}
