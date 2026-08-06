package index

import (
	"strings"
	"testing"

	"numen/internal/core/skill"
)

type fakeStore struct {
	entries []skill.SkillIndexEntry
}

func (f *fakeStore) Index() ([]skill.SkillIndexEntry, error) {
	return f.entries, nil
}

func (f *fakeStore) Load(id string) (skill.SkillDocument, error) {
	return skill.SkillDocument{SkillID: id, Body: "full body"}, nil
}

func (f *fakeStore) CreateDraft(doc skill.SkillDocument) error         { return nil }
func (f *fakeStore) Enable(id, trace string) error                     { return nil }
func (f *fakeStore) Disable(id, trace string) error                    { return nil }
func (f *fakeStore) Patch(doc skill.SkillDocument, trace string) error { return nil }
func (f *fakeStore) Archive(id, trace string) error                    { return nil }
func (f *fakeStore) Pin(id, trace string) error                        { return nil }
func (f *fakeStore) Unpin(id, trace string) error                      { return nil }
func (f *fakeStore) Stats(id string) (skill.SkillStats, error) {
	return skill.SkillStats{}, nil
}
func (f *fakeStore) RecordUse(id string, source skill.SkillSource) error { return nil }
func (f *fakeStore) Similar(threshold float64) ([]skill.SkillSimilaritySuggestion, error) {
	return nil, nil
}

func TestIndexOnlyInjection(t *testing.T) {
	i := New(&fakeStore{entries: []skill.SkillIndexEntry{
		{SkillID: "alpha", Name: "Alpha", Description: "do alpha", Status: skill.SkillActive, Enabled: true},
	}})
	text, err := i.Render()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "alpha") || strings.Contains(text, "full body") {
		t.Fatalf("index leaked full body: %s", text)
	}
}

func TestLoadAndDisable(t *testing.T) {
	st := &fakeStore{}
	doc, err := st.Load("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if doc.SkillID != "alpha" || doc.Body != "full body" {
		t.Fatalf("unexpected loaded doc %+v", doc)
	}
	if err := st.Disable("alpha", "eval-trace"); err != nil {
		t.Fatal(err)
	}
}
