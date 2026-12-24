import { expect, test } from "@playwright/test";
import { seedStocked, type Product } from "./seed";

let product: Product;
test.beforeAll(async ({ request }) => {
  product = (await seedStocked(request, "ux-a", 1, "UX Basics"))[0];
});

test("[CHK-01] an empty cart shows no subtotal and no dead checkout button", async ({ page }) => {
  await page.goto("/en/cart");
  await expect(page.getByRole("heading", { name: "Your cart is empty" })).toBeVisible();
  await expect(page.locator("main")).not.toContainText("Subtotal");
  await expect(page.locator("main").getByRole("button")).toHaveCount(0);
});

test("[NFR-05] adding the same coffee again writes a new status message, so it is read out again", async ({ page }) => {
  await page.goto(`/en/product/${product.slug}`);
  const add = page.getByRole("button", { name: "Add to cart" });
  await add.click();
  const said = page.getByRole("status").getByText("Added to cart");
  await said.evaluate((el) => el.setAttribute("data-first", ""));
  await add.click();
  await expect(said).toBeVisible();
  await expect(said).not.toHaveAttribute("data-first");
});

test("[NFR-05][SHP-02] choosing a delivery area keeps keyboard focus at that spot", async ({ page }) => {
  await page.goto(`/en/product/${product.slug}`);
  await page.getByRole("button", { name: "Add to cart" }).click();
  await page.goto("/en/checkout");
  await page.getByLabel("District or postal code").fill("tebet");
  await page.getByRole("button", { name: /^Choose Tebet/ }).first().press("Enter");
  await expect(page.getByRole("button", { name: "Change area" })).toBeFocused();
  await expect(page.getByRole("button", { name: "Change area" })).toHaveAccessibleDescription(/Tebet/);
});
