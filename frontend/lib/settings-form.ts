import type { components } from "./api/schema";
import { wholeNumber } from "./number-input";

export type Settings = components["schemas"]["Settings"];
export type SettingsUpdate = components["schemas"]["SettingsUpdate"];
type BankAccount = components["schemas"]["BankAccount"];

export const MAX_BANKS = 5;

export type BankRow = { key: string; bank: string; account_number: string; account_name: string };

/** code: which rule failed; min/max fill the message for "range". */
export type FieldError = { code: "required" | "integer" | "number" | "range" | "format" | "whatsapp" | "flatCost" | "time" | "window" | "days" | "codesOrder" | "extOrder" | "accountNumber" | "tooMany"; min?: number; max?: number };
export type FieldErrors = Record<string, FieldError>;

const blankRow = (key: string): BankRow => ({ key, bank: "", account_number: "", account_name: "" });

/** The stored accounts as editable rows; an empty list still shows one blank row. */
export function toBankRows(accounts: BankAccount[], nextKey: () => string): BankRow[] {
  return accounts.length ? accounts.map((a) => ({ key: nextKey(), ...a })) : [blankRow(nextKey())];
}

export function addBankRow(rows: BankRow[], key: string): BankRow[] {
  return rows.length >= MAX_BANKS ? rows : [...rows, blankRow(key)];
}

export function removeBankRow(rows: BankRow[], key: string): BankRow[] {
  return rows.length <= 1 || !rows.some((r) => r.key === key) ? rows : rows.filter((r) => r.key !== key);
}

const text = (d: FormData, k: string) => String(d.get(k) ?? "").trim();
const len = (s: string) => [...s].length;

const PREFIX = /^[A-Z]{2,6}$/;
const POSTAL = /^[0-9]{5}$/;
const ACCOUNT = /^[0-9][0-9 .-]*[0-9]$/;
const WHATSAPP = /^(\+?62|0)8[1-9][0-9]{7,11}$/;
const TIME = /^([01][0-9]|2[0-3]):[0-5][0-9]$/;

/** Collects errors and parsed numbers while walking the form. */
class Reader {
  errors: FieldErrors = {};
  constructor(private d: FormData) {}

  fail(name: string, e: FieldError) {
    this.errors[name] ??= e;
  }

  /** Parses a number field; returns undefined (and records the error) when it is not usable. */
  num(name: string, min: number, max: number, whole = true): number | undefined {
    const raw = text(this.d, name);
    if (raw === "") return void this.fail(name, { code: "required" });
    const n = whole ? wholeNumber(raw) : Number(raw);
    if (!Number.isFinite(n)) return void this.fail(name, { code: "number" });
    if (whole && !Number.isInteger(n)) return void this.fail(name, { code: "integer" });
    if (n < min || n > max) return void this.fail(name, { code: "range", min, max });
    return n;
  }

  /** Required single-line text with a length limit. */
  str(name: string, max: number, required = true): string {
    const v = text(this.d, name);
    if (required && v === "") this.fail(name, { code: "required" });
    else if (len(v) > max) this.fail(name, { code: "range", min: 0, max });
    return v;
  }

  time(name: string): string | undefined {
    const v = text(this.d, name);
    if (v === "") return void this.fail(name, { code: "required" });
    if (!TIME.test(v)) return void this.fail(name, { code: "time" });
    return v;
  }

  days(name: string): number[] {
    const ds = [...new Set(this.d.getAll(name).map(Number))].filter((n) => Number.isInteger(n) && n >= 1 && n <= 7).sort((a, b) => a - b);
    if (ds.length === 0) this.fail(name, { code: "days" });
    return ds;
  }
}

function banks(r: Reader, rows: BankRow[]): BankAccount[] {
  const filled = rows.filter((x) => [x.bank, x.account_number, x.account_name].some((v) => v.trim() !== ""));
  if (filled.length > MAX_BANKS) r.fail("bank_list", { code: "tooMany", max: MAX_BANKS });
  // With nothing filled in, point at the first row so focus lands where the owner has to type.
  const use = filled.length ? filled : rows.slice(0, 1);
  return use.map((row) => {
    const bank = row.bank.trim();
    const number = row.account_number.trim();
    const name = row.account_name.trim();
    const f = (field: string) => `bank_${row.key}_${field}`;
    if (bank === "") r.fail(f("bank"), { code: "required" });
    else if (len(bank) > 40) r.fail(f("bank"), { code: "range", min: 0, max: 40 });
    if (name === "") r.fail(f("account_name"), { code: "required" });
    else if (len(name) > 100) r.fail(f("account_name"), { code: "range", min: 0, max: 100 });
    if (number === "") r.fail(f("account_number"), { code: "required" });
    else if (len(number) < 5 || len(number) > 30 || !ACCOUNT.test(number)) r.fail(f("account_number"), { code: "accountNumber", min: 5, max: 30 });
    return { bank, account_number: number, account_name: name };
  });
}

