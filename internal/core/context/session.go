package context

import "time"

// Session aggregates ordered messages for one user conversation.
type Session struct {
	SessionID     string    `json:"sessionId"`
	UserID        string    `json:"userId"`
	CreatedAt     time.Time `json:"createdAt"`
	LastMessageAt time.Time `json:"lastMessageAt,omitempty"`
	MessageCount  int       `json:"messageCount"`
}

// SessionStore persists and loads sessions and their raw message history.
type SessionStore interface {
	Create(Session) error
	Get(sessionID string) (Session, error)
	AppendMessage(sessionID string, m Message) error
	LoadMessages(sessionID string) ([]Message, error)
	UpdateLastMessageAt(sessionID string) error
	ListByUser(userID string) ([]Session, error)
}
