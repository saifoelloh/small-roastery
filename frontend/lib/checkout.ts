import type { components } from "./api/schema";
import type { CartItem } from "./cart";
import { formatNumber } from "./format";
import { fmt, type Locale } from "./i18n";
import type { Dict } from "./i18n/dict";

type S = components["schemas"];
export type CreateOrderRequest = S["CreateOrderRequest"];
export type ShippingRate = S["ShippingRate"];
export type ShippingArea = S["ShippingArea"];
export type PublicStore = S["PublicStore"];
export type CourierClass = S["CourierClass"];
export type VoucherReason = S["VoucherInvalidReason"];
export type StockShortage = S["StockShortage"];
export type Totals = S["OrderTotals"];

/** The fake captcha verifier accepts exactly this token (PROVIDER_MODE=fake); the live widget replaces it later. */
export const FAKE_CAPTCHA_TOKEN = "dev-ok";
export const NOTE_MAX = 500;
export const AREA_MIN_QUERY = 3;
export const AREA_MAX_RESULTS = 20;

export type Values = {
  name: string;
  phone: string;
  email: string;
  address: string;
  postal: string;
  note: string;
};
export type FieldCode = "required" | "phone" | "email" | "length" | "postal" | "area" | "shipping";
export type FieldErrors = Partial<Record<keyof Values | "area" | "shipping", { code: FieldCode; min?: number; max?: number }>>;

const PHONE = /^(\+?62|0)8[1-9][0-9]{7,11}$/;
const EMAIL = /^[^@\s]+@[^@\s]+\.[^@\s]+$/;
const len = (s: string) => [...s].length;

/** Spaces, dots and dashes are formatting only; the API pattern sees digits and a leading +. */
export const cleanPhone = (raw: string): string => raw.replace(/[\s.()-]/g, "");

/** Client-side mirror of the order contract's field rules; the server stays the authority (CHK-04). */
export function validate(v: Values, areaId: string | null, hasRate: boolean): FieldErrors {
  const e: FieldErrors = {};
  const name = v.name.trim();
  if (!name) e.name = { code: "required" };
  else if (len(name) > 100) e.name = { code: "length", min: 1, max: 100 };
  const phone = cleanPhone(v.phone.trim());
  if (!phone) e.phone = { code: "required" };
  else if (!PHONE.test(phone) || phone.length < 8 || phone.length > 20) e.phone = { code: "phone" };
  const email = v.email.trim();
  if (!email) e.email = { code: "required" };
  else if (!EMAIL.test(email) || email.length < 3 || email.length > 254) e.email = { code: "email" };
  const address = v.address.trim();
  if (!address) e.address = { code: "required" };
  else if (len(address) < 10 || len(address) > 500) e.address = { code: "length", min: 10, max: 500 };
  // The postal code is asked for only once an area is chosen; before that its field is hidden (CHK-13).
  if (areaId && !v.postal.trim()) e.postal = { code: "required" };
  else if (areaId && !/^[0-9]{5}$/.test(v.postal.trim())) e.postal = { code: "postal" };
  if (!areaId) e.area = { code: "area" };
  else if (!hasRate) e.shipping = { code: "shipping" };
  if (len(v.note) > NOTE_MAX) e.note = { code: "length", min: 0, max: NOTE_MAX };
  return e;
}

/** Field ids in page order, so the error summary lists them top to bottom. */
export const FIELD_ORDER: (keyof Values | "area" | "shipping")[] = ["name", "phone", "email", "area", "address", "postal", "shipping", "note"];

export type OrderInput = {
  items: CartItem[];
  values: Values;
  areaId: string;
  rate: Pick<ShippingRate, "courier" | "service" | "class">;
  coords: { lat: number; lng: number } | null;
  voucher: string | null;
  captchaToken: string;
  /** The subtotal, discount and shipping on screen when the buyer presses the button (CHK-15). */
  expected: Totals;
};

/** Body for POST /api/orders. No price is sent: the server recomputes them and only compares them with `expected`. */
export function buildOrderRequest(i: OrderInput): CreateOrderRequest {
  const note = i.values.note.trim();
  const address: CreateOrderRequest["address"] = { text: i.values.address.trim(), postal_code: i.values.postal.trim(), destination_area_id: i.areaId };
  if (i.rate.class === "INSTANT" && i.coords) {
    address.dest_lat = i.coords.lat;
    address.dest_lng = i.coords.lng;
  }
  const req: CreateOrderRequest = {
    items: i.items.map((c) => ({ variant_id: c.variantId, qty: c.qty })),
    customer: { name: i.values.name.trim(), phone: cleanPhone(i.values.phone.trim()), email: i.values.email.trim() },
    address,
    shipping: { courier: i.rate.courier, service: i.rate.service, class: i.rate.class },
    captcha_token: i.captchaToken,
    expected: i.expected,
  };
  if (i.voucher) req.voucher_code = i.voucher;
  if (note) req.note = note;
  return req;
}

