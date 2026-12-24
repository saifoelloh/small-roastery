import { Reader, type InvErrors } from "./inventory-form";
import type { components } from "./api/schema";

type S = components["schemas"];
export type OrderStatus = S["OrderStatus"];
export type OrderAction = S["OrderAction"];
/** The actions that are state transitions; edit_shipment and edit_address are field edits with their own forms. */
export type TransitionAction = Exclude<OrderAction, "edit_shipment" | "edit_address">;
export type AdminOrder = S["AdminOrder"];
export type AdminOrderSummary = S["AdminOrderSummary"];
export type DuplicateRef = S["DuplicateOrderRef"];
export type NoteInput = { note?: string };
export type ShipmentInput = S["ShipmentInput"];
export type AddressInput = S["AddressTextInput"];
export type OrderErrors = InvErrors;
type Built<T> = { input: T } | { errors: OrderErrors };

/** undefined is the "All" tab; PAYMENT_REVIEW is first because the queue lists it first (PAY-13). */
export const orderTabs: (OrderStatus | undefined)[] = [undefined, "PAYMENT_REVIEW", "AWAITING_PAYMENT", "PAID", "PROCESSING", "SHIPPED", "COMPLETED", "EXPIRED", "REFUND_REQUIRED", "REFUNDED"];

const STATUSES = new Set<string>(orderTabs.filter((s): s is OrderStatus => !!s));
export const orderPageSizes = [10, 20, 50, 100] as const;
const DEFAULT_SIZE = 20;
const MAX_AMOUNT = 1_000_000_000;

export type OrderListParams = { status?: OrderStatus; q?: string; amount?: number; page: number; size: number };

/** Reads the URL leniently: anything invalid falls back to its default instead of failing. */
export function parseOrderList(sp: URLSearchParams): OrderListParams {
  const status = sp.get("status") ?? "";
  const q = sp.get("q")?.trim().slice(0, 100);
  const amount = Number(sp.get("amount"));
  const page = Number(sp.get("page"));
  const size = Number(sp.get("size"));
  return {
    ...(STATUSES.has(status) ? { status: status as OrderStatus } : {}),
    ...(q ? { q } : {}),
    ...(Number.isInteger(amount) && amount >= 1 && amount <= MAX_AMOUNT ? { amount } : {}),
    page: Number.isInteger(page) && page >= 1 ? page : 1,
    size: (orderPageSizes as readonly number[]).includes(size) ? size : DEFAULT_SIZE,
  };
}

export function orderListHref(p: OrderListParams): string {
  const q = new URLSearchParams();
  if (p.status) q.set("status", p.status);
  if (p.q) q.set("q", p.q);
  if (p.amount) q.set("amount", String(p.amount));
  if (p.page > 1) q.set("page", String(p.page));
  if (p.size !== DEFAULT_SIZE) q.set("size", String(p.size));
  const s = q.toString();
  return s ? `/admin/orders?${s}` : "/admin/orders";
}

/** Query string for GET /api/admin/orders. */
export function orderListQuery(p: OrderListParams): string {
  const q = new URLSearchParams({ page: String(p.page), page_size: String(p.size) });
  if (p.status) q.set("status", p.status);
  if (p.amount) q.set("amount", String(p.amount));
  if (p.q) q.set("q", p.q);
  return q.toString();
}

/** A plain 4 to 10 digit number (dots, commas, "Rp" allowed) is an exact transfer amount (PAY-07); anything else is a text search. */
export function classifySearch(raw: string): { q?: string; amount?: number } {
  const text = raw.trim();
  if (!text) return {};
  // A trailing ",00", ".00" or ",-" is how banks print whole rupiah; any other decimals are not an amount.
  const whole = text.replace(/^rp\.?\s*/i, "").replace(/(?:[.,]00|,-)$/, "");
  const digits = whole.replace(/[.,\s]/g, "");
  if (!/[.,]\d{1,2}$/.test(whole) && /^[1-9]\d{3,9}$/.test(digits)) {
    const n = Number(digits);
    if (n <= MAX_AMOUNT) return { amount: n };
  }
  return { q: text.slice(0, 100) };
}

