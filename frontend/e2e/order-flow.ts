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

/** Creates a real order through the public API: first area match for "tebet", its first REGULAR rate, fake captcha. */
export async function placeOrder(request: APIRequestContext, product: Product, buyer: Buyer, opts: { note?: string; voucher?: string } = {}): Promise<Placed> {
  const variant = product.variants.find((v) => v.weight_g === 100)!;
  const areas = await request.get("/api/shipping/areas?q=tebet");
  expect(areas.status()).toBe(200);
  const area = (await areas.json()).items[0];
  const rates = await request.post("/api/shipping/rates", { data: { destination_area_id: area.id, items: [{ variant_id: variant.id, qty: 1 }] } });
  expect(rates.status()).toBe(200);
  const rate = (await rates.json()).rates.find((r: { class: string }) => r.class === "REGULAR");
  const res = await request.post("/api/orders", {
    headers: { "Idempotency-Key": `e2e_${crypto.randomUUID().replaceAll("-", "")}` },
    data: {
      items: [{ variant_id: variant.id, qty: 1 }],
      customer: { name: buyer.name, phone: buyer.phone, email: buyer.email },
      address: { text: buyer.address, postal_code: area.postal_code, destination_area_id: area.id },
      shipping: { courier: rate.courier, service: rate.service, class: rate.class },
      captcha_token: "dev-ok",
      ...(opts.note ? { note: opts.note } : {}),
      ...(opts.voucher ? { voucher_code: opts.voucher } : {}),
    },
  });
  expect(res.status()).toBe(201);
  return (await res.json()) as Placed;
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

  async act(action: "approve" | "process" | "complete" | "return-to-pending", data?: Record<string, unknown>) {
    const res = await this.request.post(`/api/admin/orders/${await this.orderId()}/${action}`, { headers: await csrf(this.request), data: data ?? {} });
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
