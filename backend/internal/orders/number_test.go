package orders_test

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"smallroastery/internal/clock"
	"smallroastery/internal/dbgen"
	"smallroastery/internal/orders"
	"smallroastery/internal/testutil"
)

func TestNumberAlphabetIs32CharactersWithoutAmbiguousOnes(t *testing.T) { // ORD-09
	if orders.NumberAlphabet != "23456789ABCDEFGHJKLMNPQRSTUVWXYZ" {
		t.Fatalf("alphabet = %q", orders.NumberAlphabet)
	}
	if len(orders.NumberAlphabet) != 32 {
		t.Fatalf("alphabet length = %d", len(orders.NumberAlphabet))
	}
	for _, bad := range "0O1I" {
		if strings.ContainsRune(orders.NumberAlphabet, bad) {
			t.Fatalf("alphabet contains ambiguous %q", bad)
		}
	}
}

func TestNumberFormat(t *testing.T) { // ORD-09
	g := orders.NewNumberGenerator("RST", clock.NewFake(t0))
	re := regexp.MustCompile(`^RST-261222-[2-9A-HJ-NP-Z]{4}$`)
	seen := map[rune]bool{}
	for range 3000 {
		n := g.Next()
		if !re.MatchString(n) {
			t.Fatalf("number %q does not match RST-YYMMDD-xxxx", n)
		}
		for _, r := range n[len(n)-4:] {
			seen[r] = true
		}
	}
	if len(seen) != 32 {
		t.Fatalf("only %d of 32 alphabet characters ever generated", len(seen))
	}
}

func TestNumberMapsRandomIndexToAlphabet(t *testing.T) { // ORD-09
	var args []int
	script := []int{0, 1, 2, 31}
	g := &orders.NumberGenerator{Prefix: "RST", Clock: clock.NewFake(t0), Intn: func(n int) int {
		args = append(args, n)
		v := script[0]
		script = script[1:]
		return v
	}}
	if got := g.Next(); got != "RST-261222-234Z" {
		t.Fatalf("number = %q, want RST-261222-234Z", got)
	}
	if !slices.Equal(args, []int{32, 32, 32, 32}) {
		t.Fatalf("Intn called with %v, want four calls with 32", args)
	}
}

func TestNumberDateIsBusinessDayInJakarta(t *testing.T) { // ORD-09
	cases := []struct {
		name string
		at   time.Time
		want string
	}{
		{"23:59 Jakarta is still the 21st", time.Date(2026, 12, 21, 16, 59, 0, 0, time.UTC), "RST-261221-"},
		{"00:00 Jakarta is the 22nd although UTC says the 21st", time.Date(2026, 12, 21, 17, 0, 0, 0, time.UTC), "RST-261222-"},
		{"new year rolls the two-digit year", time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC), "RST-270101-"},
	}
	for _, c := range cases {
		g := orders.NewNumberGenerator("RST", clock.NewFake(c.at))
		if got := g.Next(); !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: %q, want prefix %q", c.name, got, c.want)
		}
	}
}

func TestNumberUsesConfiguredPrefix(t *testing.T) { // ORD-09
	g := orders.NewNumberGenerator("KOPI", clock.NewFake(t0))
	if got := g.Next(); !strings.HasPrefix(got, "KOPI-261222-") || len(got) != len("KOPI-261222-XXXX") {
		t.Fatalf("number = %q", got)
	}
}

func scriptedGen(numbers ...string) *orders.NumberGenerator {
	// Each number is "RST-261222-" + 4 chars; the script feeds alphabet indices so Next() yields exactly these.
	var idx []int
	for _, n := range numbers {
		for _, c := range n[len(n)-4:] {
			idx = append(idx, strings.IndexRune(orders.NumberAlphabet, c))
		}
	}
	return &orders.NumberGenerator{Prefix: "RST", Clock: clock.NewFake(t0), Intn: func(int) int {
		v := idx[0]
		idx = idx[1:]
		return v
	}}
}

