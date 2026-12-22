package httpserver_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAnnouncementENHTTP(t *testing.T) { // ADM-05
	e := newSEnv(t, sopts{})
	publicStore := func() map[string]any {
		t.Helper()
		rec := e.do("GET", "/api/store", "", nil, nil)
		if rec.Code != 200 {
			t.Fatalf("GET /api/store = %d %s", rec.Code, rec.Body)
		}
		var m map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	t.Run("[ADM-05] both reads carry an empty announcement_en by default", func(t *testing.T) {
		if v, ok := e.adminGet(t)["announcement_en"]; !ok || v != "" {
			t.Fatalf("admin GET announcement_en = %v (present %v)", v, ok)
		}
		if v, ok := publicStore()["announcement_en"]; !ok || v != "" {
			t.Fatalf("public GET announcement_en = %v (present %v)", v, ok)
		}
	})
	t.Run("[ADM-05] a PUT stores each language on its own and both reads return them", func(t *testing.T) {
		rec := e.put(t, `{"announcement":"Libur tanggal 25","announcement_en":"  Closed on the 25th  "}`)
		if rec.Code != 200 {
			t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
		}
		var got map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if got["announcement_en"] != "Closed on the 25th" || got["announcement"] != "Libur tanggal 25" {
			t.Fatalf("PUT response = %v", got)
		}
		for name, m := range map[string]map[string]any{"admin": e.adminGet(t), "public": publicStore()} {
			if m["announcement_en"] != "Closed on the 25th" || m["announcement"] != "Libur tanggal 25" {
				t.Fatalf("%s read = %v", name, m)
			}
		}
	})
	t.Run("[ADM-05] a PUT without announcement_en leaves it as it was", func(t *testing.T) {
		if rec := e.put(t, `{"announcement":"Buka lagi tanggal 26"}`); rec.Code != 200 {
			t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
		}
		m := publicStore()
		if m["announcement"] != "Buka lagi tanggal 26" || m["announcement_en"] != "Closed on the 25th" {
			t.Fatalf("public read = %v", m)
		}
	})
	t.Run("[ADM-05] 501 characters, a control character and null are 400 and change nothing", func(t *testing.T) {
		for name, body := range map[string]string{
			"501 characters":    `{"announcement_en":"` + strings.Repeat("a", 501) + `"}`,
			"control character": `{"announcement_en":"a\u0007b"}`,
			"null":              `{"announcement_en":null}`,
			"number":            `{"announcement_en":7}`,
		} {
			rec := e.put(t, body)
			if rec.Code != 400 {
				t.Fatalf("%s: status %d %s", name, rec.Code, rec.Body)
			}
			if m := publicStore(); m["announcement_en"] != "Closed on the 25th" {
				t.Fatalf("%s changed the stored text: %v", name, m)
			}
		}
	})
	t.Run("[ADM-05] an empty string clears only the English text", func(t *testing.T) {
		if rec := e.put(t, `{"announcement_en":""}`); rec.Code != 200 {
			t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
		}
		m := publicStore()
		if m["announcement_en"] != "" || m["announcement"] != "Buka lagi tanggal 26" {
			t.Fatalf("public read = %v", m)
		}
	})
}
