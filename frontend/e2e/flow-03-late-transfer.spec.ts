import { expect, test } from "@playwright/test";
import { adminAct, adminActions, adminOrder, adminPost, adminStatus, buyerStatus, closeShop, createLot, createProduct, createVoucher, expire, isAvailable, one, openInAdmin, openShop, place, quota, roastBatch, RUN, stock, voucherUsed } from "./flow";
import { track, type Placed } from "./order-flow";
import type { Product } from "./seed";

// E2E-03: a transfer arrives after the order expired. With the stock still there the admin recovers the order (stock sold, slot and
// voucher taken again); with the stock gone the recovery is refused without a trace and the order goes to refund, then refunded.
test.describe.configure({ mode: "serial", timeout: 180_000 });
test.use({ viewport: { width: 1280, height: 900 } });

let PR: Product; // exactly one 100 g bag, recovered later
let PF: Product; // exactly one 100 g bag, bought by someone else before the late transfer is looked at
let voucherR = "";
let voucherF = "";
let voucherRId = "";
let voucherFId = "";
let R: Placed;
let F: Placed;
let usedBefore = 0;
let usedAfterExpiry = 0;
let saved: Awaited<ReturnType<typeof openShop>>;

test.beforeAll(async ({ request }) => {
  saved = await openShop(request);
  PR = await createProduct(request, `flow3r-${RUN}`, `Flow Three R ${RUN}`, "FILTER");
  PF = await createProduct(request, `flow3f-${RUN}`, `Flow Three F ${RUN}`, "FILTER");
  const lot = await createLot(request, `Flow Three Lot ${RUN}`, 1000);
  await roastBatch(request, lot, PR.id, 120, 100);
  await roastBatch(request, lot, PF.id, 120, 100);
  voucherR = `F3R${RUN.toUpperCase()}`;
  voucherF = `F3F${RUN.toUpperCase()}`;
  voucherRId = await createVoucher(request, voucherR);
  voucherFId = await createVoucher(request, voucherF);
});

test.afterAll(async ({ request }) => {
  await closeShop(request, saved);
});

test("[E2E-03][ORD-03][PAY-13][PAY-15][E-06] two orders expire for real; the buyer's late-transfer button only raises an alert, the status and the stock stay as they were", async ({ page, request }) => {
  usedBefore = (await quota(request)).used;
  R = await place(request, one(PR), "e2e03r", voucherR);
  F = await place(request, one(PF), "e2e03f", voucherF);
  expect((await quota(request)).used).toBe(usedBefore + 2);
  expect([await voucherUsed(request, voucherRId), await voucherUsed(request, voucherFId)]).toEqual([1, 1]);

  await expire([R.order_number, F.order_number]);
  usedAfterExpiry = (await quota(request)).used;
  expect(usedAfterExpiry, "both slots are back").toBe(usedBefore);
  expect([await voucherUsed(request, voucherRId), await voucherUsed(request, voucherFId)]).toEqual([0, 0]);
  for (const p of [PR, PF]) expect(await stock(request, p.id)).toEqual({ on_hand: 100, reserved: 0, available: 100 });

  for (const o of [R, F]) {
    const before = await track(request, o.tracking_token);
    await page.goto(`/en/order/${o.tracking_token}`);
    await expect(buyerStatus(page)).toHaveText("Expired");
    await page.getByRole("button", { name: "I already transferred" }).click();
    await expect(page.getByText("We've been told about your transfer and will check it.")).toBeVisible();
    await expect(buyerStatus(page)).toHaveText("Expired");
    const after = await track(request, o.tracking_token);
    expect(after.status).toBe("EXPIRED");
    expect(after.claim.claim_count, "the claim is recorded").toBe(before.claim.claim_count + 1);
    expect(after.expires_at, "a claim on an expired order does not extend anything").toBe(before.expires_at);
  }
  for (const p of [PR, PF]) expect(await stock(request, p.id), "and reserves nothing").toEqual({ on_hand: 100, reserved: 0, available: 100 });
  expect((await quota(request)).used).toBe(usedAfterExpiry);
});

