import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { adminPost, closeShop, createProduct, expectRefused, inventoryReport, isAvailable, newBuyer, one, openShop, place, postOrder, RUN, stock, today, variantOf } from "./flow";
import { csrf, type Product } from "./seed";
import { getSettings } from "./order-flow";
import type { components } from "../lib/api/schema";

// E2E-05: one green lot is roasted twice, once as an espresso and once as a filter. The two roasts are two products with their
// own batches and prices; both are sold, and the inventory report must agree with every gram.
test.describe.configure({ mode: "serial", timeout: 180_000 });
test.use({ viewport: { width: 1280, height: 900 } });

const SUPPLIER = `Flow Five Lot ${RUN}`;
const LOT_G = 10_000;
const ESPRESSO = { green: 4000, roasted: 3400 };
const FILTER = { green: 5000, roasted: 4300 };

let PE: Product;
let PF: Product;
let lotId = "";
let saved: Awaited<ReturnType<typeof openShop>>;

const batchRow = (page: Page, text: string | RegExp) => page.getByRole("list", { name: "Batches" }).getByRole("listitem").filter({ hasText: text });
const lotLine = async (request: APIRequestContext) => (await inventoryReport(request)).lots.find((l) => l.lot_id === lotId)!;
const batchLine = async (request: APIRequestContext, productId: string) => {
  const lines = (await inventoryReport(request)).batches.filter((b) => b.product_id === productId);
  expect(lines, "one batch per product").toHaveLength(1);
  return lines[0];
};