/** Idempotency-Key matching ^[A-Za-z0-9_-]{16,128}$ (CHK-05). */
export const newIdempotencyKey = (): string => `ck_${crypto.randomUUID().replaceAll("-", "")}`;

/** One key per checkout attempt: the same key on every retry, a new one only when asked (after a conflict). */
export function keyHolder(generate: () => string = newIdempotencyKey) {
  let key = generate();
  return { current: () => key, renew: () => (key = generate()) };
}

export type OrderErrorCode =
  | "validation"
  | "captcha_failed"
  | "store_closed"
  | "daily_cap_full"
  | "out_of_stock"
  | "idempotency_conflict"
  | "voucher_invalid"
  | "shipping_unavailable"
  | "rate_limited"
  | "unique_code_exhausted"
  | "total_changed"
  | "unknown";

const CODES: readonly string[] = ["validation", "captcha_failed", "store_closed", "daily_cap_full", "out_of_stock", "idempotency_conflict", "voucher_invalid", "shipping_unavailable", "rate_limited", "unique_code_exhausted", "total_changed"];

export type OrderFailure = { code: OrderErrorCode; shortages: StockShortage[]; voucherReason?: VoucherReason; retryAfter?: number; network?: boolean; totals?: Totals };

const REASONS: readonly string[] = ["not_found", "inactive", "not_started", "expired", "min_spend", "quota_exhausted", "per_buyer_limit"];

const TOTAL_KEYS = ["subtotal_idr", "discount_idr", "shipping_idr"] as const;
const readTotals = (v: unknown): Totals | undefined => {
  if (typeof v !== "object" || v === null) return undefined;
  const o = v as Record<string, unknown>;
  return TOTAL_KEYS.every((k) => Number.isInteger(o[k]) && (o[k] as number) >= 0) ? (Object.fromEntries(TOTAL_KEYS.map((k) => [k, o[k]])) as Totals) : undefined;
};

/** Reads an error response. Only the stable `code` and structured detail are used; the server's text is never shown. */
export function parseOrderFailure(status: number, body: unknown, retryAfterHeader?: string | null): OrderFailure {
  const o = typeof body === "object" && body !== null ? (body as Record<string, unknown>) : {};
  let code: OrderErrorCode = typeof o.code === "string" && CODES.includes(o.code) ? (o.code as OrderErrorCode) : "unknown";
  if (code === "unknown" && status === 429) code = "rate_limited";
  // Without the new amounts there is nothing to ask the buyer to approve.
  const totals = code === "total_changed" ? readTotals(o.totals) : undefined;
  if (code === "total_changed" && !totals) code = "unknown";
  const shortages = Array.isArray(o.shortages) ? (o.shortages as StockShortage[]) : [];
  const reason = typeof o.voucher_reason === "string" && REASONS.includes(o.voucher_reason) ? (o.voucher_reason as VoucherReason) : undefined;
  const bodySeconds = typeof o.retry_after_seconds === "number" ? o.retry_after_seconds : undefined;
  const header = retryAfterHeader ? Number.parseInt(retryAfterHeader, 10) : Number.NaN;
  const retryAfter = bodySeconds ?? (Number.isFinite(header) && header >= 0 ? header : undefined);
  return { code, shortages, voucherReason: reason, retryAfter, ...(totals ? { totals } : {}) };
}

/** Units still available per shortage line, keyed by variant, so the cart rows that ran short can be marked (CHK-14). */
export const shortageQty = (shortages: StockShortage[]): Record<string, number> => Object.fromEntries(shortages.map((s) => [s.variant_id, s.available_qty]));

export type TotalChange = { key: keyof Totals; from: number; to: number };

/** The parts of the total that differ, in the order the summary lists them. */
export function totalChanges(from: Totals, to: Totals): TotalChange[] {
  return TOTAL_KEYS.filter((k) => from[k] !== to[k]).map((key) => ({ key, from: from[key], to: to[key] }));
}

export const totalOf = (t: Totals): number => displayTotal(t.subtotal_idr, t.discount_idr, t.shipping_idr);

/** Whole rupiah for display only: subtotal - discount + shipping. The order response carries the authoritative figures. */
export const displayTotal = (subtotal: number, discount: number, shipping: number): number => Math.max(0, subtotal - discount) + shipping;

