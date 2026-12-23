import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  CART_KEY,
  MAX_ITEMS,
  MAX_QTY,
  addItem,
  cartStore,
  parseCart,
  removeItem,
  serializeCart,
  setQty,
  subtotal,
  totalQty,
  type CartItem,
} from "./cart";

const item = (n: number, over: Partial<CartItem> = {}): CartItem => ({
  variantId: `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`,
  productSlug: `coffee-${n}`,
  name: `Coffee ${n}`,
  weight_g: 250,
  unit_price_idr: 100_000,
  qty: 1,
  ...over,
});

describe("addItem", () => {
  it("[CHK-01] adds a new line", () => {
    const r = addItem([], item(1, { qty: 2 }));
    expect(r.status).toBe("ok");
    expect(r.items).toEqual([item(1, { qty: 2 })]);
  });

  it("[CHK-01] merges the same variant by summing qty instead of adding a second line", () => {
    const r = addItem([item(1, { qty: 2 })], item(1, { qty: 3 }));
    expect(r.items).toHaveLength(1);
    expect(r.items[0].qty).toBe(5);
    expect(r.status).toBe("ok");
  });

  it("[CHK-01] keeps different sizes of one product as separate lines", () => {
    const r = addItem([item(1)], item(2, { productSlug: "coffee-1", weight_g: 500 }));
    expect(r.items).toHaveLength(2);
  });

  it("[CHK-01] caps a merged line at MAX_QTY and says so", () => {
    const r = addItem([item(1, { qty: 18 })], item(1, { qty: 5 }));
    expect(r.items[0].qty).toBe(MAX_QTY);
    expect(r.status).toBe("capped");
  });

  it("[CHK-01] exactly MAX_QTY is not reported as capped", () => {
    const r = addItem([item(1, { qty: 15 })], item(1, { qty: 5 }));
    expect(r.items[0].qty).toBe(MAX_QTY);
    expect(r.status).toBe("ok");
  });

  it("[CHK-01] rejects a new line beyond MAX_ITEMS but still merges into an existing one", () => {
    const full = Array.from({ length: MAX_ITEMS }, (_, i) => item(i + 1));
    const r = addItem(full, item(99));
    expect(r.status).toBe("full");
    expect(r.items).toHaveLength(MAX_ITEMS);
    expect(r.items.some((i) => i.variantId === item(99).variantId)).toBe(false);
    const merged = addItem(full, item(3));
    expect(merged.status).toBe("ok");
    expect(merged.items.find((i) => i.variantId === item(3).variantId)?.qty).toBe(2);
  });

  it("[CHK-01] the limits match the order contract: 20 lines, 20 per line", () => {
    expect([MAX_ITEMS, MAX_QTY]).toEqual([20, 20]);
  });

  it("[CHK-01] the MAX_ITEMS-th line is accepted", () => {
    const nineteen = Array.from({ length: MAX_ITEMS - 1 }, (_, i) => item(i + 1));
    const r = addItem(nineteen, item(99));
    expect(r.status).toBe("ok");
    expect(r.items).toHaveLength(MAX_ITEMS);
  });

  it("[CHK-01] a qty outside 1..MAX_QTY or a fraction is refused", () => {
    for (const qty of [0, -1, 21, 1.5, NaN]) {
      const r = addItem([], item(1, { qty }));
      expect(r.status, `qty ${qty}`).toBe("invalid");
      expect(r.items).toEqual([]);
    }
  });
});

