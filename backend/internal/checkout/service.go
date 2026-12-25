package checkout

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/captcha"
	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/dbgen"
	"smallroastery/internal/discount"
	"smallroastery/internal/inventory"
	"smallroastery/internal/notify"
	"smallroastery/internal/orders"
	"smallroastery/internal/payment"
	"smallroastery/internal/pricing"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
)

const (
	notifyTimeout = 10 * time.Second
	emailLang     = "id"
)

// SettingsSource is the read side of the settings module.
type SettingsSource interface {
	Get(ctx context.Context) (settings.Snapshot, error)
}

// Notifier sends the post-commit email and admin alert (NTF-01, NTF-07).
type Notifier interface {
	SendOrderCreated(ctx context.Context, d notify.OrderEmailData) error
	AlertNewOrder(ctx context.Context, d notify.OrderEmailData) error
}

// Deps wires a Service; every field except RateCache and PublicBaseURL is required.
type Deps struct {
	Pool          *pgxpool.Pool
	Clock         clock.Clock
	Settings      SettingsSource
	Inventory     *inventory.Service
	Discount      *discount.Service
	Orders        *orders.Service
	Provider      shipping.Provider
	RateCache     shipping.RateCache
	Captcha       captcha.Verifier
	Notifier      Notifier
	PublicBaseURL string
}

type Service struct {
	d     Deps
	areas *shipping.Service
}

func New(d Deps) (*Service, error) {
	switch {
	case d.Pool == nil, d.Clock == nil, d.Settings == nil, d.Inventory == nil, d.Discount == nil, d.Orders == nil,
		d.Provider == nil, d.Captcha == nil, d.Notifier == nil:
		return nil, errors.New("checkout: missing dependency")
	}
	areas, err := shipping.NewService(shipping.Config{Provider: d.Provider, Timeout: areaLookupTimeout})
	if err != nil {
		return nil, fmt.Errorf("checkout: area search: %w", err)
	}
	return &Service{d: d, areas: areas}, nil
}

// line is one merged cart line with the data read for it.
type line struct {
	item      Item
	row       dbgen.CheckoutVariantsRow
	allocated []batchGrams // filled once the stock is reserved
}

type batchGrams struct {
	batch uuid.UUID
	grams int
}

// Create runs TRD section 6 createOrder. Rejected orders are *Failure; anything else is an internal error.
func (s *Service) Create(ctx context.Context, in Input) (Result, error) {
	n, err := validate(in)
	if err != nil {
		return Result{}, err
	}
	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("checkout: load settings: %w", err)
	}

	// Step 1: an earlier request with this key answers first, even when the store has closed since.
	if res, ok, err := s.replay(ctx, dbgen.New(s.d.Pool), n, snap); err != nil || ok {
		return res, err
	}

	// Step 2: store open, captcha, sellable variants and the shipping rate (all before any lock is taken).
	if !snap.StoreOpen {
		return Result{}, fail(ErrStoreClosed, "toko sedang tutup, pesanan belum bisa dibuat")
	}
	if err := s.d.Captcha.Verify(ctx, in.CaptchaToken, in.ClientIP); err != nil {
		if errors.Is(err, captcha.ErrInvalid) {
			return Result{}, fail(ErrCaptchaFailed, "verifikasi captcha gagal")
		}
		return Result{}, fmt.Errorf("checkout: captcha: %w", err)
	}
	lines, err := s.loadLines(ctx, dbgen.New(s.d.Pool), n.items)
	if err != nil {
		return Result{}, err
	}
	weight, err := totalWeight(lines, snap.PackagingTareG)
	if err != nil {
		return Result{}, err
	}
	rate, err := s.pickRate(ctx, snap, n, weight)
	if err != nil {
		return Result{}, err
	}
	promise, err := snap.Promise()
	if err != nil {
		return Result{}, fmt.Errorf("checkout: stored shipping promise: %w", err)
	}
	var area shipping.Area
	if !rate.IsFallback { // a fallback rate means the provider is down: do not wait on it twice
		area = s.lookupArea(ctx, n) // best effort and outside the transaction (ORD-05)
	}
	if n.in.Class == shipping.ClassInstant && !shipping.NearCity(area.City, shipping.Coord{Lat: *n.in.DestLat, Lng: *n.in.DestLng}) {
		return Result{}, invalid("titik lokasi berada di luar %s", area.City)
	}

	now := s.d.Clock.Now()
	p := plan{
		n: n, snap: snap, rate: rate, weight: weight, now: now, areaLabel: areaLabel(area),
		capDate: businessDate(now), expiresAt: now.Add(time.Duration(snap.PaymentTTLHours) * time.Hour),
		estShip: businessDate(shipping.EstShipDate(now, rate.Class, promise)),
	}
	placed, err := s.place(ctx, p)
	if err != nil {
		return Result{}, err
	}
	if placed.replay != nil {
		return *placed.replay, nil
	}

	s.notify(ctx, placed.email)
	return Result{Created: placed.created}, nil
}

