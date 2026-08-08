package postgres

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	"numen/internal/core/memory"
)

func TestSemanticIndexStoreHas(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewSemanticIndexStore(pool)
	mock.ExpectQuery("SELECT COUNT").
		WithArgs("u1", "default", memory.CategoryEvent).
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(1))
	if !s.Has("u1", "default", memory.CategoryEvent) {
		t.Fatal("expected semantic index present")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestSemanticIndexStoreSearchSimilar(t *testing.T) {
	pool, mock := newMockPool(t)
	s := NewSemanticIndexStore(pool)
	entry := memory.MemoryEntry{MemoryID: "mem-1", UserID: "u1", RoleID: "default", Category: memory.CategoryEvent}
	entryData := mustJSON(entry)
	vectorData, _ := json.Marshal([]float32{1, 0})
	mock.ExpectQuery("SELECT me.data, si.vector").
		WithArgs("u1", "default", "").
		WillReturnRows(pgxmock.NewRows([]string{"data", "vector"}).AddRow(entryData, vectorData))
	hits, err := s.SearchSimilar(context.Background(), memory.MemorySearchQuery{UserID: "u1", RoleID: "default"}, []float32{1, 0}, 0.5, 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 1 || hits[0].Entry.MemoryID != "mem-1" {
		t.Fatalf("unexpected hits: %+v", hits)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
