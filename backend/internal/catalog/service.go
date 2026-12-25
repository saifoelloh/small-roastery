package catalog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
	"smallroastery/internal/dbgen"
	"smallroastery/internal/markdown"
)

type Service struct {
	pool  *pgxpool.Pool
	q     *dbgen.Queries
	clk   clock.Clock
	stock Availability
}

func NewService(pool *pgxpool.Pool, clk clock.Clock, stock Availability) *Service {
	return &Service{pool: pool, q: dbgen.New(pool), clk: clk, stock: stock}
}

func sku(slug string, weightG int) string { return fmt.Sprintf("%s-%dg", slug, weightG) }

// mapErr converts database errors the API cares about.
func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return fmt.Errorf("%w: %s", ErrConflict, pgErr.ConstraintName)
	}
	return err
}

func (s *Service) CreateProduct(ctx context.Context, f Fields, vs []VariantInput) (Product, error) {
	f = f.normalized()
	if err := f.validate(); err != nil {
		return Product{}, err
	}
	if len(vs) == 0 {
		return Product{}, invalid("at least one variant is required")
	}
	seen := map[int]bool{}
	for _, v := range vs {
		if err := v.validate(); err != nil {
			return Product{}, err
		}
		if seen[v.WeightG] {
			return Product{}, invalid("duplicate weight %dg", v.WeightG)
		}
		seen[v.WeightG] = true
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Product{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := s.q.WithTx(tx)

	row, err := q.CreateProduct(ctx, createParams(f, s.clk.Now()))
	if err != nil {
		return Product{}, mapErr(err)
	}
	p := Product{ID: row.ID, Fields: fieldsFrom(row)}
	for _, v := range vs {
		vr, err := q.CreateVariant(ctx, dbgen.CreateVariantParams{ProductID: row.ID, Sku: sku(f.Slug, v.WeightG), WeightG: int32(v.WeightG), PriceIdr: v.PriceIDR})
		if err != nil {
			return Product{}, mapErr(err)
		}
		p.Variants = append(p.Variants, variantFrom(vr))
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, err
	}
	sortVariants(p.Variants)
	return p, nil
}

func (s *Service) UpdateProduct(ctx context.Context, id uuid.UUID, f Fields) (Product, error) {
	f = f.normalized()
	if err := f.validate(); err != nil {
		return Product{}, err
	}
	p := dbgen.UpdateProductParams{ID: id}
	c := createParams(f, s.clk.Now())
	p.Slug, p.Name, p.Description, p.Type, p.Series = c.Slug, c.Name, c.Description, c.Type, c.Series
	p.Origin, p.Process, p.TastingNotes, p.BrewRecipe = c.Origin, c.Process, c.TastingNotes, c.BrewRecipe
	p.RestDaysHint, p.ImagePaths, p.IsArchived, p.IsActive, p.UpdatedAt = c.RestDaysHint, c.ImagePaths, c.IsArchived, c.IsActive, c.CreatedAt
	if _, err := s.q.UpdateProduct(ctx, p); err != nil {
		return Product{}, mapErr(err)
	}
	return s.GetProduct(ctx, id)
}

func (s *Service) GetProduct(ctx context.Context, id uuid.UUID) (Product, error) {
	row, err := s.q.GetProduct(ctx, id)
	if err != nil {
		return Product{}, mapErr(err)
	}
	ps, err := s.withVariants(ctx, []dbgen.Product{row}, false)
	if err != nil {
		return Product{}, err
	}
	return ps[0], nil
}

func (s *Service) AdminList(ctx context.Context) ([]Product, error) {
	rows, err := s.q.ListProducts(ctx, dbgen.ListProductsParams{})
	if err != nil {
		return nil, err
	}
	return s.withVariants(ctx, rows, false)
}

func (s *Service) AddVariant(ctx context.Context, productID uuid.UUID, v VariantInput) (Variant, error) {
	if err := v.validate(); err != nil {
		return Variant{}, err
	}
	p, err := s.q.GetProduct(ctx, productID)
	if err != nil {
		return Variant{}, mapErr(err)
	}
	row, err := s.q.CreateVariant(ctx, dbgen.CreateVariantParams{ProductID: productID, Sku: sku(p.Slug, v.WeightG), WeightG: int32(v.WeightG), PriceIdr: v.PriceIDR})
	if err != nil {
		return Variant{}, mapErr(err)
	}
	return variantFrom(row), nil
}

func (s *Service) UpdateVariant(ctx context.Context, id uuid.UUID, u VariantUpdate) (Variant, error) {
	if u.PriceIDR != nil && (*u.PriceIDR < 1 || *u.PriceIDR > maxPriceIDR) {
		return Variant{}, invalid("price_idr must be between 1 and %d", int64(maxPriceIDR))
	}
	row, err := s.q.UpdateVariant(ctx, dbgen.UpdateVariantParams{ID: id, PriceIdr: u.PriceIDR, IsActive: u.IsActive})
	if err != nil {
		return Variant{}, mapErr(err)
	}
	return variantFrom(row), nil
}

// PublicList returns active products (archived ones included, flagged) with availability.
func (s *Service) PublicList(ctx context.Context, f Filter) ([]PublicProduct, error) {
	params := dbgen.ListProductsParams{OnlyActive: true}
	if f.Type != "" {
		if !validType(f.Type) {
			return nil, invalid("unknown type %q", f.Type)
		}
		params.Type = &f.Type
	}
	if f.Series != "" {
		if !validSeries(f.Series) {
			return nil, invalid("unknown series %q", f.Series)
		}
		params.Series = &f.Series
	}
	rows, err := s.q.ListProducts(ctx, params)
	if err != nil {
		return nil, err
	}
	ps, err := s.withVariants(ctx, rows, true)
	if err != nil {
		return nil, err
	}
	out := make([]PublicProduct, 0, len(ps))
	stocks, err := s.stocks(ctx, ps)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		pp, err := present(p, stocks[p.ID])
		if err != nil {
			return nil, err
		}
		if f.OnlyAvailable && !pp.Available {
			continue
		}
		out = append(out, pp)
	}
	slices.SortStableFunc(out, func(a, b PublicProduct) int { return cmp.Compare(rank(a), rank(b)) })
	return out, nil
}

// rank orders the storefront: buyable first, then sold out, then archived (the query already sorts newest first).
func rank(p PublicProduct) int {
	switch {
	case p.IsArchived:
		return 2
	case !p.Available:
		return 1
	}
	return 0
}

func (s *Service) PublicGet(ctx context.Context, slug string) (PublicProduct, error) {
	row, err := s.q.GetProductBySlug(ctx, slug)
	if err != nil {
		return PublicProduct{}, mapErr(err)
	}
	if !row.IsActive {
		return PublicProduct{}, ErrNotFound
	}
	ps, err := s.withVariants(ctx, []dbgen.Product{row}, true)
	if err != nil {
		return PublicProduct{}, err
	}
	stocks, err := s.stocks(ctx, ps)
	if err != nil {
		return PublicProduct{}, err
	}
	return present(ps[0], stocks[ps[0].ID])
}

// stocks asks inventory once for all products (no query per product).
func (s *Service) stocks(ctx context.Context, ps []Product) (map[uuid.UUID]Stock, error) {
	ids := make([]uuid.UUID, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	if b, ok := s.stock.(BatchAvailability); ok {
		m, err := b.ForProducts(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("availability: %w", err)
		}
		return m, nil
	}
	m := make(map[uuid.UUID]Stock, len(ids))
	for _, id := range ids {
		st, err := s.stock.For(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("availability of %s: %w", id, err)
		}
		m[id] = st
	}
	return m, nil
}

// present adds what the public may know about stock (CAT-14): per size whether the real stock covers it, and the
// sellable grams capped at MaxPublicStockG.
func present(p Product, st Stock) (PublicProduct, error) {
	html, err := markdown.Render(p.Description)
	if err != nil {
		return PublicProduct{}, fmt.Errorf("render description of %s: %w", p.Slug, err)
	}
	anySize := false
	for i := range p.Variants {
		p.Variants[i].InStock = st.SellableG >= p.Variants[i].WeightG
		anySize = anySize || p.Variants[i].InStock
	}
	return PublicProduct{
		Product: p, Available: p.IsActive && !p.IsArchived && anySize, AvailableG: min(st.SellableG, MaxPublicStockG),
		DescriptionHTML: html, DescriptionText: markdown.PlainText(p.Description),
	}, nil
}

var jakarta = mustLocation("Asia/Jakarta")

func mustLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err) // tzdata is embedded, so this cannot happen at runtime
	}
	return loc
}

