import { expect, test, type Page } from "@playwright/test";

// The admin session comes from auth.setup.ts.
async function login(page: Page) {
  await page.goto("/admin");
  await expect(page).toHaveURL(/\/admin$/);
}

test.describe.serial("[ADM-04][CAT-01][CAT-02][CAT-05][CAT-06][CAT-08] catalog", () => {
  const name = `E2E Guji ${Date.now()}`;
  const slug = name.toLowerCase().replace(/[^a-z0-9]+/g, "-");

  test("admin creates a product with two variants; the slug is derived from the name", async ({ page }) => {
    await login(page);
    await page.goto("/admin/products/new");
    await page.getByLabel("Name", { exact: true }).fill(name);
    await expect(page.getByLabel("Slug")).toHaveValue(slug);
    await page.getByLabel("Origin").fill("Guji");
    await page.getByLabel("Process", { exact: true }).fill("Washed");
    await page.getByLabel("Tasting notes", { exact: true }).fill("Jasmine, peach");
    await page.getByLabel("100 g (Rp)").fill("65000");
    await page.getByLabel("200 g (Rp)").fill("120000");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page).toHaveURL(/\/admin\/products\/[0-9a-f-]{36}$/);
    await expect(page.getByText("Rp 65,000", { exact: true })).toBeVisible();
    await expect(page.getByText("Rp 120,000", { exact: true })).toBeVisible();
  });

  test("a repeated slug is rejected with a readable error", async ({ page }) => {
    await login(page);
    await page.goto("/admin/products/new");
    await page.getByLabel("Name", { exact: true }).fill(name);
    await page.getByLabel("Origin").fill("Guji");
    await page.getByLabel("Process", { exact: true }).fill("Washed");
    await page.getByLabel("Tasting notes", { exact: true }).fill("Jasmine");
    await page.getByLabel("100 g (Rp)").fill("1000");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.locator("p[role=alert]")).toHaveText("That slug or size weight is already in use.");
  });

  test("admin changes a variant price and adds a 500 g variant", async ({ page }) => {
    await login(page);
    await page.goto("/admin/products?q=" + encodeURIComponent(name));
    await page.getByRole("link", { name }).click();
    await expect(page.getByText("New price", { exact: true }).first(), "[ADM-04] the price box has a visible label").toBeVisible();
    await page.getByLabel("New price for 100 g").fill("70000");
    await page.getByRole("button", { name: "Change price" }).first().click();
    await expect(page.getByRole("status").filter({ hasText: "100 g: Rp 70,000 saved" })).toBeVisible();
    await expect(page.getByLabel("New price for 100 g")).toHaveValue("");
    await expect(page.getByText("Rp 70,000", { exact: true })).toBeVisible();
    await page.getByLabel("Weight (g)").fill("500");
    await page.getByLabel("Price (Rp)", { exact: true }).fill("280000");
    await page.getByRole("button", { name: "Add size" }).click();
    await expect(page.getByText("Rp 280,000", { exact: true })).toBeVisible();
  });

  test("[CAT-01] admin uploads a photo; non-images are refused; the photo shows on the public pages", async ({ page }) => {
    const png = Buffer.from(
      "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
      "base64",
    );
    await login(page);
    await page.goto("/admin/products?q=" + encodeURIComponent(name));
    await page.getByRole("link", { name }).click();

    await page.getByLabel(/Product photo/).setInputFiles({ name: "notes.txt", mimeType: "image/jpeg", buffer: Buffer.from("not an image") });
    await expect(page.locator("p[role=alert]")).toHaveText("The file must be a JPEG, PNG or WebP image.");

    await page.getByLabel(/Product photo/).setInputFiles({ name: "photo.png", mimeType: "image/png", buffer: png });
    await expect(page.getByRole("list", { name: "Uploaded photos" }).locator("img")).toHaveCount(1);
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByRole("status")).toHaveText("Saved.");

    await page.goto(`/en/product/${slug}`);
    const img = page.getByRole("img", { name });
    await expect(img).toBeVisible();
    expect(await img.evaluate((el: HTMLImageElement) => el.complete && el.naturalWidth > 0)).toBe(true);
  });

  test("the public catalog lists it as sold out, and the product page shows prices and share metadata", async ({ page }) => {
    await page.goto("/en/coffee?q=" + encodeURIComponent(name));
    const card = page.locator("main ul > li").filter({ has: page.locator("h2") }).filter({ hasText: name });
    await expect(card).toContainText("Sold out");
    await expect(card).toContainText("From Rp 70,000");

    await page.goto("/en/coffee?available=true&q=" + encodeURIComponent(name));
    await expect(page.locator("main ul > li").filter({ has: page.locator("h2") }).filter({ hasText: name })).toHaveCount(0);

    await page.goto(`/en/product/${slug}`);
    await expect(page.getByRole("heading", { name })).toBeVisible();
    await expect(page.getByRole("status")).toHaveText("Sold out");
    await expect(page.getByText("Rp 280,000", { exact: true })).toBeVisible();
    await expect(page.locator('meta[property="og:title"]')).toHaveAttribute("content", name);
  });

  test("an inactive product disappears from the public site, an archived one stays but cannot be bought", async ({ page }) => {
    await login(page);
    await page.goto("/admin/products?q=" + encodeURIComponent(name));
    await page.getByRole("link", { name }).click();
    await page.getByLabel("Archived (past release)").check();
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByRole("status")).toHaveText("Saved.");

    await page.goto("/en/coffee?q=" + encodeURIComponent(name));
    await expect(page.locator("main ul > li").filter({ has: page.locator("h2") }).filter({ hasText: name })).toContainText("Archived");

    await page.goto("/admin/products?q=" + encodeURIComponent(name));
    await page.getByRole("link", { name }).click();
    await page.getByRole("checkbox", { name: /^Active/ }).uncheck();
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByRole("status")).toHaveText("Saved.");

    await page.goto("/en/coffee?q=" + encodeURIComponent(name));
    await expect(page.locator("main ul > li").filter({ has: page.locator("h2") }).filter({ hasText: name })).toHaveCount(0);
    // Cache Components streams the shell first, so the status stays 200; Next marks the page noindex instead.
    await page.goto(`/en/product/${slug}`);
    await expect(page.getByText("This page could not be found.")).toBeVisible();
    await expect(page.locator('head meta[name="robots"]')).toHaveAttribute("content", "noindex");
    await expect(page.getByRole("heading", { name })).toHaveCount(0);
  });

  test("the admin product list requires login", async ({ browser }) => {
    const page = await (await browser.newContext({ storageState: { cookies: [], origins: [] } })).newPage();
    await page.goto("/admin/products");
    await expect(page).toHaveURL(/\/admin\/login$/);
  });
});
