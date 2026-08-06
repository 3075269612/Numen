package openai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"numen/internal/core/memory"
)

func TestEmbedReturnsVectors(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"index": 0, "embedding": []float32{0.1, 0.2}}},
		})
	}))
	defer ts.Close()
	c, err := NewClient(memory.SemanticConfig{BaseURL: ts.URL, EmbeddingModel: "m"})
	if err != nil {
		t.Fatal(err)
	}
	vectors, err := c.Embed(context.Background(), []string{"hello"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 1 || len(vectors[0]) != 2 {
		t.Fatalf("unexpected vectors %+v", vectors)
	}
}

func TestEmbedFailureIsUnavailable(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer ts.Close()
	c, _ := NewClient(memory.SemanticConfig{BaseURL: ts.URL, EmbeddingModel: "m"})
	_, err := c.Embed(context.Background(), []string{"hello"})
	if !errors.Is(err, memory.ErrSemanticUnavailable) {
		t.Fatalf("expected unavailable, got %v", err)
	}
}

func TestRerankOrdersDocuments(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/rerank" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []map[string]any{
				{"index": 1, "relevance_score": 0.9},
				{"index": 0, "relevance_score": 0.2},
			},
		})
	}))
	defer ts.Close()
	c, _ := NewClient(memory.SemanticConfig{BaseURL: ts.URL, EmbeddingModel: "m", RerankModel: "r"})
	scores, err := c.Rerank(context.Background(), "q", []string{"a", "b"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(scores) != 2 || scores[0].Index != 1 || scores[0].Score != 0.9 {
		t.Fatalf("unexpected rerank scores %+v", scores)
	}
}

func TestRerankMissingModelIsUnavailable(t *testing.T) {
	c, _ := NewClient(memory.SemanticConfig{BaseURL: "http://127.0.0.1:1", EmbeddingModel: "m"})
	_, err := c.Rerank(context.Background(), "q", []string{"a"}, 1)
	if !errors.Is(err, memory.ErrSemanticUnavailable) {
		t.Fatalf("expected unavailable, got %v", err)
	}
}
