package catalog

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"smallroastery/internal/dbgen"
)

const (
	defaultPageSize = 12
	maxPageSize     = 48
)

// Query is a storefront search: text, filters, sort, and paging.
type Query struct {
	Filter
	Q          string
	Process    string
	RoastLevel string
	Sort       string // recommended (default) | newest | price_asc | price_desc | name
	Page       int    // 1-based; 0 means 1
	PageSize   int    // 0 means 12; at most 48
}

type Facet struct {
	Value string
	Count int
}

// Result is one page of a search plus the filter options of the whole active catalog.
type Result struct {
	Items         []PublicProduct
	Total         int // matches across all pages
	Page          int
	PageSize      int
	ProcessFacets []Facet
	RoastFacets   []Facet
}

type candidate struct {
	PublicProduct
	index int // position in the newest-first database order
	score int // text relevance, 0 when there is no text query
	price int64
	hasPr bool
}

// Search filters, sorts, and pages the public catalog. The catalog is small and availability comes
// from inventory per product, so this works on the whole active list in memory.
func (s *Service) Search(ctx context.Context, q Query) (Result, error) {
	if q.Page == 0 {
		q.Page = 1
	}
	if q.PageSize == 0 {
		q.PageSize = defaultPageSize
	}
	switch {
	case q.Page < 1:
		return Result{}, invalid("page must be 1 or more")
	case q.PageSize < 1 || q.PageSize > maxPageSize:
		return Result{}, invalid("page_size must be between 1 and %d", maxPageSize)
	}
	if q.Sort == "" {
		q.Sort = "recommended"
	}
	if !slices.Contains([]string{"recommended", "newest", "price_asc", "price_desc", "name"}, q.Sort) {
		return Result{}, invalid("unknown sort %q", q.Sort)
	}
	if q.Type != "" && !validType(q.Type) {
		return Result{}, invalid("unknown type %q", q.Type)
	}
	if q.Series != "" && !validSeries(q.Series) {
		return Result{}, invalid("unknown series %q", q.Series)
	}

	rows, err := s.q.ListProducts(ctx, dbgen.ListProductsParams{OnlyActive: true})
	if err != nil {
		return Result{}, err
	}
	ps, err := s.withVariants(ctx, rows, true)
	if err != nil {
		return Result{}, err
	}
	all := make([]candidate, 0, len(ps))
	for i, p := range ps {
		pp, err := s.present(ctx, p)
		if err != nil {
			return Result{}, err
		}
		c := candidate{PublicProduct: pp, index: i}
		for _, v := range pp.Variants {
			if !c.hasPr || v.PriceIDR < c.price {
				c.price, c.hasPr = v.PriceIDR, true
			}
		}
		all = append(all, c)
	}

	res := Result{Page: q.Page, PageSize: q.PageSize}
	res.ProcessFacets = facets(all, func(p PublicProduct) string { return p.Process })
	res.RoastFacets = facets(all, func(p PublicProduct) string { return p.RoastLevel })

	tokens := strings.Fields(strings.ToLower(q.Q))
	matched := all[:0:0]
	for _, c := range all {
		if q.Type != "" && c.Type != q.Type || q.Series != "" && c.Series != q.Series ||
			q.OnlyAvailable && !c.Available ||
			q.Process != "" && !strings.EqualFold(strings.TrimSpace(c.Process), strings.TrimSpace(q.Process)) ||
			q.RoastLevel != "" && !strings.EqualFold(strings.TrimSpace(c.RoastLevel), strings.TrimSpace(q.RoastLevel)) {
			continue
		}
		score, ok := relevance(c.PublicProduct, tokens)
		if !ok {
			continue
		}
		c.score = score
		matched = append(matched, c)
	}
	sortCandidates(matched, q.Sort, len(tokens) > 0)

	res.Total = len(matched)
	start := min((q.Page-1)*q.PageSize, len(matched))
	end := min(start+q.PageSize, len(matched))
	res.Items = make([]PublicProduct, 0, end-start)
	for _, c := range matched[start:end] {
		res.Items = append(res.Items, c.PublicProduct)
	}
	return res, nil
}

// relevance scores every word against the product (name 3, origin/process/roast 2, other text 1) and
// reports whether all words matched. With no words it matches everything with score 0.
func relevance(p PublicProduct, tokens []string) (int, bool) {
	if len(tokens) == 0 {
		return 0, true
	}
	name := strings.ToLower(p.Name)
	facts := strings.ToLower(p.Origin + " " + p.Process + " " + p.RoastLevel)
	rest := strings.ToLower(p.TastingNotes + " " + p.DescriptionText)
	total := 0
	for _, t := range tokens {
		switch {
		case strings.Contains(name, t):
			total += 3
		case strings.Contains(facts, t):
			total += 2
		case strings.Contains(rest, t):
			total++
		default:
			return 0, false
		}
	}
	return total, true
}

func sortCandidates(cs []candidate, sortBy string, hasText bool) {
	byName := func(a, b candidate) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) }
	byPrice := func(desc bool) func(a, b candidate) int {
		return func(a, b candidate) int {
			if a.hasPr != b.hasPr { // products without an active variant always go last
				if a.hasPr {
					return -1
				}
				return 1
			}
			c := cmp.Compare(a.price, b.price)
			if desc {
				c = -c
			}
			if c != 0 {
				return c
			}
			return byName(a, b)
		}
	}
	var less func(a, b candidate) int
	switch sortBy {
	case "newest":
		less = func(a, b candidate) int { return cmp.Compare(a.index, b.index) }
	case "name":
		less = byName
	case "price_asc":
		less = byPrice(false)
	case "price_desc":
		less = byPrice(true)
	default:
		less = func(a, b candidate) int {
			if hasText {
				if c := cmp.Compare(b.score, a.score); c != 0 {
					return c
				}
			}
			if c := cmp.Compare(rank(a.PublicProduct), rank(b.PublicProduct)); c != 0 {
				return c
			}
			return cmp.Compare(a.index, b.index)
		}
	}
	slices.SortStableFunc(cs, less)
}

// facets counts non-blank values case-insensitively. The spelling shown is the one that sorts first
// in byte order (so "Washed" wins over "washed"), and values are listed most common first.
func facets(cs []candidate, get func(PublicProduct) string) []Facet {
	type agg struct {
		shown string
		count int
	}
	byKey := map[string]*agg{}
	for _, c := range cs {
		v := strings.TrimSpace(get(c.PublicProduct))
		if v == "" {
			continue
		}
		k := strings.ToLower(v)
		a := byKey[k]
		if a == nil {
			a = &agg{shown: v}
			byKey[k] = a
		}
		a.count++
		if v < a.shown {
			a.shown = v
		}
	}
	out := make([]Facet, 0, len(byKey))
	for k, a := range byKey {
		_ = k
		out = append(out, Facet{Value: a.shown, Count: a.count})
	}
	slices.SortFunc(out, func(a, b Facet) int {
		if c := cmp.Compare(b.Count, a.Count); c != 0 {
			return c
		}
		return cmp.Compare(strings.ToLower(a.Value), strings.ToLower(b.Value))
	})
	return out
}