func TestInsertWithUniqueNumberRetriesOnCollision(t *testing.T) { // ORD-09
	f := newFx(t)
	ctx := f.ctx
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	q := dbgen.New(tx)
	if _, err := q.InsertOrder(ctx, testutil.OrderParams("RST-261222-AAAA", 101)); err != nil {
		t.Fatal(err)
	}
	if _, err := q.InsertOrder(ctx, testutil.OrderParams("RST-261222-BBBB", 102)); err != nil {
		t.Fatal(err)
	}

	var tried []string
	insert := func(ctx context.Context, tx pgx.Tx, number string) error {
		tried = append(tried, number)
		_, err := dbgen.New(tx).InsertOrder(ctx, testutil.OrderParams(number, 103))
		return err
	}
	got, err := orders.InsertWithUniqueNumber(ctx, tx, scriptedGen("RST-261222-AAAA", "RST-261222-BBBB", "RST-261222-CCCC"), insert)
	if err != nil {
		t.Fatal(err)
	}
	if got != "RST-261222-CCCC" || !slices.Equal(tried, []string{"RST-261222-AAAA", "RST-261222-BBBB", "RST-261222-CCCC"}) {
		t.Fatalf("got %q after trying %v", got, tried)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM orders`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("orders in tx = %d (%v), want 3: collisions must not leave rows and the tx must stay usable", n, err)
	}
}

func TestInsertWithUniqueNumberGivesUpAfterTenAttempts(t *testing.T) { // ORD-09
	f := newFx(t)
	ctx := f.ctx
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := dbgen.New(tx).InsertOrder(ctx, testutil.OrderParams("RST-261222-AAAA", 101)); err != nil {
		t.Fatal(err)
	}
	calls := 0
	insert := func(ctx context.Context, tx pgx.Tx, number string) error {
		calls++
		_, err := dbgen.New(tx).InsertOrder(ctx, testutil.OrderParams(number, 102))
		return err
	}
	always := make([]string, 12)
	for i := range always {
		always[i] = "RST-261222-AAAA"
	}
	_, err = orders.InsertWithUniqueNumber(ctx, tx, scriptedGen(always...), insert)
	if !errors.Is(err, orders.ErrNumberExhausted) {
		t.Fatalf("err = %v, want ErrNumberExhausted", err)
	}
	if calls != 10 {
		t.Fatalf("insert called %d times, want 10", calls)
	}
}

func TestInsertWithUniqueNumberDoesNotSwallowOtherErrors(t *testing.T) { // PAY-02
	f := newFx(t)
	ctx := f.ctx
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := dbgen.New(tx).InsertOrder(ctx, testutil.OrderParams("RST-261222-AAAA", 101)); err != nil {
		t.Fatal(err)
	}
	calls := 0
	insert := func(ctx context.Context, tx pgx.Tx, number string) error {
		calls++
		_, err := dbgen.New(tx).InsertOrder(ctx, testutil.OrderParams(number, 101)) // same amount as the first order
		return err
	}
	_, err = orders.InsertWithUniqueNumber(ctx, tx, scriptedGen("RST-261222-DDDD", "RST-261222-EEEE"), insert)
	if err == nil || errors.Is(err, orders.ErrNumberExhausted) {
		t.Fatalf("err = %v, want the amount violation to surface", err)
	}
	if calls != 1 {
		t.Fatalf("insert called %d times, want 1 (a non-number violation is not retried)", calls)
	}
	if err := tx.QueryRow(ctx, `SELECT 1`).Scan(new(int)); err != nil {
		t.Fatalf("tx unusable after the failed attempt (savepoint not rolled back): %v", err)
	}
}

func TestInsertWithUniqueNumberReturnsPlainErrorsUnretried(t *testing.T) { // ORD-09
	f := newFx(t)
	ctx := f.ctx
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	boom := errors.New("boom")
	calls := 0
	insert := func(context.Context, pgx.Tx, string) error { calls++; return boom }
	_, err = orders.InsertWithUniqueNumber(ctx, tx, scriptedGen("RST-261222-DDDD", "RST-261222-EEEE"), insert)
	if !errors.Is(err, boom) || errors.Is(err, orders.ErrNumberExhausted) {
		t.Fatalf("err = %v, want the insert error unchanged", err)
	}
	if calls != 1 {
		t.Fatalf("insert called %d times, want 1 (only a number collision is retried)", calls)
	}
}
