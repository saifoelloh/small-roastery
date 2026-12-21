package httpserver_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// checkoutOps maps each checkout-to-completion operation to the stub file that holds its placeholder.
var checkoutOps = map[string]string{
	"adminListGreenLots": "inventory", "adminCreateGreenLot": "inventory", "adminGetGreenLot": "inventory",
	"adminUpdateGreenLot": "inventory", "adminDeleteGreenLot": "inventory", "adminListBatches": "inventory",
	"adminPlanBatch": "inventory", "adminCompleteBatch": "inventory", "adminCancelBatch": "inventory",
	"adminAdjustStock": "inventory", "adminInventoryReport": "inventory",
	"adminListVouchers": "vouchers", "adminCreateVoucher": "vouchers", "adminGetVoucher": "vouchers",
	"adminUpdateVoucher": "vouchers", "adminDeleteVoucher": "vouchers",
	"searchShippingAreas": "shipping", "getShippingRates": "shipping", "validateVoucher": "shipping",
	"createOrder": "orders_public", "trackOrder": "orders_public", "lookupOrder": "orders_public",
	"claimPayment": "orders_public", "undoClaimPayment": "orders_public",
	"adminListOrders": "orders_admin", "adminGetOrder": "orders_admin", "adminApproveOrder": "orders_admin",
	"adminReturnOrderToPending": "orders_admin", "adminRecoverOrder": "orders_admin",
	"adminProcessOrder": "orders_admin", "adminMarkRefundRequired": "orders_admin",
	"adminMarkRefunded": "orders_admin", "adminCompleteOrder": "orders_admin",
	"adminUpdateShipment": "orders_admin", "adminUpdateOrderAddress": "orders_admin",
	"adminGetSettings": "settings", "adminUpdateSettings": "settings",
	"adminDashboard": "dashboard", "getStore": "store",
}

func TestSpecCheckoutOperationsAreRegistered(t *testing.T) {
	e := newEnv(t, true)
	cookie, csrf := e.login(t)
	hdr := map[string]string{"X-CSRF-Token": csrf, "Idempotency-Key": "test-key-0123456789"}

	seen := map[string]bool{}
	for _, op := range specOperations(t) {
		mod, ok := checkoutOps[op.id]
		if !ok {
			continue
		}
		seen[op.id] = true
		path := strings.ReplaceAll(op.path, "{token}", strings.Repeat("a", 43))
		if op.id == "searchShippingAreas" {
			path += "?q=abc"
		}
		t.Run("[SPEC] "+op.id, func(t *testing.T) {
			rec := e.do(op.method, path, "{}", hdr, cookie)
			if rec.Code == 405 || (rec.Code == 404 && !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json")) {
				t.Fatalf("%s %s = %d: route not registered", op.method, op.path, rec.Code)
			}
			if _, err := os.Stat("stubs_" + mod + ".go"); err != nil {
				return // implemented: the stub file is gone, behavior is covered by the module's own tests
			}
			var body struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 501 || body.Code != "not_implemented" {
				t.Fatalf("%s %s = %d %s, want 501 not_implemented while stubs_%s.go exists", op.method, op.path, rec.Code, rec.Body, mod)
			}
		})
	}
	for id := range checkoutOps {
		if !seen[id] {
			t.Errorf("[SPEC] operation %s is missing from openapi.yaml", id)
		}
	}
}
