package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	toolskills "numen/internal/adapter/tool/skills"
	"numen/internal/core/memory"
	"numen/internal/core/run"
	coreskill "numen/internal/core/skill"
)

// SkillStore persists skills, stats, and provenance in PostgreSQL.
type SkillStore struct {
	pool     *Pool
	Traces   run.TraceStore
	Embedder memory.EmbeddingProvider
	Now      func() time.Time
}

// NewSkillStore creates a PostgreSQL skill store.
func NewSkillStore(pool *Pool, traces run.TraceStore) *SkillStore {
	return &SkillStore{pool: pool, Traces: traces}
}

func (s *SkillStore) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *SkillStore) trace(action string, detail map[string]any, traceID string) {
	if s.Traces == nil {
		return
	}
	_ = s.Traces.Append(run.Trace{
		TraceID: traceID, Kind: "skill", Action: action,
		Detail: detail, Timestamp: s.now(),
	})
}

func (s *SkillStore) Index() ([]coreskill.SkillIndexEntry, error) {
	rows, err := s.pool.Query(context.Background(),
		`SELECT skill_id, name, description, status, enabled, pinned, source_trace_id, use_count, last_used_at
		 FROM skills ORDER BY skill_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]coreskill.SkillIndexEntry, 0)
	for rows.Next() {
		var (
			skillID, name, description, status string
			enabled, pinned                    bool
			sourceTrace                        *string
			useCount                           int
			lastUsedAt                         *time.Time
		)
		if err := rows.Scan(&skillID, &name, &description, &status, &enabled, &pinned,
			&sourceTrace, &useCount, &lastUsedAt); err != nil {
			return nil, err
		}
		entry := coreskill.SkillIndexEntry{
			SkillID: skillID, Name: name, Description: description,
			Status: coreskill.SkillStatus(status), Enabled: enabled, Pinned: pinned,
			UseCount: useCount,
		}
		if sourceTrace != nil {
			entry.SourceTraceID = *sourceTrace
		}
		if lastUsedAt != nil {
			entry.LastUsedAt = *lastUsedAt
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

func (s *SkillStore) Load(skillID string) (coreskill.SkillDocument, error) {
	return s.loadDoc(context.Background(), skillID)
}

func (s *SkillStore) CreateDraft(doc coreskill.SkillDocument) error {
	if !safeSkillName(doc.SkillID) {
		return coreskill.ErrNotFound
	}
	if doc.SourceTraceID == "" {
		return errors.New("sourceTraceId required for skill draft")
	}
	ctx := context.Background()
	now := s.now()
	data, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	traceIDs, err := json.Marshal([]string{doc.SourceTraceID})
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx,
		`INSERT INTO skills
		   (skill_id, name, description, body, status, enabled, pinned, source_trace_id,
		    source_trace_ids, use_count, patch_count, archive_count, enable_count, pin_count,
		    created_at, updated_at, data)
		 VALUES ($1,$2,$3,$4,$5,FALSE,FALSE,$6,$7,0,0,0,0,0,$8,$8,$9)
		 ON CONFLICT (skill_id) DO NOTHING`,
		doc.SkillID, doc.Name, doc.Description, doc.Body, coreskill.SkillDraft,
		doc.SourceTraceID, traceIDs, now, data); err != nil {
		return err
	}
	if err := appendSource(ctx, tx, doc.SkillID, coreskill.SkillActionDraft, doc.SourceTraceID, coreskill.SkillSource{}, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *SkillStore) Enable(skillID, sourceTraceID string) error {
	return s.setState(skillID, coreskill.SkillActive, true, sourceTraceID, coreskill.SkillActionEnable, true)
}

func (s *SkillStore) Disable(skillID, sourceTraceID string) error {
	return s.setState(skillID, coreskill.SkillDisabled, false, sourceTraceID, coreskill.SkillActionDisable, false)
}

func (s *SkillStore) Patch(doc coreskill.SkillDocument, sourceTraceID string) error {
	if !safeSkillName(doc.SkillID) {
		return coreskill.ErrNotFound
	}
	if sourceTraceID == "" {
		return errors.New("sourceTraceId required for skill patch")
	}
	if strings.TrimSpace(doc.Body) == "" {
		return errors.New("skill body required for patch")
	}
	ctx := context.Background()
	now := s.now()
	existing, err := s.loadDoc(ctx, doc.SkillID)
	if err != nil {
		return err
	}
	existing.Body = doc.Body
	if doc.Name != "" {
		existing.Name = doc.Name
	}
	if doc.Description != "" {
		existing.Description = doc.Description
	}
	data, err := json.Marshal(existing)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := updateSkillRow(ctx, tx, existing.SkillID, existing.Name, existing.Description, existing.Body,
		existing.Status, existing.Enabled, existing.Pinned, existing.SourceTraceID, existing.SourceTraceIDs,
		"patch_count", 1, now, data); err != nil {
		return err
	}
	if err := appendSource(ctx, tx, existing.SkillID, coreskill.SkillActionPatch, sourceTraceID, coreskill.SkillSource{}, now); err != nil {
		return err
	}
	eventID := run.NewTraceID()
	s.trace(run.SkillPatch, map[string]any{"skillId": existing.SkillID, "action": coreskill.SkillActionPatch}, eventID)
	return tx.Commit(ctx)
}

func (s *SkillStore) Archive(skillID, sourceTraceID string) error {
	if !safeSkillName(skillID) {
		return coreskill.ErrNotFound
	}
	ctx := context.Background()
	now := s.now()
	existing, err := s.loadDoc(ctx, skillID)
	if err != nil {
		return err
	}
	if existing.Status == coreskill.SkillArchived {
		return nil
	}
	existing.Status = coreskill.SkillArchived
	existing.Enabled = false
	data, err := json.Marshal(existing)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := updateSkillRow(ctx, tx, existing.SkillID, existing.Name, existing.Description, existing.Body,
		existing.Status, existing.Enabled, existing.Pinned, existing.SourceTraceID, existing.SourceTraceIDs,
		"archive_count", 1, now, data); err != nil {
		return err
	}
	if err := appendSource(ctx, tx, existing.SkillID, coreskill.SkillActionArchive, sourceTraceID, coreskill.SkillSource{}, now); err != nil {
		return err
	}
	eventID := run.NewTraceID()
	s.trace(run.SkillArchive, map[string]any{"skillId": existing.SkillID, "action": coreskill.SkillActionArchive}, eventID)
	return tx.Commit(ctx)
}

func (s *SkillStore) Pin(skillID, sourceTraceID string) error {
	return s.setPinned(skillID, true, sourceTraceID)
}

func (s *SkillStore) Unpin(skillID, sourceTraceID string) error {
	return s.setPinned(skillID, false, sourceTraceID)
}

func (s *SkillStore) Stats(skillID string) (coreskill.SkillStats, error) {
	if !safeSkillName(skillID) {
		return coreskill.SkillStats{}, coreskill.ErrNotFound
	}
	ctx := context.Background()
	row := s.pool.QueryRow(ctx,
		`SELECT skill_id, use_count, patch_count, archive_count, enable_count, pin_count, last_used_at, pinned
		 FROM skills WHERE skill_id=$1`, skillID)
	var (
		stats      coreskill.SkillStats
		lastUsedAt *time.Time
	)
	if err := row.Scan(&stats.SkillID, &stats.UseCount, &stats.PatchCount, &stats.ArchiveCount,
		&stats.EnableCount, &stats.PinCount, &lastUsedAt, &stats.Pinned); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return coreskill.SkillStats{}, coreskill.ErrNotFound
		}
		return coreskill.SkillStats{}, err
	}
	if lastUsedAt != nil {
		stats.LastUsedAt = *lastUsedAt
	}
	sources, err := s.loadSources(ctx, skillID)
	if err != nil {
		return coreskill.SkillStats{}, err
	}
	stats.Sources = sources
	eventID := run.NewTraceID()
	s.trace(run.SkillStats, map[string]any{"skillId": skillID}, eventID)
	return stats, nil
}

func (s *SkillStore) RecordUse(skillID string, source coreskill.SkillSource) error {
	if !safeSkillName(skillID) {
		return coreskill.ErrNotFound
	}
	ctx := context.Background()
	now := s.now()
	var status string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM skills WHERE skill_id=$1`, skillID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return coreskill.ErrNotFound
		}
		return err
	}
	if coreskill.SkillStatus(status) == coreskill.SkillArchived {
		return nil
	}
	if source.Action == "" {
		source.Action = coreskill.SkillActionUse
	}
	if source.TraceID == "" {
		source.TraceID = run.NewTraceID()
	}
	source.RecordedAt = now
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx,
		`UPDATE skills SET use_count=use_count+1, last_used_at=$1, updated_at=$1 WHERE skill_id=$2`,
		now, skillID); err != nil {
		return err
	}
	if err := appendSource(ctx, tx, skillID, source.Action, source.TraceID, source, source.RecordedAt); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.trace(run.SkillUse, map[string]any{"skillId": skillID, "action": source.Action}, source.TraceID)
	return nil
}

