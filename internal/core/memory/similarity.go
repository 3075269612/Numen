package memory

import "math"

// CosineSimilarity computes the cosine similarity of two vectors.
func CosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// RRFScore combines ranks from multiple lists using reciprocal rank fusion.
func RRFScore(rank int, k int) float64 {
	if rank < 0 {
		return 0
	}
	return 1.0 / float64(k+rank+1)
}
