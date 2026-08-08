package im

// BindingStore persists IM bindings and QR codes.
type BindingStore interface {
	Create(Binding) error
	GetByAccount(accountID string) (Binding, error)
	GetByCode(code string) (Binding, error)
	ListByUser(userID string) ([]Binding, error)
	Update(Binding) error
}

// MessageStore persists inbound and outbound IM messages.
type MessageStore interface {
	Append(Message) error
	ListByAccount(accountID string, limit int) ([]Message, error)
}
