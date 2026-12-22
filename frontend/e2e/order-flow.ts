import { expect, type APIRequestContext } from "@playwright/test";
import type { components } from "../lib/api/schema";
import { csrf, type Product } from "./seed";

export type Buyer = { name: string; phone: string; email: string; address: string };
export type Placed = {
  tracking_token: string;
  order_number: string;
  status: string;
  subtotal_idr: number;
  discount_idr: number;
  shipping_cost_idr: number;
  unique_code: number;
  transfer_amount_idr: number;
  bank_accounts: { bank: string; account_number: string; account_name: string }[];
  expires_at: string;
  est_ship_date: string;
};
export type Tracked = components["schemas"]["OrderView"];

export type Line = { variant_id: string; qty: number };
type OrderOpts = { note?: string; voucher?: string };

// Looked up once per run: area search and rates are rate limited per IP.
let shipping: { destination_area_id: string; postal_code: string; choice: { courier: string; service: string; class: string } } | null = null;

async function shippingFor(request: APIRequestContext, items: Line[]) {
  if (shipping) return shipping;
  const areas = await request.get("/api/shipping/areas?q=tebet");
  expect(areas.status()).toBe(200);
  const area = (await areas.json()).items[0];
  const rates = await request.post("/api/shipping/rates", { data: { destination_area_id: area.id, items } });
  expect(rates.status()).toBe(200);
  const rate = (await rates.json()).rates.find((r: { class: string }) => r.class === "REGULAR");
  shipping = { destination_area_id: area.id, postal_code: area.postal_code, choice: { courier: rate.courier, service: rate.service, class: rate.class } };
  return shipping;
}

/** POST /api/orders as a guest (first "tebet" area, first REGULAR rate, fake captcha); the raw response, so refusals can be asserted. */
export async function postOrder(request: APIRequestContext, lines: Line[], buyer: Buyer, opts: OrderOpts = {}) {
  const ship = await shippingFor(request, lines);
  return request.post("/api/orders", {
    headers: { "Idempotency-Key": `e2e_${crypto.randomUUID().replaceAll("-", "")}` },
    data: {
      items: lines,
      customer: { name: buyer.name, phone: buyer.phone, email: buyer.email },
      address: { text: buyer.address, postal_code: ship.postal_code, destination_area_id: ship.destination_area_id },
      shipping: ship.choice,
      captcha_token: "dev-ok",
      ...(opts.note ? { note: opts.note } : {}),
      ...(opts.voucher ? { voucher_code: opts.voucher } : {}),
    },
  });
}

export async function placeLines(request: APIRequestContext, lines: Line[], buyer: Buyer, opts: OrderOpts = {}): Promise<Placed> {
  const res = await postOrder(request, lines, buyer, opts);
  expect(res.status(), await res.text()).toBe(201);
  return res.json();
}

/** Creates a real order for one 100 g bag. */
export async function placeOrder(request: APIRequestContext, product: Product, buyer: Buyer, opts: OrderOpts = {}): Promise<Placed> {
  return placeLines(request, [{ variant_id: product.variants.find((v) => v.weight_g === 100)!.id, qty: 1 }], buyer, opts);
}

export async function track(request: APIRequestContext, token: string): Promise<Tracked> {
  const res = await request.get(`/api/orders/track/${token}`);
  expect(res.status()).toBe(200);
  return res.json();
}

/** The admin API drives what the buyer then sees; the stored admin session is the one every spec uses. */
export class Admin {
  private id: string | null = null;
  constructor(
    private request: APIRequestContext,
    private orderNumber: string,
  ) {}

  private async orderId(): Promise<string> {
    if (this.id) return this.id;
    const res = await this.request.get(`/api/admin/orders?q=${encodeURIComponent(this.orderNumber)}`);
    expect(res.status()).toBe(200);
    const items = (await res.json()).items as { id: string; order_number: string }[];
    this.id = items.find((o) => o.order_number === this.orderNumber)!.id;
    return this.id;
  }

  async post(action: string, data: Record<string, unknown> = {}) {
    return this.request.post(`/api/admin/orders/${await this.orderId()}/${action}`, { headers: await csrf(this.request), data });
  }

  async detail(): Promise<components["schemas"]["AdminOrder"]> {
    const res = await this.request.get(`/api/admin/orders/${await this.orderId()}`);
    expect(res.status()).toBe(200);
    return res.json();
  }

  async act(action: "approve" | "process" | "complete" | "return-to-pending", data?: Record<string, unknown>) {
    const res = await this.post(action, data);
    expect(res.status(), `${action}: ${await res.text()}`).toBe(200);
  }

  async ship(trackingNumber: string, courier = "JNE", service = "REG") {
    const res = await this.request.patch(`/api/admin/orders/${await this.orderId()}/shipment`, { headers: await csrf(this.request), data: { courier, service, tracking_number: trackingNumber } });
    expect(res.status(), await res.text()).toBe(200);
  }
}

export async function putSettings(request: APIRequestContext, patch: Record<string, unknown>) {
  const res = await request.put("/api/admin/settings", { headers: await csrf(request), data: patch });
  expect(res.status(), await res.text()).toBe(200);
}

export async function getSettings(request: APIRequestContext): Promise<components["schemas"]["Settings"]> {
  const res = await request.get("/api/admin/settings");
  expect(res.status()).toBe(200);
  return res.json();
}
