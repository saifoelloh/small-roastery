import type { Voucher, VoucherInput } from "./voucher-form";
export type VoucherStatus = "all" | "active" | "inactive";
export type VoucherListParams = { q?: string; status: VoucherStatus; page: number; size: number };

export const voucherStatuses: VoucherStatus[] = ["all", "active", "inactive"];
export const voucherPageSizes = [10, 20, 50, 100] as const;
const DEFAULT_SIZE = 20;

/** Reads the URL leniently: anything invalid falls back to its default instead of failing. */
export function parseVoucherList(sp: URLSearchParams): VoucherListParams {
  const q = sp.get("q")?.trim().slice(0, 100);
  const status = sp.get("status") as VoucherStatus;
  const page = Number(sp.get("page"));
  const size = Number(sp.get("size"));
  return {
    ...(q ? { q } : {}),
    status: voucherStatuses.includes(status) ? status : "all",
    page: Number.isInteger(page) && page >= 1 ? page : 1,
    size: (voucherPageSizes as readonly number[]).includes(size) ? size : DEFAULT_SIZE,
  };
}

export function voucherListHref(p: VoucherListParams): string {
  const q = new URLSearchParams();
  if (p.q) q.set("q", p.q);
  if (p.status !== "all") q.set("status", p.status);
  if (p.page > 1) q.set("page", String(p.page));
  if (p.size !== DEFAULT_SIZE) q.set("size", String(p.size));
  const s = q.toString();
  return s ? `/admin/vouchers?${s}` : "/admin/vouchers";
}

/** The API's is_active filter for a tab; undefined sends none. */
export const isActiveFilter = (s: VoucherStatus): boolean | undefined => (s === "all" ? undefined : s === "active");

/** The editable fields of a voucher as an update body, with changes applied; used to switch a voucher on or off. */
export function voucherToInput(v: Voucher, change: Partial<VoucherInput> = {}): VoucherInput {
  return {
    code: v.code, type: v.type, percent: v.percent, amount_idr: v.amount_idr, max_discount_idr: v.max_discount_idr, min_spend_idr: v.min_spend_idr,
    starts_at: v.starts_at, ends_at: v.ends_at, max_total_uses: v.max_total_uses, max_per_buyer: v.max_per_buyer, is_active: v.is_active, ...change,
  };
}
