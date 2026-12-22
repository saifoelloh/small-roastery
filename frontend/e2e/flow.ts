import { spawn, spawnSync } from "node:child_process";
import { setTimeout as sleep } from "node:timers/promises";
import { expect, type APIRequestContext, type APIResponse, type Page } from "@playwright/test";
import type { components } from "../lib/api/schema";
import { Admin, getSettings, placeLines, putSettings, type Buyer, type Line } from "./order-flow";
import { csrf, postProduct, type Product } from "./seed";

export { postOrder } from "./order-flow";
export { createLot, roastBatch, today } from "./seed";

// Helpers for the flow-*.spec.ts files. Every spec makes its own products, lots and vouchers (names carry RUN), so a re-run
// against the same database never sees stale stock.

export const RUN = Date.now().toString(36);
export const rp = (n: number) => `Rp ${n.toLocaleString("en-US")}`;
export const BANKS = [{ bank: "BCA", account_number: "123 456 7890", account_name: "Small Roastery" }];

type Grams = { on_hand: number; reserved: number; available: number };
type Report = components["schemas"]["InventoryReport"];

export const variantOf = (p: Product, grams: number) => p.variants.find((v) => v.weight_g === grams)!;
export const one = (p: Product, grams = 100, qty = 1): Line[] => [{ variant_id: variantOf(p, grams).id, qty }];

const unsettled: string[] = [];
/** Registers an order that closeShop must expire if it is still open, so later specs inherit no reservation or slot. */
export const leftOpen = (orderNumber: string) => unsettled.push(orderNumber);

/** Puts the shop in a known state and returns the settings found, for closeShop. */
export async function openShop(request: APIRequestContext) {
  for (const name of ["E2E_SERVER_BIN", "E2E_PSQL"]) {
    if (!process.env[name]) throw new Error(`${name} is not set (see scripts/dev/e2e.sh and .github/workflows/ci.yml)`);
  }
  const found = await getSettings(request);
  await putSettings(request, {
    bank_accounts: BANKS,
    origin: { area_id: "FAKE-JKT-CILANDAK", address: "Jl. Kopi 1" },
    daily_order_cap: 500,
    store_open: true,
    announcement: "",
    flat_rate_fallback: { enabled: false, cost_idr: 0, label: "Tarif flat" },
  });
  return found;
}

export async function closeShop(request: APIRequestContext, found: components["schemas"]["Settings"]) {
  const restore = { daily_order_cap: found.daily_order_cap, store_open: found.store_open };
  try {
    await expire(unsettled.splice(0), false);
  } finally {
    await putSettings(request, restore);
    expect(await getSettings(request), "the shop settings are back to what they were").toMatchObject(restore);
  }
}

export async function createProduct(request: APIRequestContext, slug: string, name: string, type: "FILTER" | "ESPRESSO"): Promise<Product> {
  const res = await postProduct(request, slug, name, type);
  expect(res.status(), await res.text()).toBe(201);
  const got = await request.get(`/api/products/${slug}`);
  expect(got.status()).toBe(200);
  return got.json();
}

export async function inventoryReport(request: APIRequestContext): Promise<Report> {
  const res = await request.get("/api/admin/inventory/report?include_empty=true");
  expect(res.status()).toBe(200);
  return res.json();
}

export async function stock(request: APIRequestContext, productId: string): Promise<Grams> {
  const rows = (await inventoryReport(request)).batches.filter((b) => b.product_id === productId);
  const sum = (pick: (b: Report["batches"][number]) => number) => rows.reduce((s, b) => s + pick(b), 0);
  const g = { on_hand: sum((b) => b.on_hand_g), reserved: sum((b) => b.reserved_g), available: sum((b) => b.available_g) };
  expect(g.available, "available = on hand - reserved").toBe(g.on_hand - g.reserved);
  return g;
}

export async function isAvailable(request: APIRequestContext, slug: string): Promise<boolean> {
  const res = await request.get(`/api/products/${slug}`);
  expect(res.status()).toBe(200);
  return ((await res.json()) as Product).available;
}

