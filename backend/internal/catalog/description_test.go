package catalog_test

import (
	"context"
	"errors"
	"testing"

	"smallroastery/internal/catalog"
)

func TestDescriptionMarkdown(t *testing.T) {
	ctx := context.Background()

	t.Run("[CAT-12] raw HTML in the description is rejected on create and update, and nothing is stored", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		for name, desc := range map[string]string{
			"script tag":   "<script>alert(1)</script>",
			"inline tag":   "Bright <b>citrus</b>",
			"block":        "<div>\nhello\n</div>",
			"event attrib": "x <img src=a onerror=alert(1)>",
		} {
			f := fields("html-" + name[:3])
			f.Description = desc
			if _, err := s.CreateProduct(ctx, f, variants()); !errors.Is(err, catalog.ErrInvalid) {
				t.Errorf("create %s: err = %v, want ErrInvalid", name, err)
			}
		}
		if list, _ := s.AdminList(ctx); len(list) != 0 {
			t.Fatalf("%d products stored despite raw HTML", len(list))
		}
		p, err := s.CreateProduct(ctx, fields("ok"), variants())
		if err != nil {
			t.Fatal(err)
		}
		bad := fields("ok")
		bad.Description = "<script>alert(1)</script>"
		if _, err := s.UpdateProduct(ctx, p.ID, bad); !errors.Is(err, catalog.ErrInvalid) {
			t.Errorf("update: err = %v, want ErrInvalid", err)
		}
	})

	t.Run("[CAT-12] plain text and Markdown that merely contains < or code are accepted and stored as written", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		want := "Grown at 1800 m (< 2000 m).\n\nUse `<div>` freely and **bold**."
		f := fields("md")
		f.Description = want
		p, err := s.CreateProduct(ctx, f, variants())
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.GetProduct(ctx, p.ID)
		if err != nil || got.Description != want {
			t.Fatalf("stored %q (err %v), want %q", got.Description, err, want)
		}
	})

	t.Run("[CAT-12][CAT-10] search matches the readable text of the description, not its Markdown syntax", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		f := fields("cherry-bomb")
		f.Name = "Plain name"
		f.Origin, f.Process, f.RoastLevel, f.TastingNotes = "Peru", "Washed", "Medium", "Nuts"
		f.Description = "Notes of **cherry** and [honey](/en/secretpath)"
		if _, err := s.CreateProduct(ctx, f, variants()); err != nil {
			t.Fatal(err)
		}
		for q, want := range map[string]int{"cherry": 1, "honey": 1, "secretpath": 0, "**": 0} {
			if got := len(search(t, s, catalog.Query{Q: q}).Items); got != want {
				t.Errorf("q=%q -> %d products, want %d", q, got, want)
			}
		}
	})
}
