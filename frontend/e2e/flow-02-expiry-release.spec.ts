import { expect, test } from "@playwright/test";
import { closeShop, createLot, createProduct, createVoucher, expectRefused, expire, isAvailable, newBuyer, one, openShop, place, postOrder, quota, roastBatch, RUN, stock, voucherUsed } from "./flow";
import { putSettings, track, type Placed } from "./order-flow";
import type { Product } from "./seed";

// E2E-02: an unpaid order expires and gives back its stock, its daily slot and its voucher use, each proved by what the shop does
// next (an order that was refused now goes through, exactly once) and by the numbers.
test.describe.configure({ mode: "serial", timeout: 180_000 });

let PX: Product; // stock for exactly one 100 g bag: the order that expires holds all of it
let PY: Product; // the same, for the control order that must not expire
let PZ: Product; // plenty of stock, used to probe the slot and the voucher on their own
let voucherX = "";
let voucherY = "";
let voucherXId = "";
let voucherYId = "";
let usedBefore = 0;
let saved: Awaited<ReturnType<typeof openShop>>;
let X: Placed;
let Y: Placed;

test.beforeAll(async ({ request }) => {
  saved = await openShop(request);
  PX = await createProduct(request, `flow2x-${RUN}`, `Flow Two X ${RUN}`, "FILTER");
  PY = await createProduct(request, `flow2y-${RUN}`, `Flow Two Y ${RUN}`, "FILTER");
  PZ = await createProduct(request, `flow2z-${RUN}`, `Flow Two Z ${RUN}`, "FILTER");
  const lot = await createLot(request, `Flow Two Lot ${RUN}`, 2000);
  await roastBatch(request, lot, PX.id, 120, 100);
  await roastBatch(request, lot, PY.id, 120, 100);
  await roastBatch(request, lot, PZ.id, 1200, 1000);
  voucherX = `F2X${RUN.toUpperCase()}`;
  voucherY = `F2Y${RUN.toUpperCase()}`;
  voucherXId = await createVoucher(request, voucherX);
  voucherYId = await createVoucher(request, voucherY);
});

test.afterAll(async ({ request }) => {
  await closeShop(request, saved);
});

test("[E2E-02][CAP-02][CAP-03][DSC-05][CHK-06][INV-09] two open orders hold their stock, a slot and a voucher use: each is felt by the next buyer", async ({ request }) => {
  usedBefore = (await quota(request)).used;
  X = await place(request, one(PX), "e2e02x", voucherX);
  Y = await place(request, one(PY), "e2e02y", voucherY);
  expect(X.discount_idr, "the voucher is applied to the order").toBe(5000);

  for (const p of [PX, PY]) {
    expect(await stock(request, p.id)).toEqual({ on_hand: 100, reserved: 100, available: 0 });
    expect(await isAvailable(request, p.slug), "a product with every gram reserved is not for sale").toBe(false);
  }
  expect((await quota(request)).used).toBe(usedBefore + 2);
  expect([await voucherUsed(request, voucherXId), await voucherUsed(request, voucherYId)]).toEqual([1, 1]);

  // Each refusal has exactly one possible cause: the slot, the grams, or the voucher.
  await putSettings(request, { daily_order_cap: usedBefore + 2 });
  await expectRefused(await postOrder(request, one(PZ), newBuyer("e2e02-cap")), 409, "daily_cap_full");
  await putSettings(request, { daily_order_cap: 500 });
  await expectRefused(await postOrder(request, one(PX), newBuyer("e2e02-stock")), 409, "out_of_stock");
  await expectRefused(await postOrder(request, one(PZ), newBuyer("e2e02-voucher"), { voucher: voucherX }), 422, "voucher_invalid", "quota_exhausted");

  expect(await stock(request, PZ.id), "refused orders reserved nothing").toEqual({ on_hand: 1000, reserved: 0, available: 1000 });
  expect((await quota(request)).used, "and took no slot").toBe(usedBefore + 2);
  expect(await voucherUsed(request, voucherXId), "and used no voucher").toBe(1);
});

test("[E2E-02][ORD-03][ORD-02] the worker expires the order that is due and leaves the one that is not", async ({ page, request }) => {
  await expire([X.order_number]);

  const expired = await track(request, X.tracking_token);
  expect(expired.status).toBe("EXPIRED");
  expect(expired.timeline.at(-1)).toMatchObject({ from_status: "AWAITING_PAYMENT", to_status: "EXPIRED", actor: "SYSTEM" });
  expect((await track(request, Y.tracking_token)).status, "the control order was not due").toBe("AWAITING_PAYMENT");

  await page.goto(`/en/order/${X.tracking_token}`);
  await expect(page.getByTestId("status")).toHaveText("Expired");
  await expect(page.getByRole("heading", { name: "This order expired" })).toBeVisible();
  await expect(page.getByTestId("transfer-amount")).toHaveCount(0);
  await expect(page.getByRole("list", { name: "Transfer to" })).toHaveCount(0);
});

test("[E2E-02][CAP-02][CAP-04][E-06] the freed slot is released exactly once: one more order fits, the next is refused, and a second pass releases only the newly due order", async ({ request }) => {
  expect((await quota(request)).used, "X's slot is back, Y's is not").toBe(usedBefore + 1);
  await putSettings(request, { daily_order_cap: usedBefore + 2 });
  const extra = await place(request, one(PZ), "e2e02-slot");
  expect((await quota(request)).used).toBe(usedBefore + 2);
  await expectRefused(await postOrder(request, one(PZ), newBuyer("e2e02-slot2")), 409, "daily_cap_full");

  await expire([extra.order_number]);
  expect((await quota(request)).used, "the pass released that slot only, not X's again").toBe(usedBefore + 1);
  await putSettings(request, { daily_order_cap: 500 });
});

test("[E2E-02][INV-08][INV-09][E-06] the freed grams are sellable again, exactly once, and the control order keeps its own", async ({ request }) => {
  expect(await stock(request, PX.id)).toEqual({ on_hand: 100, reserved: 0, available: 100 });
  expect(await isAvailable(request, PX.slug)).toBe(true);
  expect(await stock(request, PY.id), "Y still holds its grams").toEqual({ on_hand: 100, reserved: 100, available: 0 });

  await place(request, one(PX), "e2e02-regrab");
  expect(await stock(request, PX.id)).toEqual({ on_hand: 100, reserved: 100, available: 0 });
  await expectRefused(await postOrder(request, one(PX), newBuyer("e2e02-regrab2")), 409, "out_of_stock");
});

test("[E2E-02][DSC-02][DSC-05][E-06] the freed voucher use works again, exactly once, and the control order keeps its own", async ({ request }) => {
  expect(await voucherUsed(request, voucherXId), "X's use was returned").toBe(0);
  expect(await voucherUsed(request, voucherYId), "Y's use was not").toBe(1);

  const again = await place(request, one(PZ), "e2e02-voucher2", voucherX);
  expect(again.discount_idr).toBe(5000);
  expect(await voucherUsed(request, voucherXId)).toBe(1);
  await expectRefused(await postOrder(request, one(PZ), newBuyer("e2e02-voucher3"), { voucher: voucherX }), 422, "voucher_invalid", "quota_exhausted");
  await expectRefused(await postOrder(request, one(PZ), newBuyer("e2e02-voucher4"), { voucher: voucherY }), 422, "voucher_invalid", "quota_exhausted");
});