export async function quota(request: APIRequestContext): Promise<{ used: number; cap: number }> {
  const res = await request.get("/api/admin/dashboard");
  expect(res.status()).toBe(200);
  return (await res.json()).today_quota;
}

/** A single-use Rp 5,000 voucher. */
export async function createVoucher(request: APIRequestContext, code: string): Promise<string> {
  const res = await request.post("/api/admin/vouchers", { headers: await csrf(request), data: { code, type: "FIXED", amount_idr: 5000, min_spend_idr: 0, max_total_uses: 1, is_active: true } });
  expect(res.status(), await res.text()).toBe(201);
  return ((await res.json()) as { id: string }).id;
}

export async function voucherUsed(request: APIRequestContext, id: string): Promise<number> {
  const res = await request.get(`/api/admin/vouchers/${id}`);
  expect(res.status()).toBe(200);
  return ((await res.json()) as { used_count: number }).used_count;
}

let seq = 0;
export function newBuyer(label: string): Buyer {
  seq += 1;
  return {
    name: `Flow ${label} ${RUN}`,
    phone: `0812${String(10_000_000 + Math.floor(Math.random() * 89_999_999))}`,
    email: `flow-${label}-${seq}-${RUN}@example.com`.toLowerCase(),
    address: `Jl. Tebet Raya No. ${seq}, RT 3/RW 2`,
  };
}

/** Places an order for a new buyer over the API and registers it for cleanup. */
export async function place(request: APIRequestContext, lines: Line[], label: string, voucher?: string) {
  const order = await placeLines(request, lines, newBuyer(label), { voucher });
  leftOpen(order.order_number);
  return order;
}

export async function expectRefused(res: APIResponse, status: number, code: string, voucherReason?: string) {
  const body = (await res.json()) as { code: string; voucher_reason?: string };
  expect([res.status(), body.code, body.voucher_reason]).toEqual([status, code, voucherReason]);
}

export const adminOrder = (request: APIRequestContext, orderNumber: string) => new Admin(request, orderNumber).detail();
export const adminPost = (request: APIRequestContext, orderNumber: string, action: string) => new Admin(request, orderNumber).post(action);

const scrub = (text: string) => text.replace(/postgres(ql)?:\/\/\S+/g, "postgres://<redacted>").slice(-1500);

function psql(statement: string): string[] {
  const r = spawnSync("sh", ["-c", process.env.E2E_PSQL!], { input: statement, encoding: "utf8", timeout: 30_000 });
  if (r.status !== 0) throw new Error(`psql exited with ${r.status}: ${scrub(r.stderr || String(r.error))}`);
  return r.stdout.split("\n").map((l) => l.trim()).filter(Boolean);
}

/**
 * Expires orders for real. payment_ttl_hours has a minimum of 1 hour, so their deadline is moved into the past with SQL (the
 * production expiry code is untouched, the deadline is just data) and the real `server worker` runs until none is open.
 * With `strict`, every order must have been open.
 */
export async function expire(orderNumbers: string[], strict = true) {
  if (orderNumbers.length === 0) return;
  for (const n of orderNumbers) expect(n).toMatch(/^[A-Z]{2,6}-\d{6}-[A-Z0-9]{4}$/);
  const open = `order_number IN (${orderNumbers.map((n) => `'${n}'`).join(",")}) AND status IN ('AWAITING_PAYMENT', 'PAYMENT_REVIEW')`;
  const due = psql(`UPDATE orders SET expires_at = now() - interval '1 hour' WHERE ${open} RETURNING order_number;`).filter((l) => orderNumbers.includes(l));
  if (strict) expect(due.sort(), "only open orders can be made due").toEqual([...orderNumbers].sort());
  await runWorker(() => psql(`SELECT count(*) FROM orders WHERE ${open};`)[0] === "0");
}

/**
 * The worker runs every job once at start and then waits (expire-orders repeats every 5 minutes), so it is started per expiry.
 * Its other jobs also run over the whole e2e database.
 */
