package cli

import (
	"os"
	"path/filepath"
	"testing"

	personamemory "numen/internal/adapter/persona/memory"
	"numen/internal/core/persona"
)

func TestRolesImportReadsJSONAndStoresCard(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "professor.json")
	data := `{"roleId":"professor","name":"教授","setting":"设定","worldBackground":"世界","replyStyle":"风格","exampleDialogs":["例子"]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := &persona.Service{Store: personamemory.New()}
	app := &App{Personas: svc}
	app.RolesImport("u1", path)
	card, err := svc.GetRoleCard("u1", "professor")
	if err != nil || card.Name != "教授" {
		t.Fatalf("CLI import did not store card: %+v err=%v", card, err)
	}
	if card.Enabled {
		t.Fatalf("import must default disabled: %+v", card)
	}
}

func TestRolesCrossUserReadIsRejected(t *testing.T) {
	svc := &persona.Service{Store: personamemory.New()}
	if _, err := svc.ImportRoleCard("u1", persona.RoleCard{
		RoleID: "professor", Name: "教授", Setting: "设定", WorldBackground: "世界", ReplyStyle: "风格",
	}); err != nil {
		t.Fatal(err)
	}
	app := &App{Personas: svc}
	app.RolesShow("u2", "professor")
	if _, err := svc.GetRoleCard("u2", "professor"); err == nil {
		t.Fatal("cross-user role lookup must fail")
	}
}