// plan is everything decided before the transaction.
type plan struct {
	n         normalized
	snap      settings.Snapshot
	rate      shipping.Rate
	weight    int
	now       time.Time
	areaLabel string // "" when the lookup failed or found nothing
	capDate   time.Time
	expiresAt time.Time
	estShip   time.Time
}

type placed struct {
	created Created
	email   notify.OrderEmailData
	replay  *Result // set when a concurrent request with the same key won the race
}

// place is steps 3 to 7 in one transaction: slot, stock, voucher, price, unique code, insert, commit.
func (s *Service) place(ctx context.Context, p plan) (placed, error) {
	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		return placed{}, fmt.Errorf("checkout: begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := dbgen.New(tx)

	// Serialise requests with one Idempotency-Key, then look again: the winner has committed by now.
	if err := q.LockIdempotencyKey(ctx, p.n.in.IdempotencyKey); err != nil {
		return placed{}, fmt.Errorf("checkout: lock idempotency key: %w", err)
	}
	if res, ok, err := s.replay(ctx, q, p.n, p.snap); err != nil || ok {
		return placed{replay: &res}, err
	}

	// Step 3: daily quota slot (global lock order starts with the counter).
	if _, err := q.TakeDailySlot(ctx, dbgen.TakeDailySlotParams{CapDate: pgDate(p.capDate), Cap: int32(p.snap.DailyOrderCap)}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return placed{}, fail(ErrDailyCapFull, "kuota hari ini penuh, coba lagi besok")
		}
		return placed{}, fmt.Errorf("checkout: take daily slot: %w", err)
	}

	// Step 4: prices as of now, then lock the products and allocate FIFO.
	lines, err := s.loadLines(ctx, q, p.n.items)
	if err != nil {
		return placed{}, err
	}
	orderID := uuid.New()
	if err := s.reserve(ctx, tx, orderID, lines); err != nil {
		return placed{}, err
	}
	lp := make([]pricing.Line, len(lines))
	for i, l := range lines {
		lp[i] = pricing.Line{UnitPriceIDR: l.row.PriceIdr, Qty: l.item.Qty}
	}
	subtotal, err := pricing.Subtotal(lp)
	if err != nil {
		return placed{}, fmt.Errorf("checkout: subtotal: %w", err)
	}

	// Step 5: voucher.
	var disc int64
	var voucherID pgtype.UUID
	if p.n.voucher != "" {
		res, err := s.d.Discount.Apply(ctx, tx, discount.Input{
			Code: p.n.voucher, Subtotal: subtotal, ShippingCost: p.rate.CostIDR, Email: p.n.email, Phone: p.n.phone, Now: p.now,
		}, orderID)
		if err != nil {
			return placed{}, fmt.Errorf("checkout: apply voucher: %w", err)
		}
		if !res.Valid {
			return placed{}, &Failure{Kind: ErrVoucherInvalid, Message: "kode voucher tidak bisa dipakai", VoucherReason: res.Reason}
		}
		// PRD "aturan hitung": a discount never exceeds the subtotal (also an orders CHECK).
		disc = clampDiscount(res, subtotal)
		voucherID = pgtype.UUID{Bytes: res.VoucherID, Valid: true}
	}

	// Step 6: the buyer must have seen these amounts (CHK-15). Returning rolls the transaction back, so the quota
	// slot, stock, voucher use and the idempotency lock are released untouched.
	if e := p.n.in.Expected; e != nil && (e.SubtotalIDR != subtotal || e.DiscountIDR != disc || e.ShippingIDR != p.rate.CostIDR) {
		return placed{}, &Failure{
			Kind: ErrTotalChanged, Message: "total pesanan berubah, mohon periksa dan setujui lagi",
			Totals: &Totals{SubtotalIDR: subtotal, DiscountIDR: disc, ShippingIDR: p.rate.CostIDR},
		}
	}

	// Price, then insert with the unique code.
	b, err := pricing.ComputeBreakdown(subtotal, disc, p.rate.CostIDR, 0)
	if err != nil {
		return placed{}, fmt.Errorf("checkout: price: %w", err)
	}
	token, err := newToken()
	if err != nil {
		return placed{}, err
	}
	snapshot, err := shippingSnapshot(p)
	if err != nil {
		return placed{}, err
	}
	gen := orders.NewNumberGenerator(p.snap.OrderPrefix, s.d.Clock)
	var number string
	cfg := payment.Config{
		Primary:  payment.Range{Min: p.snap.UniqueCodeRange.Min, Max: p.snap.UniqueCodeRange.Max},
		Extended: payment.Range{Min: p.snap.UniqueCodeRange.ExtendedMin, Max: p.snap.UniqueCodeRange.ExtendedMax},
	}
	unique, err := payment.AllocateUniqueCode(ctx, tx, b.Base, cfg, func(ctx context.Context, sp pgx.Tx, code int, amount int64) error {
		transfer, err := pricing.TransferAmount(subtotal, disc, p.rate.CostIDR, int64(code))
		if err != nil {
			return fmt.Errorf("transfer amount: %w", err)
		}
		if transfer != amount {
			return fmt.Errorf("transfer amount %d differs from allocated %d", transfer, amount)
		}
		number, err = orders.InsertWithUniqueNumber(ctx, sp, gen, func(ctx context.Context, sp pgx.Tx, number string) error {
			params, err := orderParams(p, orderID, number, token, snapshot, subtotal, disc, code, transfer, voucherID)
			if err != nil {
				return err
			}
			_, err = dbgen.New(sp).CreateCheckoutOrder(ctx, params)
			return err
		})
		return err
	})
	if err != nil {
		if errors.Is(err, payment.ErrExhausted) {
			return placed{}, fail(ErrUniqueCodeExhausted, "kode unik pembayaran habis, coba lagi sebentar lagi")
		}
		return placed{}, fmt.Errorf("checkout: insert order: %w", err)
	}

	itemLines, err := s.insertItems(ctx, q, orderID, lines)
	if err != nil {
		return placed{}, err
	}
	if err := s.d.Orders.RecordCreated(ctx, tx, orderID); err != nil {
		return placed{}, fmt.Errorf("checkout: %w", err)
	}

	// Step 7: commit; notifications follow outside the transaction.
	if err := tx.Commit(ctx); err != nil {
		return placed{}, fmt.Errorf("checkout: commit: %w", err)
	}
	created := Created{
		OrderID: orderID, TrackingToken: token, OrderNumber: number, Status: orders.AwaitingPayment,
		SubtotalIDR: subtotal, DiscountIDR: disc, ShippingCostIDR: p.rate.CostIDR, UniqueCode: unique.Code,
		TransferAmountIDR: unique.Amount, BankAccounts: p.snap.BankAccounts, ExpiresAt: p.expiresAt, EstShipDate: p.estShip,
	}
	return placed{created: created, email: s.emailData(p, created, itemLines)}, nil
}

