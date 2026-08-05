package file_test

import (
	"errors"
	"testing"

	personafile "numen/internal/adapter/persona/file"
	"numen/internal/core/persona"
)

func TestFileStorePersistsAndListsByUser(t *testing.T) {
	dir := t.TempDir()
	store, err := personafile.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	card := persona.RoleCard{UserID: "u1", RoleID: "professor", Name: "教授", Setting: "s", WorldBackground: "w", ReplyStyle: "r", Enabled: true, Version: 1}
	if err := store.SaveRoleCard(card); err != nil {
		t.Fatal(err)
	}
	reopened, err := personafile.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.GetRoleCard("u1", "professor")
	if err != nil || got.Name != "教授" {
		t.Fatalf("reopened store lost card: %+v err=%v", got, err)
	}
	_, err = reopened.GetRoleCard("u2", "professor")
	if !errors.Is(err, persona.ErrNotFound) {
		t.Fatalf("cross-user read should fail: %v", err)
	}
	list, err := reopened.ListRoleCards("u2")
	if err != nil || len(list) != 0 {
		t.Fatalf("cross-user list should be empty: %+v err=%v", list, err)
	}
}