async function planAndRoast(page: Page, p: Product, w: { green: number; roasted: number }, profile: string) {
  await page.goto("/admin/batches");
  await page.getByLabel("Green lot").selectOption(lotId);
  await page.getByLabel("Product").selectOption({ label: p.name });
  await page.getByLabel("Green weight (g)").fill(String(w.green));
  await page.getByLabel("Profile (optional)").fill(profile);
  await page.getByRole("button", { name: "Plan batch" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Batch planned." })).toBeVisible();
  const row = batchRow(page, profile);
  await expect(row).toContainText("Planned");
  await expect(row).toContainText(`${w.green.toLocaleString("en-US")} g`);
  await row.getByRole("button", { name: /^Complete batch/ }).click();
  await page.getByLabel("Roasted weight (g)").fill(String(w.roasted));
  await page.getByRole("button", { name: "Save result" }).click();
  await expect(row).toContainText("Roasted");
  return row;
}

test.beforeAll(async ({ request }) => {
  saved = await openShop(request);
  PE = await createProduct(request, `flow5e-${RUN}`, `Flow Five Espresso ${RUN}`, "ESPRESSO");
  PF = await createProduct(request, `flow5f-${RUN}`, `Flow Five Filter ${RUN}`, "FILTER");
});

test.afterAll(async ({ request }) => {
  await closeShop(request, saved);
});

test("[E2E-05][INV-01][INV-02][INV-03][INV-04][INV-05][INV-12][INV-16] the owner records one 10 kg lot and roasts 4,000 g of it as the espresso: planning adds no stock, finishing adds the real grams", async ({ page, request }) => {
  await page.goto("/admin/green-lots");
  await page.getByLabel("Supplier", { exact: true }).fill(SUPPLIER);
  await page.getByLabel("Weight (kg)").fill("10");
  await page.getByLabel("Price per kg (Rp)").fill("120000");
  await page.getByRole("button", { name: "Save lot" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Lot saved." })).toBeVisible();
  const found = await request.get(`/api/admin/green-lots?q=${encodeURIComponent(SUPPLIER)}`);
  lotId = ((await found.json()).items as { id: string; weight_g: number }[]).find((l) => l.weight_g === LOT_G)!.id;
  expect(lotId).toBeTruthy();

  await page.goto("/admin/batches");
  await page.getByLabel("Green lot").selectOption(lotId);
  await expect(page.getByText("Left in this lot: 10,000 g")).toBeVisible();
  await page.getByLabel("Product").selectOption({ label: PE.name });
  await page.getByLabel("Green weight (g)").fill(String(ESPRESSO.green));
  await page.getByLabel("Profile (optional)").fill("Espresso 11:00");
  await page.getByRole("button", { name: "Plan batch" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Batch planned." })).toBeVisible();
  const row = batchRow(page, "Espresso 11:00");
  await expect(row).toContainText("Planned");
  const shrink = (await getSettings(request)).shrink_default_pct.espresso;
  await expect(row).toContainText(`${Math.round(ESPRESSO.green * (1 - shrink / 100)).toLocaleString("en-US")} g`);
  expect((await lotLine(request)).remaining_g, "a planned batch already takes its green").toBe(LOT_G - ESPRESSO.green);
  expect((await inventoryReport(request)).batches.filter((b) => b.product_id === PE.id), "a plan is not stock").toHaveLength(0);
  expect(await isAvailable(request, PE.slug)).toBe(false);

  await row.getByRole("button", { name: /^Complete batch/ }).click();
  await page.getByLabel("Roasted weight (g)").fill(String(ESPRESSO.roasted));
  await expect(page.getByRole("status").filter({ hasText: "Shrink 15%" })).toBeVisible();
  await page.getByRole("button", { name: "Save result" }).click();
  await expect(row).toContainText("Roasted");
  await expect(row).toContainText("Shrink 15%");

  const line = await batchLine(request, PE.id);
  expect([line.green_g, line.roasted_g, line.on_hand_g, line.reserved_g, line.available_g]).toEqual([ESPRESSO.green, ESPRESSO.roasted, ESPRESSO.roasted, 0, ESPRESSO.roasted]);
  expect(line.shrink_pct_actual).toBeCloseTo(15, 5);
  expect(await isAvailable(request, PE.slug)).toBe(true);
});

test("[E2E-05][INV-15][INV-16][INV-06] the same lot is roasted a second time as the filter; the lot cannot be drawn past its weight", async ({ page, request }) => {
  let sent = 0;
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().includes("/api/admin/batches")) sent += 1;
  });
  const row = await planAndRoast(page, PF, FILTER, "Filter 9:30");
  await expect(row).toContainText("Shrink 14%");
  expect(sent, "planning and completing were each sent").toBe(2);

  const lot = await lotLine(request);
  expect([lot.weight_g, lot.committed_g, lot.remaining_g]).toEqual([LOT_G, ESPRESSO.green + FILTER.green, LOT_G - ESPRESSO.green - FILTER.green]);
  const e = await batchLine(request, PE.id);
  const f = await batchLine(request, PF.id);
  expect(e.batch_id).not.toBe(f.batch_id);
  expect([f.green_g, f.on_hand_g]).toEqual([FILTER.green, FILTER.roasted]);
  expect(f.shrink_pct_actual).toBeCloseTo(14, 5);

  const over = await request.post("/api/admin/batches", { headers: await csrf(request), data: { green_lot_id: lotId, product_id: PF.id, green_g: 1001, planned_for: today() } });
  expect(over.status(), "1,001 g does not fit in the 1,000 g left").toBe(409);
  expect((await lotLine(request)).remaining_g).toBe(1000);

  await page.goto("/admin/batches");
  await page.getByLabel("Green lot").selectOption(lotId);
  await expect(page.getByText("Left in this lot: 1,000 g")).toBeVisible();
  await page.getByLabel("Product").selectOption({ label: PF.name });
  await page.getByLabel("Green weight (g)").fill("1001");
  await page.getByRole("button", { name: "Plan batch" }).click();
  await expect(page.getByText("Only 1,000 g is left in this lot.")).toBeVisible();
  expect(sent, "refused before anything was sent").toBe(2);
  expect((await lotLine(request)).remaining_g).toBe(1000);
});

test("[E2E-05][INV-07][INV-09][INV-13][ADM-03][PAY-08][CHK-06] both products are sold in one order: reserved, then sold from their own batches, and the report, the dashboard and the stock page agree in grams", async ({ page, request }) => {
  const order = await place(request, [...one(PE, 250, 2), ...one(PF, 100, 3)], "e2e05");
  expect(order.subtotal_idr).toBe(2 * variantOf(PE, 250).price_idr + 3 * variantOf(PF, 100).price_idr);
  expect(await stock(request, PE.id), "2 x 250 g reserved from the espresso batch").toEqual({ on_hand: 3400, reserved: 500, available: 2900 });
  expect(await stock(request, PF.id), "3 x 100 g reserved from the filter batch").toEqual({ on_hand: 4300, reserved: 300, available: 4000 });

  expect((await adminPost(request, order.order_number, "approve")).status()).toBe(200);
  expect(await stock(request, PE.id)).toEqual({ on_hand: 2900, reserved: 0, available: 2900 });
  expect(await stock(request, PF.id)).toEqual({ on_hand: 4000, reserved: 0, available: 4000 });

  await place(request, one(PF, 250, 1), "e2e05b");
  expect(await stock(request, PF.id), "a second, unpaid order holds 250 g more").toEqual({ on_hand: 4000, reserved: 250, available: 3750 });
  expect(await stock(request, PE.id)).toEqual({ on_hand: 2900, reserved: 0, available: 2900 });

  const lot = await lotLine(request);
  expect(lot.remaining_g, "selling roasted coffee does not touch the green left").toBe(1000);

  const dash = (await (await request.get("/api/admin/dashboard")).json()) as components["schemas"]["Dashboard"];
  for (const [p, want] of [[PE, { on_hand_g: 2900, reserved_g: 0, available_g: 2900 }], [PF, { on_hand_g: 4000, reserved_g: 250, available_g: 3750 }]] as const) {
    expect(dash.roasted_stock.find((r) => r.product_id === p.id), `dashboard row for ${p.name}`).toMatchObject(want);
  }

  await page.goto("/admin/stock");
  const cells = (name: string) => page.getByRole("table", { name: "Stock per product" }).getByRole("row").filter({ hasText: name }).getByRole("cell");
  // batches, green, roasted, on hand, reserved, available
  await expect(cells(PE.name)).toHaveText(["1", "4,000 g", "3,400 g", "2,900 g", "0 g", "2,900 g"]);
  await expect(cells(PF.name)).toHaveText(["1", "5,000 g", "4,300 g", "4,000 g", "250 g", "3,750 g"]);
  await expect(page.getByRole("table", { name: "Green left per lot" }).getByRole("row").filter({ hasText: SUPPLIER })).toContainText("1,000 g");
  await expect(page.getByRole("table", { name: "Batches, oldest first" }).getByRole("row").filter({ hasText: PE.name })).toContainText("15%");

  expect(await isAvailable(request, PE.slug)).toBe(true);
  expect(await isAvailable(request, PF.slug)).toBe(true);
  await expectRefused(await postOrder(request, one(PE, 250, 12), newBuyer("e2e05-over")), 409, "out_of_stock");
  expect(await stock(request, PE.id), "an order for more than is left reserves nothing").toEqual({ on_hand: 2900, reserved: 0, available: 2900 });
});
