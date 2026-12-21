package catalog

import (
	"context"

	"github.com/google/uuid"
)

// SellableVariant returns a variant that can go in a cart: the variant and its product are active
// and the product is not archived (CAT-07). Anything else is ErrNotFound. Stock is not checked.
func (s *Service) SellableVariant(ctx context.Context, id uuid.UUID) (Variant, error) {
	v, err := s.q.GetVariant(ctx, id)
	if err != nil {
		return Variant{}, mapErr(err)
	}
	p, err := s.q.GetProduct(ctx, v.ProductID)
	if err != nil {
		return Variant{}, mapErr(err)
	}
	if !v.IsActive || !p.IsActive || p.IsArchived {
		return Variant{}, ErrNotFound
	}
	return variantFrom(v), nil
}