describe("setQty / removeItem", () => {
  const base = [item(1, { qty: 2 }), item(2)];

  it("[CHK-01] changes only the targeted line", () => {
    const r = setQty(base, item(1).variantId, 7);
    expect(r.map((i) => i.qty)).toEqual([7, 1]);
  });

  it("[CHK-01] clamps to 1..MAX_QTY", () => {
    expect(setQty(base, item(1).variantId, 99)[0].qty).toBe(MAX_QTY);
    expect(setQty(base, item(1).variantId, 0)[0].qty).toBe(1);
    expect(setQty(base, item(1).variantId, -4)[0].qty).toBe(1);
  });

  it("[CHK-01] ignores a non-integer qty", () => {
    expect(setQty(base, item(1).variantId, 2.5)).toEqual(base);
    expect(setQty(base, item(1).variantId, NaN)).toEqual(base);
  });

  it("[CHK-01] removes exactly one line", () => {
    expect(removeItem(base, item(1).variantId)).toEqual([item(2)]);
    expect(removeItem(base, "missing")).toEqual(base);
  });
});

describe("totals", () => {
  it("[CHK-01] totalQty sums quantities, not lines", () => {
    expect(totalQty([item(1, { qty: 2 }), item(2, { qty: 3 })])).toBe(5);
    expect(totalQty([])).toBe(0);
  });

  it("[CHK-04] subtotal is integer rupiah, qty times unit price, skipping excluded lines", () => {
    const items = [item(1, { qty: 2, unit_price_idr: 85_000 }), item(2, { qty: 1, unit_price_idr: 160_000 })];
    expect(subtotal(items)).toBe(330_000);
    expect(subtotal(items, new Set([item(2).variantId]))).toBe(170_000);
  });
});

describe("parseCart", () => {
  it("[CHK-01] round-trips what serializeCart wrote", () => {
    const items = [item(1, { qty: 3, image: "/uploads/a.png" }), item(2)];
    expect(parseCart(serializeCart(items))).toEqual(items);
  });

  it("[CHK-11] a cart saved before photos were kept still reads: the line has no image, with every other field intact", () => {
    const old = { variantId: "v-old", productSlug: "old", name: "Old", weight_g: 250, unit_price_idr: 90000, qty: 2 };
    const [line] = parseCart(JSON.stringify({ v: 1, items: [old] }));
    expect(line).toEqual(old);
    expect(line.image).toBeUndefined();
    expect(parseCart(JSON.stringify({ v: 1, items: [{ ...old, image: "/uploads/a.png" }] }))[0].image).toBe("/uploads/a.png");
  });

  it("[CHK-01] null, empty, or broken JSON gives an empty cart", () => {
    for (const raw of [null, "", "{", "not json", "[]", "null", "42"]) expect(parseCart(raw), String(raw)).toEqual([]);
  });

  it("[CHK-01] an unknown schema version is discarded", () => {
    expect(parseCart(JSON.stringify({ v: 2, items: [item(1)] }))).toEqual([]);
    expect(parseCart(JSON.stringify({ items: [item(1)] }))).toEqual([]);
  });

  it("[CHK-01] drops corrupt lines but keeps the valid ones", () => {
    const bad = [
      { ...item(2), qty: 0 },
      { ...item(3), qty: 21 },
      { ...item(4), qty: 1.5 },
      { ...item(5), qty: "2" },
      { ...item(6), unit_price_idr: -1 },
      { ...item(7), unit_price_idr: 1.5 },
      { ...item(8), weight_g: 0 },
      { ...item(9), variantId: "" },
      { ...item(10), name: 5 },
      { ...item(11), productSlug: undefined },
      { ...item(12), image: 7 },
      "text",
      null,
    ];
    expect(parseCart(JSON.stringify({ v: 1, items: [item(1), ...bad] }))).toEqual([item(1)]);
  });

  it("[CHK-01] merges duplicate variants and enforces the line and qty limits on read", () => {
    const dup = parseCart(JSON.stringify({ v: 1, items: [item(1, { qty: 15 }), item(1, { qty: 15 })] }));
    expect(dup).toHaveLength(1);
    expect(dup[0].qty).toBe(MAX_QTY);
    const many = Array.from({ length: MAX_ITEMS + 5 }, (_, i) => item(i + 1));
    expect(parseCart(JSON.stringify({ v: 1, items: many }))).toHaveLength(MAX_ITEMS);
  });
});

