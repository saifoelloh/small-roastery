package catalog

import (
	"context"
	"hash/fnv"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/clock"
)

// DemoStock is a stand-in for inventory in demos (DEMO_STOCK=true): about three in four products are
// sellable, each with a stable roast date 0-5 days ago. It is replaced by the real ledger in BE-21.
type DemoStock struct{ clk clock.Clock }

func NewDemoStock(clk clock.Clock) DemoStock { return DemoStock{clk: clk} }

func (d DemoStock) For(_ context.Context, id uuid.UUID) (Stock, error) {
	h := fnv.New32a()
	h.Write(id[:])
	n := h.Sum32()
	if n%4 == 0 {
		return Stock{}, nil
	}
	now := d.clk.Now().In(jakarta)
	roast := time.Date(now.Year(), now.Month(), now.Day()-int(n/4%6), 0, 0, 0, 0, jakarta)
	grams := [...]int{400, 900, 2500, 8000}[n/24%4]
	return Stock{Sellable: true, SellableG: grams, RoastDate: &roast}, nil
}