test("[E2E-03][PAY-07][PAY-08][PAY-10][CAP-06][DSC-08] the admin finds the late transfer by its amount and recovers the order: paid, stock sold, slot and voucher taken again", async ({ page, request }) => {
  await openInAdmin(page, R);
  await expect(adminStatus(page)).toHaveText("Expired");
  await expect(adminActions(page).getByRole("button")).toHaveText(["Recover late payment", "Mark refund needed"]);
  await adminAct(page, "Recover late payment", { note: "BCA transfer received 14:05" });
  await expect(adminStatus(page)).toHaveText("Paid");

  const detail = await adminOrder(request, R.order_number);
  expect(detail.status).toBe("PAID");
  expect(detail.paid_at).not.toBeNull();
  expect(detail.timeline.at(-1)).toMatchObject({ from_status: "EXPIRED", to_status: "PAID", actor: "ADMIN", note: "BCA transfer received 14:05" });
  expect(await stock(request, PR.id), "the 100 g was reserved again and sold").toEqual({ on_hand: 0, reserved: 0, available: 0 });
  expect(await isAvailable(request, PR.slug)).toBe(false);
  expect((await quota(request)).used, "the recovered order holds a slot again").toBe(usedAfterExpiry + 1);
  expect(await voucherUsed(request, voucherRId), "and its voucher use").toBe(1);

  await page.goto(`/en/order/${R.tracking_token}`);
  await expect(buyerStatus(page)).toHaveText("Paid");
  await expect(page.getByRole("list", { name: "Transfer to" })).toHaveCount(0);

  const refund = await adminPost(request, R.order_number, "refund-required");
  expect(refund.status(), "refund-required is reachable only from EXPIRED").toBe(409);
  expect((await adminPost(request, R.order_number, "recover")).status(), "a recovered order cannot be recovered twice").toBe(409);
  expect(await stock(request, PR.id)).toEqual({ on_hand: 0, reserved: 0, available: 0 });
  expect((await quota(request)).used).toBe(usedAfterExpiry + 1);
});

test("[E2E-03][E-03][PAY-10][INV-09] with the grams gone, recovering is refused and leaves no slot, no reservation and no voucher use behind", async ({ page, request }) => {
  const rival = await place(request, one(PF), "e2e03-rival");
  expect((await adminPost(request, rival.order_number, "approve")).status()).toBe(200);
  expect(await stock(request, PF.id), "the rival bought and paid for the last 100 g").toEqual({ on_hand: 0, reserved: 0, available: 0 });
  const used = (await quota(request)).used;
  expect(used).toBe(usedAfterExpiry + 2);

  await openInAdmin(page, F);
  await adminAct(page, "Recover late payment", { note: "late transfer" });
  await expect(page.getByRole("main").getByRole("alert").filter({ hasText: "There is not enough roasted stock to recover this order." })).toBeVisible();
  await expect(page.getByRole("form", { name: "Recover late payment", exact: true })).toBeVisible();
  await expect(adminStatus(page)).toHaveText("Expired");

  expect((await adminOrder(request, F.order_number)).status).toBe("EXPIRED");
  expect(await stock(request, PF.id)).toEqual({ on_hand: 0, reserved: 0, available: 0 });
  expect((await quota(request)).used, "no slot was taken").toBe(used);
  expect(await voucherUsed(request, voucherFId), "no voucher use was taken").toBe(0);
  expect((await track(request, F.tracking_token)).status).toBe("EXPIRED");
});

test("[E2E-03][PAY-10][PAY-11][ORD-02] the refused order goes to refund required, and refunded needs a note", async ({ page, request }) => {
  const used = (await quota(request)).used;
  await openInAdmin(page, F);
  await adminAct(page, "Mark refund needed", {});
  await expect(adminStatus(page)).toHaveText("Refund due");
  await expect(adminActions(page).getByRole("button")).toHaveText(["Mark refunded"]);

  await page.goto(`/en/order/${F.tracking_token}`);
  await expect(buyerStatus(page)).toHaveText("Refund in progress");
  await expect(page.getByText("We're arranging a refund for your payment.")).toBeVisible();

  await openInAdmin(page, F);
  await adminActions(page).getByRole("button", { name: "Mark refunded", exact: true }).click();
  const form = page.getByRole("form", { name: "Mark refunded", exact: true });
  await form.getByRole("button", { name: "Confirm" }).click();
  await expect(form.getByText("This field is required.")).toBeVisible();
  expect((await adminOrder(request, F.order_number)).status, "no note, no refund").toBe("REFUND_REQUIRED");
  await form.getByLabel("Note").fill("Transferred back via BCA, 22 Dec");
  await form.getByRole("button", { name: "Confirm" }).click();
  await expect(adminStatus(page)).toHaveText("Refunded");
  await expect(adminActions(page).getByText("No action is available for this status.")).toBeVisible();

  const detail = await adminOrder(request, F.order_number);
  expect(detail.timeline.slice(-3).map((e) => [e.from_status, e.to_status, e.actor])).toEqual([
    ["AWAITING_PAYMENT", "EXPIRED", "SYSTEM"],
    ["EXPIRED", "REFUND_REQUIRED", "ADMIN"],
    ["REFUND_REQUIRED", "REFUNDED", "ADMIN"],
  ]);
  expect(detail.timeline.at(-1)?.note).toBe("Transferred back via BCA, 22 Dec");

  await page.goto(`/en/order/${F.tracking_token}`);
  await expect(buyerStatus(page)).toHaveText("Refunded");
  await expect(page.getByText("Your payment has been refunded.")).toBeVisible();

  expect((await adminPost(request, F.order_number, "recover")).status(), "a refunded order cannot be recovered").toBe(409);
  expect(await stock(request, PF.id), "a refund moves no stock").toEqual({ on_hand: 0, reserved: 0, available: 0 });
  expect((await quota(request)).used, "and no slot").toBe(used);
  expect(await voucherUsed(request, voucherFId)).toBe(0);
});
