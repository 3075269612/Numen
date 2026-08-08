package postgres

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"numen/internal/core/memory"
)

// SemanticIndexStore persists derived memory embeddings in PostgreSQL.
type SemanticIndexStore struct {
	pool      *Pool
	Embedder  memory.EmbeddingProvider
	BatchSize int
}

// NewSemanticIndexStore creates a PostgreSQL semantic index store.
func NewSemanticIndexStore(pool *Pool) *SemanticIndexStore {
	return &SemanticIndexStore{pool: pool, BatchSize: 1}
}

func (s *SemanticIndexStore) key(userID, roleID string, category memory.MemoryCategory) string {
	return userID + ":" + roleID + ":" + string(category)
}

func (s *SemanticIndexStore) Has(userID, roleID string, category memory.MemoryCategory) bool {
	var count int
	if category != "" {
		err := s.pool.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM semantic_index WHERE user_id=$1 AND role_id=$2 AND category=$3`,
			userID, roleID, category).Scan(&count)
		return err == nil && count > 0
	}
	err := s.pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM semantic_index WHERE user_id=$1 AND role_id=$2`,
		userID, roleID).Scan(&count)
	return err == nil && count > 0
}

func (s *SemanticIndexStore) Rebuild(ctx context.Context, entries []memory.MemoryEntry) error {
	if s.Embedder == nil {
		return memory.ErrSemanticUnavailable
	}
	groups := map[string][]memory.MemoryEntry{}
	for _, e := range entries {
		k := s.key(e.UserID, e.RoleID, e.Category)
		groups[k] = append(groups[k], e)
	}
	for k, group := range groups {
		parts := strings.SplitN(k, ":", 3)
		if len(parts) != 3 {
			continue
		}
		indexed, err := s.embedEntries(ctx, group)
		if err != nil {
			return err
		}
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx,
			`DELETE FROM semantic_index WHERE user_id=$1 AND role_id=$2 AND category=$3`,
			parts[0], parts[1], parts[2]); err != nil {
			return err
		}
		for _, ie := range indexed {
			if err := insertSemanticEntryTx(ctx, tx, ie); err != nil {
				return err
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (s *SemanticIndexStore) Upsert(ctx context.Context, entry memory.MemoryEntry) error {
	if s.Embedder == nil {
		return memory.ErrSemanticUnavailable
	}
	vectors, err := s.Embedder.Embed(ctx, []string{entry.Content})
	if err != nil || len(vectors) == 0 {
		if err == nil {
			err = memory.ErrSemanticUnavailable
		}
		return err
	}
	return insertSemanticEntry(ctx, s.pool, memory.SemanticIndexEntry{
		Entry: entry, Vector: vectors[0], Version: 1, UpdatedAt: time.Now(),
	})
}

func (s *SemanticIndexStore) SearchSimilar(ctx context.Context, query memory.MemorySearchQuery, embedding []float32, minSimilarity float64, limit int) ([]memory.SemanticHit, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT me.data, si.vector
		 FROM semantic_index si
		 JOIN memory_entries me ON me.memory_id = si.memory_id
		 WHERE si.user_id=$1 AND si.role_id=$2
		   AND ($3 = '' OR si.category = $3)
		   AND me.archived = false`,
		query.UserID, query.RoleID, string(query.Category))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]memory.SemanticHit, 0)
	for rows.Next() {
		var rawEntry []byte
		var rawVector []byte
		if err := rows.Scan(&rawEntry, &rawVector); err != nil {
			return nil, err
		}
		var e memory.MemoryEntry
		if err := json.Unmarshal(rawEntry, &e); err != nil {
			return nil, err
		}
		var vector []float32
		if err := json.Unmarshal(rawVector, &vector); err != nil {
			return nil, err
		}
		score := memory.CosineSimilarity(embedding, vector)
		if score < minSimilarity {
			continue
		}
		out = append(out, memory.SemanticHit{Entry: e, Score: score})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, rows.Err()
}

func (s *SemanticIndexStore) embedEntries(ctx context.Context, entries []memory.MemoryEntry) ([]memory.SemanticIndexEntry, error) {
	batch := s.BatchSize
	if batch <= 0 {
		batch = 1
	}
	out := make([]memory.SemanticIndexEntry, 0, len(entries))
	for i := 0; i < len(entries); i += batch {
		end := i + batch
		if end > len(entries) {
			end = len(entries)
		}
		texts := make([]string, 0, end-i)
		for _, e := range entries[i:end] {
			texts = append(texts, e.Content)
		}
		vectors, err := s.Embedder.Embed(ctx, texts)
		if err != nil {
			return nil, err
		}
		if len(vectors) != end-i {
			return nil, memory.ErrSemanticUnavailable
		}
		for j, e := range entries[i:end] {
			out = append(out, memory.SemanticIndexEntry{
				Entry: e, Vector: vectors[j], Version: 1, UpdatedAt: time.Now(),
			})
		}
	}
	return out, nil
}

func insertSemanticEntry(ctx context.Context, q pgxQuerier, ie memory.SemanticIndexEntry) error {
	return insertSemanticEntryTx(ctx, q, ie)
}

func insertSemanticEntryTx(ctx context.Context, q pgxQuerier, ie memory.SemanticIndexEntry) error {
	vector, err := json.Marshal(ie.Vector)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx,
		`INSERT INTO semantic_index (memory_id, user_id, role_id, category, vector, version, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (memory_id) DO UPDATE
		 SET user_id=EXCLUDED.user_id, role_id=EXCLUDED.role_id, category=EXCLUDED.category,
		     vector=EXCLUDED.vector, version=semantic_index.version+1, updated_at=EXCLUDED.updated_at`,
		ie.Entry.MemoryID, ie.Entry.UserID, ie.Entry.RoleID, ie.Entry.Category,
		vector, ie.Version, ie.UpdatedAt)
	return err
}
