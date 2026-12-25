import { beforeEach, describe, expect, it, vi } from "vitest";
import { CART_KEY, MAX_ITEMS, MAX_QTY, addItem, cartStore, lineMax, overStock, parseCart, serializeCart, setQty, showGrams, stopReason, type CartItem } from "./cart";

const A = "00000000-0000-4000-8000-00000000000a"; // 100 g
const B = "00000000-0000-4000-8000-00000000000b"; // 250 g
const line = (variantId: string, weight_g: number, qty: number, productSlug = "guji"): CartItem => ({
  variantId,
  productSlug,
  name: "Guji",
  weight_g,
  unit_price_idr: 100_000,
  qty,
});
const a = (qty: number, slug?: string) => line(A, 100, qty, slug);
const b = (qty: number, slug?: string) => line(B, 250, qty, slug);
const ref = { variantId: B, productSlug: "guji", weight_g: 250 };

describe("[CHK-14] lineMax: one gram stock shared by every size of a product", () => {
  it("counts the grams of the other sizes in the cart", () => {
    expect(lineMax([a(5)], ref, 1000)).toBe(2); // (1000 - 500) / 250
  });
  it("ignores the lines of other products", () => {
    expect(lineMax([a(9, "other")], ref, 1000)).toBe(4);
  });
  it("never counts the line itself", () => {
    expect(lineMax([a(3)], { variantId: A, productSlug: "guji", weight_g: 100 }, 300)).toBe(3);
  });
  it("is cut at 20 per size however much is in stock", () => {
    expect(lineMax([], { variantId: A, productSlug: "guji", weight_g: 100 }, 5000)).toBe(MAX_QTY);
  });
  it("rounds down to whole units and is exact at the boundary", () => {
    const r = { variantId: A, productSlug: "guji", weight_g: 100 };
    expect(lineMax([], r, 1000)).toBe(10);
    expect(lineMax([], r, 999)).toBe(9);
    expect(lineMax([], r, 99)).toBe(0);
  });
  it("is zero when the other sizes already take everything", () => {
    expect(lineMax([a(10)], ref, 1000)).toBe(0);
  });
  it("is just the 20 per size limit while the stock is not known yet", () => {
    expect(lineMax([a(10)], ref)).toBe(MAX_QTY);
  });
});

describe("[CHK-14] stopReason says which limit a stopped stepper hit", () => {
  it("stock when the grams run out before 20 units", () => {
    expect(stopReason([a(5)], ref, 1000)).toBe("stock");
  });
  it("size when 20 units is the limit that bites", () => {
    expect(stopReason([], { variantId: A, productSlug: "guji", weight_g: 100 }, 5000)).toBe("size");
  });
  it("is size without stock data, because only the size limit is known", () => {
    expect(stopReason([a(5)], ref)).toBe("size");
  });
});

describe("[CHK-14] addItem fits what is left and reports how many went in", () => {
  it("adds everything when it fits", () => {
    const r = addItem([], a(3), 1000);
    expect(r).toMatchObject({ status: "ok", added: 3 });
    expect(r.items).toEqual([a(3)]);
  });
  it("adds as many as fit when the request passes the stock", () => {
    const r = addItem([b(2)], a(8), 1000); // 500 g left -> 5
    expect(r).toMatchObject({ status: "stock", added: 5 });
    expect(r.items.find((i) => i.variantId === A)?.qty).toBe(5);
  });
  it("merges a partial add into the existing line", () => {
    const r = addItem([a(3)], a(4), 500);
    expect(r).toMatchObject({ status: "stock", added: 2 });
    expect(r.items).toEqual([a(5)]);
  });
  it("adds nothing, and no empty line, when no gram is left", () => {
    const start = [b(2)];
    const r = addItem(start, a(1), 500);
    expect(r).toMatchObject({ status: "stock", added: 0 });
    expect(r.items).toEqual(start);
  });
  it("tells the 20 per size limit from the stock limit", () => {
    expect(addItem([a(18)], a(5), 5000)).toMatchObject({ status: "capped", added: 2 });
    expect(addItem([a(18)], a(5), 1900)).toMatchObject({ status: "stock", added: 1 });
    expect(addItem([a(18)], a(5), 2000), "both limits stop at 20: the size limit is what is reported").toMatchObject({ status: "capped", added: 2 });
  });
  it("without stock data it behaves as before and reports the whole request as added", () => {
    expect(addItem([], a(4))).toMatchObject({ status: "ok", added: 4 });
    expect(addItem([a(18)], a(5))).toMatchObject({ status: "capped", added: 2 });
  });
  it("a full cart is still full, with nothing added", () => {
    const full = Array.from({ length: MAX_ITEMS }, (_, i) => line(`v-${i}`, 100, 1, `p-${i}`));
    expect(addItem(full, a(1), 5000)).toMatchObject({ status: "full", added: 0 });
  });
  it("an invalid quantity adds nothing", () => {
    expect(addItem([], a(0), 1000)).toMatchObject({ status: "invalid", added: 0 });
  });
});