/** "+62…" and "08…" with spaces, dots, dashes or parentheses are fine; the server stores one canonical form. */
function whatsapp(d: FormData, r: Reader): string {
  const raw = text(d, "whatsapp_number");
  if (raw !== "" && !WHATSAPP.test(raw.replace(/[ ().-]/g, ""))) r.fail("whatsapp_number", { code: "whatsapp" });
  return raw;
}

/**
 * Reads the whole settings form. Rules mirror the server (which stays authoritative) so mistakes
 * show next to the field instead of as one failed save.
 */
export function buildSettingsUpdate(data: FormData, bankRows: BankRow[]): { update: SettingsUpdate } | { errors: FieldErrors } {
  const r = new Reader(data);

  const bank_accounts = banks(r, bankRows);
  const prefix = text(data, "order_prefix").toUpperCase();
  if (!PREFIX.test(prefix)) r.fail("order_prefix", { code: "format" });
  const announcement = r.str("announcement", 500, false);
  const announcement_en = r.str("announcement_en", 500, false);

  const postal = text(data, "origin_postal_code");
  if (postal !== "" && !POSTAL.test(postal)) r.fail("origin_postal_code", { code: "format" });
  const origin = { area_id: r.str("origin_area_id", 100), address: r.str("origin_address", 300), ...(postal ? { postal_code: postal } : {}) };

  const flatEnabled = data.get("flat_enabled") === "on";
  const flatCost = r.num("flat_cost", 0, 1_000_000);
  if (flatEnabled && flatCost === 0) r.fail("flat_cost", { code: "flatCost" });
  const flat = { enabled: flatEnabled, cost_idr: flatCost ?? 0, label: r.str("flat_label", 60) };

  const start = r.time("instant_start");
  const end = r.time("instant_end");
  if (start && end && start >= end) r.fail("instant_end", { code: "window" });
  const instant = { window_start: start ?? "", window_end: end ?? "", ship_days: r.days("instant_days") };
  const regular = { cutoff: r.time("regular_cutoff") ?? "", ship_days: r.days("regular_days") };

  const cMin = r.num("code_min", 1, 9999);
  const cMax = r.num("code_max", 1, 9999);
  const eMin = r.num("code_ext_min", 1, 99999);
  const eMax = r.num("code_ext_max", 1, 99999);
  if (cMin !== undefined && cMax !== undefined && cMin > cMax) r.fail("code_max", { code: "codesOrder" });
  if (cMax !== undefined && eMin !== undefined && eMin <= cMax) r.fail("code_ext_min", { code: "extOrder" });
  if (eMin !== undefined && eMax !== undefined && eMax < eMin) r.fail("code_ext_max", { code: "extOrder" });

  const update: SettingsUpdate = {
    bank_accounts,
    origin,
    packaging_tare_g: r.num("packaging_tare_g", 0, 5000),
    box_dims: { length_cm: r.num("box_length", 1, 200) ?? 0, width_cm: r.num("box_width", 1, 200) ?? 0, height_cm: r.num("box_height", 1, 200) ?? 0 },
    payment_ttl_hours: r.num("payment_ttl_hours", 1, 168),
    daily_order_cap: r.num("daily_order_cap", 1, 1000),
    shrink_default_pct: { filter: r.num("shrink_filter", 0, 50, false) ?? 0, espresso: r.num("shrink_espresso", 0, 50, false) ?? 0 },
    rest_days: r.num("rest_days", 0, 30),
    store_open: data.get("store_open") === "on",
    announcement,
    announcement_en,
    flat_rate_fallback: flat,
    shipping_promise: { instant, regular },
    instant_rounding: r.num("instant_rounding", 1, 100000),
    claim_extension_hours: r.num("claim_extension_hours", 0, 48),
    claim_undo_seconds: r.num("claim_undo_seconds", 0, 3600),
    order_prefix: prefix,
    whatsapp_number: whatsapp(data, r),
    pirt_number: r.str("pirt_number", 60, false),
    completed_after_days: r.num("completed_after_days", 1, 60),
    rate_cache_ttl_h: r.num("rate_cache_ttl_h", 1, 168),
    unique_code_range: { min: cMin ?? 0, max: cMax ?? 0, extended_min: eMin ?? 0, extended_max: eMax ?? 0 },
  };
  return Object.keys(r.errors).length ? { errors: r.errors } : { update };
}
