package persona_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	personamemory "numen/internal/adapter/persona/memory"
	storemem "numen/internal/adapter/store/memory"
	"numen/internal/core/persona"
	"numen/internal/core/run"
)

func now() time.Time { return time.Unix(1700000000, 0).UTC() }

func validCard() persona.RoleCard {
	return persona.RoleCard{
		RoleID:          "professor",
		Name:            "严谨教授",
		Setting:         "你是语言学教授，重视证据。",
		WorldBackground: "故事发生在东方学城。",
		ReplyStyle:      "先结论后理由。",
		ExampleDialogs:  []string{"问：怎么学？答：先输入后输出。"},
		StyleIDs:        []string{"concise"},
	}
}

func validStyle() persona.StyleEntry {
	return persona.StyleEntry{
		StyleID:   "concise",
		Name:      "精简风",
		Format:    "每个要点一行。",
		Tone:      "中性专业。",
		Splitting: "要点独立成行。",
	}
}

func newService(t *testing.T) (*persona.Service, *personamemory.Store, *storemem.TraceStore) {
	t.Helper()
	store := personamemory.New()
	traces := storemem.NewTraceStore()
	return &persona.Service{Store: store, Traces: traces, Now: now}, store, traces
}

func TestImportRoleCardDefaultsDisabledAndAudits(t *testing.T) {
	svc, store, traces := newService(t)
	card, err := svc.ImportRoleCard("u1", validCard())
	if err != nil {
		t.Fatal(err)
	}
	if card.Enabled || card.Version != 1 {
		t.Fatalf("new card should be disabled v1: %+v", card)
	}
	got, err := store.GetRoleCard("u1", "professor")
	if err != nil || got.Name != "严谨教授" {
		t.Fatalf("card not stored: %+v err=%v", got, err)
	}
	all, _ := traces.ListByRun("")
	if !containsAction(all, "role_card_imported") {
		t.Fatalf("missing import audit: %+v", all)
	}
	if !containsEvent(all, run.EventPersonaChanged) {
		t.Fatalf("missing PERSONA_CHANGED event: %+v", all)
	}
}

func TestUpdatePreservesEnabledAndIncrementsVersion(t *testing.T) {
	svc, _, _ := newService(t)
	_, err := svc.ImportRoleCard("u1", validCard())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetRoleCardEnabled("u1", "professor", true); err != nil {
		t.Fatal(err)
	}
	card := validCard()
	card.Setting = "更新后的设定。"
	card, err = svc.ImportRoleCard("u1", card)
	if err != nil {
		t.Fatal(err)
	}
	if !card.Enabled || card.Version != 2 {
		t.Fatalf("update should preserve enabled and increment version: %+v", card)
	}
}

func TestPrivacySensitiveContentRejected(t *testing.T) {
	svc, store, traces := newService(t)
	card := validCard()
	card.Setting = "password: hunter2"
	if _, err := svc.ImportRoleCard("u1", card); err == nil {
		t.Fatal("privacy-sensitive card accepted")
	}
	if _, err := store.GetRoleCard("u1", "professor"); !errors.Is(err, persona.ErrNotFound) {
		t.Fatalf("rejected card must not be stored: %v", err)
	}
	all, _ := traces.ListByRun("")
	if !containsAction(all, "role_card_rejected") {
		t.Fatalf("missing rejection audit: %+v", all)
	}
	if !containsEvent(all, run.EventPersonaDenied) {
		t.Fatalf("missing PERSONA_DENIED event: %+v", all)
	}
}

func TestCrossUserIsolation(t *testing.T) {
	svc, _, _ := newService(t)
	if _, err := svc.ImportRoleCard("u1", validCard()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetRoleCard("u2", "professor"); !errors.Is(err, persona.ErrNotFound) {
		t.Fatalf("cross-user read must fail: %v", err)
	}
	cards, err := svc.ListRoleCards("u2")
	if err != nil || len(cards) != 0 {
		t.Fatalf("cross-user list must be empty: %+v err=%v", cards, err)
	}
}

func TestResolveRoleWithStylesAndUnavailableStyle(t *testing.T) {
	svc, _, _ := newService(t)
	if _, err := svc.ImportStyleEntry("u1", validStyle()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetStyleEntryEnabled("u1", "concise", true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ImportRoleCard("u1", validCard()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetRoleCardEnabled("u1", "professor", true); err != nil {
		t.Fatal(err)
	}
	sources, resolution, err := svc.Resolve("u1", "professor")
	if err != nil {
		t.Fatal(err)
	}
	if sources.RoleCardID != "professor" || sources.Fallback {
		t.Fatalf("unexpected resolution: %+v %+v", sources, resolution)
	}
	if !strings.Contains(sources.RoleCard, "严谨教授") || !strings.Contains(sources.StyleConstraints, "Format:") {
		t.Fatalf("role/style not rendered: %+v", sources)
	}

	card := validCard()
	card.StyleIDs = []string{"missing"}
	card.Setting = "新设定"
	if _, err := svc.ImportRoleCard("u1", card); err != nil {
		t.Fatal(err)
	}
	sources, resolution, err = svc.Resolve("u1", "professor")
	if err != nil {
		t.Fatal(err)
	}
	if sources.Fallback || len(resolution.UnavailableStyleIDs) != 1 || resolution.UnavailableStyleIDs[0] != "missing" {
		t.Fatalf("unavailable style should be skipped: %+v %+v", sources, resolution)
	}
	if !strings.Contains(sources.RoleCard, "严谨教授") {
		t.Fatalf("role should still apply when referenced style is missing: %+v", sources)
	}
}

func TestResolveFallsBackForMissingAndDisabledRoles(t *testing.T) {
	svc, _, _ := newService(t)
	sources, resolution, err := svc.Resolve("u1", "unknown")
	if err != nil {
		t.Fatal(err)
	}
	if !sources.Fallback || resolution.Reason != "role_card_missing" || sources.RoleCard != "Numen agent" {
		t.Fatalf("missing role fallback broken: %+v %+v", sources, resolution)
	}
	if _, err := svc.ImportRoleCard("u1", validCard()); err != nil {
		t.Fatal(err)
	}
	sources, resolution, err = svc.Resolve("u1", "professor")
	if err != nil {
		t.Fatal(err)
	}
	if !sources.Fallback || resolution.Reason != "role_card_disabled" {
		t.Fatalf("disabled role fallback broken: %+v %+v", sources, resolution)
	}
}

func TestAuditPayloadHasNoRoleBody(t *testing.T) {
	svc, _, traces := newService(t)
	if _, err := svc.ImportRoleCard("u1", validCard()); err != nil {
		t.Fatal(err)
	}
	all, _ := traces.ListByRun("")
	for _, tr := range all {
		data, _ := json.Marshal(tr.Detail)
		if strings.Contains(string(data), "语言学教授") || strings.Contains(string(data), "东方学城") {
			t.Fatalf("audit leaked persona body: %s", data)
		}
	}
}

func containsAction(traces []run.Trace, want string) bool {
	for _, tr := range traces {
		if tr.Action == want {
			return true
		}
	}
	return false
}

func containsEvent(traces []run.Trace, want run.EventType) bool {
	for _, tr := range traces {
		if tr.EventType == want {
			return true
		}
	}
	return false
}
