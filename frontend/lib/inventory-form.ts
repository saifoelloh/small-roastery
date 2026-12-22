import type { components } from "./api/schema";
import { formatKg } from "./format";
import type { Locale } from "./i18n";
import { wholeNumber } from "./number-input";

export type GreenLotInput = components["schemas"]["GreenLotInput"];
export type BatchPlanInput = components["schemas"]["BatchPlanInput"];
export type BatchCompleteInput = components["schemas"]["BatchCompleteInput"];
export type StockAdjustInput = components["schemas"]["StockAdjustInput"];

/** code: which rule failed; min/max fill the message for "range" and "exceeds". */
export type InvError = { code: "required" | "integer" | "number" | "range" | "date" | "decimals" | "exceeds"; min?: number; max?: number };
export type InvErrors = Record<string, InvError>;
type Built<T> = { input: T } | { errors: InvErrors };

const text = (d: FormData, k: string) => String(d.get(k) ?? "").trim();
const len = (s: string) => [...s].length;

/** Jakarta business date as YYYY-MM-DD. */
export const todayJakarta = (now = new Date()): string => now.toLocaleDateString("en-CA", { timeZone: "Asia/Jakarta" });

/** "12.5" or "12,5" kilograms to whole grams by string math; null when not a plain number with at most 3 decimals. */
export function kgToGrams(raw: string): number | null {
  const m = /^(\d+)(?:[.,](\d{1,3}))?$/.exec(raw.trim());
  if (!m) return null;
  return Number(m[1]) * 1000 + Number((m[2] ?? "").padEnd(3, "0"));
}

/** Whole grams as the kg field shows them, the inverse of kgToGrams: 1005 -> "1,005", 1500 -> "1,5". */
export function gramsToKg(g: number): string {
  const frac = String(g % 1000).padStart(3, "0").replace(/0+$/, "");
  return `${Math.floor(g / 1000)}${frac && `,${frac}`}`;
}

/** Grams the server says are already in batches when it refuses a lot weight (409); null for any other text. */
export function committedFloorG(message: string): number | null {
  const m = /weight_g \d+ is below the (\d+) g already committed to batches$/.exec(message);
  return m ? Number(m[1]) : null;
}

/** What a typed kilogram weight comes to, e.g. "1500" -> "1.500 kg" (id); null while it is empty or not a weight yet. */
export function kgPreview(raw: string, lang: Locale): string | null {
  const g = kgToGrams(raw.replace(/,$/, ""));
  return g === null ? null : formatKg(g, lang);
}

function isDate(v: string): boolean {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(v);
  if (!m) return false;
  const d = new Date(Date.UTC(+m[1], +m[2] - 1, +m[3]));
  return d.getUTCFullYear() === +m[1] && d.getUTCMonth() === +m[2] - 1 && d.getUTCDate() === +m[3];
}

export class Reader {
  errors: InvErrors = {};
  constructor(private d: FormData) {}
  fail(name: string, e: InvError) {
    this.errors[name] ??= e;
  }
  int(name: string, min: number, max: number): number | undefined {
    const raw = text(this.d, name);
    if (raw === "") return void this.fail(name, { code: "required" });
    const n = wholeNumber(raw);
    if (!Number.isFinite(n)) return void this.fail(name, { code: "number" });
    if (!Number.isInteger(n)) return void this.fail(name, { code: "integer" });
    if (n < min || n > max) return void this.fail(name, { code: "range", min, max });
    return n;
  }
  str(name: string, min: number, max: number, required = true): string {
    const v = text(this.d, name);
    if (v === "") {
      if (required) this.fail(name, { code: "required" });
    } else if (len(v) < min || len(v) > max) this.fail(name, { code: "range", min, max });
    return v;
  }
  date(name: string): string {
    const v = text(this.d, name);
    if (v === "") this.fail(name, { code: "required" });
    else if (!isDate(v)) this.fail(name, { code: "date" });
    return v;
  }
  done<T>(input: T): Built<T> {
    return Object.keys(this.errors).length ? { errors: this.errors } : { input };
  }
}

