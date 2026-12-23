import { describe, expect, it } from "vitest";
import { activeFilters, catalogHref, parseCatalogParams, withChange } from "./catalog-query";

describe("parseCatalogParams", () => {
  it("[CAT-10] reads known params and applies defaults", () => {
    expect(parseCatalogParams({})).toEqual({ sort: "recommended", page: 1 });
    expect(
      parseCatalogParams({ q: " guji ", type: "FILTER", series: "LIMITED", process: "Natural", available: "true", sort: "price_asc", page: "3" }),
    ).toEqual({ q: "guji", type: "FILTER", series: "LIMITED", process: "Natural", available: true, sort: "price_asc", page: 3 });
  });

  it("[CAT-10] ignores a roast_level left in an old link, and never writes one back", () => {
    const parsed = parseCatalogParams({ process: "Natural", roast_level: "Light" });
    expect(parsed).toEqual({ process: "Natural", sort: "recommended", page: 1 });
    expect(catalogHref(parsed, "en")).toBe("/en/coffee?process=Natural");
    expect(activeFilters(parsed, "en").map((c) => c.kind)).toEqual(["process"]);
  });

  it("[CAT-10] ignores invalid values instead of failing", () => {
    expect(parseCatalogParams({ type: "TURKISH", series: "x", sort: "random", page: "abc", available: "maybe" })).toEqual({ sort: "recommended", page: 1 });
    expect(parseCatalogParams({ page: "0" }).page).toBe(1);
    expect(parseCatalogParams({ page: "-4" }).page).toBe(1);
    expect(parseCatalogParams({ page: "2.5" }).page).toBe(1);
    expect(parseCatalogParams({ q: "   " })).toEqual({ sort: "recommended", page: 1 });
  });

  it("[CAT-10] takes the first of repeated params and caps the text at 100 characters", () => {
    expect(parseCatalogParams({ type: ["ESPRESSO", "FILTER"] }).type).toBe("ESPRESSO");
    expect(parseCatalogParams({ q: "a".repeat(300) }).q).toHaveLength(100);
  });
});

describe("catalogHref", () => {
  it("[CAT-10] is /{lang}/coffee with no params for defaults", () => {
    expect(catalogHref({ sort: "recommended", page: 1 }, "en")).toBe("/en/coffee");
    expect(catalogHref({ sort: "recommended", page: 1 }, "id")).toBe("/id/coffee");
  });
  it("[CAT-10] omits defaults and encodes values", () => {
    expect(catalogHref({ q: "kopi susu & gula", type: "ESPRESSO", available: true, sort: "price_desc", page: 2 }, "en")).toBe(
      "/en/coffee?q=kopi+susu+%26+gula&type=ESPRESSO&available=true&sort=price_desc&page=2",
    );
  });
});

describe("withChange", () => {
  const base = parseCatalogParams({ type: "FILTER", page: "4" });
  it("[CAT-10] changing a filter or the sort goes back to page 1", () => {
    expect(withChange(base, { process: "Natural" }).page).toBe(1);
    expect(withChange(base, { sort: "name" }).page).toBe(1);
    expect(withChange(base, { type: undefined })).toEqual({ sort: "recommended", page: 1 });
  });
  it("[CAT-10] an explicit page is kept", () => {
    expect(withChange(base, { page: 5 }).page).toBe(5);
  });
});

describe("activeFilters", () => {
  it("[CAT-10] lists each active filter with a link that removes only that filter", () => {
    const p = parseCatalogParams({ q: "guji", type: "FILTER", available: "true", sort: "name", page: "2" });
    const chips = activeFilters(p, "en");
    expect(chips.map((c) => [c.kind, c.value])).toEqual([["q", "guji"], ["type", "FILTER"], ["available", "true"]]);
    expect(chips[0].removeHref).toBe("/en/coffee?type=FILTER&available=true&sort=name");
    expect(chips[2].removeHref).toBe("/en/coffee?q=guji&type=FILTER&sort=name");
    expect(activeFilters(p, "id")[0].removeHref.startsWith("/id/coffee")).toBe(true);
  });
  it("[CAT-10] is empty without filters (sort alone is not a filter)", () => {
    expect(activeFilters(parseCatalogParams({ sort: "name" }), "en")).toEqual([]);
  });
});
