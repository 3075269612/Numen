package governance

import "testing"

func TestWhitelist(t *testing.T) {
	w := DefaultWhitelist()
	if !w.Allowed(CapMemoryWrite) || !w.Allowed(CapSkillDraft) {
		t.Fatal("default whitelist missing memory.write or skill.draft")
	}
	if w.Allowed(Capability("tool.run")) {
		t.Fatal("unexpected capability allowed")
	}
}
