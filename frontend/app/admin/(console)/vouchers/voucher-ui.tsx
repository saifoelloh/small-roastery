import { formatRupiah } from "@/lib/format";
import { fmt, type Locale } from "@/lib/i18n";
import type { Dict } from "@/lib/i18n/dict";
import type { Voucher, VoucherState } from "@/lib/voucher-form";

export type VoucherText = Dict["admin"]["vouchers"];

const tone: Record<VoucherState, string> = {
  active: "bg-green-100 text-green-900",
  inactive: "bg-sand text-bean",
  not_started: "bg-amber-100 text-amber-900",
  expired: "bg-red-100 text-red-900",
  quota_exhausted: "bg-red-100 text-red-900",
};

export function StateBadge({ state, text }: { state: VoucherState; text: VoucherText["state"] }) {
  return <span className={`inline-flex shrink-0 items-center rounded-full px-3 py-1 text-xs font-medium ${tone[state]}`}>{text[state]}</span>;
}

/** What the buyer gets, in words. */
export function offerText(x: Pick<Voucher, "type" | "percent" | "amount_idr" | "max_discount_idr">, v: VoucherText, lang: Locale): string {
  const cap = x.max_discount_idr != null ? formatRupiah(x.max_discount_idr, lang) : null;
  if (x.type === "PERCENT") return cap ? fmt(v.percentCap, { percent: x.percent ?? 0, cap }) : fmt(v.percent, { percent: x.percent ?? 0 });
  if (x.type === "FIXED") return fmt(v.fixed, { amount: formatRupiah(x.amount_idr ?? 0, lang) });
  return cap ? fmt(v.shippingCap, { cap }) : v.shipping;
}
