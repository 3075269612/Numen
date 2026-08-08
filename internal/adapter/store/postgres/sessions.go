package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	corectx "numen/internal/core/context"
)

// SessionStore persists sessions and ordered messages in PostgreSQL.
type SessionStore struct {
	pool *Pool
}

// NewSessionStore creates a PostgreSQL session store.
func NewSessionStore(pool *Pool) *SessionStore {
	return &SessionStore{pool: pool}
}

func (s *SessionStore) Create(session corectx.Session) error {
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(context.Background(),
		`INSERT INTO sessions (session_id, user_id, created_at, last_message_at, message_count, data)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		session.SessionID, session.UserID, session.CreatedAt,
		nullableTime(session.LastMessageAt), session.MessageCount, data)
	if isUniqueViolation(err, "") {
		return corectx.ErrNotFound
	}
	return err
}

func (s *SessionStore) Get(sessionID string) (corectx.Session, error) {
	var data []byte
	err := s.pool.QueryRow(context.Background(),
		`SELECT data FROM sessions WHERE session_id = $1`, sessionID).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return corectx.Session{}, corectx.ErrNotFound
	}
	if err != nil {
		return corectx.Session{}, err
	}
	var session corectx.Session
	if err := json.Unmarshal(data, &session); err != nil {
		return corectx.Session{}, err
	}
	return session, nil
}

func (s *SessionStore) AppendMessage(sessionID string, m corectx.Message) error {
	if err := corectx.ValidateMessage(m); err != nil {
		return err
	}
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var raw []byte
	if err := tx.QueryRow(ctx,
		`SELECT data FROM sessions WHERE session_id = $1 FOR UPDATE`, sessionID).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return corectx.ErrNotFound
		}
		return err
	}
	var session corectx.Session
	if err := json.Unmarshal(raw, &session); err != nil {
		return err
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now()
	}
	session.MessageCount++
	session.LastMessageAt = m.CreatedAt
	var seq int64
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(seq), 0) + 1 FROM messages WHERE session_id = $1`, sessionID).Scan(&seq); err != nil {
		return err
	}
	msgData, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO messages (session_id, seq, created_at, data) VALUES ($1, $2, $3, $4)`,
		sessionID, seq, m.CreatedAt, msgData); err != nil {
		return err
	}
	sessionData, err := json.Marshal(session)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE sessions SET last_message_at=$1, message_count=$2, data=$3 WHERE session_id=$4`,
		session.LastMessageAt, session.MessageCount, sessionData, sessionID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *SessionStore) LoadMessages(sessionID string) ([]corectx.Message, error) {
	rows, err := s.pool.Query(context.Background(),
		`SELECT data FROM messages WHERE session_id = $1 ORDER BY seq`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]corectx.Message, 0)
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var m corectx.Message
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		if _, err := s.Get(sessionID); err != nil {
			return nil, err
		}
	}
	return out, rows.Err()
}

func (s *SessionStore) UpdateLastMessageAt(sessionID string) error {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var raw []byte
	if err := tx.QueryRow(ctx,
		`SELECT data FROM sessions WHERE session_id = $1 FOR UPDATE`, sessionID).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return corectx.ErrNotFound
		}
		return err
	}
	var session corectx.Session
	if err := json.Unmarshal(raw, &session); err != nil {
		return err
	}
	session.LastMessageAt = time.Now()
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx,
		`UPDATE sessions SET last_message_at=$1, data=$2 WHERE session_id=$3`,
		session.LastMessageAt, data, sessionID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *SessionStore) ListByUser(userID string) ([]corectx.Session, error) {
	rows, err := s.pool.Query(context.Background(),
		`SELECT data FROM sessions WHERE user_id = $1 ORDER BY last_message_at DESC NULLS LAST`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]corectx.Session, 0)
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var session corectx.Session
		if err := json.Unmarshal(data, &session); err != nil {
			return nil, err
		}
		out = append(out, session)
	}
	return out, rows.Err()
}
