import { NoAnswer, fetchWithin } from "./fetch-within";
import type { components } from "./schema";
import { parseOrderFailure, type OrderFailure, type CreateOrderRequest, type PublicStore, type ShippingArea } from "../checkout";

type S = components["schemas"];
export type ShippingRates = S["ShippingRates"];
export type VoucherResult = S["VoucherValidateResponse"];
export type CreatedOrder = S["CreatedOrder"];

/** A failed public call: HTTP status (0 when the network failed or nobody answered: code "timeout") and the API's stable code. */
export class ShopError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
  ) {
    super(`shop api ${status} ${code}`);
  }
}

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response;
  try {
    res = await fetchWithin(path, { cache: "no-store", ...init });
  } catch (err) {
    if (err instanceof DOMException && err.name === "AbortError") throw err;
    throw new ShopError(0, err instanceof NoAnswer ? "timeout" : "network");
  }
  if (!res.ok) {
    const body = (await res.json().catch(() => null)) as { code?: string } | null;
    throw new ShopError(res.status, body?.code ?? "unknown");
  }
  return (await res.json()) as T;
}

const post = (body: unknown): RequestInit => ({ method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

/** Null when the store info cannot be read; the server still validates at order time. */
export const fetchStore = (): Promise<PublicStore | null> => call<PublicStore>("/api/store").catch(() => null);

export const searchAreas = (q: string, signal: AbortSignal): Promise<{ items: ShippingArea[] }> => call(`/api/shipping/areas?q=${encodeURIComponent(q)}`, { signal });

export const getRates = (body: S["ShippingRatesRequest"], signal: AbortSignal): Promise<ShippingRates> => call("/api/shipping/rates", { ...post(body), signal });

export const validateVoucher = (body: S["VoucherValidateRequest"], signal: AbortSignal): Promise<VoucherResult> => call("/api/vouchers/validate", { ...post(body), signal });

export type CreateOutcome = { ok: true; replay: boolean; order: CreatedOrder } | { ok: false; failure: OrderFailure };

/** 201 and 200 (an idempotent replay) both mean the order exists. Anything else is reduced to an OrderFailure. */
export async function createOrder(key: string, body: CreateOrderRequest): Promise<CreateOutcome> {
  let res: Response;
  try {
    res = await fetchWithin("/api/orders", { method: "POST", headers: { "Content-Type": "application/json", "Idempotency-Key": key }, body: JSON.stringify(body) });
  } catch {
    return { ok: false, failure: { code: "unknown", shortages: [], network: true } };
  }
  if (res.status === 201 || res.status === 200) return { ok: true, replay: res.status === 200, order: (await res.json()) as CreatedOrder };
  const data = await res.json().catch(() => null);
  return { ok: false, failure: parseOrderFailure(res.status, data, res.headers.get("Retry-After")) };
}
