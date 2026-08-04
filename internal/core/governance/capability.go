package governance

// Capability is one whitelisted background or automation write capability.
type Capability string

const (
	CapMemoryWrite Capability = "memory.write"
	CapSkillDraft  Capability = "skill.draft"
)

// Whitelist restricts background and automation writes to named capabilities.
type Whitelist struct {
	allowed map[Capability]bool
}

// DefaultWhitelist returns the memory.write and skill.draft capabilities.
func DefaultWhitelist() *Whitelist {
	return NewWhitelist(CapMemoryWrite, CapSkillDraft)
}

// NewWhitelist builds a whitelist from the provided capabilities.
func NewWhitelist(caps ...Capability) *Whitelist {
	w := &Whitelist{allowed: map[Capability]bool{}}
	for _, c := range caps {
		w.allowed[c] = true
	}
	return w
}

// Allowed reports whether a capability is whitelisted.
func (w *Whitelist) Allowed(c Capability) bool {
	if w == nil {
		return false
	}
	return w.allowed[c]
}

// All returns the whitelisted capabilities in stable order.
func (w *Whitelist) All() []Capability {
	if w == nil {
		return nil
	}
	out := make([]Capability, 0, len(w.allowed))
	for _, c := range []Capability{CapMemoryWrite, CapSkillDraft} {
		if w.allowed[c] {
			out = append(out, c)
		}
	}
	return out
}
