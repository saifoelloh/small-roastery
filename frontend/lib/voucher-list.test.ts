import { describe, expect, it } from "vitest";
import { isActiveFilter, parseVoucherList, voucherListHref, voucherToInput } from "./voucher-list";

describe("voucherToInput", () => {
  it("[DSC-02] keeps exactly the editable fields so a toggle replays the voucher unchanged", () => {
    const v = { id: "x", used_count: 3, created_at: "2026-01-01T00:00:00Z", code: "A1", type: "PERCENT", percent: 10, amount_idr: null, max_discount_idr: 5000, min_spend_idr: 0, starts_at: null, ends_at: "2030-01-01T00:00:00Z", max_total_uses: 9, max_per_buyer: null, is_active: true } as const;
    const input = voucherToInput(v, { is_active: false });
    expect(input).toEqual({ code: "A1", type: "PERCENT", percent: 10, amount_idr: null, max_discount_idr: 5000, min_spend_idr: 0, starts_at: null, ends_at: "2030-01-01T00:00:00Z", max_total_uses: 9, max_per_buyer: null, is_active: false });
    expect(v.is_active).toBe(true);
    expect("id" in input || "used_count" in input).toBe(false);
  });
});

describe("parseVoucherList", () => {
  it("[ADM-09] defaults: all vouchers, page 1, 20 per page", () => {
    expect(parseVoucherList(new URLSearchParams())).toEqual({ status: "all", page: 1, size: 20 });
  });
  it("[ADM-09] reads every known param", () => {
    expect(parseVoucherList(new URLSearchParams("q=%20promo%20&status=inactive&page=3&size=50"))).toEqual({ q: "promo", status: "inactive", page: 3, size: 50 });
  });
  it("[ADM-09] falls back instead of failing on junk", () => {
    expect(parseVoucherList(new URLSearchParams("status=expired&page=0&size=7"))).toEqual({ status: "all", page: 1, size: 20 });
    expect(parseVoucherList(new URLSearchParams("page=1.5")).page).toBe(1);
    expect(parseVoucherList(new URLSearchParams("q=%20%20")).q).toBeUndefined();
    expect(parseVoucherList(new URLSearchParams("q=" + "x".repeat(300))).q).toHaveLength(100);
  });
});

describe("voucherListHref", () => {
  it("[ADM-09] is the bare list for defaults and omits default values", () => {
    expect(voucherListHref({ status: "all", page: 1, size: 20 })).toBe("/admin/vouchers");
    expect(voucherListHref({ q: "a b", status: "active", page: 2, size: 10 })).toBe("/admin/vouchers?q=a+b&status=active&page=2&size=10");
  });
  it("[ADM-09] round-trips through the parser", () => {
    const p = { q: "kopi", status: "inactive", page: 5, size: 100 } as const;
    expect(parseVoucherList(new URLSearchParams(voucherListHref(p).split("?")[1]))).toEqual(p);
  });
});

describe("isActiveFilter", () => {
  it("[ADM-09] maps the tab to the API's is_active filter; all sends none", () => {
    expect(isActiveFilter("all")).toBeUndefined();
    expect(isActiveFilter("active")).toBe(true);
    expect(isActiveFilter("inactive")).toBe(false);
  });
});
