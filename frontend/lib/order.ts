import type { components } from "./api/schema";
import { intlTag, type Locale } from "./i18n";

type S = components["schemas"];
export type OrderView = S["OrderView"];
export type OrderStatus = S["OrderStatus"];
export type TimelineEntry = S["TimelineEntry"];

/** Same shape the API enforces for tracking tokens (256-bit, URL-safe). */
export const TOKEN_RE = /^[A-Za-z0-9_-]{32,128}$/;

const ZONE = "Asia/Jakarta";

/** Whole seconds until a server deadline, never negative. The deadline itself always comes from the API. */
export const remainingSeconds = (deadlineIso: string, nowMs: number): number => Math.max(0, Math.ceil((Date.parse(deadlineIso) - nowMs) / 1000));

const two = (n: number) => String(n).padStart(2, "0");

export function formatCountdown(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  return `${two(Math.floor(s / 3600))}:${two(Math.floor((s % 3600) / 60))}:${two(s % 60)}`;
}

export function formatMinSec(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  return `${Math.floor(s / 60)}:${two(s % 60)}`;
}

/** Server clock minus browser clock in ms, from the response Date header (1 s resolution). */
export function serverSkew(dateHeader: string | null, nowMs: number): number {
  const t = dateHeader ? Date.parse(dateHeader) : Number.NaN;
  return Number.isFinite(t) ? t - nowMs : 0;
}

function clock(iso: string): string {
  const parts = new Intl.DateTimeFormat("en-GB", { timeZone: ZONE, hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).formatToParts(new Date(iso));
  const get = (t: string) => parts.find((p) => p.type === t)?.value ?? "00";
  return `${get("hour")}:${get("minute")}`;
}

/** "Dec 22, 2026, 14:05 WIB": date in the page language, time always HH:mm. */
export function formatWib(iso: string, lang: Locale): string {
  const date = new Intl.DateTimeFormat(intlTag[lang], { timeZone: ZONE, day: "numeric", month: "short", year: "numeric" }).format(new Date(iso));
  return `${date}, ${clock(iso)} WIB`;
}

export const formatWibTime = (iso: string): string => `${clock(iso)} WIB`;

/** A datetime-local value is what the buyer typed in Jakarta time; undefined when blank or not that shape. */
export function localInputToIso(v: string): string | undefined {
  return /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(v) ? `${v}:00+07:00` : undefined;
}

export type Phase = "pay" | "expired" | "track";

export function phaseOf(status: OrderStatus): Phase {
  if (status === "AWAITING_PAYMENT" || status === "PAYMENT_REVIEW") return "pay";
  return status === "EXPIRED" ? "expired" : "track";
}

export type ClaimUi = { kind: "claim" } | { kind: "limit" } | { kind: "wait"; until: string } | { kind: "none" };

/** The claim area follows the API's claim state; this only picks which explanation to show when the button is off. */
export function claimUi(o: Pick<OrderView, "status" | "claim">, nowMs: number): ClaimUi {
  if (o.status !== "AWAITING_PAYMENT" && o.status !== "EXPIRED") return { kind: "none" };
  if (o.claim.can_claim) return { kind: "claim" };
  if (o.claim.claim_count >= 3) return { kind: "limit" };
  const next = o.claim.next_claim_at;
  if (next && Date.parse(next) > nowMs) return { kind: "wait", until: next };
  return { kind: "none" };
}

export type TimelineKey = "created" | OrderStatus;

export function timelineLabelKey(e: Pick<TimelineEntry, "from_status" | "to_status">): TimelineKey {
  return e.from_status === null && e.to_status === "AWAITING_PAYMENT" ? "created" : e.to_status;
}

export const maskedFallback = (v: string): string => (v.trim() ? v : "—");

/* Lookup form (ORD-10) */

export type LookupMethod = "email" | "phone";
export type LookupValues = { orderNumber: string; method: LookupMethod; email: string; phoneLast4: string };
export type LookupFields = { order?: "required" | "format"; email?: "required" | "format"; phone?: "required" | "format" };
export type LookupState = { values?: LookupValues; fields?: LookupFields; error?: "not_found" | "rate_limited" | "unavailable" | "no_answer" };

const str = (f: FormData, k: string) => (typeof f.get(k) === "string" ? (f.get(k) as string).trim() : "");

export function readLookup(f: FormData): LookupValues {
  return { orderNumber: str(f, "order_number").toUpperCase(), method: str(f, "method") === "phone" ? "phone" : "email", email: str(f, "email"), phoneLast4: str(f, "phone_last4") };
}

const NUMBER_RE = /^[A-Z]{2,6}-\d{6}-[A-Z0-9]{4}$/;
const EMAIL_RE = /^[^@\s]+@[^@\s]+\.[^@\s]+$/;

export function validateLookup(v: LookupValues): LookupFields {
  const e: LookupFields = {};
  if (!v.orderNumber) e.order = "required";
  else if (!NUMBER_RE.test(v.orderNumber)) e.order = "format";
  if (v.method === "email") {
    if (!v.email) e.email = "required";
    else if (!EMAIL_RE.test(v.email) || v.email.length > 254) e.email = "format";
  } else if (!v.phoneLast4) e.phone = "required";
  else if (!/^[0-9]{4}$/.test(v.phoneLast4)) e.phone = "format";
  return e;
}

/** Exactly one verification field, as the API requires. */
export function buildLookupBody(v: LookupValues): S["OrderLookupRequest"] {
  return v.method === "email" ? { order_number: v.orderNumber, email: v.email } : { order_number: v.orderNumber, phone_last4: v.phoneLast4 };
}

/** A wrong number and a wrong email/phone arrive as the same 404 and must stay one outcome (E-11). */
export function classifyLookup(status: number): "ok" | "not_found" | "rate_limited" | "unavailable" {
  if (status >= 200 && status < 300) return "ok";
  if (status === 404 || status === 400) return "not_found";
  return status === 429 ? "rate_limited" : "unavailable";
}
