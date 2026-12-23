import { expect, test, type APIRequestContext } from "@playwright/test";
import { Admin, placeOrder, type Placed } from "./order-flow";
import { createLot, csrf, postProduct, today, type Product } from "./seed";

const RUN = Date.now().toString(36);
const ROAST_DATE = "2026-12-05"; // an early day of the month, so a one-day shift or a leading zero would show
const ANY_ROAST_LINE = /Roast date:|Tanggal sangrai|Tanggal roasting|Roasted (today|yesterday|hari ini|kemarin|\d+ )/;

async function stockedProduct(request: APIRequestContext, slug: string): Promise<Product> {
  const made = await postProduct(request, slug, `Roast Date ${slug}`);
  expect(made.status(), await made.text()).toBe(201);
  const product = (await made.json()) as Product;
  const headers = await csrf(request);
  const lot = await createLot(request, `Roast Date Lot ${RUN}`, 5000);
  const plan = await request.post("/api/admin/batches", { headers, data: { green_lot_id: lot, product_id: product.id, green_g: 2000, planned_for: today() } });
  expect(plan.status(), await plan.text()).toBe(201);
  const done = await request.post(`/api/admin/batches/${((await plan.json()) as { id: string }).id}/complete`, { headers, data: { roasted_g: 1700, roast_date: ROAST_DATE } });
  expect(done.status(), await done.text()).toBe(200);
  return product;
}

test.describe("[CAT-04][CAT-09] the roast date is for the back office only", () => {
  const slug = `roast-date-${RUN}`;
  let order: Placed;

  test.beforeAll(async ({ request }) => {
    const product = await stockedProduct(request, slug);
    order = await placeOrder(request, product, { name: "Rani Roast", phone: "081234500011", email: "rani.roast@example.com", address: "Jl. Tebet Raya No. 3" });
  });

  for (const lang of ["en", "id"]) {
    test(`the ${lang} product page and order page show no roast date`, async ({ page }) => {
      await page.goto(`/${lang}/product/${slug}`);
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      await expect(page.getByRole("main")).not.toContainText(ANY_ROAST_LINE);
      await expect(page.getByRole("main")).not.toContainText(/Roast level/);
      await page.goto(`/${lang}/order/${order.tracking_token}`);
      await expect(page.getByText(order.order_number).first()).toBeVisible();
      await expect(page.getByRole("main")).not.toContainText(ANY_ROAST_LINE);
    });
  }

  test("the admin order shows the roast date of each line, for the package label", async ({ page, request }) => {
    const { id } = await new Admin(request, order.order_number).detail();
    await page.goto(`/admin/orders/${id}`);
    await expect(page.getByRole("region", { name: "Items" }).getByRole("listitem")).toContainText("Roast date: 5 Dec 2026");
  });
});
