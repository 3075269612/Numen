package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	memfile "numen/internal/adapter/memory/file"
	memfusion "numen/internal/adapter/memory/fusion"
	semindex "numen/internal/adapter/semantic/index"
	semopenai "numen/internal/adapter/semantic/openai"
	storemem "numen/internal/adapter/store/memory"
	"numen/internal/core/memory"
)

const (
	evalUser   = "u1"
	evalRole   = "r1"
	evalTopK   = 5
	evalBatch  = 32
	evalBudget = 120 * time.Second
)

type benchmarkDataset struct {
	SchemaVersion string      `json:"schemaVersion"`
	Name          string      `json:"name"`
	Description   string      `json:"description"`
	Facts         []benchFact `json:"facts"`
	Cases         []benchCase `json:"cases"`
}

type benchFact struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Content  string `json:"content"`
}

type benchCase struct {
	Query    string   `json:"query"`
	Expected []string `json:"expected"`
}

type benchReport struct {
	SchemaVersion       string       `json:"schemaVersion"`
	Dataset             string       `json:"dataset"`
	Facts               int          `json:"facts"`
	Queries             int          `json:"queries"`
	TopN                int          `json:"topN"`
	CandidateLimit      int          `json:"candidateLimit"`
	Top1Accuracy        float64      `json:"top1Accuracy"`
	RecallAtTopN        float64      `json:"recallAtTopN"`
	KeywordTop1Accuracy float64      `json:"keywordTop1Accuracy"`
	KeywordRecallAtTopN float64      `json:"keywordRecallAtTopN"`
	MeanQueryLatencyMs  float64      `json:"meanQueryLatencyMs"`
	SemanticFirstHits   int          `json:"semanticFirstHits"`
	KeywordFirstHits    int          `json:"keywordFirstHits"`
	FailedQueries       int          `json:"failedQueries"`
	Cases               []caseResult `json:"cases"`
}

type caseResult struct {
	Query            string   `json:"query"`
	Expected         []string `json:"expected"`
	Top1             bool     `json:"top1"`
	HitAtTopN        bool     `json:"hitAtTopN"`
	Retrieved        []string `json:"retrieved"`
	FirstHitSource   string   `json:"firstHitSource,omitempty"`
	KeywordRetrieved []string `json:"keywordRetrieved,omitempty"`
	LatencyMs        float64  `json:"latencyMs"`
	Error            string   `json:"error,omitempty"`
}

func main() {
	semanticPath := flag.String("semantic-config", "semantic.json", "path to semantic service config")
	casesPath := flag.String("cases", "testdata/retrieval/benchmark-v1.json", "path to retrieval benchmark dataset")
	flag.Parse()

	ds, err := loadDataset(*casesPath)
	if err != nil {
		fail(err)
	}
	cfg, err := loadSemanticConfig(*semanticPath)
	if err != nil {
		fail(err)
	}
	client, err := semopenai.NewClient(cfg)
	if err != nil {
		fail(err)
	}
	report, err := runBenchmark(ds, cfg, client)
	if err != nil {
		fail(err)
	}
	out, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(out))
}

func loadDataset(path string) (benchmarkDataset, error) {
	var ds benchmarkDataset
	data, err := os.ReadFile(path)
	if err != nil {
		return ds, err
	}
	if err := json.Unmarshal(data, &ds); err != nil {
		return ds, err
	}
	return ds, nil
}

func loadSemanticConfig(path string) (memory.SemanticConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return memory.SemanticConfig{}, err
	}
	var cfg memory.SemanticConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return memory.SemanticConfig{}, err
	}
	return cfg.Normalize()
}

