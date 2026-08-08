package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"numen/internal/core/memory"
	"numen/internal/core/run"
)

// MemoryStore persists long-term memory entries in PostgreSQL.
type MemoryStore struct {
	pool   *Pool
	Traces run.TraceStore
	Now    func() time.Time
}

// NewMemoryStore creates a PostgreSQL memory store.
func NewMemoryStore(pool *Pool, traces run.TraceStore) *MemoryStore {
	return &MemoryStore{pool: pool, Traces: traces}
}

func (s *MemoryStore) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *MemoryStore) trace(action string, detail map[string]any) {
	if s.Traces == nil {
		return
	}
	_ = s.Traces.Append(run.Trace{
		TraceID: run.NewTraceID(), Kind: "memory", Action: action,
		Detail: detail, Timestamp: s.now(),
	})
}

func (s *MemoryStore) Write(req memory.MemoryWriteRequest) (memory.MemoryWriteResult, error) {
	if err := req.Validate(); err != nil {
		return memory.MemoryWriteResult{}, err
	}
	if err := memory.ValidateScopeIDs(req.UserID, req.RoleID, req.Category); err != nil {
		return memory.MemoryWriteResult{}, err
	}
	ctx := context.Background()
	lockKey := fmt.Sprintf("memory:%s:%s:%s", req.UserID, req.RoleID, req.Category)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return memory.MemoryWriteResult{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockKey); err != nil {
		return memory.MemoryWriteResult{}, err
	}

	now := s.now()
	dup, err := s.findDuplicate(ctx, tx, req)
	if err != nil {
		return memory.MemoryWriteResult{}, err
	}
	if dup != nil {
		updated := *dup
		updated.Sources = append(updated.Sources, memory.MemorySource{
			SessionID: req.SourceSessionID, MessageID: req.SourceMessageID,
			TraceID: req.SourceTraceID, RecordedAt: now,
		})
		updated.Confidence = bumpConfidence(updated.Confidence)
		updated.UpdatedAt = now
		if err := s.updateEntry(ctx, tx, updated); err != nil {
			return memory.MemoryWriteResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return memory.MemoryWriteResult{}, err
		}
		s.trace(run.MemoryWriteDuplicate, map[string]any{
			"memoryId": updated.MemoryID, "userId": req.UserID, "roleId": req.RoleID,
			"category": string(req.Category), "confidence": updated.Confidence,
		})
		return memory.MemoryWriteResult{
			MemoryID: updated.MemoryID, Success: true, DuplicateOf: updated.MemoryID,
			Outcome: memory.OutcomeDuplicate, Similarity: 1, Confidence: updated.Confidence,
		}, nil
	}

	var count int
	if err := tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM memory_entries WHERE user_id=$1 AND role_id=$2 AND category=$3`,
		req.UserID, req.RoleID, req.Category).Scan(&count); err != nil {
		return memory.MemoryWriteResult{}, err
	}
	entry := memory.MemoryEntry{
		MemoryID:        fmt.Sprintf("mem-%d-%d", now.UnixNano(), count),
		UserID:          req.UserID,
		RoleID:          req.RoleID,
		Category:        req.Category,
		Scope:           memory.ScopeRole,
		Content:         strings.TrimSpace(req.Content),
		SourceSessionID: req.SourceSessionID,
		SourceMessageID: req.SourceMessageID,
		SourceTraceID:   req.SourceTraceID,
		Sources: []memory.MemorySource{{
			SessionID: req.SourceSessionID, MessageID: req.SourceMessageID,
			TraceID: req.SourceTraceID, RecordedAt: now,
		}},
		Confidence: req.Confidence,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.insertEntry(ctx, tx, entry); err != nil {
		return memory.MemoryWriteResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return memory.MemoryWriteResult{}, err
	}
	s.trace(run.MemoryWriteCreated, map[string]any{
		"memoryId": entry.MemoryID, "userId": req.UserID, "roleId": req.RoleID,
		"category": string(req.Category), "confidence": entry.Confidence,
	})
	return memory.MemoryWriteResult{
		MemoryID: entry.MemoryID, Success: true, Outcome: memory.OutcomeCreated,
		Confidence: entry.Confidence,
	}, nil
}

func (s *MemoryStore) Update(req memory.MemoryUpdateRequest) (memory.MemoryEntry, error) {
	if req.UserID == "" || req.MemoryID == "" {
		return memory.MemoryEntry{}, fmt.Errorf("userId and memoryId required")
	}
	if req.Source.TraceID == "" {
		return memory.MemoryEntry{}, fmt.Errorf("source trace required")
	}
	ctx := context.Background()
	entry, err := s.find(ctx, req.UserID, req.MemoryID)
	if err != nil {
		return memory.MemoryEntry{}, err
	}
	now := s.now()
	if req.Content != "" {
		entry.Content = strings.TrimSpace(req.Content)
	}
	if req.Confidence > 0 {
		entry.Confidence = req.Confidence
	} else if entry.Confidence == 0 {
		entry.Confidence = 80
	}
	entry.Sources = append(entry.Sources, req.Source)
	entry.UpdatedAt = now
	if err := s.updateEntry(ctx, s.pool, entry); err != nil {
		return memory.MemoryEntry{}, err
	}
	s.trace(run.MemoryWriteUpdated, map[string]any{
		"memoryId": entry.MemoryID, "userId": req.UserID, "roleId": entry.RoleID,
		"category": string(entry.Category), "confidence": entry.Confidence,
	})
	return entry, nil
}

func (s *MemoryStore) Archive(userID, memoryID string) (memory.MemoryEntry, error) {
	ctx := context.Background()
	entry, err := s.find(ctx, userID, memoryID)
	if err != nil {
		return memory.MemoryEntry{}, err
	}
	if !entry.Archived {
		entry.Archived = true
		if err := s.updateEntry(ctx, s.pool, entry); err != nil {
			return memory.MemoryEntry{}, err
		}
	}
	return entry, nil
}

func (s *MemoryStore) Read(userID, memoryID string) (memory.MemoryEntry, error) {
	return s.find(context.Background(), userID, memoryID)
}

func (s *MemoryStore) Search(query memory.MemorySearchQuery) (memory.MemorySearchResult, error) {
	if query.Category != "" {
		if err := memory.ValidateScopeIDs(query.UserID, query.RoleID, query.Category); err != nil {
			return memory.MemorySearchResult{}, err
		}
	} else {
		if !memory.ValidScopeID(query.UserID) || !memory.ValidScopeID(query.RoleID) {
			return memory.MemorySearchResult{}, fmt.Errorf("invalid scope")
		}
	}
	sql := `SELECT data FROM memory_entries
		WHERE user_id=$1 AND role_id=$2
		  AND ($3 = '' OR category = $3)
		  AND archived=$4
		  AND ($5 = '' OR content ILIKE $6)
		ORDER BY created_at`
	args := []any{query.UserID, query.RoleID, string(query.Category), query.IncludeArchived, query.Query, "%" + query.Query + "%"}
	if query.Limit > 0 {
		sql += " LIMIT $7"
		args = append(args, query.Limit)
	}
	rows, err := s.pool.Query(context.Background(), sql, args...)
	if err != nil {
		return memory.MemorySearchResult{}, err
	}
	defer rows.Close()
	out := make([]memory.MemoryEntry, 0)
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return memory.MemorySearchResult{}, err
		}
		var e memory.MemoryEntry
		if err := json.Unmarshal(data, &e); err != nil {
			return memory.MemorySearchResult{}, err
		}
		out = append(out, e)
	}
	return memory.MemorySearchResult{Entries: out, Total: len(out)}, rows.Err()
}

func (s *MemoryStore) find(ctx context.Context, userID, memoryID string) (memory.MemoryEntry, error) {
	var data []byte
	err := s.pool.QueryRow(ctx,
		`SELECT data FROM memory_entries WHERE memory_id=$1 AND user_id=$2`, memoryID, userID).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return memory.MemoryEntry{}, memory.ErrNotFound
	}
	if err != nil {
		return memory.MemoryEntry{}, err
	}
	var e memory.MemoryEntry
	if err := json.Unmarshal(data, &e); err != nil {
		return memory.MemoryEntry{}, err
	}
	return e, nil
}

func (s *MemoryStore) findDuplicate(ctx context.Context, q pgxQuerier, req memory.MemoryWriteRequest) (*memory.MemoryEntry, error) {
	var data []byte
	err := q.QueryRow(ctx,
		`SELECT data FROM memory_entries
		 WHERE user_id=$1 AND role_id=$2 AND category=$3
		   AND content=$4 AND archived=false
		 ORDER BY created_at LIMIT 1`,
		req.UserID, req.RoleID, req.Category, strings.TrimSpace(req.Content)).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var e memory.MemoryEntry
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

func (s *MemoryStore) insertEntry(ctx context.Context, q pgxQuerier, e memory.MemoryEntry) error {
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx,
		`INSERT INTO memory_entries (memory_id, user_id, role_id, category, content, archived, confidence, created_at, updated_at, data)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		e.MemoryID, e.UserID, e.RoleID, e.Category, e.Content, e.Archived,
		e.Confidence, e.CreatedAt, e.UpdatedAt, data)
	return err
}

func (s *MemoryStore) updateEntry(ctx context.Context, q pgxQuerier, e memory.MemoryEntry) error {
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	tag, err := q.Exec(ctx,
		`UPDATE memory_entries SET category=$1, content=$2, archived=$3, confidence=$4,
		        updated_at=$5, data=$6 WHERE memory_id=$7`,
		e.Category, e.Content, e.Archived, e.Confidence, e.UpdatedAt, data, e.MemoryID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return memory.ErrNotFound
	}
	return nil
}

func bumpConfidence(current int) int {
	if current >= 100 {
		return 100
	}
	if current+5 > 100 {
		return 100
	}
	return current + 5
}
