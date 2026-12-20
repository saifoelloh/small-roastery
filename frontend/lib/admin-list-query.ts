export type AdminStatus = "all" | "active" | "archived" | "inactive";
export type AdminSort = "newest" | "name";
export type AdminListParams = { q?: string; status: AdminStatus; sort: AdminSort; page: number; size: number };

export const adminStatuses: AdminStatus[] = ["all", "active", "archived", "inactive"];
export const adminSorts: AdminSort[] = ["newest", "name"];
export const adminPageSizes = [10, 20, 50, 100] as const;
const DEFAULT_SIZE = 20;

/** Reads the URL leniently: anything invalid falls back to its default instead of failing. */
export function parseAdminListParams(sp: URLSearchParams): AdminListParams {
  const q = sp.get("q")?.trim().slice(0, 100);
  const status = sp.get("status") as AdminStatus;
  const sort = sp.get("sort") as AdminSort;
  const page = Number(sp.get("page"));
  const size = Number(sp.get("size"));
  return {
    ...(q ? { q } : {}),
    status: adminStatuses.includes(status) ? status : "all",
    sort: adminSorts.includes(sort) ? sort : "newest",
    page: Number.isInteger(page) && page >= 1 ? page : 1,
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
