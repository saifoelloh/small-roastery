import { expect, test, type BrowserContext, type Page } from "@playwright/test";
import { adminPost, adminOrder, adminAct, adminActions, adminStatus, addToCart, BANKS, buyerStatus, closeShop, createLot, createProduct, fillCheckout, goToCheckout, isAvailable, leftOpen, openInAdmin, openShop, placeButton, quota, roastBatch, rp, RUN, stock, newBuyer } from "./flow";
import { getSettings, track, type Tracked } from "./order-flow";
import type { Product } from "./seed";

// E2E-01: one order from a real shopper's checkout to COMPLETED, driven through the browser by two people (buyer and admin) who
// share nothing but the database. Stock is made through the inventory API, so the grams in every assertion are real ledger numbers.
test.describe.configure({ mode: "serial", timeout: 180_000 });
test.use({ viewport: { width: 1280, height: 900 } });

const BUYER = newBuyer("e2e01");
const RESI = `JNE${RUN.toUpperCase()}01`;
const wibClock = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit", hour12: false });
const wibDate = (iso: string) => new Date(iso).toLocaleDateString("en-US", { timeZone: "Asia/Jakarta", day: "numeric", month: "short", year: "numeric" });
const wib = (iso: string) => `${wibDate(iso)}, ${wibClock(iso)} WIB`;

let P: Product;
let buyerCtx: BrowserContext;
let buyer: Page;
let placed: Tracked;
let token = "";
let saved: Awaited<ReturnType<typeof openShop>>;
let usedBefore = 0;

test.beforeAll(async ({ browser, request }, info) => {
  saved = await openShop(request);
  P = await createProduct(request, `flow1-${RUN}`, `Flow One ${RUN}`, "FILTER");
  const lot = await createLot(request, `Flow One Lot ${RUN}`, 2000);
  await roastBatch(request, lot, P.id, 1200, 1000);
  buyerCtx = await browser.newContext({ baseURL: String(info.project.use.baseURL) });
  buyer = await buyerCtx.newPage();
});

test.afterAll(async ({ request }) => {
  try {
    await buyerCtx?.close();
  } finally {
    await closeShop(request, saved);
  }
});

test("[E2E-01][CHK-01][CHK-02][CHK-06][CAP-02][PAY-01][PAY-05][PAY-06] a guest buys 2 x 250 g of real stock and sees the transfer instructions with a unique amount", async ({ request }) => {
  expect(await stock(request, P.id)).toEqual({ on_hand: 1000, reserved: 0, available: 1000 });
  usedBefore = (await quota(request)).used;

  await addToCart(buyer, P, 250, 2);
  await goToCheckout(buyer);
  await fillCheckout(buyer, BUYER);
  await placeButton(buyer).click();
  await expect(buyer).toHaveURL(/\/en\/order\/[A-Za-z0-9_-]{20,}$/);
  token = new URL(buyer.url()).pathname.split("/").pop()!;
  placed = await track(request, token);
  leftOpen(placed.order_number);

  expect(placed.status).toBe("AWAITING_PAYMENT");
  expect(placed.items.map((i) => [i.weight_g, i.quantity])).toEqual([[250, 2]]);
  expect(placed.subtotal_idr).toBe(2 * 190_000);
  expect(placed.unique_code).toBeGreaterThanOrEqual(101);
  expect(placed.unique_code).toBeLessThanOrEqual(999);
  expect(placed.transfer_amount_idr, "amount = subtotal - discount + shipping + unique code").toBe(placed.subtotal_idr - placed.discount_idr + placed.shipping_cost_idr + placed.unique_code);
  const ttlMs = (await getSettings(request)).payment_ttl_hours * 3_600_000;
  expect(Math.abs(Date.parse(placed.expires_at) - Date.now() - ttlMs)).toBeLessThan(5 * 60_000);

  await expect(buyer.getByRole("heading", { name: "Your order", level: 1 })).toBeVisible();
  await expect(buyerStatus(buyer)).toHaveText("Awaiting payment");
  await expect(buyer.getByTestId("order-number")).toHaveText(placed.order_number);
  await expect(buyer.getByTestId("transfer-amount")).toHaveText(rp(placed.transfer_amount_idr));
  const accounts = buyer.getByRole("list", { name: "Transfer to" }).getByRole("listitem");
  await expect(accounts).toHaveCount(1);
  await expect(accounts.first()).toContainText(BANKS[0].bank);
  await expect(accounts.first()).toContainText(BANKS[0].account_number);
  await expect(accounts.first()).toContainText(`Account name: ${BANKS[0].account_name}`);
  const line = (label: string) => buyer.getByTestId("breakdown").locator(`dt:text-is("${label}") + dd`);
  await expect(line("Subtotal")).toHaveText(rp(placed.subtotal_idr));
  await expect(line("Shipping")).toHaveText(rp(placed.shipping_cost_idr));
  await expect(line("Unique code")).toHaveText(rp(placed.unique_code));
  await expect(buyer.getByTestId("deadline")).toContainText(`Pay before ${wib(placed.expires_at)}`);
  await expect(buyer.getByTestId("countdown")).toBeVisible();
  await expect(buyer.getByRole("button", { name: "Copy amount" })).toBeVisible();
  await expect(buyer.getByRole("button", { name: "I've paid" })).toBeVisible();

  expect(await stock(request, P.id), "500 g is reserved, nothing is sold yet").toEqual({ on_hand: 1000, reserved: 500, available: 500 });
  expect((await quota(request)).used, "the order took one daily slot").toBe(usedBefore + 1);
});

