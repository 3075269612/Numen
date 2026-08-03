package file_test

import (
	"testing"
	"time"

	"numen/internal/adapter/artifact/file"
	"numen/internal/core/artifact"
)

func TestFileArtifactStorePersistsAndRecovers(t *testing.T) {
	dir := t.TempDir()
	s, err := file.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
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
	s2, err := file.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s2.Get("art_1")
	if err != nil || got.Content != "hello" {
		t.Fatalf("recovery failed: %v %+v", err, got)
	}
	byCall, err := s2.FindByCall("c1")
	if err != nil || byCall.ArtifactID != "art_1" {
		t.Fatalf("find by call failed: %v %+v", err, byCall)
	}
}
