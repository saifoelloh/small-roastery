package httpserver

import (
	"context"
	"errors"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"smallroastery/internal/api"
	"smallroastery/internal/catalog"
)

// catalogErr maps catalog errors to API errors.
func catalogErr(err error) error {
	switch {
	case errors.Is(err, catalog.ErrInvalid):
		return &apiError{http.StatusBadRequest, "validation", err.Error()}
	case errors.Is(err, catalog.ErrNotFound):
		return &apiError{http.StatusNotFound, "not_found", "not found"}
	case errors.Is(err, catalog.ErrConflict):
		return &apiError{http.StatusConflict, "conflict", "slug, SKU, or weight already exists"}
	}
	return err
}

func (s *server) AdminListProducts(ctx context.Context, req api.AdminListProductsRequestObject) (api.AdminListProductsResponseObject, error) {
	p := req.Params
	q := catalog.AdminQuery{Q: orDefault(p.Q, "")}
	if len(q.Q) > 100 {
		return nil, &apiError{http.StatusBadRequest, "validation", "q must be at most 100 characters"}
	}
	if p.Status != nil {
		q.Status = string(*p.Status)
	}
	if p.Sort != nil {
		q.Sort = string(*p.Sort)
	}
	// An explicit 0 must not silently fall back to the default, so pass it through to validation.
	if p.Page != nil {
		if q.Page = *p.Page; q.Page == 0 {
			q.Page = -1
		}
	}
	if p.PageSize != nil {
		if q.PageSize = *p.PageSize; q.PageSize == 0 {
			q.PageSize = -1
		}
	}
	res, err := s.deps.Catalog.AdminSearch(ctx, q)
	if err != nil {
		return nil, catalogErr(err)
	}
	items := make([]api.AdminProduct, len(res.Items))
	for i, p := range res.Items {
		items[i] = adminProduct(p)
	}
	sum := res.Summary
	return api.AdminListProducts200JSONResponse{
		Items: items, Total: res.Total, Page: res.Page, PageSize: res.PageSize,
		Summary: api.AdminSummary{
			All: sum.All, Active: sum.Active, Archived: sum.Archived, Inactive: sum.Inactive,
			WithoutPhoto: sum.WithoutPhoto, WithoutActiveVariant: sum.WithoutActiveVariant,
		},
	}, nil
}

func (s *server) AdminCreateProduct(ctx context.Context, req api.AdminCreateProductRequestObject) (api.AdminCreateProductResponseObject, error) {
	b := req.Body
	vs := make([]catalog.VariantInput, len(b.Variants))
	for i, v := range b.Variants {
		vs[i] = catalog.VariantInput{WeightG: v.WeightG, PriceIDR: v.PriceIdr}
	}
	p, err := s.deps.Catalog.CreateProduct(ctx, fieldsFromAPI(api.ProductFields{
		BrewRecipe: b.BrewRecipe, Description: b.Description, ImagePaths: b.ImagePaths, IsActive: b.IsActive,
		IsArchived: b.IsArchived, Name: b.Name, Origin: b.Origin, Process: b.Process, RestDaysHint: b.RestDaysHint,
		RoastLevel: b.RoastLevel, Series: b.Series, Slug: b.Slug, TastingNotes: b.TastingNotes, Type: b.Type,
	}), vs)
	if err != nil {
		return nil, catalogErr(err)
	}
	return api.AdminCreateProduct201JSONResponse(adminProduct(p)), nil
}

func (s *server) AdminGetProduct(ctx context.Context, req api.AdminGetProductRequestObject) (api.AdminGetProductResponseObject, error) {
	p, err := s.deps.Catalog.GetProduct(ctx, req.Id)
	if err != nil {
		return nil, catalogErr(err)
	}
	return api.AdminGetProduct200JSONResponse(adminProduct(p)), nil
}

func (s *server) AdminUpdateProduct(ctx context.Context, req api.AdminUpdateProductRequestObject) (api.AdminUpdateProductResponseObject, error) {
	p, err := s.deps.Catalog.UpdateProduct(ctx, req.Id, fieldsFromAPI(*req.Body))
	if err != nil {
		return nil, catalogErr(err)
	}
	return api.AdminUpdateProduct200JSONResponse(adminProduct(p)), nil
}

func (s *server) AdminCreateVariant(ctx context.Context, req api.AdminCreateVariantRequestObject) (api.AdminCreateVariantResponseObject, error) {
	v, err := s.deps.Catalog.AddVariant(ctx, req.Id, catalog.VariantInput{WeightG: req.Body.WeightG, PriceIDR: req.Body.PriceIdr})
	if err != nil {
		return nil, catalogErr(err)
	}
	return api.AdminCreateVariant201JSONResponse(variantToAPI(v)), nil
}

func (s *server) AdminUpdateVariant(ctx context.Context, req api.AdminUpdateVariantRequestObject) (api.AdminUpdateVariantResponseObject, error) {
	v, err := s.deps.Catalog.UpdateVariant(ctx, req.Id, catalog.VariantUpdate{PriceIDR: req.Body.PriceIdr, IsActive: req.Body.IsActive})
	if err != nil {
		return nil, catalogErr(err)
	}
	return api.AdminUpdateVariant200JSONResponse(variantToAPI(v)), nil
}