test("[E2E-01][PAY-13][PAY-15] 'I've paid' moves the order to review, extends the deadline and keeps the transfer details", async ({ request }) => {
  await buyer.getByLabel("Sender name (optional)").fill("Flow Buyer");
  await buyer.getByRole("button", { name: "I've paid" }).click();
  await expect(buyerStatus(buyer)).toHaveText("Being checked");
  await expect(buyer.getByTestId("transfer-amount")).toHaveText(rp(placed.transfer_amount_idr));
  await expect(buyer.getByRole("button", { name: "I've paid" })).toHaveCount(0);

  const after = await track(request, token);
  expect(after.status).toBe("PAYMENT_REVIEW");
  expect(after.claim.claim_count).toBe(1);
  expect(Date.parse(after.expires_at) - Date.parse(placed.expires_at)).toBe((await getSettings(request)).claim_extension_hours * 3_600_000);
  expect(await stock(request, P.id), "a claim does not touch stock").toEqual({ on_hand: 1000, reserved: 500, available: 500 });
});

test("[E2E-01][PAY-07][PAY-08][INV-08][ORD-02] the admin finds the order by its exact amount, marks it paid, and the reservation becomes sold exactly once", async ({ page, request }) => {
  await openInAdmin(page, placed);
  await expect(adminStatus(page)).toHaveText("Needs checking");
  await expect(page.getByRole("region", { name: "Payment" })).toContainText("Flow Buyer");
  await adminAct(page, "Mark as paid", { note: "Checked in BCA statement" });
  await expect(adminStatus(page)).toHaveText("Paid");

  const detail = await adminOrder(request, placed.order_number);
  expect(detail.status).toBe("PAID");
  expect(detail.paid_at).not.toBeNull();
  expect(detail.timeline.at(-1)?.note).toBe("Checked in BCA statement");
  expect(await stock(request, P.id), "reserved 500 g became sold: on hand drops, reservation is gone").toEqual({ on_hand: 500, reserved: 0, available: 500 });

  const again = await adminPost(request, placed.order_number, "approve");
  expect(again.status(), "a second approve is refused").toBe(409);
  expect(await stock(request, P.id), "and does not sell the grams twice").toEqual({ on_hand: 500, reserved: 0, available: 500 });

  await buyer.reload();
  await expect(buyerStatus(buyer)).toHaveText("Paid");
  await expect(buyer.getByRole("list", { name: "Transfer to" })).toHaveCount(0);
  await expect(buyer.getByTestId("countdown")).toHaveCount(0);
});

test("[E2E-01][ADM-04][SHP-08] the admin processes the order and ships it with a tracking number", async ({ page, request }) => {
  await openInAdmin(page, placed);
  await expect(adminActions(page).getByRole("button")).toHaveText(["Start processing"]);
  await adminAct(page, "Start processing");
  await expect(adminStatus(page)).toHaveText("Processing");

  await buyer.reload();
  await expect(buyerStatus(buyer)).toHaveText("Preparing");
  await expect(buyer.getByText("Tracking number not available yet")).toBeVisible();

  await adminAct(page, "Enter tracking number");
  const form = page.getByRole("form", { name: "Enter tracking number" });
  await form.getByLabel("Courier").fill("JNE");
  await form.getByLabel("Service").fill("REG");
  await form.getByLabel("Tracking number").fill(RESI);
  await form.getByRole("button", { name: "Save and ship" }).click();
  await expect(adminStatus(page)).toHaveText("Shipped");
  await expect(page.getByRole("region", { name: "Shipping" })).toContainText(RESI);
  const detail = await adminOrder(request, placed.order_number);
  expect([detail.status, detail.shipment?.courier, detail.shipment?.tracking_number]).toEqual(["SHIPPED", "JNE", RESI]);
  expect(await stock(request, P.id)).toEqual({ on_hand: 500, reserved: 0, available: 500 });
});

test("[E2E-01][ORD-07][ORD-11] the buyer sees the tracking number, then the admin completes the order and the timeline ends there", async ({ page, request }) => {
  await buyer.reload();
  await expect(buyerStatus(buyer)).toHaveText("Shipped");
  await expect(buyer.getByTestId("tracking-number")).toHaveText(RESI);
  await expect(buyer.getByTestId("shipment")).toContainText("JNE REG");
  await expect(buyer.getByText("Tracking number not available yet")).toHaveCount(0);

  await openInAdmin(page, placed);
  await adminAct(page, "Mark completed", {});
  await expect(adminStatus(page)).toHaveText("Completed");
  await expect(adminActions(page).getByText("No action is available for this status.")).toBeVisible();

  await buyer.reload();
  await expect(buyerStatus(buyer)).toHaveText("Completed");
  await expect(buyer.getByTestId("tracking-number")).toHaveText(RESI);
  const done = await track(request, token);
  expect(done.timeline.map((e) => e.to_status)).toEqual(["AWAITING_PAYMENT", "PAYMENT_REVIEW", "PAID", "PROCESSING", "SHIPPED", "COMPLETED"]);
  const progress = buyer.getByRole("list", { name: "Progress" }).getByRole("listitem");
  await expect(progress).toHaveCount(done.timeline.length);
  await expect(progress.first()).toContainText("Order placed");
  await expect(progress.last()).toContainText("Completed");
  await expect(buyer.locator("body")).not.toContainText(token);

  expect(await stock(request, P.id), "completing an order does not move stock").toEqual({ on_hand: 500, reserved: 0, available: 500 });
  expect(await isAvailable(request, P.slug), "the 500 g left is still for sale").toBe(true);
});