// replay returns the order stored under the request's key. A different request body under the same key is a
// conflict.
func (s *Service) replay(ctx context.Context, q *dbgen.Queries, n normalized, snap settings.Snapshot) (Result, bool, error) {
	row, err := q.GetOrderByIdempotencyKey(ctx, n.in.IdempotencyKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, false, nil
	}
	if err != nil {
		return Result{}, false, fmt.Errorf("checkout: look up idempotency key: %w", err)
	}
	if row.RequestHash != n.hash {
		return Result{}, false, fail(ErrIdempotencyConflict, "Idempotency-Key ini sudah dipakai untuk pesanan lain")
	}
	return Result{Replayed: true, Created: Created{
		OrderID: row.ID, TrackingToken: row.TrackingToken, OrderNumber: row.OrderNumber, Status: orders.Status(row.Status),
		SubtotalIDR: row.SubtotalIdr, DiscountIDR: row.DiscountIdr, ShippingCostIDR: row.ShippingCostIdr, UniqueCode: int(row.UniqueCode),
		TransferAmountIDR: row.TransferAmountIdr, BankAccounts: snap.BankAccounts, ExpiresAt: row.ExpiresAt.UTC(), EstShipDate: row.EstShipDate.Time,
	}}, true, nil
}

// DailyCapFull reports whether today's quota (Jakarta date) is used up, for the storefront banner (CAP-03).
func (s *Service) DailyCapFull(ctx context.Context) (bool, error) {
	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return false, fmt.Errorf("checkout: load settings: %w", err)
	}
	n, err := dbgen.New(s.d.Pool).DailyCount(ctx, pgDate(businessDate(s.d.Clock.Now())))
	if err != nil {
		return false, fmt.Errorf("checkout: daily count: %w", err)
	}
	return int(n) >= snap.DailyOrderCap, nil
}

