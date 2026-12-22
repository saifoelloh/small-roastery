import { describe, expect, it } from "vitest";
import type { PublicProduct } from "./api/public";
import { productDescription } from "./seo";

const p = (over: Partial<PublicProduct>): PublicProduct => ({ origin: "Guji", process: "Washed", tasting_notes: "Jasmine", description_text: "", ...over }) as PublicProduct;

describe("[CAT-06][CAT-12] productDescription", () => {
  it("uses the plain description text, never the origin fields, when there is one", () => {
    expect(productDescription(p({ description_text: "Sweet and floral." }), "en")).toBe("Sweet and floral.");
  });
  it("falls back to origin, process, and notes for an empty or blank description", () => {
    expect(productDescription(p({}), "en")).toBe("Guji · Washed · Jasmine");
    expect(productDescription(p({ description_text: "  " }), "en")).toBe("Guji · Washed · Jasmine");
  });
  it("falls back to the site description when nothing else is filled in, never to an empty string", () => {
    const got = productDescription(p({ origin: "", process: "", tasting_notes: "" }), "id");
    expect(got).toMatch(/\S/);
    expect(got).toContain("kopi");
  });
  it("leaves a short text alone and cuts a long one at a word boundary with an ellipsis", () => {
    expect(productDescription(p({ description_text: "short" }), "en", 155)).toBe("short");
    const long = Array.from({ length: 60 }, (_, i) => `word${i}`).join(" ");
    const cut = productDescription(p({ description_text: long }), "en", 155);
    expect(cut.length).toBeLessThanOrEqual(156);
    expect(cut.endsWith("…")).toBe(true);
    expect(long.startsWith(cut.slice(0, -1))).toBe(true);
    expect(cut.slice(0, -1)).toMatch(/word\d+$/);
  });
  it("returns the whole text when no limit is given", () => {
    const long = "x ".repeat(300).trim();
    expect(productDescription(p({ description_text: long }), "en")).toBe(long);
  });
});