func runBenchmark(ds benchmarkDataset, cfg memory.SemanticConfig, client *semopenai.Client) (benchReport, error) {
	root, err := os.MkdirTemp("", "numen-retrieval-eval-*")
	if err != nil {
		return benchReport{}, err
	}
	defer os.RemoveAll(root)

	base, err := memfile.New(root)
	if err != nil {
		return benchReport{}, err
	}
	idx := semindex.New(root)
	idx.Embedder = client
	idx.BatchSize = evalBatch
	traces := storemem.NewTraceStore()
	hybrid := &memfusion.Search{
		Keyword:              base,
		Embedder:             client,
		Index:                idx,
		Reranker:             client,
		Traces:               traces,
		MinSimilarity:        cfg.MinSimilarity,
		CandidateLimit:       cfg.CandidateLimit,
		TopK:                 evalTopK,
		RerankCandidateLimit: cfg.RerankCandidateLimit,
	}

	byFactContent := map[string]string{}
	for _, f := range ds.Facts {
		_, err := base.Write(memory.MemoryWriteRequest{
			UserID:        evalUser,
			RoleID:        evalRole,
			Category:      memory.MemoryCategory(f.Category),
			Scope:         memory.ScopeRole,
			Content:       f.Content,
			SourceTraceID: "eval-" + f.ID,
			Confidence:    80,
		})
		if err != nil {
			return benchReport{}, fmt.Errorf("write fact %s: %w", f.ID, err)
		}
		byFactContent[f.Content] = f.ID
	}

	report := benchReport{
		SchemaVersion:  ds.SchemaVersion,
		Dataset:        ds.Name,
		Facts:          len(ds.Facts),
		Queries:        len(ds.Cases),
		TopN:           evalTopK,
		CandidateLimit: cfg.CandidateLimit,
		Cases:          make([]caseResult, 0, len(ds.Cases)),
	}
	var top1Hit, recallHit, kwTop1Hit, kwRecallHit, semanticFirst, keywordFirst int
	var latencyTotal time.Duration

	for _, c := range ds.Cases {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), evalBudget)
		res, err := hybrid.Search(ctx, memory.MemorySearchQuery{
			UserID: evalUser,
			RoleID: evalRole,
			Query:  c.Query,
			Limit:  evalTopK,
		})
		cancel()
		latency := time.Since(start)
		latencyTotal += latency

		row := caseResult{
			Query:     c.Query,
			Expected:  c.Expected,
			LatencyMs: float64(latency.Microseconds()) / 1000.0,
		}
		if err != nil {
			row.Error = err.Error()
			report.FailedQueries++
		} else {
			row.Retrieved = toFactIDs(res.Entries, byFactContent)
			row.Top1 = matches(row.Retrieved, c.Expected, 1)
			row.HitAtTopN = matches(row.Retrieved, c.Expected, evalTopK)
			if len(res.Hits) > 0 {
				row.FirstHitSource = res.Hits[0].Source
			}
			if row.Top1 {
				top1Hit++
			}
			if row.HitAtTopN {
				recallHit++
			}
			if row.FirstHitSource == "keyword" {
				keywordFirst++
			} else {
				semanticFirst++
			}
		}

		kwRes, kwErr := base.Search(memory.MemorySearchQuery{
			UserID: evalUser,
			RoleID: evalRole,
			Query:  c.Query,
			Limit:  evalTopK,
		})
		if kwErr == nil {
			row.KeywordRetrieved = toFactIDs(kwRes.Entries, byFactContent)
			if matches(row.KeywordRetrieved, c.Expected, 1) {
				kwTop1Hit++
			}
			if matches(row.KeywordRetrieved, c.Expected, evalTopK) {
				kwRecallHit++
			}
		}
		report.Cases = append(report.Cases, row)
	}

	n := len(ds.Cases)
	report.Top1Accuracy = round3(float64(top1Hit) / float64(n))
	report.RecallAtTopN = round3(float64(recallHit) / float64(n))
	report.KeywordTop1Accuracy = round3(float64(kwTop1Hit) / float64(n))
	report.KeywordRecallAtTopN = round3(float64(kwRecallHit) / float64(n))
	if n > 0 {
		report.MeanQueryLatencyMs = float64(latencyTotal.Microseconds()) / 1000.0 / float64(n)
	}
	report.SemanticFirstHits = semanticFirst
	report.KeywordFirstHits = keywordFirst
	return report, nil
}

func toFactIDs(entries []memory.MemoryEntry, byContent map[string]string) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if id, ok := byContent[e.Content]; ok {
			out = append(out, id)
		}
	}
	return out
}

func matches(retrieved, expected []string, topN int) bool {
	if len(retrieved) > topN {
		retrieved = retrieved[:topN]
	}
	for _, got := range retrieved {
		for _, want := range expected {
			if got == want {
				return true
			}
		}
	}
	return false
}

func round3(v float64) float64 {
	return float64(int(v*1000+0.5)) / 1000
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