func (s *SkillStore) Similar(threshold float64) ([]coreskill.SkillSimilaritySuggestion, error) {
	rows, err := s.pool.Query(context.Background(),
		`SELECT skill_id, name, description, body FROM skills WHERE status <> 'archived' ORDER BY skill_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	docs := make([]coreskill.SkillDocument, 0)
	for rows.Next() {
		var doc coreskill.SkillDocument
		if err := rows.Scan(&doc.SkillID, &doc.Name, &doc.Description, &doc.Body); err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	suggestions := toolskills.SuggestSimilar(context.Background(), docs, threshold, s.Embedder)
	eventID := run.NewTraceID()
	s.trace(run.SkillSimilar, map[string]any{"threshold": threshold, "count": len(suggestions)}, eventID)
	return suggestions, rows.Err()
}

func (s *SkillStore) setState(skillID string, status coreskill.SkillStatus, enabled bool, sourceTraceID string, action coreskill.SkillSourceAction, count bool) error {
	if !safeSkillName(skillID) {
		return coreskill.ErrNotFound
	}
	ctx := context.Background()
	now := s.now()
	existing, err := s.loadDoc(ctx, skillID)
	if err != nil {
		return err
	}
	existing.Status = status
	existing.Enabled = enabled
	if sourceTraceID != "" {
		existing.SourceTraceID = sourceTraceID
		existing.SourceTraceIDs = appendUnique(existing.SourceTraceIDs, sourceTraceID)
	}
	data, err := json.Marshal(existing)
	if err != nil {
		return err
	}
	counter := ""
	if count {
		counter = "enable_count"
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := updateSkillRow(ctx, tx, existing.SkillID, existing.Name, existing.Description, existing.Body,
		existing.Status, existing.Enabled, existing.Pinned, existing.SourceTraceID, existing.SourceTraceIDs,
		counter, 1, now, data); err != nil {
		return err
	}
	if err := appendSource(ctx, tx, existing.SkillID, action, sourceTraceID, coreskill.SkillSource{}, now); err != nil {
		return err
	}
	eventID := run.NewTraceID()
	s.trace(runAction(action), map[string]any{"skillId": existing.SkillID, "action": action}, eventID)
	return tx.Commit(ctx)
}

func (s *SkillStore) setPinned(skillID string, pinned bool, sourceTraceID string) error {
	if !safeSkillName(skillID) {
		return coreskill.ErrNotFound
	}
	ctx := context.Background()
	now := s.now()
	existing, err := s.loadDoc(ctx, skillID)
	if err != nil {
		return err
	}
	if existing.Status == coreskill.SkillArchived {
		return errors.New("archived skill cannot be pinned")
	}
	existing.Pinned = pinned
	if sourceTraceID != "" {
		existing.SourceTraceID = sourceTraceID
		existing.SourceTraceIDs = appendUnique(existing.SourceTraceIDs, sourceTraceID)
	}
	data, err := json.Marshal(existing)
	if err != nil {
		return err
	}
	action := coreskill.SkillActionPin
	if !pinned {
		action = coreskill.SkillActionUnpin
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := updateSkillRow(ctx, tx, existing.SkillID, existing.Name, existing.Description, existing.Body,
		existing.Status, existing.Enabled, existing.Pinned, existing.SourceTraceID, existing.SourceTraceIDs,
		"pin_count", 1, now, data); err != nil {
		return err
	}
	if err := appendSource(ctx, tx, existing.SkillID, action, sourceTraceID, coreskill.SkillSource{}, now); err != nil {
		return err
	}
	eventID := run.NewTraceID()
	s.trace(runAction(action), map[string]any{"skillId": existing.SkillID, "action": action}, eventID)
	return tx.Commit(ctx)
}

func (s *SkillStore) loadDoc(ctx context.Context, skillID string) (coreskill.SkillDocument, error) {
	if !safeSkillName(skillID) {
		return coreskill.SkillDocument{}, coreskill.ErrNotFound
	}
	var data []byte
	err := s.pool.QueryRow(ctx, `SELECT data FROM skills WHERE skill_id=$1`, skillID).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return coreskill.SkillDocument{}, coreskill.ErrNotFound
	}
	if err != nil {
		return coreskill.SkillDocument{}, err
	}
	var doc coreskill.SkillDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return coreskill.SkillDocument{}, err
	}
	return doc, nil
}

func (s *SkillStore) loadSources(ctx context.Context, skillID string) ([]coreskill.SkillSource, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT trace_id, action, user_id, session_id, role_id, recorded_at
		 FROM skill_sources WHERE skill_id=$1 ORDER BY recorded_at, id`, skillID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]coreskill.SkillSource, 0)
	for rows.Next() {
		var src coreskill.SkillSource
		var action string
		if err := rows.Scan(&src.TraceID, &action, &src.UserID, &src.SessionID, &src.RoleID, &src.RecordedAt); err != nil {
			return nil, err
		}
		src.Action = coreskill.SkillSourceAction(action)
		out = append(out, src)
	}
	return out, rows.Err()
}

