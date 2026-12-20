import type { Locale } from "./i18n";

export type Sort = "recommended" | "newest" | "price_asc" | "price_desc" | "name";
export type CatalogParams = {
  q?: string;
  type?: "FILTER" | "ESPRESSO";
  series?: "DAILY" | "LIMITED";
  process?: string;
  roast_level?: string;
  available?: boolean;
  sort: Sort;
  page: number;
};

export const sorts: Sort[] = ["recommended", "newest", "price_asc", "price_desc", "name"];

type RawParams = { [key: string]: string | string[] | undefined };

const first = (v: string | string[] | undefined) => (Array.isArray(v) ? v[0] : v);

/** Reads URL params leniently: anything invalid falls back to the default instead of failing. */
export function parseCatalogParams(sp: RawParams): CatalogParams {
  const out: CatalogParams = { sort: "recommended", page: 1 };
  const q = first(sp.q)?.trim().slice(0, 100);
  if (q) out.q = q;
  const type = first(sp.type);
  if (type === "FILTER" || type === "ESPRESSO") out.type = type;
  const series = first(sp.series);
  if (series === "DAILY" || series === "LIMITED") out.series = series;
  const process = first(sp.process)?.trim().slice(0, 60);
  if (process) out.process = process;
  const roast = first(sp.roast_level)?.trim().slice(0, 60);
  if (roast) out.roast_level = roast;
  if (first(sp.available) === "true") out.available = true;
  const sort = first(sp.sort);
  if (sort && (sorts as string[]).includes(sort)) out.sort = sort as Sort;
  const page = Number(first(sp.page));
  if (Number.isInteger(page) && page >= 1) out.page = page;
  return out;
}

/** The filter and sort params as a query, without the page. */
export function catalogQuery(p: CatalogParams): URLSearchParams {
  const q = new URLSearchParams();
  if (p.q) q.set("q", p.q);
  if (p.type) q.set("type", p.type);
  if (p.series) q.set("series", p.series);
  if (p.process) q.set("process", p.process);
  if (p.roast_level) q.set("roast_level", p.roast_level);
  if (p.available) q.set("available", "true");
  if (p.sort !== "recommended") q.set("sort", p.sort);
  return q;
}

export function catalogHref(p: CatalogParams, lang: Locale): string {
  const q = catalogQuery(p);
  if (p.page > 1) q.set("page", String(p.page));
  const s = q.toString();
  return s ? `/${lang}/coffee?${s}` : `/${lang}/coffee`;
}

/** Applies a change; any change other than the page itself returns to page 1. */
export function withChange(p: CatalogParams, patch: Partial<CatalogParams>): CatalogParams {
  return { ...p, page: 1, ...patch };
}

export type FilterChip = { kind: "q" | "type" | "series" | "process" | "roast_level" | "available"; value: string; removeHref: string };

export function activeFilters(p: CatalogParams, lang: Locale): FilterChip[] {
  const chips: FilterChip[] = [];
  const add = (kind: FilterChip["kind"], value: string, patch: Partial<CatalogParams>) =>
    chips.push({ kind, value, removeHref: catalogHref(withChange(p, patch), lang) });
  if (p.q) add("q", p.q, { q: undefined });
  if (p.type) add("type", p.type, { type: undefined });
  if (p.series) add("series", p.series, { series: undefined });
  if (p.process) add("process", p.process, { process: undefined });
  if (p.roast_level) add("roast_level", p.roast_level, { roast_level: undefined });
  if (p.available) add("available", "true", { available: undefined });
  return chips;
}
