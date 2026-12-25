import { describe, expect, it } from "vitest";
import type { CartItem } from "./cart";
import { reconcile, type CheckedProduct } from "./cart-check";

const V1 = "00000000-0000-4000-8000-000000000001";
const V2 = "00000000-0000-4000-8000-000000000002";
const line = (variantId: string, over: Partial<CartItem> = {}): CartItem => ({
  variantId,
  productSlug: "guji",
  name: "Guji",
  weight_g: 250,
  unit_price_idr: 100_000,
  qty: 2,
  ...over,
});
const product = (over: Partial<CheckedProduct> = {}): CheckedProduct => ({
  name: "Guji",
  available: true,
  is_archived: false,
  available_g: 5000,
  variants: [
    { id: V1, weight_g: 250, price_idr: 100_000, is_active: true, in_stock: true },
    { id: V2, weight_g: 500, price_idr: 190_000, is_active: true, in_stock: true },
  ],
  ...over,
});

describe("reconcile", () => {
  it("[CHK-04] a line that still matches the catalog is untouched and has no issue", () => {
    const items = [line(V1)];
    const r = reconcile(items, { guji: product() });
    expect(r.items).toEqual(items);
    expect(r.issues).toEqual({});
    expect(r.priceChanges).toEqual([]);
    expect(r.unverified).toBe(false);
  });

  it("[CHK-04] a variant the admin deactivated is flagged 'variant'", () => {
    const p = product({ variants: [{ id: V1, weight_g: 250, price_idr: 100_000, is_active: false, in_stock: true }] });
    expect(reconcile([line(V1)], { guji: p }).issues).toEqual({ [V1]: "variant" });
  });

  it("[CHK-04] a variant that no longer exists is flagged 'variant'", () => {
    const p = product({ variants: [{ id: V2, weight_g: 500, price_idr: 190_000, is_active: true, in_stock: true }] });
    expect(reconcile([line(V1)], { guji: p }).issues).toEqual({ [V1]: "variant" });
  });

  it("[CHK-04] sold out and archived products are told apart", () => {
    expect(reconcile([line(V1)], { guji: product({ available: false }) }).issues).toEqual({ [V1]: "soldout" });
    expect(reconcile([line(V1)], { guji: product({ available: false, is_archived: true }) }).issues).toEqual({ [V1]: "archived" });
  });

  it("[CHK-04] a product the API no longer returns (404) is flagged 'gone'", () => {
    expect(reconcile([line(V1)], { guji: null }).issues).toEqual({ [V1]: "gone" });
  });

  it("[CHK-04] a changed price is adopted and reported with old and new values", () => {
    const p = product({ variants: [{ id: V1, weight_g: 250, price_idr: 110_000, is_active: true, in_stock: true }] });
    const r = reconcile([line(V1)], { guji: p });
    expect(r.items[0].unit_price_idr).toBe(110_000);
    expect(r.priceChanges).toEqual([{ variantId: V1, name: "Guji", weight_g: 250, from: 100_000, to: 110_000 }]);
    expect(r.issues).toEqual({});
  });

  it("[CHK-04] an unavailable line does not get its price rewritten or reported", () => {
    const p = product({ available: false, variants: [{ id: V1, weight_g: 250, price_idr: 120_000, is_active: true, in_stock: true }] });
    const r = reconcile([line(V1)], { guji: p });
    expect(r.priceChanges).toEqual([]);
    expect(r.items[0].unit_price_idr).toBe(100_000);
  });

  it("[CHK-04] a lookup that failed (undefined) is unverified, not unavailable", () => {
    const r = reconcile([line(V1)], { guji: undefined });
    expect(r.unverified).toBe(true);
    expect(r.issues).toEqual({});
    expect(r.items[0].unit_price_idr).toBe(100_000);
  });

  it("[CHK-04] lines of different products are judged independently", () => {
    const other = line(V2, { productSlug: "other", name: "Other" });
    const r = reconcile([line(V1), other], { guji: product(), other: null });
    expect(r.issues).toEqual({ [V2]: "gone" });
  });

  it("[CHK-04] a renamed product or resized variant refreshes the display fields", () => {
    const p = product({ name: "Guji Natural", variants: [{ id: V1, weight_g: 200, price_idr: 100_000, is_active: true, in_stock: true }] });
    const r = reconcile([line(V1)], { guji: p });
    expect(r.items[0]).toMatchObject({ name: "Guji Natural", weight_g: 200 });
  });
});
