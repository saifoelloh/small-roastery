import { expect, test, type APIRequestContext } from "@playwright/test";
import { createLot, csrf, postProduct, today } from "./seed";

const RUN = Date.now().toString(36);
const ROAST_DATE = "2026-12-05"; // an early day of the month, so a one-day shift or a leading zero would show

async function stockedProduct(request: APIRequestContext, slug: string) {
  const made = await postProduct(request, slug, `Roast Date ${slug}`);
  expect(made.status(), await made.text()).toBe(201);
  const product = (await made.json()) as { id: string };
  const headers = await csrf(request);
  const lot = await createLot(request, `Roast Date Lot ${RUN}`, 5000);
  const plan = await request.post("/api/admin/batches", { headers, data: { green_lot_id: lot, product_id: product.id, green_g: 2000, planned_for: today() } });
  expect(plan.status(), await plan.text()).toBe(201);
  const done = await request.post(`/api/admin/batches/${((await plan.json()) as { id: string }).id}/complete`, { headers, data: { roasted_g: 1700, roast_date: ROAST_DATE } });
  expect(done.status(), await done.text()).toBe(200);
}

test.describe("[CAT-04][CAT-09] the product page shows the roast date as a plain date, never as days ago", () => {
  const slug = `roast-date-${RUN}`;
  const bare = `no-stock-${RUN}`;

  test.beforeAll(async ({ request }) => {
    await stockedProduct(request, slug);
    const made = await postProduct(request, bare, `No Stock ${bare}`);
    expect(made.status(), await made.text()).toBe(201);
  });

  test("English: 'Roast date: Dec 5, 2026'", async ({ page }) => {
    await page.goto(`/en/product/${slug}`);
    await expect(page.getByText("Roast date: Dec 5, 2026")).toBeVisible();
    await expect(page.getByRole("main")).not.toContainText(/Roasted (today|yesterday|\d+ days ago)/);
  });

  test("Indonesian: 'Tanggal sangrai: 5 Des 2026'", async ({ page }) => {
    await page.goto(`/id/product/${slug}`);
    await expect(page.getByText("Tanggal sangrai: 5 Des 2026")).toBeVisible();
    await expect(page.getByRole("main")).not.toContainText(/Roasted (hari ini|kemarin|\d+ hari lalu)/);
  });

  test("a product without a roast date shows no roast date line", async ({ page }) => {
    await page.goto(`/en/product/${bare}`);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByRole("main")).not.toContainText(/Roast date/);
    await expect(page.getByRole("main")).not.toContainText(/Roast level/);
  });

  test("the product page carries no roast level fact", async ({ page }) => {
    await page.goto(`/en/product/${slug}`);
    await expect(page.getByText("Origin", { exact: true })).toBeVisible();
    await expect(page.getByRole("main")).not.toContainText(/Roast level/);
  });

  test("product cards show no 'Roasted ... ago' line", async ({ page }) => {
    await page.goto(`/en/coffee?q=roast+date+${slug}`);
    await expect(page.getByRole("link", { name: new RegExp(`Roast Date ${slug}`) }).first()).toBeVisible();
    await expect(page.getByRole("main")).not.toContainText(/Roasted (today|yesterday|\d+ days ago)/);
  });
});
