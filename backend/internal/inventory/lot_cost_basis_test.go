package inventory_test

import (
	"encoding/json"
	"testing"

	"smallroastery/internal/inventory"
)

func TestRestockSameGreenAtHigherPriceIsSeparateLot(t *testing.T) { // CR-02
	f := newFx(t)
	in := inventory.LotInput{Supplier: "Gayo Farm", WeightG: 1000, PricePerKgIDR: 150000, ReceivedAt: today}
	old, err := f.svc.CreateLot(f.ctx, actor, in)
	if err != nil {
		t.Fatal(err)
	}
	in.PricePerKgIDR = 180000
	fresh, err := f.svc.CreateLot(f.ctx, actor, in)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.ID == old.ID || old.PricePerKgIDR != 150000 || fresh.PricePerKgIDR != 180000 {
		t.Fatalf("[INV-01] restock merged into the old lot: old %+v fresh %+v", old, fresh)
	}
	p := f.product("FILTER")
	f.plan(fresh.ID, p, 400)
	got, err := f.svc.GetLot(f.ctx, old.ID)
	if err != nil || got.CommittedG != 0 || got.PricePerKgIDR != 150000 {
		t.Fatalf("[INV-15] a batch of the new lot touched the old lot: %+v %v", got, err)
	}
	if got, _ = f.svc.GetLot(f.ctx, fresh.ID); got.CommittedG != 400 || got.RemainingG != 600 {
		t.Fatalf("[INV-15] new lot committed: %+v", got)
	}
}

func TestGreenWriteOffViaLotWeightKeepsAuditTrail(t *testing.T) { // CR-01
	f := newFx(t)
	lot := f.lot(1000)
	f.plan(lot.ID, f.product("FILTER"), 600)
	in := inventory.LotInput{Supplier: lot.Supplier, WeightG: 800, PricePerKgIDR: lot.PricePerKgIDR, ReceivedAt: today, Note: "200 g moldy"}
	if _, err := f.svc.UpdateLot(f.ctx, actor, lot.ID, in); err != nil {
		t.Fatal(err)
	}
	var action string
	var before, after []byte
	err := f.pool.QueryRow(f.ctx, `SELECT action, before, after FROM audit_logs WHERE entity = 'green_lot' AND action = 'inventory.lot.update' AND entity_id = $1`, lot.ID.String()).Scan(&action, &before, &after)
	if err != nil {
		t.Fatalf("[ADM-06] no audit row for the lot update: %v", err)
	}
	var b, a struct {
		WeightG int    `json:"WeightG"`
		Note    string `json:"Note"`
	}
	if json.Unmarshal(before, &b) != nil || json.Unmarshal(after, &a) != nil || b.WeightG != 1000 || a.WeightG != 800 || a.Note != "200 g moldy" {
		t.Fatalf("[ADM-06] audit before/after: %s -> %s", before, after)
	}
}
