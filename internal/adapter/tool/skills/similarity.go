package skills

import (
	"context"
	"sort"
	"strings"

	"numen/internal/core/memory"
	coreskill "numen/internal/core/skill"
)

const (
	similarityMergeThreshold = 0.90
	defaultSimilarityLimit   = 100
)

// SuggestSimilar returns read-only archive/merge suggestions.
func SuggestSimilar(ctx context.Context, docs []coreskill.SkillDocument, threshold float64, embedder memory.EmbeddingProvider) []coreskill.SkillSimilaritySuggestion {
	if threshold <= 0 {
		threshold = 0.75
	}
	local := localScores(docs)
	semantic := semanticScores(ctx, docs, embedder)
	var out []coreskill.SkillSimilaritySuggestion
	for i := 0; i < len(docs); i++ {
		for j := i + 1; j < len(docs); j++ {
			key := docs[i].SkillID + "\x00" + docs[j].SkillID
			score := local[key]
			reason := "local"
			if s, ok := semantic[key]; ok && s > score {
				score = s
				reason = "semantic"
			} else if _, ok := semantic[key]; ok && s > 0 && score > 0 {
				reason = "hybrid"
			}
			if score < threshold {
				continue
			}
			action := "archive"
			if score >= similarityMergeThreshold {
				action = "merge"
			}
			a, b := docs[i].SkillID, docs[j].SkillID
			if a > b {
				a, b = b, a
			}
			out = append(out, coreskill.SkillSimilaritySuggestion{
				SkillA:          a,
				SkillB:          b,
				Score:           roundScore(score),
				SuggestedAction: action,
				Reason:          reason,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if out[i].SkillA != out[j].SkillA {
			return out[i].SkillA < out[j].SkillA
		}
		return out[i].SkillB < out[j].SkillB
	})
	if len(out) > defaultSimilarityLimit {
		out = out[:defaultSimilarityLimit]
	}
	return out
}

func localScores(docs []coreskill.SkillDocument) map[string]float64 {
	texts := make([]string, len(docs))
	for i, d := range docs {
		texts[i] = skillText(d)
	}
	out := map[string]float64{}
	for i := 0; i < len(docs); i++ {
		for j := i + 1; j < len(docs); j++ {
			out[docKey(docs[i], docs[j])] = localSimilarity(texts[i], texts[j])
		}
	}
	return out
}

func semanticScores(ctx context.Context, docs []coreskill.SkillDocument, embedder memory.EmbeddingProvider) map[string]float64 {
	if embedder == nil || len(docs) < 2 {
		return nil
	}
	texts := make([]string, len(docs))
	for i, d := range docs {
		texts[i] = skillText(d)
	}
	vectors, err := embedder.Embed(ctx, texts)
	if err != nil || len(vectors) != len(docs) {
		return nil
	}
	out := map[string]float64{}
	for i := 0; i < len(docs); i++ {
		for j := i + 1; j < len(docs); j++ {
			out[docKey(docs[i], docs[j])] = memory.CosineSimilarity(vectors[i], vectors[j])
		}
	}
	return out
}

func docKey(a, b coreskill.SkillDocument) string {
	if a.SkillID > b.SkillID {
		a, b = b, a
	}
	return a.SkillID + "\x00" + b.SkillID
}

func skillText(d coreskill.SkillDocument) string {
	return strings.ToLower(strings.TrimSpace(d.Name + " " + d.Description + "\n" + d.Body))
}

// localSimilarity uses rune-bigram Jaccard similarity.
func localSimilarity(a, b string) float64 {
	sa := runeBigrams(a)
	sb := runeBigrams(b)
	if len(sa) == 0 || len(sb) == 0 {
		return 0
	}
	intersection := 0
	for bigram, count := range sa {
		if c, ok := sb[bigram]; ok {
			if count < c {
				intersection += count
			} else {
				intersection += c
			}
		}
	}
	union := len(sa)
	for bigram, count := range sb {
		if _, ok := sa[bigram]; !ok {
			union += count
		}
	}
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

func runeBigrams(s string) map[string]int {
	runes := []rune(strings.ToLower(s))
	out := map[string]int{}
	for i := 0; i+1 < len(runes); i++ {
		bigram := string(runes[i : i+2])
		out[bigram]++
	}
	return out
}

func roundScore(v float64) float64 {
	return float64(int(v*10000+0.5)) / 10000
}
