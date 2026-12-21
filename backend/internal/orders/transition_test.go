package orders_test

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/orders"
)

// expected is TRD section 5 written out literally; it must not be derived from orders.Rules().
var expected = []struct {
	from, to string
	actors   []string
	noteFor  []string
}{
	{"AWAITING_PAYMENT", "PAID", []string{"ADMIN"}, nil},
	{"PAYMENT_REVIEW", "PAID", []string{"ADMIN"}, nil},
	{"AWAITING_PAYMENT", "EXPIRED", []string{"SYSTEM"}, nil},
	{"PAYMENT_REVIEW", "EXPIRED", []string{"SYSTEM"}, nil},
	{"AWAITING_PAYMENT", "PAYMENT_REVIEW", []string{"BUYER"}, nil},
	{"PAYMENT_REVIEW", "AWAITING_PAYMENT", []string{"BUYER", "ADMIN"}, []string{"ADMIN"}},
	{"EXPIRED", "PAID", []string{"ADMIN"}, nil},
	{"EXPIRED", "REFUND_REQUIRED", []string{"ADMIN"}, nil},
	{"PAID", "PROCESSING", []string{"ADMIN"}, nil},
	{"PROCESSING", "SHIPPED", []string{"ADMIN"}, nil},
	{"SHIPPED", "COMPLETED", []string{"ADMIN", "SYSTEM"}, nil},
	{"REFUND_REQUIRED", "REFUNDED", []string{"ADMIN"}, []string{"ADMIN"}},
}

var nineStatuses = []string{"AWAITING_PAYMENT", "PAYMENT_REVIEW", "PAID", "PROCESSING", "SHIPPED", "COMPLETED", "EXPIRED", "REFUND_REQUIRED", "REFUNDED"}

func allowed(from, to, actor string) bool {
	for _, e := range expected {
		if e.from == from && e.to == to && slices.Contains(e.actors, actor) {
			return true
		}
	}
	return false
}

func TestStatusSetHasNoCancelled(t *testing.T) { // ORD-01, ORD-04
	got := make([]string, 0, 9)
	for _, s := range orders.AllStatuses() {
		got = append(got, string(s))
	}
	slices.Sort(got)
	want := slices.Clone(nineStatuses)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("[ORD-01] statuses = %v, want exactly the nine in the PRD %v", got, want)
	}
	if slices.Contains(got, "CANCELLED") {
		t.Fatal("[ORD-04] CANCELLED must not exist")
	}
}

func TestRulesMatchTRDTable(t *testing.T) { // ORD-01
	type row struct{ from, to, actors, noteFor string }
	join := func(in []string) string {
		c := slices.Clone(in)
		slices.Sort(c)
		return strings.Join(c, ",")
	}
	var got, want []row
	for _, r := range orders.Rules() {
		var a, n []string
		for _, x := range r.Actors {
			a = append(a, string(x))
		}
		for _, x := range r.NoteRequiredFor {
			n = append(n, string(x))
		}
		got = append(got, row{string(r.From), string(r.To), join(a), join(n)})
	}
	for _, e := range expected {
		want = append(want, row{e.from, e.to, join(e.actors), join(e.noteFor)})
	}
	key := func(r row) string { return r.from + ">" + r.to }
	slices.SortFunc(got, func(a, b row) int { return strings.Compare(key(a), key(b)) })
	slices.SortFunc(want, func(a, b row) int { return strings.Compare(key(a), key(b)) })
	if !slices.Equal(got, want) {
		t.Fatalf("[ORD-01] rule table differs from TRD section 5\n got  %v\n want %v", got, want)
	}
}

func TestEveryNonTerminalStatusCanReachATerminal(t *testing.T) { // ORD-04 recovery paths
	terminal := map[string]bool{"COMPLETED": true, "REFUNDED": true}
	next := map[string][]string{}
	for _, r := range orders.Rules() {
		next[string(r.From)] = append(next[string(r.From)], string(r.To))
	}
	for _, s := range nineStatuses {
		if terminal[s] {
			if len(next[s]) != 0 {
				t.Errorf("[ORD-04] terminal %s has outgoing transitions %v", s, next[s])
			}
			continue
		}
		seen := map[string]bool{s: true}
		queue := []string{s}
		reached := false
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			if terminal[cur] {
				reached = true
			}
			for _, n := range next[cur] {
				if !seen[n] {
					seen[n] = true
					queue = append(queue, n)
				}
			}
		}
		if !reached {
			t.Errorf("[ORD-04] non-terminal %s cannot reach COMPLETED or REFUNDED", s)
		}
	}
	// the one status that has no incoming path from a payment state must stay reachable only through EXPIRED (PAY-10)
	var into []string
	for _, r := range orders.Rules() {
		if r.To == "REFUND_REQUIRED" {
			into = append(into, string(r.From))
		}
	}
	if !slices.Equal(into, []string{"EXPIRED"}) {
		t.Fatalf("[PAY-10] REFUND_REQUIRED reachable from %v, want only EXPIRED", into)
	}
}

