package settings_test

import (
	"encoding/json"
	"testing"

	"smallroastery/internal/settings"
)

// normalizeJSON parses and normalizes a patch and returns it as its JSON object.
func normalizeJSON(t *testing.T, body string) (map[string]any, error) {
	t.Helper()
	p, err := settings.ParsePatch([]byte(body))
	if err != nil {
		return nil, err
	}
	n, err := settings.Normalize(p)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(n)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	return m, json.Unmarshal(b, &m)
}

func TestAnnouncementENValidation(t *testing.T) { // ADM-05
	runCases(t, []vcase{
		{"en 500 runes of 2 bytes", `{"announcement_en":` + q(rep("é", 500)) + `}`, true},
		{"en 501", `{"announcement_en":` + q(rep("a", 501)) + `}`, false},
		{"en empty clears", `{"announcement_en":""}`, true},
		{"en with control char", `{"announcement_en":"a\u0007b"}`, false},
		{"en null", `{"announcement_en":null}`, false},
		{"en wrong type", `{"announcement_en":5}`, false},
		{"en does not relax the Indonesian limit", `{"announcement":` + q(rep("a", 501)) + `,"announcement_en":"ok"}`, false},
	})
}

func TestAnnouncementENIsTrimmed(t *testing.T) { // ADM-05
	n, err := normalizeJSON(t, `{"announcement_en":"  Closed on the 25th  "}`)
	if err != nil {
		t.Fatal(err)
	}
	if n["announcement_en"] != "Closed on the 25th" {
		t.Fatalf("not trimmed: %v", n)
	}
	if _, ok := n["announcement"]; ok {
		t.Fatalf("the Indonesian text must not appear in a patch that does not carry it: %v", n)
	}
}

func TestAnnouncementENPersistsAndIsAudited(t *testing.T) { // ADM-05
	svc, pool, _ := newSvc(t)
	ctx := t.Context()
	snap := func() map[string]any {
		t.Helper()
		got, err := svc.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(got)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m
	}
	lastAudit := func() (before, after map[string]any) {
		t.Helper()
		var b, a []byte
		if err := pool.QueryRow(ctx, `SELECT before, after FROM audit_logs ORDER BY id DESC LIMIT 1`).Scan(&b, &a); err != nil {
			t.Fatal(err)
		}
		_ = json.Unmarshal(b, &before)
		_ = json.Unmarshal(a, &after)
		return before, after
	}
	auditRows := func() int {
		t.Helper()
		var n int
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs`).Scan(&n)
		return n
	}

	if v, ok := snap()["announcement_en"]; !ok || v != "" {
		t.Fatalf("[default] announcement_en = %v (present %v), want an empty string", v, ok)
	}

	if _, err := svc.Update(ctx, "owner@x.id", patch(t, `{"announcement":"Libur tanggal 25","announcement_en":"Closed on the 25th"}`)); err != nil {
		t.Fatal(err)
	}
	m := snap()
	if m["announcement_en"] != "Closed on the 25th" || m["announcement"] != "Libur tanggal 25" {
		t.Fatalf("both languages must be stored independently: %v", m)
	}
	before, after := lastAudit()
	if before["announcement_en"] != "" || after["announcement_en"] != "Closed on the 25th" || len(after) != 2 {
		t.Fatalf("audit before=%v after=%v (want announcement_en \"\" -> text, next to announcement)", before, after)
	}

	rows := auditRows()
	if _, err := svc.Update(ctx, "owner@x.id", patch(t, `{"announcement_en":"Closed on the 25th"}`)); err != nil {
		t.Fatal(err)
	}
	if auditRows() != rows {
		t.Fatal("saving the same English text again must not write an audit row")
	}

	if _, err := svc.Update(ctx, "owner@x.id", patch(t, `{"announcement_en":""}`)); err != nil {
		t.Fatal(err)
	}
	m = snap()
	if m["announcement_en"] != "" || m["announcement"] != "Libur tanggal 25" {
		t.Fatalf("clearing English must leave Indonesian alone: %v", m)
	}
	before, after = lastAudit()
	if before["announcement_en"] != "Closed on the 25th" || after["announcement_en"] != "" || len(after) != 1 {
		t.Fatalf("audit before=%v after=%v (want the old text in before and only announcement_en changed)", before, after)
	}
}

func TestAnnouncementENStoredGarbageFallsBackToEmpty(t *testing.T) { // ADM-05
	svc, pool, _ := newSvc(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO settings (key, value) VALUES ('announcement_en', '12')`); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(t.Context())
	if err != nil {
		t.Fatalf("a corrupt stored value must not break Get: %v", err)
	}
	b, _ := json.Marshal(got)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if v, ok := m["announcement_en"]; !ok || v != "" {
		t.Fatalf("corrupt value should read as empty: %v (present %v)", v, ok)
	}
}