func (s *Service) withVariants(ctx context.Context, rows []dbgen.Product, onlyActive bool) ([]Product, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	vrows, err := s.q.ListVariantsByProducts(ctx, ids)
	if err != nil {
		return nil, err
	}
	byProduct := map[uuid.UUID][]Variant{}
	for _, v := range vrows {
		if onlyActive && !v.IsActive {
			continue
		}
		byProduct[v.ProductID] = append(byProduct[v.ProductID], variantFrom(v))
	}
	out := make([]Product, len(rows))
	for i, r := range rows {
		out[i] = Product{ID: r.ID, Fields: fieldsFrom(r), Variants: byProduct[r.ID]}
	}
	return out, nil
}

func sortVariants(vs []Variant) {
	slices.SortFunc(vs, func(a, b Variant) int { return cmp.Compare(a.WeightG, b.WeightG) })
}

func createParams(f Fields, now time.Time) dbgen.CreateProductParams {
	var hint *int32
	if f.RestDaysHint != nil {
		h := int32(*f.RestDaysHint)
		hint = &h
	}
	images := f.ImagePaths
	if images == nil {
		images = []string{}
	}
	return dbgen.CreateProductParams{
		Slug: f.Slug, Name: f.Name, Description: f.Description, Type: f.Type, Series: f.Series,
		Origin: f.Origin, Process: f.Process, TastingNotes: f.TastingNotes,
		BrewRecipe: f.BrewRecipe, RestDaysHint: hint, ImagePaths: images,
		IsArchived: f.IsArchived, IsActive: f.IsActive, CreatedAt: now,
	}
}

func fieldsFrom(r dbgen.Product) Fields {
	f := Fields{
		Slug: r.Slug, Name: r.Name, Description: r.Description, Type: r.Type, Series: r.Series,
		Origin: r.Origin, Process: r.Process, TastingNotes: r.TastingNotes,
		BrewRecipe: r.BrewRecipe, ImagePaths: r.ImagePaths, IsArchived: r.IsArchived, IsActive: r.IsActive,
	}
	if r.RestDaysHint != nil {
		h := int(*r.RestDaysHint)
		f.RestDaysHint = &h
	}
	return f
}

func variantFrom(r dbgen.ProductVariant) Variant {
	return Variant{ID: r.ID, SKU: r.Sku, WeightG: int(r.WeightG), PriceIDR: r.PriceIdr, IsActive: r.IsActive}
}