func TestTransitionMatrix(t *testing.T) { // ORD-01, ORD-04: every status pair x actor, via the database
	f := newFx(t)
	tos := append(slices.Clone(nineStatuses), "CANCELLED")
	var accepted, rejected int
	for _, from := range nineStatuses {
		for _, to := range tos {
			for _, actor := range []string{"SYSTEM", "BUYER", "ADMIN", "ROBOT"} {
				id := f.order(orders.Status(from))
				_, err := f.transition(orders.TransitionInput{OrderID: id, From: orders.Status(from), To: orders.Status(to), Actor: orders.Actor(actor), Note: "catatan uji"})
				name := from + ">" + to + " by " + actor
				if allowed(from, to, actor) {
					accepted++
					if err != nil {
						t.Errorf("[ORD-01] %s must be accepted: %v", name, err)
						continue
					}
					if got := f.status(id); string(got) != to {
						t.Errorf("[ORD-01] %s: status = %s", name, got)
					}
					if n := f.logCount(id); n != 1 {
						t.Errorf("[ORD-02] %s: %d log rows, want 1", name, n)
					}
				} else {
					rejected++
					if !errors.Is(err, orders.ErrInvalidTransition) {
						t.Errorf("[ORD-04] %s must be rejected with ErrInvalidTransition, got %v", name, err)
					}
					if got := f.status(id); string(got) != from {
						t.Errorf("[ORD-04] %s: rejected but status moved to %s", name, got)
					}
					if n := f.logCount(id); n != 0 {
						t.Errorf("[ORD-02] %s: rejected but %d log rows written", name, n)
					}
				}
			}
		}
	}
	// 14 (pair, actor) rows in TRD section 5; 9 x 10 x 4 = 360 cases in total.
	if accepted != 14 || rejected != 346 {
		t.Fatalf("matrix covered accepted=%d rejected=%d, want 14 and 346", accepted, rejected)
	}
}

