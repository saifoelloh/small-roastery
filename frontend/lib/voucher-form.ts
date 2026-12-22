import type { components } from "./api/schema";
import { localInputToIso } from "./order";
import { wholeNumber } from "./number-input";

type S = components["schemas"];
export type Voucher = S["Voucher"];
export type VoucherInput = S["VoucherInput"];
export type VoucherType = S["VoucherType"];

export type VoucherError = { code: "required" | "integer" | "number" | "range" | "format" | "date" | "order" | "belowUsed"; min?: number; max?: number };
export type VoucherErrors = Record<string, VoucherError>;
type Built = { input: VoucherInput } | { errors: VoucherErrors };

const MAX_MONEY = 100_000_000;
const text = (d: FormData, k: string) => String(d.get(k) ?? "").trim();
const TYPES: VoucherType[] = ["PERCENT", "FIXED", "SHIPPING"];

/** Reads the voucher form. Rules mirror the server (which stays authoritative); fields that do not apply to the type are sent as null. */
export function buildVoucherInput(d: FormData, opts: { usedCount?: number } = {}): Built {
  const errors: VoucherErrors = {};
  const fail = (name: string, e: VoucherError) => {
    errors[name] ??= e;
    return null;
  };

  function int(name: string, min: number, max: number, required: boolean): number | null {
    const raw = text(d, name);
    if (raw === "") {
      if (required) fail(name, { code: "required" });
      return null;
    }
    const n = wholeNumber(raw);
    if (!Number.isFinite(n)) return fail(name, { code: "number" });
    if (!Number.isInteger(n)) return fail(name, { code: "integer" });
    if (n < min || n > max) return fail(name, { code: "range", min, max });
    return n;
  }

  function when(name: string): { iso: string | null; ms: number } {
    const raw = text(d, name);
    if (raw === "") return { iso: null, ms: NaN };
    const iso = localInputToIso(raw);
    const rolled = iso && !Number.isNaN(Date.parse(iso)) && isoToLocalInput(iso) === raw;
    if (!iso || !rolled) {
      fail(name, { code: "date" });
      return { iso: null, ms: NaN };
    }
    return { iso, ms: Date.parse(iso) };
  }

  const code = text(d, "code").toUpperCase();
  if (!code) fail("code", { code: "required" });
  else if ([...code].length < 3 || [...code].length > 32) fail("code", { code: "range", min: 3, max: 32 });
  else if (!/^[A-Z0-9_-]+$/.test(code)) fail("code", { code: "format" });

  const type = text(d, "type") as VoucherType;
  if (!TYPES.includes(type)) fail("type", { code: "required" });

  const percent = type === "PERCENT" ? int("percent", 1, 100, true) : null;
  const amount = type === "FIXED" ? int("amount_idr", 1, MAX_MONEY, true) : null;
  const cap = type === "PERCENT" || type === "SHIPPING" ? int("max_discount_idr", 1, MAX_MONEY, false) : null;
  const min_spend_idr = int("min_spend_idr", 0, 1_000_000_000, false) ?? 0;
  const start = when("starts_at");
  const end = when("ends_at");
  if (start.iso && end.iso && !(end.ms > start.ms)) fail("ends_at", { code: "order" });
  const max_total_uses = int("max_total_uses", 1, 1_000_000, false);
  if (max_total_uses !== null && opts.usedCount && max_total_uses < opts.usedCount) fail("max_total_uses", { code: "belowUsed", min: opts.usedCount });
  const max_per_buyer = int("max_per_buyer", 1, 1000, false);

  if (Object.keys(errors).length) return { errors };
  return {
    input: {
      code, type, percent, amount_idr: amount, max_discount_idr: cap, min_spend_idr,
      starts_at: start.iso, ends_at: end.iso, max_total_uses, max_per_buyer, is_active: d.get("is_active") === "on",
    },
  };
}

/** An API instant as the Jakarta wall time a datetime-local field expects; "" when open. */
export function isoToLocalInput(iso: string | null | undefined): string {
  if (!iso) return "";
  const parts = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).formatToParts(new Date(iso));
  const g = (t: string) => parts.find((p) => p.type === t)?.value ?? "00";
  return `${g("year")}-${g("month")}-${g("day")}T${g("hour")}:${g("minute")}`;
}

export type VoucherState = "active" | "inactive" | "not_started" | "expired" | "quota_exhausted";

/** Display only: the same reasons the buyer sees (DSC-03), from the stored fields. The server decides at checkout. */
export function voucherState(v: Pick<Voucher, "is_active" | "starts_at" | "ends_at" | "max_total_uses" | "used_count">, nowMs: number): VoucherState {
  if (!v.is_active) return "inactive";
  if (v.starts_at && Date.parse(v.starts_at) > nowMs) return "not_started";
  if (v.ends_at && Date.parse(v.ends_at) <= nowMs) return "expired";
  if (v.max_total_uses != null && v.used_count >= v.max_total_uses) return "quota_exhausted";
  return "active";
}
