import { expect, test } from "@playwright/test";
import { createLot, csrf, postProduct, today } from "./seed";

const RUN = Date.now().toString(36);

test("[INV-04] a result far from the expected shrink is asked about before the batch is completed", async ({ page, request }) => {
  const made = await postProduct(request, `shrink-${RUN}`, `Shrink ${RUN}`);
  expect(made.status(), await made.text()).toBe(201);
  const product = await made.json();
  const headers = await csrf(request);
  const lot = await createLot(request, `Shrink Lot ${RUN}`, 5000);
  const plan = await request.post("/api/admin/batches", { headers, data: { green_lot_id: lot, product_id: product.id, green_g: 3000, planned_for: today(), profile: `shrink ${RUN}` } });
  expect(plan.status(), await plan.text()).toBe(201);

  await page.goto("/admin/batches");
  const row = page.getByRole("list", { name: "Batches" }).getByRole("listitem").filter({ hasText: `shrink ${RUN}` });
  await row.getByRole("button", { name: /^Complete batch/ }).click();
  await row.getByLabel("Roasted weight (g)").fill("255");
  await row.getByRole("button", { name: "Save result" }).click();
  await expect(row.getByRole("alert")).toContainText("91.5%");
  await expect(row.getByText("Planned", { exact: true }), "nothing was saved yet").toBeVisible();
  await row.getByRole("button", { name: "Yes, save this result" }).click();
  await expect(row.getByText("Roasted", { exact: true })).toBeVisible();
});

test("[NFR-06] an unknown address gets a 404 page in the visitor's language, with a way home", async ({ page }) => {
  const res = await page.goto("/id/tidak-ada");
  expect(res!.status()).toBe(404);
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("main").getByRole("link").first()).toBeVisible();
});