// No DOM in the node test environment: a minimal window + localStorage stand-in.
function fakeBrowser() {
  const data = new Map<string, string>();
  vi.stubGlobal("window", new EventTarget());
  vi.stubGlobal("localStorage", {
    getItem: (k: string) => data.get(k) ?? null,
    setItem: (k: string, v: string) => void data.set(k, v),
    removeItem: (k: string) => void data.delete(k),
    clear: () => data.clear(),
  });
}
const storageEvent = (key: string | null) => window.dispatchEvent(Object.assign(new Event("storage"), { key }));

describe("cartStore (localStorage, cross-tab)", () => {
  beforeEach(() => {
    fakeBrowser();
    cartStore.reset();
  });

  it("[CHK-01] writes through to localStorage and reads back", () => {
    cartStore.add(item(1, { qty: 2 }));
    expect(parseCart(localStorage.getItem(CART_KEY))).toEqual([item(1, { qty: 2 })]);
    expect(cartStore.getSnapshot()).toEqual([item(1, { qty: 2 })]);
  });

  it("[CHK-01] returns a stable snapshot until the data changes (useSyncExternalStore contract)", () => {
    cartStore.add(item(1));
    const a = cartStore.getSnapshot();
    expect(cartStore.getSnapshot()).toBe(a);
    cartStore.add(item(2));
    expect(cartStore.getSnapshot()).not.toBe(a);
  });

  it("[CHK-01] the server snapshot is always empty", () => {
    cartStore.add(item(1));
    expect(cartStore.getServerSnapshot()).toEqual([]);
  });

  it("[CHK-01] a corrupt stored value reads as empty and does not throw", () => {
    localStorage.setItem(CART_KEY, "{oops");
    expect(cartStore.getSnapshot()).toEqual([]);
    cartStore.add(item(1));
    expect(cartStore.getSnapshot()).toEqual([item(1)]);
  });

  it("[CHK-01] picks up a change made by another tab and notifies subscribers", () => {
    let calls = 0;
    const off = cartStore.subscribe(() => calls++);
    const raw = serializeCart([item(5, { qty: 4 })]);
    localStorage.setItem(CART_KEY, raw);
    storageEvent(CART_KEY);
    expect(calls).toBe(1);
    expect(cartStore.getSnapshot()).toEqual([item(5, { qty: 4 })]);
    off();
  });

  it("[CHK-01] ignores storage events for other keys and stops notifying after unsubscribe", () => {
    let calls = 0;
    const off = cartStore.subscribe(() => calls++);
    storageEvent("something-else");
    expect(calls).toBe(0);
    off();
    storageEvent(CART_KEY);
    expect(calls).toBe(0);
  });

  it("[CHK-01] clearing from another tab (key removed) empties the cart", () => {
    cartStore.add(item(1));
    localStorage.removeItem(CART_KEY);
    storageEvent(CART_KEY);
    expect(cartStore.getSnapshot()).toEqual([]);
  });

  it("[CHK-01] add, setQty, remove and clear go through the store", () => {
    cartStore.add(item(1));
    cartStore.add(item(2));
    cartStore.setQty(item(1).variantId, 4);
    expect(cartStore.getSnapshot().map((i) => i.qty)).toEqual([4, 1]);
    cartStore.remove(item(2).variantId);
    expect(cartStore.getSnapshot()).toHaveLength(1);
    cartStore.clear();
    expect(cartStore.getSnapshot()).toEqual([]);
    expect(localStorage.getItem(CART_KEY)).toBeNull();
  });

  it("[CHK-01] store.add reports the limit status and leaves the cart untouched when full", () => {
    for (let i = 1; i <= MAX_ITEMS; i++) cartStore.add(item(i));
    expect(cartStore.add(item(99))).toBe("full");
    expect(cartStore.getSnapshot()).toHaveLength(MAX_ITEMS);
  });
});
