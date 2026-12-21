package checkout_test

import (
	"errors"
	"fmt"
	"testing"

	"smallroastery/internal/checkout"
	"smallroastery/internal/discount"
)

func TestNotificationFailureDoesNotCancelTheOrder(t *testing.T) {
	f := newStockedFx(t)
	f.ntf.fail = errors.New("smtp down")
	res, err := f.svc.Create(f.ctx, f.input())
	if err != nil {
		t.Fatalf("[NTF-05] create failed because notification failed: %v", err)
	}
	if f.row(res.OrderNumber).Status != "AWAITING_PAYMENT" || f.orderCount() != 1 || f.reserveRows() != 1 {
		t.Fatal("[NTF-05] the order was not kept")
	}
	if e, a := f.ntf.counts(); e != 1 || a != 1 {
		t.Fatalf("[NTF-05] emails=%d alerts=%d, want both attempted once", e, a)
	}
}

func TestConcurrentSameKey(t *testing.T) {
	for round := range 3 {
		t.Run(fmt.Sprintf("[CHK-05][E-04] eight parallel requests with one key make one order (round %d)", round), func(t *testing.T) {
			f := newFx(t)
			b := f.roasted(f.gayo, 450, date(2026, 12, 20)) // exactly one order's worth: a replay must not trip over stock
			in := f.input()
			outs := f.race(8, func(int) checkout.Input { return in })
			ok, failed := f.tally(outs)
			if len(ok) != 8 || len(failed) != 0 {
				t.Fatalf("successes=%d failures=%v, want 8 and none (every request gets the one order)", len(ok), failed)
			}
			replays := 0
			for _, r := range ok {
				if r.OrderID != ok[0].OrderID || r.OrderNumber != ok[0].OrderNumber || r.TrackingToken != ok[0].TrackingToken {
					t.Fatalf("different orders came back: %+v vs %+v", r.Created, ok[0].Created)
				}
				if r.Replayed {
					replays++
				}
			}
			if replays != 7 {
				t.Fatalf("replays = %d, want 7 (one request creates)", replays)
			}
			if f.orderCount() != 1 || f.reserveRows() != 1 || f.counter("2026-12-22") != 1 || f.available(b) != 0 {
				t.Fatalf("orders=%d reserve rows=%d counter=%d available=%d, want 1 1 1 0", f.orderCount(), f.reserveRows(), f.counter("2026-12-22"), f.available(b))
			}
			if e, a := f.ntf.counts(); e != 1 || a != 1 {
				t.Fatalf("notifications = %d emails %d alerts, want 1 and 1", e, a)
			}
		})
	}
}

func TestConcurrentLastStock(t *testing.T) {
	for round := range 3 {
		t.Run(fmt.Sprintf("[CHK-07][E-01] eight buyers race for the last 200 g: exactly one wins (round %d)", round), func(t *testing.T) {
			f := newFx(t)
			b := f.roasted(f.gayo, 200, date(2026, 12, 20))
			outs := f.race(8, func(i int) checkout.Input {
				return f.input(func(in *checkout.Input) {
					in.Items = []checkout.Item{{VariantID: f.v100, Qty: 2}}
					in.Email, in.Phone = fmt.Sprintf("buyer%d@example.com", i), fmt.Sprintf("08123456%04d", i)
				})
			})
			ok, failed := f.tally(outs)
			if len(ok) != 1 || failed[checkout.ErrOutOfStock] != 7 {
				t.Fatalf("successes=%d failures=%v, want 1 success and 7 out_of_stock", len(ok), failed)
			}
			var onHand, reserved, available int
			if err := f.pool.QueryRow(f.ctx, `SELECT SUM(on_hand_delta_g), SUM(on_hand_delta_g - available_delta_g), SUM(available_delta_g) FROM stock_ledger WHERE batch_id = $1`, b).Scan(&onHand, &reserved, &available); err != nil {
				t.Fatal(err)
			}
			if onHand != 200 || reserved != 200 || available != 0 {
				t.Fatalf("on_hand=%d reserved=%d available=%d, want 200 200 0 (no oversell)", onHand, reserved, available)
			}
			if f.orderCount() != 1 || f.reserveRows() != 1 || f.counter("2026-12-22") != 1 {
				t.Fatalf("orders=%d reserve rows=%d counter=%d, want 1 1 1 (losers rolled back)", f.orderCount(), f.reserveRows(), f.counter("2026-12-22"))
			}
			if e, a := f.ntf.counts(); e != 1 || a != 1 {
				t.Fatalf("notifications = %d/%d, want 1/1", e, a)
			}
		})
	}
}

