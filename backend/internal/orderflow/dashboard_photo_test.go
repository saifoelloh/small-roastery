package orderflow_test

import (
	"testing"

	"smallroastery/internal/orderflow/orderflowtest"
)

func TestDashboardProductsWithoutPhoto(t *testing.T) { // CR-14
	e := orderflowtest.New(t)
	add := func(slug string, active bool, photos []string) {
		e.Exec(`INSERT INTO products (slug, name, type, series, origin, process, roast_level, tasting_notes, is_active, image_paths) VALUES ($1, $1, 'FILTER', 'DAILY', 'Gayo', 'Honey', 'Medium', 'sweet', $2, $3)`, slug, active, photos)
	}
	base := dash(t, e).ProductsWithoutPhoto // the test env already holds a product
	add("with-photo", true, []string{"/uploads/a.jpg"})
	if n := dash(t, e).ProductsWithoutPhoto; n != base {
		t.Errorf("[ADM-03] an active product with a photo counted: %d", n)
	}
	add("inactive-no-photo", false, []string{})
	if n := dash(t, e).ProductsWithoutPhoto; n != base {
		t.Errorf("[ADM-03] an inactive product without photo counted: %d", n)
	}
	add("active-no-photo", true, []string{})
	if n := dash(t, e).ProductsWithoutPhoto; n != base+1 {
		t.Errorf("[ADM-03] an active product without photo: %d, want base+1 (base %d)", n, base)
	}
	add("active-no-photo-2", true, []string{})
	if n := dash(t, e).ProductsWithoutPhoto; n != base+2 {
		t.Errorf("[ADM-03] two active products without photo: %d, want base+2 (base %d)", n, base)
	}
}
