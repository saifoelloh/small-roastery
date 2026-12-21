package inventory_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"smallroastery/internal/inventory"
)

// Random sequences of stock operations never break the ledger invariants (INV-09).
func TestPropertyLedgerInvariants(t *testing.T) {
	f := newFx(t)
	rapid.Check(t, func(rt *rapid.T) {
		p := f.product("FILTER")
		b1 := f.roasted(p, 500, date(2026, 12, 18))
		b2 := f.roasted(p, 300, date(2026, 12, 19))
		batches := []uuid.UUID{b1.ID, b2.ID}
		orders := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
		held := map[uuid.UUID]int{} // grams each order holds
		onHand := 800

		check := func() {
			total := 0
			reserved := 0
			for _, b := range batches {
				on, res, av := f.stock(b)
				if res < 0 || av < 0 || av > on || on-av != res {
					rt.Fatalf("[INV-09] batch %s: on_hand=%d reserved=%d available=%d", b, on, res, av)
				}
				total += on
				reserved += res
			}
			want := 0
			for _, g := range held {
				want += g
			}
			if total != onHand || reserved != want {
				rt.Fatalf("[INV-07] ledger on_hand=%d reserved=%d, model on_hand=%d reserved=%d", total, reserved, onHand, want)
			}
		}

		ops := rapid.SliceOfN(rapid.Custom(func(rt *rapid.T) [3]int {
			return [3]int{rapid.IntRange(0, 3).Draw(rt, "op"), rapid.IntRange(0, 2).Draw(rt, "order"), rapid.IntRange(-400, 700).Draw(rt, "grams")}
		}), 1, 25).Draw(rt, "ops")
		for _, op := range ops {
			o := orders[op[1]]
			switch op[0] {
			case 0: // reserve
				g := max(op[2], 1)
				_, err := f.reserve(o, need(p, g))
				switch {
				case err == nil:
					held[o] += g
				case errors.Is(err, inventory.ErrInsufficient), errors.Is(err, inventory.ErrAlreadyHeld):
				default:
					rt.Fatalf("reserve: %v", err)
				}
			case 1: // release
				if err := f.release(o); err != nil {
					rt.Fatalf("release: %v", err)
				}
				delete(held, o)
			case 2: // sold
				if err := f.sold(o); err != nil {
					rt.Fatalf("sold: %v", err)
				}
				onHand -= held[o]
				delete(held, o)
			case 3: // adjust
				if op[2] == 0 {
					continue
				}
				_, err := f.svc.Adjust(f.ctx, actor, batches[op[1]%2], op[2], "property test")
				switch {
				case err == nil:
					onHand += op[2]
				case errors.Is(err, inventory.ErrConflict):
				default:
					rt.Fatalf("adjust: %v", err)
				}
			}
			check()
		}
	})
}
