package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMissing(t *testing.T) {
	prd := "- AAA-01 [MVP] one\n- AAA-02 [MVP] two\n- AAA-03 [P2] later\n- AAA-04 [MVP] four\n"

	t.Run("reports MVP IDs with no tagged test and ignores P2", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a_test.go"), []byte(`t.Run("[AAA-01] x")`), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := missing(prd, []string{dir}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"AAA-02", "AAA-04"}; !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("a tag in a non-test file does not count", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte(`// [AAA-01] [AAA-02] [AAA-04]`), 0o644); err != nil {
			t.Fatal(err)
		}
		got, _ := missing(prd, []string{dir}, nil)
		if len(got) != 3 {
			t.Fatalf("got %v, want 3 missing", got)
		}
	})

	t.Run("a missing root directory is skipped, not fatal", func(t *testing.T) {
		if _, err := missing(prd, []string{filepath.Join(t.TempDir(), "nope")}, nil); err != nil {
			t.Fatal(err)
		}
	})
}

func TestMissingPrefixFilter(t *testing.T) {
	prd := "- AAA-01 [MVP] one\n- BBB-01 [MVP] two\n- AAA-02 [MVP] three\n"
	dir := t.TempDir()

	t.Run("only requirements with the given prefixes are checked", func(t *testing.T) {
		got, err := missing(prd, []string{dir}, []string{"BBB"})
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"BBB-01"}; !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("a prefix is matched exactly, not as a substring", func(t *testing.T) {
		got, err := missing(prd, []string{dir}, []string{"AA"})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Fatalf("got %v, want none", got)
		}
	})
}
