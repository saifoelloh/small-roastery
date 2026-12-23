package db_test

import (
	"os"
	"regexp"
	"testing"

	"smallroastery/internal/testutil"
)

var grindWord = `(grind|giling|gilingan|milling)`

// CAT-03: neither products, variants, orders nor any other table carries a grind attribute, and neither does the contract.
func TestNoGrindAttribute(t *testing.T) {
	pool := testutil.NewMigratedDB(t)
	count := func(pattern string) (n int) {
		t.Helper()
		err := pool.QueryRow(t.Context(),
			`SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND column_name ~* $1`, pattern).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("[CAT-03] no column in any table names a grind attribute", func(t *testing.T) {
		if n := count(grindWord); n != 0 {
			t.Errorf("%d columns match %q", n, grindWord)
		}
	})
	t.Run("[CAT-03] the column probe does find existing attributes (it can fail)", func(t *testing.T) {
		if n := count(`^(tasting_notes|weight_g_snapshot)$`); n != 2 {
			t.Errorf("probe found %d of tasting_notes, weight_g_snapshot; the schema query is not looking at the right tables", n)
		}
	})
	t.Run("[CAT-03] the API contract has no grind property", func(t *testing.T) {
		spec, err := os.ReadFile("../api/openapi.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if loc := regexp.MustCompile(`(?i)` + grindWord).FindIndex(spec); loc != nil {
			t.Errorf("openapi.yaml mentions a grind attribute at byte %d: %q", loc[0], spec[loc[0]:loc[1]])
		}
		if !regexp.MustCompile(`(?m)^\s+tasting_notes:`).Match(spec) {
			t.Error("probe property tasting_notes not found in openapi.yaml; the file read is wrong")
		}
	})
}
