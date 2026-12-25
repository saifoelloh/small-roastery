import { describe, expect, it } from "vitest";
import type { CartItem } from "./cart";
import { reconcile, type CheckedProduct } from "./cart-check";

const V1 = "00000000-0000-4000-8000-000000000001"; // 100 g
const V2 = "00000000-0000-4000-8000-000000000002"; // 250 g
const line = (variantId: string, weight_g: number, qty: number): CartItem => ({ variantId, productSlug: "guji", name: "Guji", weight_g, unit_price_idr: 100_000, qty });
const product = (over: Partial<CheckedProduct> = {}): CheckedProduct => ({
  name: "Guji",
  available: true,
  is_archived: false,
  available_g: 5000,
  variants: [
    { id: V1, weight_g: 100, price_idr: 100_000, is_active: true, in_stock: true },
    { id: V2, weight_g: 250, price_idr: 100_000, is_active: true, in_stock: true },
  ],
  ...over,
});

describe("[CHK-14] reconcile flags lines that now exceed the stock", () => {
  it("flags the line that tips the product over, with what still fits it, and leaves the cart untouched", () => {
    const items = [line(V1, 100, 4), line(V2, 250, 4)];
    const r = reconcile(items, { guji: product({ available_g: 1000 }) });
    expect(r.excess).toEqual({ [V2]: 2 });
    expect(r.items).toEqual(items);
    expect(r.issues).toEqual({});
  });

  it("flags nothing while the shared total fits", () => {
    expect(reconcile([line(V1, 100, 5), line(V2, 250, 2)], { guji: product({ available_g: 1000 }) }).excess).toEqual({});
  });

  it("hands the stock per product on, so steppers can stop at it", () => {
    expect(reconcile([line(V1, 100, 1)], { guji: product({ available_g: 600 }) }).stock).toEqual({ guji: 600 });
  });

  it("a size that is not in stock is flagged with 0 whatever the grams say", () => {
    const p = product({
      available_g: 1000,
      variants: [
        { id: V1, weight_g: 100, price_idr: 100_000, is_active: true, in_stock: false },
        { id: V2, weight_g: 250, price_idr: 100_000, is_active: true, in_stock: true },
      ],
    });
    expect(reconcile([line(V1, 100, 1)], { guji: p }).excess).toEqual({ [V1]: 0 });
  });

  it("a line that is already unavailable (size removed, sold out) is not flagged twice", () => {
    const gone = product({ available_g: 0, variants: [{ id: V2, weight_g: 250, price_idr: 100_000, is_active: true, in_stock: true }] });
    const r = reconcile([line(V1, 100, 2)], { guji: gone });
    expect(r.issues).toEqual({ [V1]: "variant" });
    expect(r.excess).toEqual({});
    const sold = reconcile([line(V1, 100, 2)], { guji: product({ available: false, available_g: 0 }) });
    expect(sold.issues).toEqual({ [V1]: "soldout" });
    expect(sold.excess).toEqual({});
  });

  it("unavailable lines of a product do not use up its stock", () => {
    const p = product({
      available_g: 300,
      variants: [{ id: V1, weight_g: 100, price_idr: 100_000, is_active: true, in_stock: true }],
    });
    const r = reconcile([line(V2, 250, 1), line(V1, 100, 3)], { guji: p });
    expect(r.issues).toEqual({ [V2]: "variant" });
    expect(r.excess).toEqual({});
  });

  it("a lookup that failed is unverified: no flag, no stock figure", () => {
    const r = reconcile([line(V1, 100, 20)], { guji: undefined });
    expect(r.excess).toEqual({});
    expect(r.stock).toEqual({});
    expect(r.unverified).toBe(true);
  });

  it("the price is still adopted on a line that is over the stock", () => {
    const p = product({ available_g: 100, variants: [{ id: V1, weight_g: 100, price_idr: 110_000, is_active: true, in_stock: true }] });
    const r = reconcile([line(V1, 100, 3)], { guji: p });
    expect(r.excess).toEqual({ [V1]: 1 });
    expect(r.items[0].unit_price_idr).toBe(110_000);
  });
});
