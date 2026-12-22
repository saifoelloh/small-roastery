import type { CatalogParams } from "../catalog-query";
import type { PublicStore } from "../checkout";
import type { components } from "./schema";

export type PublicProduct = components["schemas"]["PublicProduct"];
export type Facets = components["schemas"]["Facets"];
export type SearchResult = {
  items: PublicProduct[];
  total: number;
  page: number;
  page_size: number;
  facets: Facets;
};
export type ProductFilter = {
  type?: components["schemas"]["ProductType"];
  series?: components["schemas"]["ProductSeries"];
  available?: boolean;
};

// Server-side only: the browser reaches the API through the same-origin /api rewrite instead.
function base(): string {
  return process.env.API_ORIGIN ?? "http://127.0.0.1:8080";
}

export async function searchProducts(params: CatalogParams, pageSize: number): Promise<SearchResult> {
  const url = new URL("/api/products", base());
  const set = (k: string, v: string | undefined) => v && url.searchParams.set(k, v);
  set("q", params.q);
  set("type", params.type);
  set("series", params.series);
  set("process", params.process);
  set("roast_level", params.roast_level);
  if (params.available) url.searchParams.set("available", "true");
  if (params.sort !== "recommended") url.searchParams.set("sort", params.sort);
  if (params.page > 1) url.searchParams.set("page", String(params.page));
  url.searchParams.set("page_size", String(pageSize));
  const res = await fetch(url.toString());
  if (!res.ok) throw new Error(`catalog request failed: ${res.status}`);
  return (await res.json()) as SearchResult;
}

export async function fetchProducts(filter: ProductFilter): Promise<PublicProduct[]> {
  const url = new URL("/api/products", base());
  if (filter.type) url.searchParams.set("type", filter.type);
  if (filter.series) url.searchParams.set("series", filter.series);
  if (filter.available) url.searchParams.set("available", "true");
  const res = await fetch(url.toString());
  if (!res.ok) throw new Error(`catalog request failed: ${res.status}`);
  return ((await res.json()) as { items: PublicProduct[] }).items;
}

/** Every public product, for the sitemap and llms.txt. */
export async function fetchAllProducts(pageSize = 48): Promise<PublicProduct[]> {
  const all: PublicProduct[] = [];
  for (let page = 1; page <= 100; page++) {
    const res = await searchProducts({ sort: "newest", page }, pageSize);
    all.push(...res.items);
    if (res.items.length === 0 || all.length >= res.total) break;
  }
  return all;
}

/** Returns null when the product does not exist or is not public. */
export async function fetchProduct(slug: string): Promise<PublicProduct | null> {
  const res = await fetch(new URL(`/api/products/${encodeURIComponent(slug)}`, base()).toString());
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(`product request failed: ${res.status}`);
  return (await res.json()) as PublicProduct;
}

/** Store info for server-rendered chrome (banner, footer); null when the API is unreachable so the page still renders. */
export async function fetchPublicStore(): Promise<PublicStore | null> {
  try {
    const res = await fetch(new URL("/api/store", base()).toString());
    return res.ok ? ((await res.json()) as PublicStore) : null;
  } catch {
    return null;
  }
}