func (s *server) ListProducts(ctx context.Context, req api.ListProductsRequestObject) (api.ListProductsResponseObject, error) {
	p := req.Params
	var q catalog.Query
	q.Q = orDefault(p.Q, "")
	if len(q.Q) > 100 {
		return nil, &apiError{http.StatusBadRequest, "validation", "q must be at most 100 characters"}
	}
	if p.Type != nil {
		q.Type = string(*p.Type)
	}
	if p.Series != nil {
		q.Series = string(*p.Series)
	}
	q.Process, q.RoastLevel = orDefault(p.Process, ""), orDefault(p.RoastLevel, "")
	q.OnlyAvailable = orDefault(p.Available, false)
	if p.Sort != nil {
		q.Sort = string(*p.Sort)
	}
	// An explicit 0 must not silently fall back to the default, so pass it through to validation.
	if p.Page != nil {
		q.Page = *p.Page
		if q.Page == 0 {
			q.Page = -1
		}
	}
	if p.PageSize != nil {
		q.PageSize = *p.PageSize
		if q.PageSize == 0 {
			q.PageSize = -1
		}
	}
	res, err := s.deps.Catalog.Search(ctx, q)
	if err != nil {
		return nil, catalogErr(err)
	}
	items := make([]api.PublicProduct, len(res.Items))
	for i, it := range res.Items {
		items[i] = publicProduct(it)
	}
	return api.ListProducts200JSONResponse{
		Items: items, Total: res.Total, Page: res.Page, PageSize: res.PageSize,
		Facets: api.Facets{Process: facetValues(res.ProcessFacets), RoastLevel: facetValues(res.RoastFacets)},
	}, nil
}

func facetValues(fs []catalog.Facet) []api.FacetValue {
	out := make([]api.FacetValue, len(fs))
	for i, f := range fs {
		out[i] = api.FacetValue{Value: f.Value, Count: f.Count}
	}
	return out
}

func (s *server) GetProduct(ctx context.Context, req api.GetProductRequestObject) (api.GetProductResponseObject, error) {
	p, err := s.deps.Catalog.PublicGet(ctx, req.Slug)
	if err != nil {
		return nil, catalogErr(err)
	}
	return api.GetProduct200JSONResponse(publicProduct(p)), nil
}

func orDefault[T any](p *T, def T) T {
	if p == nil {
		return def
	}
	return *p
}

// fieldsFromAPI treats the body as a full replacement: omitted flags fall back to active and not archived.
func fieldsFromAPI(b api.ProductFields) catalog.Fields {
	return catalog.Fields{
		Slug: b.Slug, Name: b.Name, Description: orDefault(b.Description, ""), Type: string(b.Type), Series: string(b.Series),
		Origin: orDefault(b.Origin, ""), Process: orDefault(b.Process, ""), RoastLevel: orDefault(b.RoastLevel, ""),
		TastingNotes: orDefault(b.TastingNotes, ""), BrewRecipe: orDefault(b.BrewRecipe, ""), RestDaysHint: b.RestDaysHint,
		ImagePaths: orDefault(b.ImagePaths, nil), IsArchived: orDefault(b.IsArchived, false), IsActive: orDefault(b.IsActive, true),
	}
}

func variantToAPI(v catalog.Variant) api.Variant {
	return api.Variant{Id: v.ID, Sku: v.SKU, WeightG: v.WeightG, PriceIdr: v.PriceIDR, IsActive: v.IsActive}
}

func adminProduct(p catalog.Product) api.AdminProduct {
	vs := make([]api.Variant, len(p.Variants))
	for i, v := range p.Variants {
		vs[i] = variantToAPI(v)
	}
	images := p.ImagePaths
	if images == nil {
		images = []string{}
	}
	return api.AdminProduct{
		Id: p.ID, Slug: p.Slug, Name: p.Name, Description: &p.Description, Type: api.ProductType(p.Type),
		Series: api.ProductSeries(p.Series), Origin: &p.Origin, Process: &p.Process, RoastLevel: &p.RoastLevel,
		TastingNotes: &p.TastingNotes, BrewRecipe: &p.BrewRecipe, RestDaysHint: p.RestDaysHint, ImagePaths: &images,
		IsArchived: &p.IsArchived, IsActive: &p.IsActive, Variants: vs,
	}
}

func publicProduct(p catalog.PublicProduct) api.PublicProduct {
	a := adminProduct(p.Product)
	out := api.PublicProduct{
		Id: a.Id, Slug: a.Slug, Name: a.Name, Description: a.Description, Type: a.Type, Series: a.Series,
		Origin: a.Origin, Process: a.Process, RoastLevel: a.RoastLevel, TastingNotes: a.TastingNotes,
		BrewRecipe: a.BrewRecipe, RestDaysHint: a.RestDaysHint, ImagePaths: a.ImagePaths,
		IsArchived: a.IsArchived, IsActive: a.IsActive, Variants: a.Variants,
		Available: p.Available, RoastedDaysAgo: p.RoastedDaysAgo,
		DescriptionHtml: p.DescriptionHTML, DescriptionText: p.DescriptionText,
	}
	if p.RoastDate != nil {
		out.RoastDate = &openapi_types.Date{Time: *p.RoastDate}
	}
	return out
}