// loadLines reads the variants of the cart and rejects any that cannot be bought (CAT-05, CAT-07).
func (s *Service) loadLines(ctx context.Context, q *dbgen.Queries, items []Item) ([]line, error) {
	ids := make([]uuid.UUID, len(items))
	for i, it := range items {
		ids[i] = it.VariantID
	}
	rows, err := q.CheckoutVariants(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("checkout: load variants: %w", err)
	}
	byID := make(map[uuid.UUID]dbgen.CheckoutVariantsRow, len(rows))
	for _, r := range rows {
		byID[r.VariantID] = r
	}
	lines := make([]line, len(items))
	for i, it := range items {
		r, ok := byID[it.VariantID]
		if !ok || !r.VariantActive || !r.ProductActive || r.IsArchived {
			return nil, fail(ErrValidation, fmt.Sprintf("varian %s tidak tersedia", it.VariantID))
		}
		lines[i] = line{item: it, row: r}
	}
	return lines, nil
}

func totalWeight(lines []line, tare int) (int, error) {
	grams := make([]int64, len(lines))
	for i, l := range lines {
		grams[i] = int64(l.row.WeightG) * int64(l.item.Qty)
	}
	w, err := pricing.TotalWeight(grams, int64(tare))
	if err != nil {
		return 0, fmt.Errorf("checkout: weight: %w", err)
	}
	return int(w), nil
}

// reserve holds the grams for the whole cart (all or nothing) and remembers which batches fed each line.
func (s *Service) reserve(ctx context.Context, tx pgx.Tx, orderID uuid.UUID, lines []line) error {
	grams := map[uuid.UUID]int{}
	var productOrder []uuid.UUID
	for _, l := range lines {
		if _, seen := grams[l.row.ProductID]; !seen {
			productOrder = append(productOrder, l.row.ProductID)
		}
		grams[l.row.ProductID] += int(l.row.WeightG) * l.item.Qty
	}
	needs := make([]inventory.Need, len(productOrder))
	for i, pid := range productOrder {
		needs[i] = inventory.Need{ProductID: pid, Grams: grams[pid]}
	}
	allocs, err := s.d.Inventory.Reserve(ctx, tx, orderID, needs)
	var short *inventory.InsufficientError
	if errors.As(err, &short) {
		return outOfStock(lines, short)
	}
	if err != nil {
		return fmt.Errorf("checkout: reserve stock: %w", err)
	}

	// Hand the product level FIFO allocation out to the lines of that product, in cart order.
	queue := map[uuid.UUID][]batchGrams{}
	for _, a := range allocs {
		queue[a.ProductID] = append(queue[a.ProductID], batchGrams{a.BatchID, a.Grams})
	}
	for i := range lines {
		need := int(lines[i].row.WeightG) * lines[i].item.Qty
		q := queue[lines[i].row.ProductID]
		for need > 0 {
			if len(q) == 0 {
				return errors.New("checkout: allocation is shorter than the reservation")
			}
			take := min(need, q[0].grams)
			lines[i].allocated = append(lines[i].allocated, batchGrams{q[0].batch, take})
			need -= take
			if q[0].grams -= take; q[0].grams == 0 {
				q = q[1:]
			}
		}
		queue[lines[i].row.ProductID] = q
	}
	return nil
}