func TestTransitionWritesLogInSameTransaction(t *testing.T) { // ORD-02
	f := newFx(t)
	id := f.order("AWAITING_PAYMENT")
	f.clk.Set(t0.Add(90 * time.Minute))

	res, err := f.transition(orders.TransitionInput{OrderID: id, From: "AWAITING_PAYMENT", To: "PAYMENT_REVIEW", Actor: "BUYER", Note: "sudah transfer"})
	if err != nil {
		t.Fatal(err)
	}
	if res.From != "AWAITING_PAYMENT" || res.To != "PAYMENT_REVIEW" || !res.At.Equal(t0.Add(90*time.Minute)) {
		t.Fatalf("result = %+v", res)
	}
	var from, to, actor, note string
	var at time.Time
	if err := f.pool.QueryRow(f.ctx, `SELECT from_status, to_status, actor, note, created_at FROM order_status_logs WHERE order_id = $1`, id).Scan(&from, &to, &actor, &note, &at); err != nil {
		t.Fatal(err)
	}
	if from != "AWAITING_PAYMENT" || to != "PAYMENT_REVIEW" || actor != "BUYER" || note != "sudah transfer" || !at.Equal(t0.Add(90*time.Minute)) {
		t.Fatalf("[ORD-02] log = %s>%s %s %q %v", from, to, actor, note, at)
	}

	t.Run("rolled back transaction leaves neither status nor log", func(t *testing.T) {
		id := f.order("AWAITING_PAYMENT")
		tx, err := f.pool.Begin(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(f.ctx) //nolint:errcheck
		if _, err := f.svc.Transition(f.ctx, tx, orders.TransitionInput{OrderID: id, From: "AWAITING_PAYMENT", To: "PAID", Actor: "ADMIN"}); err != nil {
			t.Fatal(err)
		}
		if err := tx.Rollback(f.ctx); err != nil {
			t.Fatal(err)
		}
		if f.status(id) != "AWAITING_PAYMENT" || f.logCount(id) != 0 || f.paidAt(id) != nil {
			t.Fatalf("[ORD-02] rollback left status=%s logs=%d paid_at=%v", f.status(id), f.logCount(id), f.paidAt(id))
		}
	})
}

func TestRecordCreated(t *testing.T) { // ORD-02
	f := newFx(t)
	id := f.order("AWAITING_PAYMENT")
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(f.ctx) //nolint:errcheck
	if err := f.svc.RecordCreated(f.ctx, tx, id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(f.ctx); err != nil {
		t.Fatal(err)
	}
	var from *string
	var to, actor string
	if err := f.pool.QueryRow(f.ctx, `SELECT from_status, to_status, actor FROM order_status_logs WHERE order_id = $1`, id).Scan(&from, &to, &actor); err != nil {
		t.Fatal(err)
	}
	if from != nil || to != "AWAITING_PAYMENT" || actor != "BUYER" {
		t.Fatalf("creation log = %v>%s by %s", from, to, actor)
	}
}

func TestTransitionIsIdempotent(t *testing.T) { // ORD-01, E-06
	f := newFx(t)
	id := f.order("AWAITING_PAYMENT")
	in := orders.TransitionInput{OrderID: id, From: "AWAITING_PAYMENT", To: "PAID", Actor: "ADMIN"}
	if _, err := f.transition(in); err != nil {
		t.Fatal(err)
	}
	first := *f.paidAt(id)
	f.clk.Advance(time.Hour)

	_, err := f.transition(in)
	if !errors.Is(err, orders.ErrStale) {
		t.Fatalf("second identical transition: %v, want ErrStale", err)
	}
	if n := f.logCount(id); n != 1 {
		t.Fatalf("log rows after duplicate = %d, want 1", n)
	}
	if got := *f.paidAt(id); !got.Equal(first) {
		t.Fatalf("paid_at moved from %v to %v on duplicate", first, got)
	}

	t.Run("a wrong From on a live order is stale, not applied", func(t *testing.T) {
		id := f.order("PAYMENT_REVIEW")
		_, err := f.transition(orders.TransitionInput{OrderID: id, From: "AWAITING_PAYMENT", To: "PAID", Actor: "ADMIN"})
		if !errors.Is(err, orders.ErrStale) || f.status(id) != "PAYMENT_REVIEW" || f.logCount(id) != 0 {
			t.Fatalf("err=%v status=%s logs=%d", err, f.status(id), f.logCount(id))
		}
	})
	t.Run("unknown order", func(t *testing.T) {
		_, err := f.transition(orders.TransitionInput{OrderID: uuid.New(), From: "AWAITING_PAYMENT", To: "PAID", Actor: "ADMIN"})
		if !errors.Is(err, orders.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})
}

func TestTransitionConcurrentWritersOneWins(t *testing.T) { // ORD-01, E-06
	f := newFx(t)
	type attempt struct {
		to    orders.Status
		actor orders.Actor
	}
	race := func(t *testing.T, a, b attempt) {
		id := f.order("AWAITING_PAYMENT")
		var wg sync.WaitGroup
		start := make(chan struct{})
		errs := make([]error, 2)
		for i, at := range []attempt{a, b} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = f.transition(orders.TransitionInput{OrderID: id, From: "AWAITING_PAYMENT", To: at.to, Actor: at.actor})
			}()
		}
		close(start)
		wg.Wait()

		wins := 0
		var winner attempt
		for i, e := range errs {
			switch {
			case e == nil:
				wins++
				winner = []attempt{a, b}[i]
			case !errors.Is(e, orders.ErrStale):
				t.Fatalf("loser error = %v, want ErrStale", e)
			}
		}
		if wins != 1 {
			t.Fatalf("%d writers won, want exactly 1 (errs=%v)", wins, errs)
		}
		if f.status(id) != winner.to || f.logCount(id) != 1 {
			t.Fatalf("status=%s logs=%d, winner moved to %s", f.status(id), f.logCount(id), winner.to)
		}
		if (winner.to == "PAID") != (f.paidAt(id) != nil) {
			t.Fatalf("paid_at=%v after winner %s", f.paidAt(id), winner.to)
		}
	}
	for range 25 {
		race(t, attempt{"PAID", "ADMIN"}, attempt{"EXPIRED", "SYSTEM"})
		race(t, attempt{"PAID", "ADMIN"}, attempt{"PAID", "ADMIN"})
	}
}

func TestTransitionNoteRules(t *testing.T) { // PAY-18, PAY-11
	f := newFx(t)
	cases := []struct {
		name     string
		from, to orders.Status
		actor    orders.Actor
		note     string
	}{
		{"admin returns to pending without note", "PAYMENT_REVIEW", "AWAITING_PAYMENT", "ADMIN", ""},
		{"admin returns to pending with blank note", "PAYMENT_REVIEW", "AWAITING_PAYMENT", "ADMIN", "   \n"},
		{"admin returns to pending with note", "PAYMENT_REVIEW", "AWAITING_PAYMENT", "ADMIN", "pembayaran belum ditemukan"},
		{"buyer undo needs no note", "PAYMENT_REVIEW", "AWAITING_PAYMENT", "BUYER", ""},
		{"refund without note", "REFUND_REQUIRED", "REFUNDED", "ADMIN", ""},
		{"refund with note", "REFUND_REQUIRED", "REFUNDED", "ADMIN", "transfer balik BCA"},
		{"approve needs no note", "AWAITING_PAYMENT", "PAID", "ADMIN", ""},
	}
	wantErr := map[string]bool{
		"admin returns to pending without note":    true,
		"admin returns to pending with blank note": true,
		"refund without note":                      true,
	}
	for _, c := range cases {
		id := f.order(c.from)
		_, err := f.transition(orders.TransitionInput{OrderID: id, From: c.from, To: c.to, Actor: c.actor, Note: c.note})
		if wantErr[c.name] {
			if !errors.Is(err, orders.ErrNoteRequired) || f.status(id) != c.from || f.logCount(id) != 0 {
				t.Errorf("%s: err=%v status=%s logs=%d", c.name, err, f.status(id), f.logCount(id))
			}
			continue
		}
		if err != nil || f.status(id) != c.to {
			t.Errorf("%s: err=%v status=%s", c.name, err, f.status(id))
		}
	}

	t.Run("note is trimmed and capped at 500 characters", func(t *testing.T) {
		id := f.order("PAYMENT_REVIEW")
		long := strings.Repeat("x", 501)
		if _, err := f.transition(orders.TransitionInput{OrderID: id, From: "PAYMENT_REVIEW", To: "AWAITING_PAYMENT", Actor: "ADMIN", Note: long}); !errors.Is(err, orders.ErrNoteTooLong) {
			t.Fatalf("501 chars: %v", err)
		}
		if _, err := f.transition(orders.TransitionInput{OrderID: id, From: "PAYMENT_REVIEW", To: "AWAITING_PAYMENT", Actor: "ADMIN", Note: "  " + strings.Repeat("x", 500) + "  "}); err != nil {
			t.Fatalf("500 chars plus padding: %v", err)
		}
		var note string
		if err := f.pool.QueryRow(f.ctx, `SELECT note FROM order_status_logs WHERE order_id = $1`, id).Scan(&note); err != nil {
			t.Fatal(err)
		}
		if len(note) != 500 {
			t.Fatalf("stored note length %d, want 500", len(note))
		}
	})
}

func TestPaidAtSetOnlyWhenBecomingPaid(t *testing.T) { // PAY-08, PAY-10
	f := newFx(t)
	for _, from := range []orders.Status{"AWAITING_PAYMENT", "PAYMENT_REVIEW", "EXPIRED"} {
		id := f.order(from)
		if _, err := f.transition(orders.TransitionInput{OrderID: id, From: from, To: "PAID", Actor: "ADMIN"}); err != nil {
			t.Fatalf("%s>PAID: %v", from, err)
		}
		if p := f.paidAt(id); p == nil || !p.Equal(t0) {
			t.Fatalf("%s>PAID: paid_at = %v, want %v", from, p, t0)
		}
	}
	id := f.order("AWAITING_PAYMENT")
	if _, err := f.transition(orders.TransitionInput{OrderID: id, From: "AWAITING_PAYMENT", To: "EXPIRED", Actor: "SYSTEM"}); err != nil {
		t.Fatal(err)
	}
	if f.paidAt(id) != nil {
		t.Fatal("EXPIRED order has paid_at")
	}
	// a later transition keeps the original paid_at
	paid := f.order("PAID")
	f.clk.Advance(48 * time.Hour)
	if _, err := f.transition(orders.TransitionInput{OrderID: paid, From: "PAID", To: "PROCESSING", Actor: "ADMIN"}); err != nil {
		t.Fatal(err)
	}
	if p := f.paidAt(paid); p == nil || !p.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("PAID>PROCESSING changed paid_at to %v", p)
	}
}
