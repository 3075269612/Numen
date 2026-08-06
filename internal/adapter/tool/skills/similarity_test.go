package skills

import (
	"context"
	"errors"
	"testing"

	coreskill "numen/internal/core/skill"
)

func TestSuggestSimilarDuplicateSkills(t *testing.T) {
	docs := []coreskill.SkillDocument{
		{SkillID: "alpha", Name: "Same", Description: "repeat workflow", Body: "# Same\nsame body"},
		{SkillID: "beta", Name: "Same", Description: "repeat workflow", Body: "# Same\nsame body"},
	}
	out := SuggestSimilar(context.Background(), docs, 0.75, nil)
	if len(out) != 1 || out[0].SuggestedAction != "merge" {
		t.Fatalf("expected merge suggestion, got %+v", out)
	}
}

func TestSuggestSimilarBelowThreshold(t *testing.T) {
	docs := []coreskill.SkillDocument{
		{SkillID: "alpha", Name: "Alpha", Body: "write documents"},
		{SkillID: "beta", Name: "Beta", Body: "calculate arithmetic expressions"},
	}
	out := SuggestSimilar(context.Background(), docs, 0.75, nil)
	if len(out) != 0 {
		t.Fatalf("expected no suggestions, got %+v", out)
	}
}

func TestSuggestSimilarFallsBackWhenSemanticFails(t *testing.T) {
	docs := []coreskill.SkillDocument{
		{SkillID: "alpha", Name: "Same", Description: "repeat workflow", Body: "# Same\nsame body"},
		{SkillID: "beta", Name: "Same", Description: "repeat workflow", Body: "# Same\nsame body"},
	}
	out := SuggestSimilar(context.Background(), docs, 0.75, &failingEmbedder{})
	if len(out) != 1 {
		t.Fatalf("semantic failure should fall back to local, got %+v", out)
	}
}

func TestSuggestSimilarSemanticEnhances(t *testing.T) {
	docs := []coreskill.SkillDocument{
		{SkillID: "alpha", Name: "Alpha", Body: "short"},
		{SkillID: "beta", Name: "Beta", Body: "short"},
	}
	out := SuggestSimilar(context.Background(), docs, 0.75, &fixedEmbedder{})
	if len(out) != 1 || out[0].Reason != "semantic" {
		t.Fatalf("expected semantic suggestion, got %+v", out)
	}
}

type failingEmbedder struct{}

func (f *failingEmbedder) Embed(context.Context, []string) ([][]float32, error) {
	return nil, errors.New("unavailable")
}

type fixedEmbedder struct{}

func (f *fixedEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{float32(i + 1), 1}
	}
	return out, nil
}
