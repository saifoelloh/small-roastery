import { describe, expect, it } from "vitest";
import { stopText } from "./cart-text";
import { en } from "./i18n/en";
import { id } from "./i18n/id";

describe("[CAT-14] the reason a stepper stopped never names 1,000 g or more", () => {
  it("stock below 1,000 g: the grams are named", () => {
    expect(stopText(en.cart, "stock", 600)).toBe("Only 600 g of this coffee is left, shared by all sizes.");
    expect(stopText(id.cart, "stock", 180)).toBe("Sisa kopi ini hanya 180 g, dipakai bersama semua ukuran.");
    expect(stopText(en.cart, "stock", 999)).toContain("999 g");
  });
  it("stock from 1,000 g up: only 'maximum reached', with no digits", () => {
    for (const g of [1000, 1500, 5000]) {
      const text = stopText(en.cart, "stock", g);
      expect(text).toBe(en.cart.stopStockMax);
      expect(text).not.toMatch(/\d/);
    }
  });
  it("the 20 per size limit says so whatever the stock", () => {
    expect(stopText(en.cart, "size", 300)).toBe("At most 20 of one size.");
    expect(stopText(id.cart, "size", 5000)).toBe("Maksimal 20 per ukuran.");
  });
});
