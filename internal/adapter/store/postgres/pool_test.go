package postgres

import (
	"testing"

	"github.com/pashagolub/pgxmock/v4"
)

func newMockPool(t *testing.T) (*Pool, pgxmock.PgxPoolIface) {
	t.Helper()
	m, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("new pgxmock: %v", err)
	}
	return &Pool{q: m, dsn: "postgres://test"}, m
}
