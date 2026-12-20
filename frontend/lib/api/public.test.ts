import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchAllProducts, fetchProduct, fetchProducts, searchProducts } from "./public";

function mockFetch(status: number, body?: unknown) {
  const fn = vi.fn().mockResolvedValue(
    new Response(body === undefined ? null : JSON.stringify(body), { status }),
  );
  vi.stubGlobal("fetch", fn);
  return fn;
}

afterEach(() => vi.unstubAllGlobals());

describe("public catalog client", () => {
  it("[CAT-08] sends only the filters that are set", async () => {
    const fn = mockFetch(200, { items: [] });
    await fetchProducts({ type: "ESPRESSO", available: true });
    const url = new URL(fn.mock.calls[0][0]);
    expect(url.pathname).toBe("/api/products");
    expect(url.searchParams.get("type")).toBe("ESPRESSO");
    expect(url.searchParams.get("available")).toBe("true");
    expect(url.searchParams.has("series")).toBe(false);
  });

  it("[CAT-08] returns the items", async () => {
    mockFetch(200, { items: [{ slug: "a" }, { slug: "b" }] });
    await expect(fetchProducts({})).resolves.toHaveLength(2);
  });

  it("[CAT-05] a 404 product is null, other failures throw", async () => {
    mockFetch(404, { code: "not_found", message: "x" });
    await expect(fetchProduct("nope")).resolves.toBeNull();
    mockFetch(500, { code: "internal", message: "x" });
    await expect(fetchProduct("nope")).rejects.toThrow();
    mockFetch(500);
    await expect(fetchProducts({})).rejects.toThrow();
  });

  it("encodes the slug in the path", async () => {
    const fn = mockFetch(200, { slug: "a b" });
    await fetchProduct("a b/../x");
    expect(fn.mock.calls[0][0]).toContain("/api/products/a%20b%2F..%2Fx");
  });
});

describe("searchProducts", () => {
  const page = { items: [{ slug: "a" }], total: 30, page: 2, page_size: 12, facets: { process: [], roast_level: [] } };

  it("[CAT-10] maps every parameter to the query string and returns the whole page", async () => {
    const fn = mockFetch(200, page);
    const res = await searchProducts({ q: "guji", type: "FILTER", series: "LIMITED", process: "Natural", roast_level: "Light", available: true, sort: "price_asc", page: 2 }, 12);
    const url = new URL(fn.mock.calls[0][0]);
    expect(Object.fromEntries(url.searchParams)).toEqual({
      q: "guji", type: "FILTER", series: "LIMITED", process: "Natural", roast_level: "Light", available: "true", sort: "price_asc", page: "2", page_size: "12",
    });
    expect(res.total).toBe(30);
  });

  it("[CAT-10] leaves default values out of the query", async () => {
    const fn = mockFetch(200, page);
    await searchProducts({ sort: "recommended", page: 1 }, 12);
    expect(Object.fromEntries(new URL(fn.mock.calls[0][0]).searchParams)).toEqual({ page_size: "12" });
  });

  it("[CAT-10] a failing backend throws", async () => {
    mockFetch(400, { code: "validation", message: "x" });
    await expect(searchProducts({ sort: "recommended", page: 1 }, 12)).rejects.toThrow();
  });
});

describe("fetchAllProducts", () => {
  it("[CAT-10] walks every page until all products are collected", async () => {
    const fn = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ items: [{ slug: "a" }, { slug: "b" }], total: 3, page: 1, page_size: 2, facets: {} })))
      .mockResolvedValueOnce(new Response(JSON.stringify({ items: [{ slug: "c" }], total: 3, page: 2, page_size: 2, facets: {} })));
    vi.stubGlobal("fetch", fn);
    const all = await fetchAllProducts(2);
    expect(all.map((p) => p.slug)).toEqual(["a", "b", "c"]);
    expect(fn).toHaveBeenCalledTimes(2);
  });

  it("[CAT-10] stops on an empty page even if the total is wrong", async () => {
    const fn = vi.fn().mockResolvedValue(new Response(JSON.stringify({ items: [], total: 99, page: 1, page_size: 2, facets: {} })));
    vi.stubGlobal("fetch", fn);
    await expect(fetchAllProducts(2)).resolves.toEqual([]);
    expect(fn).toHaveBeenCalledTimes(1);
  });
});
