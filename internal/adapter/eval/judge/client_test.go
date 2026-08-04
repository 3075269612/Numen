package evaljudge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"numen/internal/core/eval"
)

func TestClientScoresMedian(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"relevance\":4,\"persona_consistency\":5,\"tool_usage\":null,\"overall\":4}"}}]}`))
	}))
	defer server.Close()
	c := &Client{BaseURL: server.URL, Model: "judge", Samples: 3}
	score, err := c.Score(context.Background(), eval.GoldenCase{UserMessage: "hi"}, eval.RunOutcome{Status: "succeeded", FinalContent: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if score.Overall == nil || *score.Overall != 4 {
		t.Fatalf("unexpected score %+v", score)
	}
}
