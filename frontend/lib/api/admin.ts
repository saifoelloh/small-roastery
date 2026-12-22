import type { AdminListParams } from "../admin-list-query";
import { orderListQuery, type AddressInput, type AdminOrder, type AdminOrderSummary, type NoteInput, type OrderListParams, type ShipmentInput } from "../admin-orders";
import type { Voucher, VoucherInput } from "../voucher-form";
import type { components } from "./schema";
import type { BatchCompleteInput, BatchPlanInput, GreenLotInput, StockAdjustInput } from "../inventory-form";
import type { Settings, SettingsUpdate } from "../settings-form";

export type Session = components["schemas"]["Session"];
export type AdminProduct = components["schemas"]["AdminProduct"];
export type ProductInput = components["schemas"]["ProductInput"];
export type ProductFields = components["schemas"]["ProductFields"];
export type Variant = components["schemas"]["Variant"];
export type VariantInput = components["schemas"]["VariantInput"];
export type VariantUpdate = components["schemas"]["VariantUpdate"];

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
  }
}

async function toError(res: Response): Promise<ApiError> {
  try {
    const body = (await res.json()) as components["schemas"]["Error"];
    return new ApiError(res.status, body.code, body.message);
  } catch {
    return new ApiError(res.status, "unknown", res.statusText || "request failed");
  }
}

export async function adminLogin(email: string, password: string): Promise<Session> {
  const res = await fetch("/api/admin/login", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, password }),
  });
  if (!res.ok) throw await toError(res);
  return (await res.json()) as Session;
}

/** Returns null when there is no valid session. */
export async function adminMe(): Promise<Session | null> {
  const res = await fetch("/api/admin/me", { credentials: "same-origin" });
  if (res.status === 401) return null;
  if (!res.ok) throw await toError(res);
  return (await res.json()) as Session;
}

export async function adminLogout(csrfToken: string): Promise<void> {
  const res = await fetch("/api/admin/logout", {
    method: "POST",
    credentials: "same-origin",
    headers: { "X-CSRF-Token": csrfToken },
  });
  if (!res.ok && res.status !== 401) throw await toError(res);
}

