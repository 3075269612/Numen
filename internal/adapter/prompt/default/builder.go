package defaultprompt

import (
	"strings"

	corectx "numen/internal/core/context"
)

// Builder constructs stable-system-prefix prompts with isolated ephemeral
// instructions appended only to the latest user message.
type Builder struct{}

// New returns a prompt builder.
func New() *Builder {
	return &Builder{}
}

// Build implements corectx.PromptBuilder.
func (b *Builder) Build(req corectx.PromptBuildRequest) (corectx.PromptBuildResult, error) {
	stable := buildStable(req.Sources)
	messages := buildMessages(stable, req.History, req.TemporaryInstructions)
	return corectx.PromptBuildResult{
		StableSystemPrompt: stable,
		Messages:           messages,
		TokenEstimate:      estimate(stable, req.TemporaryInstructions, messages),
	}, nil
}

func buildStable(sources corectx.PromptSources) string {
	var parts []string
	if s := strings.TrimSpace(sources.RoleCard); s != "" {
		parts = append(parts, "# Role\n\n"+s)
	}
	if s := strings.TrimSpace(sources.StyleConstraints); s != "" {
		parts = append(parts, "# Style\n\n"+s)
	}
	if s := strings.TrimSpace(sources.ToolInstructions); s != "" {
		parts = append(parts, "# Tools\n\n"+s)
	}
	if s := strings.TrimSpace(sources.SkillIndex); s != "" {
		parts = append(parts, "# Skills\n\n"+s)
	}
	return strings.Join(parts, "\n\n---\n\n")
}

func buildMessages(stable string, history []corectx.Message, ephemeral string) []corectx.Message {
	out := make([]corectx.Message, 0, len(history)+1)
	if stable != "" {
		out = append(out, corectx.Message{
			ID:      "system",
			Role:    corectx.RoleSystem,
			Content: stable,
		})
	}
	ephemeral = strings.TrimSpace(ephemeral)
	lastUser := -1
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == corectx.RoleUser {
			lastUser = i
			break
		}
	}
	for i, m := range history {
		if ephemeral != "" && i == lastUser {
			combined := m.Content
			if combined != "" {
				combined += "\n\n[Instructions]\n" + ephemeral
			} else {
				combined = ephemeral
			}
			m.Content = combined
		}
		out = append(out, m)
	}
	if ephemeral != "" && lastUser < 0 {
		out = append(out, corectx.Message{
			ID:      "ephemeral",
			Role:    corectx.RoleUser,
			Content: ephemeral,
		})
	}
	return out
}

func estimate(stable, ephemeral string, messages []corectx.Message) int {
	n := len(stable) + len(ephemeral)
	if len(messages) > 0 {
		n += len(messages[len(messages)-1].Content)
	}
	return n / 4
}
