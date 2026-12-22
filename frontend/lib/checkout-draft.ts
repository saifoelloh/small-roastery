import type { ShippingArea, Values } from "./checkout";

/** Typed checkout fields and the chosen area, kept in sessionStorage so a refresh or cart -> back does not lose them. */
export const DRAFT_KEY = "roastery.checkout";
const VERSION = 1;
const MAX_TEXT = 2000;
const FIELDS = ["name", "phone", "email", "address", "postal", "note"] as const;

export type Draft = { values: Values; area: ShippingArea | null };
type Store = Pick<Storage, "getItem" | "setItem" | "removeItem">;

const text = (v: unknown): string => (typeof v === "string" ? v.slice(0, MAX_TEXT) : "");

function asArea(v: unknown): ShippingArea | null {
  if (typeof v !== "object" || v === null) return null;
  const o = v as Record<string, unknown>;
  if (typeof o.id !== "string" || !o.id || typeof o.name !== "string" || typeof o.city !== "string" || typeof o.province !== "string") return null;
  if (o.postal_code !== null && typeof o.postal_code !== "string") return null;
  return { id: o.id, name: o.name, city: o.city, province: o.province, postal_code: o.postal_code };
}

const cleanValues = (src: Record<string, unknown>) => Object.fromEntries(FIELDS.map((k) => [k, text(src[k])])) as Values;

/** Only the known fields are written: never the captcha token, the idempotency key, prices or coordinates. */
export function serializeDraft(d: Draft): string {
  return JSON.stringify({ v: VERSION, values: cleanValues(d.values), area: asArea(d.area) });
}

/** Null for anything missing, corrupt or from another version. */
export function parseDraft(raw: string | null): Draft | null {
  if (!raw) return null;
  let data: unknown;
  try {
    data = JSON.parse(raw);
  } catch {
    return null;
  }
  if (typeof data !== "object" || data === null) return null;
  const o = data as { v?: unknown; values?: unknown; area?: unknown };
  if (o.v !== VERSION || typeof o.values !== "object" || o.values === null) return null;
  return { values: cleanValues(o.values as Record<string, unknown>), area: asArea(o.area) };
}

function session(): Store | null {
  try {
    return typeof window === "undefined" ? null : window.sessionStorage;
  } catch {
    return null;
  }
}

export function loadDraft(store: Store | null = session()): Draft | null {
  try {
    return store ? parseDraft(store.getItem(DRAFT_KEY)) : null;
  } catch {
    return null;
  }
}

/** An empty form removes the draft instead of storing blanks. */
export function saveDraft(d: Draft, store: Store | null = session()): void {
  try {
    if (!store) return;
    if (d.area === null && FIELDS.every((k) => d.values[k].trim() === "")) store.removeItem(DRAFT_KEY);
    else store.setItem(DRAFT_KEY, serializeDraft(d));
  } catch {
    // Storage full or blocked: the form still works, it just is not remembered.
  }
}

export function clearDraft(store: Store | null = session()): void {
  try {
    store?.removeItem(DRAFT_KEY);
  } catch {
    // Nothing stored that we could not remove.
  }
}
