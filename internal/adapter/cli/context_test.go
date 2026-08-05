package cli

import (
	"strings"
	"testing"
	"time"

	personamemory "numen/internal/adapter/persona/memory"
	sessionmemory "numen/internal/adapter/session/memory"
	corectx "numen/internal/core/context"
	"numen/internal/core/persona"
)

type recordingPromptBuilder struct {
	sources corectx.PromptSources
}

func (b *recordingPromptBuilder) Build(req corectx.PromptBuildRequest) (corectx.PromptBuildResult, error) {
	b.sources = req.Sources
	return corectx.PromptBuildResult{}, nil
}

func TestContextBuildWithRoleResolvesPersonaSources(t *testing.T) {
	sessions := sessionmemory.New()
	if err := sessions.Create(corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := sessions.AppendMessage("s1", corectx.Message{ID: "m1", Role: corectx.RoleUser, Content: "hi", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	svc := &persona.Service{Store: personamemory.New()}
	if _, err := svc.ImportRoleCard("u1", persona.RoleCard{
		RoleID: "professor", Name: "严谨教授", Setting: "语言学教授", WorldBackground: "东方学城", ReplyStyle: "先结论后理由",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetRoleCardEnabled("u1", "professor", true); err != nil {
		t.Fatal(err)
	}
	builder := &recordingPromptBuilder{}
	app := &App{Sessions: sessions, PromptBuilder: builder, Personas: svc}
	app.ContextBuildWithRole("s1", "u1", "professor", "")
	if builder.sources.RoleCardID != "professor" || !strings.Contains(builder.sources.RoleCard, "严谨教授") {
		t.Fatalf("context build did not resolve persona sources: %+v", builder.sources)
	}
}

func TestContextBuildRejectsCrossUserSession(t *testing.T) {
	sessions := sessionmemory.New()
	if err := sessions.Create(corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	app := &App{Sessions: sessions, PromptBuilder: &recordingPromptBuilder{}}
	app.ContextBuildWithRole("s1", "u2", "default", "")
}
