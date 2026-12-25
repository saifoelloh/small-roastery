import { serverSkew, type OrderView } from "../order";
import { NoAnswer, fetchWithin } from "./fetch-within";
import { ShopError } from "./checkout";

export type OrderResult = { order: OrderView; skew: number };

async function send(path: string, init?: RequestInit): Promise<OrderResult> {
  let res: Response;
  try {
    res = await fetchWithin(path, { cache: "no-store", ...init });
  } catch (err) {
    throw new ShopError(0, err instanceof NoAnswer ? "timeout" : "network");
  }
  if (!res.ok) {
    const body = (await res.json().catch(() => null)) as { code?: string } | null;
    throw new ShopError(res.status, body?.code ?? "unknown");
  }
  const skew = serverSkew(res.headers.get("Date"), Date.now());
  return { order: (await res.json()) as OrderView, skew };
}

const base = (token: string) => `/api/orders/track/${encodeURIComponent(token)}`;

export const fetchOrder = (token: string): Promise<OrderResult> => send(base(token));

export type ClaimBody = { sender_name?: string; transferred_at?: string };

export const claimPayment = (token: string, body: ClaimBody): Promise<OrderResult> =>
  send(`${base(token)}/claim-payment`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

export const undoClaim = (token: string): Promise<OrderResult> => send(`${base(token)}/claim-payment/undo`, { method: "POST" });