export function buildGreenLotInput(d: FormData): Built<GreenLotInput> {
  const r = new Reader(d);
  const supplier = r.str("supplier", 1, 120);
  let weight_g = 0;
  const kg = text(d, "weight_kg");
  if (kg === "") r.fail("weight_kg", { code: "required" });
  else if (!/^\d+(?:[.,]\d*)?$/.test(kg)) r.fail("weight_kg", { code: "number" });
  else {
    const g = kgToGrams(kg);
    if (g === null) r.fail("weight_kg", { code: "decimals" });
    else if (g < 1 || g > 10_000_000) r.fail("weight_kg", { code: "range", min: 0.001, max: 10000 });
    else weight_g = g;
  }
  const price = r.int("price_per_kg_idr", 1, 100_000_000) ?? 0;
  const received_at = r.date("received_at");
  const note = r.str("note", 0, 500, false);
  return r.done({ supplier, weight_g, price_per_kg_idr: price, received_at, ...(note ? { note } : {}) });
}

export function buildPlanInput(d: FormData, lotRemainingG: number): Built<BatchPlanInput> {
  const r = new Reader(d);
  const green_lot_id = r.str("green_lot_id", 1, 100);
  const product_id = r.str("product_id", 1, 100);
  const green_g = r.int("green_g", 1, 1_000_000) ?? 0;
  if (green_g > lotRemainingG && green_lot_id) r.fail("green_g", { code: "exceeds", max: lotRemainingG });
  const profile = r.str("profile", 0, 120, false);
  const planned_for = r.date("planned_for");
  return r.done({ green_lot_id, product_id, green_g, planned_for, ...(profile ? { profile } : {}) });
}

export function buildCompleteInput(d: FormData, greenG: number): Built<BatchCompleteInput> {
  const r = new Reader(d);
  const roasted_g = r.int("roasted_g", 1, 1_000_000) ?? 0;
  if (roasted_g > greenG) r.fail("roasted_g", { code: "exceeds", max: greenG });
  const roast_date = r.date("roast_date");
  return r.done({ roasted_g, roast_date });
}

/** onHandG limits removals only; adding is never capped here. */
export function buildAdjustInput(d: FormData, onHandG: number): Built<StockAdjustInput> {
  const r = new Reader(d);
  const batch_id = r.str("batch_id", 1, 100);
  const remove = text(d, "direction") !== "add";
  const grams = r.int("grams", 1, 1_000_000) ?? 0;
  if (remove && grams > onHandG) r.fail("grams", { code: "exceeds", max: onHandG });
  const reason = r.str("reason", 3, 300);
  return r.done({ batch_id, grams: remove ? -grams : grams, reason });
}

/** 1 - roasted/green as a percentage with one decimal; display only, the server stores the real figure. */
export function shrinkPercent(greenG: number, roastedG: number): number | null {
  if (!(greenG > 0) || !Number.isFinite(roastedG) || roastedG < 0 || roastedG > greenG) return null;
  return Math.round(((greenG - roastedG) * 1000) / greenG) / 10;
}

/** Completing a batch cannot be undone, so a result this many points off the expected shrink is asked about first. */
const SHRINK_CONFIRM_POINTS = 10;

/** True when the real shrink is more than SHRINK_CONFIRM_POINTS off the expected one. Whole-gram math, no rounding. */
export function shrinkNeedsConfirm(greenG: number, roastedG: number, expectedRoastedG: number): boolean {
  if (!(greenG > 0) || !Number.isFinite(roastedG) || roastedG < 0 || roastedG > greenG) return false;
  return Math.abs(expectedRoastedG - roastedG) * 100 > SHRINK_CONFIRM_POINTS * greenG;
}

type Line = { product_id: string; product_name: string; green_g: number; roasted_g: number; on_hand_g: number; reserved_g: number; available_g: number };
export type ProductTotals = Line & { batches: number };

export function totalsByProduct(lines: Line[]): ProductTotals[] {
  const out = new Map<string, ProductTotals>();
  for (const l of lines) {
    const t = out.get(l.product_id) ?? { product_id: l.product_id, product_name: l.product_name, batches: 0, green_g: 0, roasted_g: 0, on_hand_g: 0, reserved_g: 0, available_g: 0 };
    t.batches += 1;
    for (const k of ["green_g", "roasted_g", "on_hand_g", "reserved_g", "available_g"] as const) t[k] += l[k];
    out.set(l.product_id, t);
  }
  return [...out.values()];
}

type DatedLot = { id: string; received_at: string; created_at: string; remaining_g: number };

/** The lot to preselect when planning a batch: the oldest received one that still has green. Ties go to the lot recorded first. */
export function oldestLotWithGreen<L extends DatedLot>(lots: readonly L[]): L | undefined {
  let best: L | undefined;
  for (const l of lots) {
    if (l.remaining_g <= 0) continue;
    if (!best || l.received_at < best.received_at || (l.received_at === best.received_at && l.created_at < best.created_at)) best = l;
  }
  return best;
}
