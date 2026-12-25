import { describe, expect, it } from "vitest";
import type { CartItem } from "./cart";
import { FAKE_CAPTCHA_TOKEN, buildOrderRequest, parseOrderFailure, shortageQty, totalChanges, totalOf, type Totals } from "./checkout";

const item: CartItem = { variantId: "v-1", productSlug: "x", name: "X", weight_g: 250, unit_price_idr: 190000, qty: 2 };
const good = { name: "Budi", phone: "081234567890", email: "budi@example.com", address: "Jl. Kopi No. 1, RT 2", postal: "12430", note: "" };
const rate = { courier: "JNE", service: "REG", class: "REGULAR" as const };
const seen: Totals = { subtotal_idr: 380000, discount_idr: 0, shipping_idr: 12000 };
const base = { items: [item], values: good, areaId: "AREA-1", rate, coords: null, voucher: null, captchaToken: FAKE_CAPTCHA_TOKEN, expected: seen };

describe("[CHK-15] the order request carries the totals the buyer saw", () => {
  it("sends expected as given, zeros included", () => {
    const req = buildOrderRequest(base);
    expect(req.expected).toEqual({ subtotal_idr: 380000, discount_idr: 0, shipping_idr: 12000 });
    expect(JSON.parse(JSON.stringify(req)).expected).toEqual(seen);
  });
  it("sends the discount that was shown, not the typed code's", () => {
    const req = buildOrderRequest({ ...base, voucher: "HELLO10", expected: { ...seen, discount_idr: 38000 } });
    expect(req.voucher_code).toBe("HELLO10");
    expect(req.expected?.discount_idr).toBe(38000);
  });
  it("still sends no unit price or total of its own", () => {
    const json = JSON.stringify(buildOrderRequest(base));
    expect(json).not.toMatch(/unit_price|price_idr|cost|transfer/);
  });
});

describe("[CHK-15] total_changed is read with the new amounts, and only with valid ones", () => {
  const fresh = { subtotal_idr: 400000, discount_idr: 40000, shipping_idr: 12000 };
  it("keeps the totals the server computed", () => {
    const f = parseOrderFailure(409, { code: "total_changed", message: "SERVER TEXT", totals: fresh });
    expect(f.code).toBe("total_changed");
    expect(f.totals).toEqual(fresh);
    expect(JSON.stringify(f)).not.toContain("SERVER TEXT");
  });
  it("without usable totals it is not a total_changed we can ask about", () => {
    for (const totals of [undefined, null, {}, { ...fresh, shipping_idr: "12000" }, { ...fresh, discount_idr: -1 }, { ...fresh, subtotal_idr: 1.5 }]) {
      expect(parseOrderFailure(409, { code: "total_changed", message: "m", totals }).code, JSON.stringify(totals)).toBe("unknown");
    }
  });
  it("other errors carry no totals", () => {
    expect(parseOrderFailure(409, { code: "store_closed", message: "m", totals: fresh }).totals).toBeUndefined();
  });
});

describe("[CHK-15] totalChanges names what moved, from and to, up or down", () => {
  it("lists only the parts that differ", () => {
    expect(totalChanges(seen, { ...seen, discount_idr: 38000 })).toEqual([{ key: "discount_idr", from: 0, to: 38000 }]);
  });
  it("covers a rise and a fall, in page order", () => {
    expect(totalChanges(seen, { subtotal_idr: 360000, discount_idr: 0, shipping_idr: 15000 })).toEqual([
      { key: "subtotal_idr", from: 380000, to: 360000 },
      { key: "shipping_idr", from: 12000, to: 15000 },
    ]);
  });
  it("is empty when nothing differs", () => {
    expect(totalChanges(seen, { ...seen })).toEqual([]);
  });
  it("totalOf is subtotal minus discount plus shipping, never below the shipping", () => {
    expect(totalOf({ subtotal_idr: 400000, discount_idr: 40000, shipping_idr: 12000 })).toBe(372000);
    expect(totalOf({ subtotal_idr: 10000, discount_idr: 99999, shipping_idr: 5000 })).toBe(5000);
  });
});

describe("[CHK-14] shortageQty maps a server shortage to its cart line", () => {
  const sh = (variant_id: string, available_qty: number) => ({ product_id: "p", variant_id, product_name: "Kopi", weight_g: 250, requested_qty: 5, available_qty });
  it("keys the available quantity by variant", () => {
    expect(shortageQty([sh("v-1", 2), sh("v-2", 0)])).toEqual({ "v-1": 2, "v-2": 0 });
  });
  it("is empty without shortages", () => {
    expect(shortageQty([])).toEqual({});
  });
});
