package defaultprompt

import (
	"strings"
	"testing"

	corectx "numen/internal/core/context"
)

func TestStablePrefixOrderingAndMissingSectionOmission(t *testing.T) {
	b := New()
	res, err := b.Build(corectx.PromptBuildRequest{
		Sources: corectx.PromptSources{
			RoleCard:         "role",
			StyleConstraints: "style",
			ToolInstructions: "tools",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	order := []string{"# Role", "# Style", "# Tools"}
	last := -1
	for _, want := range order {
		i := strings.Index(res.StableSystemPrompt, want)
		if i < 0 || i <= last {
			t.Fatalf("section order broken: %q", res.StableSystemPrompt)
		}
		last = i
	}
	if strings.Contains(res.StableSystemPrompt, "# Skills") {
		t.Fatal("missing skill section should be omitted")
	}
}

func TestTemporaryInstructionAppendToLatestUser(t *testing.T) {
	b := New()
	history := []corectx.Message{
		{ID: "u1", Role: corectx.RoleUser, Content: "hello", Attachments: []corectx.Attachment{{ID: "a1"}}},
	}
	res, err := b.Build(corectx.PromptBuildRequest{
		Sources:               corectx.PromptSources{RoleCard: "role"},
		History:               history,
		TemporaryInstructions: "do this",
	})
	if err != nil {
		t.Fatal(err)
	}
	var user corectx.Message
	for _, m := range res.Messages {
		if m.Role == corectx.RoleUser {
			user = m
		}
	}
	if !strings.Contains(user.Content, "[Instructions]") || !strings.Contains(user.Content, "do this") {
		t.Fatalf("instructions missing from latest user: %+v", user)
	}
	if len(user.Attachments) != 1 {
		t.Fatalf("attachment not preserved: %+v", user)
	}
	if strings.Contains(res.StableSystemPrompt, "do this") {
		t.Fatal("ephemeral instructions leaked into stable prefix")
	}
}

func TestTwoBuildsShareStablePrefix(t *testing.T) {
	b := New()
	sources := corectx.PromptSources{
		RoleCard:         "role",
		StyleConstraints: "style",
		ToolInstructions: "tools",
		SkillIndex:       "skills",
	}
	r1, _ := b.Build(corectx.PromptBuildRequest{Sources: sources, TemporaryInstructions: "one"})
	r2, _ := b.Build(corectx.PromptBuildRequest{Sources: sources, TemporaryInstructions: "two"})
	if r1.StableSystemPrompt != r2.StableSystemPrompt {
		t.Fatal("stable prefix changed between builds")
	}
}