async function send<T>(method: string, path: string, csrfToken: string | null, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (csrfToken) headers["X-CSRF-Token"] = csrfToken;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const res = await fetch(path, {
    method,
    credentials: "same-origin",
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!res.ok) throw await toError(res);
  return (await res.json()) as T;
}

export type AdminProductPage = {
  items: AdminProduct[];
  total: number;
  page: number;
  page_size: number;
  summary: components["schemas"]["AdminSummary"];
};

export function adminListProducts(p: AdminListParams): Promise<AdminProductPage> {
  const q = new URLSearchParams();
  if (p.q) q.set("q", p.q);
  if (p.status !== "all") q.set("status", p.status);
  if (p.sort !== "newest") q.set("sort", p.sort);
  if (p.page > 1) q.set("page", String(p.page));
  q.set("page_size", String(p.size));
  return send<AdminProductPage>("GET", `/api/admin/products?${q}`, null);
}

export const adminGetProduct = (id: string) => send<AdminProduct>("GET", `/api/admin/products/${id}`, null);

export const adminCreateProduct = (csrf: string, input: ProductInput) =>
  send<AdminProduct>("POST", "/api/admin/products", csrf, input);

export const adminUpdateProduct = (csrf: string, id: string, fields: ProductFields) =>
  send<AdminProduct>("PUT", `/api/admin/products/${id}`, csrf, fields);

export const adminCreateVariant = (csrf: string, productId: string, input: VariantInput) =>
  send<Variant>("POST", `/api/admin/products/${productId}/variants`, csrf, input);

export const adminUpdateVariant = (csrf: string, id: string, update: VariantUpdate) =>
  send<Variant>("PUT", `/api/admin/variants/${id}`, csrf, update);

export const adminGetSettings = () => send<Settings>("GET", "/api/admin/settings", null);

export const adminUpdateSettings = (csrf: string, update: SettingsUpdate) => send<Settings>("PUT", "/api/admin/settings", csrf, update);

export type ShippingArea = components["schemas"]["ShippingArea"];

/** Public endpoint (proxied by the server); the query needs at least 3 characters. */
export async function searchShippingAreas(q: string): Promise<ShippingArea[]> {
  const res = await send<{ items: ShippingArea[] }>("GET", `/api/shipping/areas?q=${encodeURIComponent(q)}`, null);
  return res.items;
}

/** Uploads one image; returns the stored /uploads/ path to put in image_paths. */
export async function adminUploadImage(csrfToken: string, file: File): Promise<string> {
  const form = new FormData();
  form.append("file", file);
  const res = await fetch("/api/admin/uploads", {
    method: "POST",
    credentials: "same-origin",
    headers: { "X-CSRF-Token": csrfToken },
    body: form,
  });
  if (!res.ok) throw await toError(res);
  return ((await res.json()) as { path: string }).path;
}

export type GreenLot = components["schemas"]["GreenLot"];
export type Batch = components["schemas"]["Batch"];
export type BatchStatus = components["schemas"]["BatchStatus"];
export type BatchStock = components["schemas"]["BatchStock"];
export type InventoryReport = components["schemas"]["InventoryReport"];

export type Paged<T> = { items: T[]; total: number; page: number; page_size: number };

/** Walks every page of a paged list (100 per page) for selects and joins that need all rows. */
export async function fetchAll<T>(get: (page: number) => Promise<Paged<T>>): Promise<T[]> {
  const out: T[] = [];
  for (let page = 1; ; page++) {
    const res = await get(page);
    out.push(...res.items);
    if (res.items.length === 0 || out.length >= res.total) return out;
  }
}

export const PAGE_SIZE = 20;

export function adminListGreenLots(q: string | undefined, page: number, size = PAGE_SIZE) {
  const p = new URLSearchParams({ page: String(page), page_size: String(size) });
  if (q) p.set("q", q);
  return send<Paged<GreenLot>>("GET", `/api/admin/green-lots?${p}`, null);
}

export const adminCreateGreenLot = (csrf: string, input: GreenLotInput) => send<GreenLot>("POST", "/api/admin/green-lots", csrf, input);

export const adminUpdateGreenLot = (csrf: string, id: string, input: GreenLotInput) => send<GreenLot>("PUT", `/api/admin/green-lots/${id}`, csrf, input);

export async function adminDeleteGreenLot(csrf: string, id: string): Promise<void> {
  const res = await fetch(`/api/admin/green-lots/${id}`, { method: "DELETE", credentials: "same-origin", headers: { "X-CSRF-Token": csrf } });
  if (!res.ok) throw await toError(res);
}

export function adminListBatches(status: BatchStatus | undefined, page: number, size = PAGE_SIZE) {
  const p = new URLSearchParams({ page: String(page), page_size: String(size) });
  if (status) p.set("status", status);
  return send<Paged<Batch>>("GET", `/api/admin/batches?${p}`, null);
}

export const adminPlanBatch = (csrf: string, input: BatchPlanInput) => send<Batch>("POST", "/api/admin/batches", csrf, input);

export const adminCompleteBatch = (csrf: string, id: string, input: BatchCompleteInput) => send<Batch>("POST", `/api/admin/batches/${id}/complete`, csrf, input);

export const adminCancelBatch = (csrf: string, id: string) => send<Batch>("POST", `/api/admin/batches/${id}/cancel`, csrf);

export const adminAdjustStock = (csrf: string, input: StockAdjustInput) => send<BatchStock>("POST", "/api/admin/stock/adjust", csrf, input);

export const adminInventoryReport = (includeEmpty: boolean) => send<InventoryReport>("GET", `/api/admin/inventory/report${includeEmpty ? "?include_empty=true" : ""}`, null);

export type OrderPage = Paged<AdminOrderSummary>;

export const adminListOrders = (p: OrderListParams) => send<OrderPage>("GET", `/api/admin/orders?${orderListQuery(p)}`, null);

export const adminGetOrder = (id: string) => send<AdminOrder>("GET", `/api/admin/orders/${id}`, null);

/** `path` is the action's URL segment from actionSpecs, e.g. "return-to-pending". */
export const adminOrderAction = (csrf: string, id: string, path: string, body: NoteInput) => send<AdminOrder>("POST", `/api/admin/orders/${id}/${path}`, csrf, body);

export const adminSetShipment = (csrf: string, id: string, input: ShipmentInput) => send<AdminOrder>("PATCH", `/api/admin/orders/${id}/shipment`, csrf, input);

export const adminSetAddress = (csrf: string, id: string, input: AddressInput) => send<AdminOrder>("PATCH", `/api/admin/orders/${id}/address`, csrf, input);

export type Dashboard = components["schemas"]["Dashboard"];

export const adminDashboard = () => send<Dashboard>("GET", "/api/admin/dashboard", null);

export function adminListVouchers(q: string | undefined, isActive: boolean | undefined, page: number, size = PAGE_SIZE) {
  const p = new URLSearchParams({ page: String(page), page_size: String(size) });
  if (q) p.set("q", q);
  if (isActive !== undefined) p.set("is_active", String(isActive));
  return send<Paged<Voucher>>("GET", `/api/admin/vouchers?${p}`, null);
}

export const adminGetVoucher = (id: string) => send<Voucher>("GET", `/api/admin/vouchers/${id}`, null);

export const adminCreateVoucher = (csrf: string, input: VoucherInput) => send<Voucher>("POST", "/api/admin/vouchers", csrf, input);

export const adminUpdateVoucher = (csrf: string, id: string, input: VoucherInput) => send<Voucher>("PUT", `/api/admin/vouchers/${id}`, csrf, input);

export async function adminDeleteVoucher(csrf: string, id: string): Promise<void> {
  const res = await fetch(`/api/admin/vouchers/${id}`, { method: "DELETE", credentials: "same-origin", headers: { "X-CSRF-Token": csrf } });
  if (!res.ok) throw await toError(res);
}