describe("[CHK-14] setQty never raises a line past the stock, and never refuses a decrease", () => {
  it("clamps an increase to what the other sizes leave", () => {
    const items = [a(5), b(2)];
    expect(setQty(items, B, 3, 1000).find((i) => i.variantId === B)?.qty).toBe(2);
  });
  it("lets a line that already exceeds the stock go down step by step", () => {
    expect(setQty([b(8)], B, 7, 1000)[0].qty).toBe(7);
  });
  it("keeps an over-stock line where it is on an increase", () => {
    expect(setQty([b(8)], B, 9, 1000)[0].qty).toBe(8);
  });
  it("without stock data only the 20 per size limit applies", () => {
    expect(setQty([b(2)], B, 99)[0].qty).toBe(MAX_QTY);
  });
});

describe("[CHK-14] overStock re-checks a cart against the shared stock, line by line", () => {
  it("flags the line that tips a product over, with the units that still fit it", () => {
    expect(overStock([a(4), b(4)], { guji: 1000 })).toEqual({ [B]: 2 });
  });
  it("counts an earlier flagged line only for what fits, so later lines get the rest", () => {
    // B asks 5000 g and fits 4 (1000 g); the 100 g left is enough for one A, not five
    expect(overStock([b(20), a(5)], { guji: 1100 })).toEqual({ [B]: 4, [A]: 1 });
  });
  it("flags nothing when the total is exactly the stock", () => {
    expect(overStock([a(10)], { guji: 1000 })).toEqual({});
    expect(overStock([a(11)], { guji: 1000 })).toEqual({ [A]: 10 });
  });
  it("lists a line with nothing left as 0", () => {
    expect(overStock([a(2)], { guji: 0 })).toEqual({ [A]: 0 });
  });
  it("judges each product on its own stock", () => {
    const items = [a(5), a(5, "other")].map((i, n) => ({ ...i, variantId: `v-${n}` }));
    expect(overStock(items, { guji: 500, other: 400 })).toEqual({ "v-1": 4 });
  });
  it("skips a product whose stock is not known", () => {
    expect(overStock([a(20)], {})).toEqual({});
  });
});

describe("[CAT-14] a remaining-grams text shows the number only below 1,000 g", () => {
  it("shows 0 to 999 and hides 1,000 and above, up to the 5,000 g cap", () => {
    expect(showGrams(0)).toBe(0);
    expect(showGrams(600)).toBe(600);
    expect(showGrams(999)).toBe(999);
    expect(showGrams(1000)).toBeNull();
    expect(showGrams(5000)).toBeNull();
  });
});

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

describe("[CHK-14] two tabs: the cart is read again before every change", () => {
  beforeEach(() => {
    fakeBrowser();
    cartStore.reset();
  });

  it("an add trims against what the other tab put in, without a storage event", () => {
    expect(cartStore.addFit(a(4), 1000)).toMatchObject({ status: "ok", added: 4 });
    localStorage.setItem(CART_KEY, serializeCart([a(4), b(2)])); // another tab added 500 g of the 250 g size
    const r = cartStore.addFit(a(4), 1000);
    expect(r).toMatchObject({ status: "stock", added: 1 });
    expect(parseCart(localStorage.getItem(CART_KEY))).toEqual([a(5), b(2)]);
  });

  it("a quantity change is clamped against the other tab's lines too", () => {
    cartStore.addFit(a(2), 1000);
    localStorage.setItem(CART_KEY, serializeCart([a(2), b(2)]));
    cartStore.setQty(A, 9, 1000);
    expect(cartStore.getSnapshot().find((i) => i.variantId === A)?.qty).toBe(5);
  });

  it("a rejected add leaves the stored cart untouched", () => {
    cartStore.addFit(b(4), 1000);
    const before = localStorage.getItem(CART_KEY);
    expect(cartStore.addFit(a(1), 1000)).toMatchObject({ status: "stock", added: 0 });
    expect(localStorage.getItem(CART_KEY)).toBe(before);
  });
});
