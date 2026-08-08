package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	"github.com/jackc/pgx/v5"

	coreskill "numen/internal/core/skill"
)

// ReviewStore persists background review snapshots in PostgreSQL.
type ReviewStore struct {
	pool *Pool
}

// NewReviewStore creates a PostgreSQL review store.
func NewReviewStore(pool *Pool) *ReviewStore {
	return &ReviewStore{pool: pool}
}

func (s *ReviewStore) Save(r coreskill.ExperienceReview) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(context.Background(),
		`INSERT INTO reviews (review_id, run_id, status, created_at, finished_at, data)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (review_id) DO UPDATE
		 SET run_id=EXCLUDED.run_id, status=EXCLUDED.status,
		     created_at=EXCLUDED.created_at, finished_at=EXCLUDED.finished_at, data=EXCLUDED.data`,
		r.ReviewID, r.RunID, r.Status, r.CreatedAt, nullableTime(r.FinishedAt), data)
	return err
}

func (s *ReviewStore) Get(reviewID string) (coreskill.ExperienceReview, error) {
	var data []byte
	err := s.pool.QueryRow(context.Background(),
		`SELECT data FROM reviews WHERE review_id = $1`, reviewID).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return coreskill.ExperienceReview{}, coreskill.ErrNotFound
	}
	if err != nil {
		return coreskill.ExperienceReview{}, err
	}
	var r coreskill.ExperienceReview
	if err := json.Unmarshal(data, &r); err != nil {
		return coreskill.ExperienceReview{}, err
	}
	return r, nil
}

func (s *ReviewStore) ListByRun(runID string) ([]coreskill.ExperienceReview, error) {
	rows, err := s.pool.Query(context.Background(),
		`SELECT data FROM reviews WHERE run_id = $1 ORDER BY created_at`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := make([]coreskill.ExperienceReview, 0)
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var r coreskill.ExperienceReview
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		all = append(all, r)
	}
	return latestByReviewID(all), rows.Err()
}

func latestByReviewID(all []coreskill.ExperienceReview) []coreskill.ExperienceReview {
	byID := map[string]coreskill.ExperienceReview{}
	for _, r := range all {
		if r.ReviewID != "" {
			byID[r.ReviewID] = r
		}
	}
	out := make([]coreskill.ExperienceReview, 0, len(byID))
	for _, r := range byID {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}
