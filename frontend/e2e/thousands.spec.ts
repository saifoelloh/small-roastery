import { expect, test } from "@playwright/test";

// Indonesian owners type thousands separators; "75.000" used to be saved as Rp 75.
const RUN = Date.now().toString(36);

test("[CAT-13] a product price typed as 75.000 is saved as Rp 75,000", async ({ page, request }) => {
  await page.goto("/admin/products/new");
  await page.getByLabel("Name", { exact: true }).fill(`Thousands ${RUN}`);
  await page.getByLabel("100 g (Rp)").fill("75.000");
  await page.locator('[name="is_active"]:visible').uncheck();
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page).toHaveURL(/\/admin\/products\/[0-9a-f-]{36}$/);
  const product = await (await request.get(`/api/admin/products/${page.url().split("/").pop()}`)).json();
  expect(product.variants.map((v: { price_idr: number }) => v.price_idr)).toEqual([75000]);

  await page.getByRole("textbox", { name: "New price for 100 g" }).fill("82.50");
  await expect(page.getByRole("textbox", { name: "New price for 100 g" })).toHaveValue("");
  await page.getByRole("button", { name: "Change price" }).click();
  await expect(page.getByRole("alert").filter({ hasText: "whole number" })).toBeVisible();
});

test("[DSC-01] a voucher amount typed as 50.000 is saved as Rp 50,000", async ({ page, request }) => {
  const code = `TH${RUN}`.toUpperCase();
  await page.goto("/admin/vouchers/new");
  await page.getByLabel("Code").fill(code);
  await page.getByLabel("Type").selectOption("FIXED");
  await page.getByLabel("Amount (Rp)").fill("50.000");
  await page.getByRole("button", { name: "Create voucher" }).click();
  await expect(page).toHaveURL(/\/admin\/vouchers\/[0-9a-f-]{36}\?created=1$/);
  const id = new URL(page.url()).pathname.split("/").pop();
  expect((await (await request.get(`/api/admin/vouchers/${id}`)).json()).amount_idr).toBe(50000);
});
