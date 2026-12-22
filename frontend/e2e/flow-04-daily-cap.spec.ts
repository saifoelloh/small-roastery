import { expect, test, type APIRequestContext } from "@playwright/test";
import { addToCart, closeShop, createLot, createProduct, expectRefused, fillCheckout, goToCheckout, isAvailable, leftOpen, newBuyer, one, openShop, place, placeButton, postOrder, quota, roastBatch, RUN, stock, variantOf } from "./flow";
import { putSettings } from "./order-flow";
import type { Product } from "./seed";

// E2E-04: the daily order cap is full. A real checkout in the browser is refused with a clear message and leaves nothing behind;
// one more slot lets the very same checkout through; two buyers racing for the last slot get one order between them.
test.describe.configure({ mode: "serial", timeout: 180_000 });

let P: Product;
let saved: Awaited<ReturnType<typeof openShop>>;
let used = 0;
const BUYER = newBuyer("e2e04");

const orders = async (request: APIRequestContext, q: string) => {
  const res = await request.get(`/api/admin/orders?q=${encodeURIComponent(q)}`);
  expect(res.status()).toBe(200);
  return (await res.json()) as { total: number };
};

test.beforeAll(async ({ request }) => {
  saved = await openShop(request);
  P = await createProduct(request, `flow4-${RUN}`, `Flow Four ${RUN}`, "FILTER");
  const lot = await createLot(request, `Flow Four Lot ${RUN}`, 1000);
  await roastBatch(request, lot, P.id, 600, 500);
});

test.afterAll(async ({ request }) => {
  await closeShop(request, saved);
});

test("[E2E-04][CAP-01][CAP-03][CHK-06] with the daily cap full the browser checkout is refused with a clear message and leaves no order and no reservation", async ({ page, request }) => {
  await place(request, one(P), "e2e04-first");
  used = (await quota(request)).used;
  expect(used, "the first order took a slot").toBeGreaterThanOrEqual(1);
  const held = await stock(request, P.id);
  expect(held).toEqual({ on_hand: 500, reserved: 100, available: 400 });

  // The buyer is already on a filled-in checkout when the last slot goes, so the server has to say no.
  await addToCart(page, P, 100, 1);
  await goToCheckout(page);
  await fillCheckout(page, BUYER);
  await putSettings(request, { daily_order_cap: used });
  expect((await quota(request)).cap).toBe(used);
  const reply = page.waitForResponse((r) => r.url().endsWith("/api/orders") && r.request().method() === "POST");
  await placeButton(page).click();
  const res = await reply;
  expect(res.status()).toBe(409);
  expect((await res.json()).code).toBe("daily_cap_full");

  await expect(page.locator('form [tabindex="-1"][role="alert"]')).toContainText("Today's order quota is full. Please try again tomorrow.");
  await expect(page).toHaveURL(/\/en\/checkout$/);
  await expect(page.locator("#store-banner")).toBeVisible();
  expect(await page.evaluate(() => localStorage.getItem("roastery.cart")), "the cart is kept").toContain(variantOf(P, 100).id);

  expect((await orders(request, BUYER.name)).total, "no order exists for this buyer").toBe(0);
  expect(await stock(request, P.id), "no grams stayed reserved").toEqual(held);
  expect((await quota(request)).used, "no slot was taken").toBe(used);
  expect(await isAvailable(request, P.slug)).toBe(true);

  await page.reload();
  await expect(page.getByLabel("Name", { exact: true }), "the typed form survives a reload").toHaveValue(BUYER.name);
  await expect(page.locator("#store-banner")).toBeVisible();
  await expect(placeButton(page), "a buyer who arrives later is told up front").toBeDisabled();
});

test("[E2E-04][CAP-03][CAP-01] one more slot and the very same checkout goes through, so the refusal was the cap and nothing else", async ({ page, request }) => {
  await putSettings(request, { daily_order_cap: used + 1 });
  await addToCart(page, P, 100, 1);
  await goToCheckout(page);
  await fillCheckout(page, BUYER);
  await expect(placeButton(page)).toBeEnabled();
  await placeButton(page).click();
  await expect(page).toHaveURL(/\/en\/order\/[A-Za-z0-9_-]{20,}$/);
  await expect(page.getByTestId("status")).toHaveText("Awaiting payment");
  leftOpen((await page.getByTestId("order-number").innerText()).trim());

  expect((await orders(request, BUYER.name)).total).toBe(1);
  expect((await quota(request)).used).toBe(used + 1);
  expect(await stock(request, P.id)).toEqual({ on_hand: 500, reserved: 200, available: 300 });
  await expectRefused(await postOrder(request, one(P), newBuyer("e2e04-after")), 409, "daily_cap_full");
});

// One round is a smoke check; the race itself is proven by backend/internal/checkout/concurrency_test.go.
test("[E2E-04][CAP-05][E-01] two buyers racing for the last slot get exactly one order, and one reservation, between them", async ({ request }) => {
  const now = (await quota(request)).used;
  await putSettings(request, { daily_order_cap: now + 1 });
  const results = await Promise.all([postOrder(request, one(P), newBuyer("e2e04-race-a")), postOrder(request, one(P), newBuyer("e2e04-race-b"))]);
  expect(results.map((r) => r.status()).sort()).toEqual([201, 409]);
  const won = results.find((r) => r.status() === 201)!;
  leftOpen(((await won.json()) as { order_number: string }).order_number);
  await expectRefused(results.find((r) => r.status() === 409)!, 409, "daily_cap_full");
  expect((await quota(request)).used).toBe(now + 1);
  expect(await stock(request, P.id), "only the winner holds grams").toEqual({ on_hand: 500, reserved: 300, available: 200 });
});
