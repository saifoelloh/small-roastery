export type AdminStatus = "all" | "active" | "archived" | "inactive";
export type AdminSort = "newest" | "name";
export type AdminListParams = { q?: string; status: AdminStatus; sort: AdminSort; page: number; size: number };

export const adminStatuses: AdminStatus[] = ["all", "active", "archived", "inactive"];
export const adminSorts: AdminSort[] = ["newest", "name"];
export const adminPageSizes = [10, 20, 50, 100] as const;
const DEFAULT_SIZE = 20;

export function parsePage(raw: string | null): number {
  const n = Number(raw);
  return Number.isInteger(n) && n >= 1 ? n : 1;
}

/** Reads the URL leniently: anything invalid falls back to its default instead of failing. */
export function parseAdminListParams(sp: URLSearchParams): AdminListParams {
  const q = sp.get("q")?.trim().slice(0, 100);
  const status = sp.get("status") as AdminStatus;
  const sort = sp.get("sort") as AdminSort;
  const size = Number(sp.get("size"));
  return {
    ...(q ? { q } : {}),
    status: adminStatuses.includes(status) ? status : "all",
    sort: adminSorts.includes(sort) ? sort : "newest",
    page: parsePage(sp.get("page")),
    size: (adminPageSizes as readonly number[]).includes(size) ? size : DEFAULT_SIZE,
  };
}

export function adminListHref(p: AdminListParams): string {
  const q = new URLSearchParams();
  if (p.q) q.set("q", p.q);
  if (p.status !== "all") q.set("status", p.status);
  if (p.sort !== "newest") q.set("sort", p.sort);
  if (p.page > 1) q.set("page", String(p.page));
  if (p.size !== DEFAULT_SIZE) q.set("size", String(p.size));
  const s = q.toString();
  return s ? `/admin/products?${s}` : "/admin/products";
}
