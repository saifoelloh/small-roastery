package catalog_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
)

func TestDemoStock(t *testing.T) {
	now := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	d := catalog.NewDemoStock(clock.NewFake(now))
	ctx := context.Background()

	t.Run("is deterministic per product", func(t *testing.T) {
		id := uuid.New()
		a, _ := d.For(ctx, id)
		b, _ := d.For(ctx, id)
		if a.Sellable != b.Sellable || (a.RoastDate == nil) != (b.RoastDate == nil) || (a.Sellable && !a.RoastDate.Equal(*b.RoastDate)) {
			t.Fatalf("%+v vs %+v", a, b)
		}
	})

	t.Run("mixes sellable and sold-out products, so every filter has something to show", func(t *testing.T) {
		sellable := 0
		for range 200 {
			s, _ := d.For(ctx, uuid.New())
			if s.Sellable {
				sellable++
			}
		}
		if sellable < 100 || sellable > 190 {
			t.Fatalf("%d of 200 sellable, want a clear mix", sellable)
		}
	})

	t.Run("a sellable product has a roast date between 0 and 5 days ago, never in the future; sold out has none", func(t *testing.T) {
		today := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
		for range 200 {
			s, _ := d.For(ctx, uuid.New())
			if !s.Sellable {
				if s.RoastDate != nil {
					t.Fatal("sold out product has a roast date")
				}
				continue
			}
			days := int(today.Sub(time.Date(s.RoastDate.Year(), s.RoastDate.Month(), s.RoastDate.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
			if days < 0 || days > 5 {
				t.Fatalf("roast date %v is %d days ago", s.RoastDate, days)
			}
		}
	})
}
