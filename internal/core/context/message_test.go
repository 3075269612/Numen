package context_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	corectx "numen/internal/core/context"
)

func TestMessagePersistsMetadataOnly(t *testing.T) {
	m := corectx.Message{
		ID:        "u1",
		Role:      corectx.RoleUser,
		Content:   "describe",
		CreatedAt: time.Now(),
		Attachments: []corectx.Attachment{{
			ID: "a1", Kind: "image", Ref: "vision.png", SizeBytes: 4, MimeType: "image/png",
		}},
		ImageParts: []corectx.ImagePart{{ID: "a1", MimeType: "image/png", Data: []byte("body")}},
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, forbidden := range []string{"imageParts", "body", "data"} {
		if strings.Contains(s, forbidden) {
			t.Fatalf("message JSON must not contain %q: %s", forbidden, s)
		}
	}
	if !strings.Contains(s, `"mimeType":"image/png"`) || !strings.Contains(s, `"sizeBytes":4`) {
		t.Fatalf("metadata missing: %s", s)
	}
}
