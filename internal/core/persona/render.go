package persona

import (
	"strings"

	corectx "numen/internal/core/context"
)

// RenderRoleCard renders one role card into the stable Role section body.
func RenderRoleCard(c RoleCard) string {
	var b strings.Builder
	b.WriteString("Name: ")
	b.WriteString(c.Name)
	b.WriteString("\n\nSetting:\n")
	b.WriteString(strings.TrimSpace(c.Setting))
	b.WriteString("\n\nWorld Background:\n")
	b.WriteString(strings.TrimSpace(c.WorldBackground))
	b.WriteString("\n\nReply Style:\n")
	b.WriteString(strings.TrimSpace(c.ReplyStyle))
	if len(c.ExampleDialogs) > 0 {
		b.WriteString("\n\nExample Dialogs:")
		for _, d := range c.ExampleDialogs {
			b.WriteString("\n- ")
			b.WriteString(strings.TrimSpace(d))
		}
	}
	return b.String()
}

// RenderStyleEntries renders enabled style entries into the Style section body.
func RenderStyleEntries(styles []StyleEntry) string {
	parts := make([]string, 0, len(styles))
	for _, s := range styles {
		var b strings.Builder
		b.WriteString("Name: ")
		b.WriteString(s.Name)
		b.WriteString("\nFormat: ")
		b.WriteString(strings.TrimSpace(s.Format))
		b.WriteString("\nTone: ")
		b.WriteString(strings.TrimSpace(s.Tone))
		b.WriteString("\nMessage Splitting: ")
		b.WriteString(strings.TrimSpace(s.Splitting))
		parts = append(parts, b.String())
	}
	return strings.Join(parts, "\n\n")
}

// RenderSources builds prompt sources from a role card and its enabled styles.
func RenderSources(c RoleCard, styles []StyleEntry) corectx.PromptSources {
	return corectx.PromptSources{
		RoleCard:         RenderRoleCard(c),
		StyleConstraints: RenderStyleEntries(styles),
		RoleCardID:       c.RoleID,
		StyleIDs:         append([]string(nil), c.StyleIDs...),
	}
}

// DefaultSources preserves the pre-persona behavior for fallback roles.
func DefaultSources() corectx.PromptSources {
	return corectx.PromptSources{
		RoleCard:         "Numen agent",
		StyleConstraints: "Concise, structured, and verifiable.",
		Fallback:         true,
	}
}