export type ActionSpec = {
  action: TransitionAction;
  /** "post" is POST /{action}; "ship" is the shipment form. */
  kind: "post" | "ship";
  /** URL segment of the order endpoint. */
  path: string;
  note: "none" | "optional" | "required";
  confirm: boolean;
  tone: "primary" | "plain" | "danger";
};

export const actionSpecs: Record<TransitionAction, ActionSpec> = {
  approve: { action: "approve", kind: "post", path: "approve", note: "optional", confirm: true, tone: "primary" },
  return_to_pending: { action: "return_to_pending", kind: "post", path: "return-to-pending", note: "required", confirm: true, tone: "plain" },
  recover: { action: "recover", kind: "post", path: "recover", note: "optional", confirm: true, tone: "primary" },
  process: { action: "process", kind: "post", path: "process", note: "optional", confirm: false, tone: "primary" },
  ship: { action: "ship", kind: "ship", path: "shipment", note: "none", confirm: false, tone: "primary" },
  refund_required: { action: "refund_required", kind: "post", path: "refund-required", note: "optional", confirm: true, tone: "danger" },
  refunded: { action: "refunded", kind: "post", path: "refunded", note: "required", confirm: true, tone: "primary" },
  complete: { action: "complete", kind: "post", path: "complete", note: "optional", confirm: true, tone: "primary" },
};

const displayOrder = Object.keys(actionSpecs) as TransitionAction[];

/** Which buttons to render: exactly what the API allows, in a fixed order. Transitions are never derived here. */
export function visibleActions(allowed: readonly OrderAction[]): ActionSpec[] {
  return displayOrder.filter((a) => allowed.includes(a)).map((a) => actionSpecs[a]);
}

const NOTE_MAX = 500;

export function buildNoteInput(raw: string, required: boolean): Built<NoteInput> {
  const note = raw.trim();
  if (!note) return required ? { errors: { note: { code: "required" } } } : { input: {} };
  if ([...note].length > NOTE_MAX) return { errors: { note: { code: "range", min: 1, max: NOTE_MAX } } };
  return { input: { note } };
}

export function buildShipmentInput(d: FormData): Built<ShipmentInput> {
  const r = new Reader(d);
  const courier = r.str("courier", 1, 60);
  const service = r.str("service", 1, 60);
  const tracking_number = r.str("tracking_number", 1, 100);
  return r.done({ courier, service, tracking_number });
}

export function buildAddressInput(d: FormData): Built<AddressInput> {
  const r = new Reader(d);
  const text = r.str("text", 10, 500);
  return r.done({ text });
}

/** @deprecated The UI reads allowed_actions (edit_address) instead; kept only because its unit test pins the old rule. */
export const canEditAddress = (status: OrderStatus): boolean => status === "AWAITING_PAYMENT" || status === "PAYMENT_REVIEW" || status === "PAID" || status === "PROCESSING";

/** @deprecated The UI reads allowed_actions (edit_shipment) instead; kept only because its unit test pins the old rule. */
export const canEditShipment = (status: OrderStatus, hasShipment: boolean): boolean => hasShipment && (status === "SHIPPED" || status === "COMPLETED");

export type Tone = "attention" | "good" | "bad" | "neutral";
const tones: Record<OrderStatus, Tone> = {
  AWAITING_PAYMENT: "neutral",
  PAYMENT_REVIEW: "attention",
  PAID: "good",
  PROCESSING: "neutral",
  SHIPPED: "neutral",
  COMPLETED: "good",
  EXPIRED: "bad",
  REFUND_REQUIRED: "bad",
  REFUNDED: "neutral",
};
export const statusTone = (s: OrderStatus): Tone => tones[s];

const timeTag = { en: "en-GB", id: "id-ID" } as const;

/** The stored 62... phone with a leading +; anything else is shown unchanged. */
export const displayPhone = (raw: string): string => (/^62\d/.test(raw) ? `+${raw}` : raw);

/** Business time (Asia/Jakarta) for the admin, e.g. "22 Dec 2026, 00:30". */
export function formatAdminTime(iso: string | null | undefined, lang: keyof typeof timeTag): string {
  const d = iso ? new Date(iso) : null;
  if (!d || Number.isNaN(d.getTime())) return "-";
  return new Intl.DateTimeFormat(timeTag[lang], { timeZone: "Asia/Jakarta", day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).format(d);
}