/** "62..." digits for wa.me from the store setting; null when the setting is empty or not a phone number. */
export function whatsappLink(raw: string, text?: string): string | null {
  let d = raw.replace(/\D/g, "");
  if (d.startsWith("0")) d = `62${d.slice(1)}`;
  if (d.length < 9) return null;
  return `https://wa.me/${d}${text ? `?text=${encodeURIComponent(text)}` : ""}`;
}

/** Waits are shown in seconds up to two minutes, then in whole minutes (rounded up). */
export function waitParts(seconds: number): { unit: "seconds" | "minutes"; n: number } {
  const s = Math.max(0, Math.ceil(seconds));
  return s <= 120 ? { unit: "seconds", n: s } : { unit: "minutes", n: Math.ceil(s / 60) };
}

/** "2026-12-23" as a calendar date, weekday included, with no time zone shift. */
export function formatShipDate(isoDate: string, intlTag: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(isoDate);
  if (!m) return isoDate;
  const d = new Date(Date.UTC(+m[1], +m[2] - 1, +m[3]));
  return new Intl.DateTimeFormat(intlTag, { weekday: "long", day: "numeric", month: "short", year: "numeric", timeZone: "UTC" }).format(d);
}

const ETD_UNITS: Record<Locale, Record<string, string> | null> = { en: null, id: { day: "hari", hour: "jam", hr: "jam", minute: "menit", min: "menit" } };

/** Courier ETD text ("2 - 3 days", "1 - 3 Hours") with its unit words in the page language; English is shown as sent. */
export function localizeEtd(etd: string, lang: Locale): string {
  const units = ETD_UNITS[lang];
  if (!units) return etd;
  return etd.replace(/(?<=\d\s*)(day|hour|hr|minute|min)s?\b/gi, (_, u: string) => units[u.toLowerCase()]);
}

/** Ship days (ISO 1 = Monday .. 7 = Sunday) as a localized list; `names[0]` is Monday. Runs of 3+ days become "Mon-Sat". */
export function describeDays(days: number[], names: string[], to: string): string {
  const sorted = [...new Set(days)].sort((a, b) => a - b);
  const parts: string[] = [];
  for (let i = 0; i < sorted.length; ) {
    let j = i;
    while (j + 1 < sorted.length && sorted[j + 1] === sorted[j] + 1) j++;
    parts.push(j - i >= 2 ? `${names[sorted[i] - 1]}${to}${names[sorted[j] - 1]}` : sorted.slice(i, j + 1).map((d) => names[d - 1]).join(", "));
    i = j + 1;
  }
  return parts.join(", ");
}

/** The promise sentence per class, composed here from the store's structured fields (the API's own text is English only). */
export function promiseText(cls: CourierClass, store: PublicStore | null, t: Dict["checkout"]): string | null {
  if (!store) return null;
  const p = store.shipping_promise;
  if (cls === "INSTANT") return fmt(t.promiseInstant, { days: describeDays(p.instant.ship_days, t.days, t.daysTo), from: p.instant.window_start, to: p.instant.window_end });
  return fmt(t.promiseRegular, { days: describeDays(p.regular.ship_days, t.days, t.daysTo), cutoff: p.regular.cutoff });
}

export const rateKey = (r: Pick<ShippingRate, "courier" | "service" | "class">): string => `${r.class}|${r.courier}|${r.service}`;

/** The postal code an area supplies when it is exactly five digits, else null (the buyer then types one). */
export function areaPostal(area: Pick<ShippingArea, "postal_code"> | null): string | null {
  const p = area?.postal_code ?? "";
  return /^[0-9]{5}$/.test(p) ? p : null;
}

/** The rate to select once rates load: the buyer's own choice while it is still offered, else the cheapest regular courier (the cheapest of all when none is regular). */
export function preselectRate(rates: ShippingRate[], picked: string | null): string | null {
  if (picked && rates.some((r) => rateKey(r) === picked)) return picked;
  const regular = rates.filter((r) => r.class === "REGULAR");
  const best = (regular.length > 0 ? regular : rates).reduce<ShippingRate | null>((a, r) => (a && a.cost_idr <= r.cost_idr ? a : r), null);
  return best ? rateKey(best) : null;
}

/** How payment works, shown under the total: manual transfer plus a unique code, with the usual range when the store data has it (CHK-10). */
export function transferNote(store: PublicStore | null, t: Dict["checkout"], lang: Locale): string {
  const r = store?.unique_code_range;
  return r ? fmt(t.payNote, { min: formatNumber(r.min, lang), max: formatNumber(r.max, lang) }) : t.payNoteNoRange;
}
