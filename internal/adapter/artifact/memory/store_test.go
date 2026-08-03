package memory_test

import (
	"testing"
	"time"

	"numen/internal/adapter/artifact/memory"
	"numen/internal/core/artifact"
)

func TestMemoryArtifactStoreCreateGetFindByCall(t *testing.T) {
	s := memory.NewStore()
	a := artifact.ToolArtifact{
		ArtifactID:  "art_1",
		CallID:      "c1",
		ToolName:    "file_read",
		ContentType: "text/plain",
		SizeBytes:   5,
		Content:     "hello",
		CreatedAt:   time.Now(),
	}
	if err := s.Create(a); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("art_1")
	if err != nil || got.Content != "hello" {
		t.Fatalf("get failed: %v %+v", err, got)
	}
	byCall, err := s.FindByCall("c1")
	if err != nil || byCall.ArtifactID != "art_1" {
		t.Fatalf("find by call failed: %v %+v", err, byCall)
	}
	if _, err := s.Get("nope"); err == nil {
		t.Fatal("missing artifact should error")
	}
}