async function runWorker(done: () => boolean) {
  const child = spawn(process.env.E2E_SERVER_BIN!, ["worker"], { stdio: ["ignore", "pipe", "pipe"] });
  let log = "";
  let code: number | null | undefined;
  for (const s of [child.stdout, child.stderr]) s.on("data", (b: Buffer) => (log += b.toString()));
  const exited = new Promise<void>((resolve) =>
    child.once("exit", (c) => {
      code = c;
      resolve();
    }),
  );
  try {
    const limit = Date.now() + 30_000;
    while (!done()) {
      if (code !== undefined) throw new Error(`worker exited with ${code} before the orders expired: ${scrub(log)}`);
      if (Date.now() > limit) throw new Error(`the orders did not expire within 30 s of starting the worker: ${scrub(log)}`);
      await sleep(300);
    }
  } finally {
    if (code === undefined) child.kill("SIGTERM");
    await Promise.race([exited, sleep(10_000)]);
    if (code === undefined) child.kill("SIGKILL");
  }
}

export async function addToCart(page: Page, p: Product, grams: 100 | 250, qty: number) {
  await page.goto(`/en/product/${p.slug}`);
  if (grams === 250) await page.locator("label", { hasText: "250 g" }).click();
  for (let i = 1; i < qty; i++) await page.getByRole("button", { name: "Increase quantity" }).click();
  await page.getByRole("button", { name: "Add to cart" }).click();
  await expect(page.getByRole("status")).toContainText("Added to cart");
}

export async function goToCheckout(page: Page) {
  await page.getByRole("status").getByRole("link", { name: "View cart" }).click();
  await page.getByRole("link", { name: "Continue to checkout" }).click();
  await expect(page).toHaveURL(/\/en\/checkout$/);
  await expect(page.getByRole("heading", { name: "Checkout", level: 1 })).toBeVisible();
}

export async function fillCheckout(page: Page, b: Buyer) {
  await page.getByLabel("Name", { exact: true }).fill(b.name);
  await page.getByLabel("WhatsApp number").fill(b.phone);
  await page.getByLabel("Email").fill(b.email);
  await page.getByLabel("Full address").fill(b.address);
  await page.getByLabel("District or postal code").fill("tebet");
  await page.getByRole("button", { name: /^Choose Tebet/ }).first().click();
  await expect(page.getByRole("radio").first()).toBeVisible();
  await page.getByRole("radio").first().check();
  await page.getByRole("checkbox", { name: "I'm not a robot" }).check();
}

export const placeButton = (page: Page) => page.getByRole("button", { name: /^(Place order|Placing your order…)$/ });

/** Finds the order by its exact transfer amount (what the owner reads off the bank statement) and opens it. */
export async function openInAdmin(page: Page, o: { order_number: string; transfer_amount_idr: number }) {
  await page.goto("/admin/orders");
  const search = page.getByRole("searchbox", { name: "Search orders" });
  await search.fill(String(o.transfer_amount_idr));
  await search.press("Enter");
  await expect(page).toHaveURL(new RegExp(`amount=${o.transfer_amount_idr}`));
  await page.getByRole("list", { name: "Orders" }).getByRole("listitem").filter({ hasText: o.order_number }).getByRole("link", { name: o.order_number }).click();
  await expect(page.getByRole("heading", { level: 1, name: o.order_number })).toBeVisible();
}

export const adminActions = (page: Page) => page.getByRole("region", { name: "Actions" });
export const adminStatus = (page: Page) => page.locator('[data-testid="order-status"]:visible');

/** With `confirm`, also fills the optional note and presses Confirm in the form the action opens. */
export async function adminAct(page: Page, action: string, confirm?: { note?: string }) {
  await adminActions(page).getByRole("button", { name: action, exact: true }).click();
  if (!confirm) return;
  const form = page.getByRole("form", { name: action, exact: true });
  if (confirm.note !== undefined) await form.getByLabel(/^Note/).fill(confirm.note);
  await form.getByRole("button", { name: "Confirm" }).click();
}

export const buyerStatus = (page: Page) => page.getByTestId("status");