func appendSource(ctx context.Context, q pgxQuerier, skillID string, action coreskill.SkillSourceAction, traceID string, src coreskill.SkillSource, at time.Time) error {
	_, err := q.Exec(ctx,
		`INSERT INTO skill_sources (skill_id, trace_id, action, user_id, session_id, role_id, recorded_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		skillID, traceID, action, src.UserID, src.SessionID, src.RoleID, at)
	return err
}

func updateSkillRow(ctx context.Context, q pgxQuerier, skillID, name, description, body string,
	status coreskill.SkillStatus, enabled, pinned bool, sourceTraceID string, sourceTraceIDs []string,
	counter string, delta int, now time.Time, data []byte) error {
	traceIDs, err := json.Marshal(sourceTraceIDs)
	if err != nil {
		return err
	}
	args := []any{name, description, body, status, enabled, pinned, sourceTraceID, traceIDs, now, data}
	sql := `UPDATE skills SET name=$1, description=$2, body=$3, status=$4, enabled=$5, pinned=$6,
	        source_trace_id=$7, source_trace_ids=$8, updated_at=$9, data=$10`
	if counter != "" {
		sql += ", " + counter + "=" + counter + "+$11"
		args = append(args, delta)
		sql += fmt.Sprintf(" WHERE skill_id=$%d", len(args)+1)
	} else {
		sql += " WHERE skill_id=$11"
	}
	args = append(args, skillID)
	_, err = q.Exec(ctx, sql, args...)
	return err
}

func runAction(action coreskill.SkillSourceAction) string {
	switch action {
	case coreskill.SkillActionEnable:
		return run.SkillEnable
	case coreskill.SkillActionPatch:
		return run.SkillPatch
	case coreskill.SkillActionArchive:
		return run.SkillArchive
	case coreskill.SkillActionPin:
		return run.SkillPin
	case coreskill.SkillActionUnpin:
		return run.SkillUnpin
	default:
		return string(action)
	}
}

func safeSkillName(name string) bool {
	if name == "" || strings.ContainsAny(name, "/\\.") {
		return false
	}
	return true
}

func appendUnique(list []string, value string) []string {
	for _, v := range list {
		if v == value {
			return list
		}
	}
	return append(list, value)
}
