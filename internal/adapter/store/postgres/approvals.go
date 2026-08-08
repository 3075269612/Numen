package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"numen/internal/core/approval"
)

// ApprovalStore persists approval requests in PostgreSQL.
type ApprovalStore struct {
	pool *Pool
}

// NewApprovalStore creates a PostgreSQL approval store.
func NewApprovalStore(pool *Pool) *ApprovalStore {
	return &ApprovalStore{pool: pool}
}

func (s *ApprovalStore) Create(a approval.Request) error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(context.Background(),
		`INSERT INTO approvals (approval_id, call_id, run_id, status, data)
		 VALUES ($1, $2, $3, $4, $5)`,
		a.ApprovalID, a.CallID, a.RunID, a.Status, data)
	if isUniqueViolation(err, "") {
		return ErrDuplicateIdentifier
	}
	return err
}

func (s *ApprovalStore) Get(id string) (approval.Request, error) {
	var data []byte
	err := s.pool.QueryRow(context.Background(),
		`SELECT data FROM approvals WHERE approval_id = $1`, id).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return approval.Request{}, approval.ErrNotFound
	}
	if err != nil {
		return approval.Request{}, err
	}
	var a approval.Request
	if err := json.Unmarshal(data, &a); err != nil {
		return approval.Request{}, err
	}
	return a, nil
}

func (s *ApprovalStore) GetByCallID(callID string) (approval.Request, error) {
	var data []byte
	err := s.pool.QueryRow(context.Background(),
		`SELECT data FROM approvals WHERE call_id = $1`, callID).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return approval.Request{}, approval.ErrNotFound
	}
	if err != nil {
		return approval.Request{}, err
	}
	var a approval.Request
	if err := json.Unmarshal(data, &a); err != nil {
		return approval.Request{}, err
	}
	return a, nil
}

func (s *ApprovalStore) List(status string) ([]approval.Request, error) {
	rows, err := s.pool.Query(context.Background(),
		`SELECT data FROM approvals WHERE $1 = '' OR status = $1 ORDER BY approval_id`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]approval.Request, 0)
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var a approval.Request
		if err := json.Unmarshal(data, &a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *ApprovalStore) Update(a approval.Request) error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(context.Background(),
		`UPDATE approvals SET status=$1, data=$2
		 WHERE approval_id=$3 AND status='pending'`,
		a.Status, data, a.ApprovalID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	current, getErr := s.Get(a.ApprovalID)
	if getErr != nil {
		return getErr
	}
	if current.Status == a.Status && current.DecidedBy == a.DecidedBy {
		return nil
	}
	return ErrApprovalConflict
}