func TestConcurrentLastDailySlot(t *testing.T) {
	t.Run("[CAP-05][E-01] six buyers race for the last slot: exactly one wins", func(t *testing.T) {
		f := newStockedFx(t)
		f.update(settingsCap(1))
		ok, failed := f.tally(f.race(6, func(i int) checkout.Input { return f.input() }))
		if len(ok) != 1 || failed[checkout.ErrDailyCapFull] != 5 {
			t.Fatalf("successes=%d failures=%v, want 1 and 5 daily_cap_full", len(ok), failed)
		}
		if f.counter("2026-12-22") != 1 || f.orderCount() != 1 || f.reserveRows() != 1 {
			t.Fatalf("counter=%d orders=%d reserve rows=%d, want 1 1 1", f.counter("2026-12-22"), f.orderCount(), f.reserveRows())
		}
	})

	t.Run("[CAP-05] ten buyers, cap 3: exactly three orders, never more", func(t *testing.T) {
		f := newStockedFx(t)
		f.update(settingsCap(3))
		ok, failed := f.tally(f.race(10, func(i int) checkout.Input { return f.input() }))
		if len(ok) != 3 || failed[checkout.ErrDailyCapFull] != 7 {
			t.Fatalf("successes=%d failures=%v, want 3 and 7 daily_cap_full", len(ok), failed)
		}
		if f.counter("2026-12-22") != 3 || f.orderCount() != 3 || f.reserveRows() != 3 {
			t.Fatalf("counter=%d orders=%d reserve rows=%d, want 3 3 3", f.counter("2026-12-22"), f.orderCount(), f.reserveRows())
		}
	})
}

func TestConcurrentUniqueCodes(t *testing.T) {
	f := newFx(t)
	f.roasted(f.gayo, 30000, date(2026, 12, 20))
	outs := f.race(50, func(int) checkout.Input { return f.input() })
	ok, failed := f.tally(outs)
	if len(ok) != 50 || len(failed) != 0 {
		t.Fatalf("[E-02] successes=%d failures=%v, want 50 and none", len(ok), failed)
	}
	amounts := map[int64]bool{}
	for _, r := range ok {
		if r.UniqueCode < 101 || r.UniqueCode > 999 || r.TransferAmountIDR != 225000+int64(r.UniqueCode) {
			t.Fatalf("[PAY-01] code=%d transfer=%d", r.UniqueCode, r.TransferAmountIDR)
		}
		amounts[r.TransferAmountIDR] = true
	}
	if len(amounts) != 50 {
		t.Fatalf("[E-14][PAY-16] %d distinct nominal for 50 identical orders, want 50", len(amounts))
	}
	if f.count(`SELECT count(DISTINCT transfer_amount_idr) FROM orders WHERE status = 'AWAITING_PAYMENT'`) != 50 || f.counter("2026-12-22") != 50 {
		t.Fatal("[PAY-02] stored amounts or counter do not match")
	}
}

func TestConcurrentVoucherQuota(t *testing.T) {
	f := newStockedFx(t)
	v := f.voucher(func(fl *discount.Fields) { fl.MaxTotalUses = ptr(1) })
	outs := f.race(6, func(i int) checkout.Input {
		return f.input(withVoucher(v.Code), func(in *checkout.Input) {
			in.Email, in.Phone = fmt.Sprintf("v%d@example.com", i), fmt.Sprintf("08130000%04d", i)
		})
	})
	ok, failed := f.tally(outs)
	if len(ok) != 1 || failed[checkout.ErrVoucherInvalid] != 5 {
		t.Fatalf("[DSC-02] successes=%d failures=%v, want 1 and 5 voucher_invalid", len(ok), failed)
	}
	for _, o := range outs {
		var fail *checkout.Failure
		if errors.As(o.err, &fail) && fail.VoucherReason != discount.ReasonQuotaExhausted {
			t.Fatalf("reason = %q, want quota_exhausted", fail.VoucherReason)
		}
	}
	if f.count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID) != 1 || f.count(`SELECT count(*) FROM voucher_usages`) != 1 ||
		f.orderCount() != 1 || f.reserveRows() != 1 || f.counter("2026-12-22") != 1 {
		t.Fatalf("[DSC-05] used=%d usages=%d orders=%d reserve rows=%d counter=%d, want 1 each (losers rolled back)",
			f.count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID), f.count(`SELECT count(*) FROM voucher_usages`), f.orderCount(), f.reserveRows(), f.counter("2026-12-22"))
	}
}

func TestConcurrentCartsInOppositeProductOrder(t *testing.T) {
	f := newFx(t)
	f.roasted(f.gayo, 5000, date(2026, 12, 20))
	f.roasted(f.espresso, 5000, date(2026, 12, 20))
	ok, failed := f.tally(f.race(10, func(i int) checkout.Input {
		return f.input(func(in *checkout.Input) {
			if i%2 == 0 {
				in.Items = []checkout.Item{{VariantID: f.v100, Qty: 1}, {VariantID: f.vEsp, Qty: 1}}
			} else {
				in.Items = []checkout.Item{{VariantID: f.vEsp, Qty: 1}, {VariantID: f.v100, Qty: 1}}
			}
		})
	}))
	if len(ok) != 10 || len(failed) != 0 {
		t.Fatalf("[CHK-07] successes=%d failures=%v, want 10 (no deadlock)", len(ok), failed)
	}
}
