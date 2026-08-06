package memory

import "testing"

func TestCosineSimilarity(t *testing.T) {
	a := []float32{1, 0, 0}
	b := []float32{1, 0, 0}
	if got := CosineSimilarity(a, b); got != 1 {
		t.Fatalf("identical vectors expected 1, got %v", got)
	}
	if got := CosineSimilarity(a, []float32{0, 1, 0}); got != 0 {
		t.Fatalf("orthogonal vectors expected 0, got %v", got)
	}
	if got := CosineSimilarity(a, []float32{1, 1, 0}); got < 0.7 || got > 0.71 {
		t.Fatalf("expected ~0.707, got %v", got)
	}
	if got := CosineSimilarity(nil, a); got != 0 {
		t.Fatalf("empty vector expected 0, got %v", got)
	}
}

func TestRRFScore(t *testing.T) {
	if got := RRFScore(0, 60); got <= 0 || got >= 1 {
		t.Fatalf("rank 0 score out of range: %v", got)
	}
	if RRFScore(0, 60) <= RRFScore(1, 60) {
		t.Fatal("higher rank must score higher")
	}
}