func outOfStock(lines []line, e *inventory.InsufficientError) error {
	byProduct := map[uuid.UUID]inventory.Shortage{}
	for _, sh := range e.Shortages {
		byProduct[sh.ProductID] = sh
	}
	f := &Failure{Kind: ErrOutOfStock, Message: "stok tidak mencukupi"}
	for _, l := range lines {
		sh, ok := byProduct[l.row.ProductID]
		if !ok {
			continue
		}
		f.Shortages = append(f.Shortages, Shortage{
			ProductID: l.row.ProductID, VariantID: l.item.VariantID, ProductName: l.row.ProductName, WeightG: int(l.row.WeightG),
			// Capped like available_g (CAT-14): an oversized order must not reveal the exact stock.
			RequestedQty: l.item.Qty, AvailableQty: min(sh.AvailableG, catalog.MaxPublicStockG) / int(l.row.WeightG),
		})
	}
	return f
}

// insertItems writes order_items and their allocations and returns the lines for the email.
func (s *Service) insertItems(ctx context.Context, q *dbgen.Queries, orderID uuid.UUID, lines []line) ([]notify.ItemLine, error) {
	out := make([]notify.ItemLine, len(lines))
	for i, l := range lines {
		lineTotal := l.row.PriceIdr * int64(l.item.Qty)
		itemID, err := q.InsertOrderItem(ctx, dbgen.InsertOrderItemParams{
			OrderID: orderID, VariantID: l.item.VariantID, NameSnapshot: l.row.ProductName, WeightGSnapshot: l.row.WeightG,
			UnitPriceIdr: l.row.PriceIdr, Quantity: int32(l.item.Qty), LineTotalIdr: lineTotal,
		})
		if err != nil {
			return nil, fmt.Errorf("checkout: insert item: %w", err)
		}
		for _, a := range l.allocated {
			if err := q.InsertOrderAllocation(ctx, dbgen.InsertOrderAllocationParams{OrderItemID: itemID, BatchID: a.batch, Grams: int32(a.grams)}); err != nil {
				return nil, fmt.Errorf("checkout: insert allocation: %w", err)
			}
		}
		out[i] = notify.ItemLine{Name: l.row.ProductName, Qty: l.item.Qty, WeightG: int(l.row.WeightG), UnitPrice: l.row.PriceIdr, LineTotal: lineTotal}
	}
	return out, nil
}

func (s *Service) emailData(p plan, c Created, items []notify.ItemLine) notify.OrderEmailData {
	d := notify.OrderEmailData{
		OrderNumber: c.OrderNumber, CustomerName: p.n.in.CustomerName, Email: p.n.email, Lang: emailLang, Items: items,
		Subtotal: c.SubtotalIDR, Discount: c.DiscountIDR, Shipping: c.ShippingCostIDR, UniqueCode: int64(c.UniqueCode),
		TransferAmount: c.TransferAmountIDR, ExpiresAt: c.ExpiresAt, ShipAddress: p.n.in.Address, PirtNumber: p.snap.PirtNumber,
	}
	if len(p.snap.BankAccounts) > 0 {
		b := p.snap.BankAccounts[0]
		d.Bank = notify.BankAccount{Bank: b.Bank, Number: b.AccountNumber, Holder: b.AccountName}
	}
	if base := strings.TrimRight(s.d.PublicBaseURL, "/"); base != "" {
		d.TrackingURL = base + "/" + emailLang + "/order/" + c.TrackingToken
	}
	return d
}

// notify sends the email and admin alert after commit; a failure is logged (without personal data) and ignored (NTF-05).
func (s *Service) notify(ctx context.Context, d notify.OrderEmailData) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), notifyTimeout)
	defer cancel()
	if err := s.d.Notifier.SendOrderCreated(ctx, d); err != nil {
		slog.WarnContext(ctx, "order email failed", "order", d.OrderNumber)
	}
	if err := s.d.Notifier.AlertNewOrder(ctx, d); err != nil {
		slog.WarnContext(ctx, "order alert failed", "order", d.OrderNumber)
	}
}
