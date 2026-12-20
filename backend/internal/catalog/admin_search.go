package catalog

import (
	"context"
	"slices"
	"strings"

	"smallroastery/internal/dbgen"
)

const (
	defaultAdminPageSize = 20
	maxAdminPageSize     = 100
)

// AdminQuery is the back-office product list: status tab, text search, sort, and paging done in the database.
type AdminQuery struct {
	Q        string
	Status   string // all (default) | active | archived | inactive
	Sort     string // newest (default) | name
	Page     int    // 1-based; 0 means 1
	PageSize int    // 0 means 20; at most 100
}

// AdminSummary counts the whole catalog, regardless of the query. Products that are switched off are not
// counted as missing a photo or a variant: there is nothing to fix until they are switched back on.
type AdminSummary struct {
	All, Active, Archived, Inactive int
	WithoutPhoto                    int
	WithoutActiveVariant            int
}

type AdminResult struct {
	Items    []Product
	Total    int // matches across all pages
	Page     int
	PageSize int
	Summary  AdminSummary
}

func (s *Service) AdminSearch(ctx context.Context, q AdminQuery) (AdminResult, error) {
	if q.Page == 0 {
		q.Page = 1
	}
	if q.PageSize == 0 {
		q.PageSize = defaultAdminPageSize
	}
	if q.Status == "" {
		q.Status = "all"
	}
	if q.Sort == "" {
		q.Sort = "newest"
	}
	switch {
	case q.Page < 1:
		return AdminResult{}, invalid("page must be 1 or more")
	case q.PageSize < 1 || q.PageSize > maxAdminPageSize:
		return AdminResult{}, invalid("page_size must be between 1 and %d", maxAdminPageSize)
	case !slices.Contains([]string{"all", "active", "archived", "inactive"}, q.Status):
		return AdminResult{}, invalid("unknown status %q", q.Status)
	case !slices.Contains([]string{"newest", "name"}, q.Sort):
		return AdminResult{}, invalid("unknown sort %q", q.Sort)
	}
	text := strings.TrimSpace(q.Q)

	rows, err := s.q.AdminSearchProducts(ctx, dbgen.AdminSearchProductsParams{
		Status: q.Status, Q: text, Sort: q.Sort, Lim: int32(q.PageSize), Off: int32((q.Page - 1) * q.PageSize),
	})
	if err != nil {
		return AdminResult{}, err
	}
	total, err := s.q.AdminCountProducts(ctx, dbgen.AdminCountProductsParams{Status: q.Status, Q: text})
	if err != nil {
		return AdminResult{}, err
	}
	sum, err := s.q.AdminProductSummary(ctx)
	if err != nil {
		return AdminResult{}, err
	}
	items, err := s.withVariants(ctx, rows, false)
	if err != nil {
		return AdminResult{}, err
	}
	return AdminResult{
		Items: items, Total: int(total), Page: q.Page, PageSize: q.PageSize,
		Summary: AdminSummary{
			All: int(sum.AllCount), Active: int(sum.ActiveCount), Archived: int(sum.ArchivedCount), Inactive: int(sum.InactiveCount),
			WithoutPhoto: int(sum.WithoutPhoto), WithoutActiveVariant: int(sum.WithoutActiveVariant),
		},
	}, nil
}
