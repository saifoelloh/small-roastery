package httpserver_test

import (
	"strings"
	"testing"
)

func TestInputLimitsHTTP(t *testing.T) {
	const tail = `"type":"FILTER","series":"DAILY","variants":[{"weight_g":100,"price_idr":65000}]}`

	t.Run("[CAT-13] an active product missing its coffee facts is a 400 that names every missing field; a draft is 201", func(t *testing.T) {
		c := newCatEnv(t)
		rec := c.admin("POST", "/api/admin/products", `{"slug":"bare","name":"Bare beans",`+tail)
		if rec.Code != 400 || errCode(t, rec) != "validation" {
			t.Fatalf("active and bare: %d %s", rec.Code, rec.Body)
		}
		for _, f := range []string{"origin", "process", "tasting_notes"} {
			if !strings.Contains(rec.Body.String(), f) {
				t.Errorf("message does not name %s: %s", f, rec.Body)
			}
		}
		if strings.Contains(rec.Body.String(), "roast_level") {
			t.Errorf("roast level is no longer a product field, but the message names it: %s", rec.Body)
		}
		if rec := c.admin("POST", "/api/admin/products", `{"slug":"bare","name":"Bare beans","is_active":false,`+tail); rec.Code != 201 {
			t.Fatalf("draft: %d %s", rec.Code, rec.Body)
		}
	})

	t.Run("[CAT-13] limits come back as 400 'validation' naming the field, never as a server error", func(t *testing.T) {
		c := newCatEnv(t)
		full := `"origin":"Guji","process":"Washed","tasting_notes":"Jasmine",`
		for name, body := range map[string]string{
			"name":         `{"slug":"a","name":"` + strings.Repeat("x", 121) + `",` + full + tail,
			"rest_days":    `{"slug":"a","name":"A","rest_days_hint":3000000000,` + full + tail,
			"control char": `{"slug":"a","name":"A\u0000B",` + full + tail,
			"weight":       `{"slug":"a","name":"A",` + full + `"type":"FILTER","series":"DAILY","variants":[{"weight_g":3000000000,"price_idr":1}]}`,
			"price":        `{"slug":"a","name":"A",` + full + `"type":"FILTER","series":"DAILY","variants":[{"weight_g":100,"price_idr":9000000000}]}`,
			"image count":  `{"slug":"a","name":"A","image_paths":["/uploads/1","/uploads/2","/uploads/3","/uploads/4","/uploads/5","/uploads/6","/uploads/7","/uploads/8","/uploads/9"],` + full + tail,
		} {
			rec := c.admin("POST", "/api/admin/products", body)
			if rec.Code != 400 || errCode(t, rec) != "validation" {
				t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
			}
		}
	})
}
