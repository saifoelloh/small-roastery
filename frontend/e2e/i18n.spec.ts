import { expect, test, type Page } from "@playwright/test";

const cookie = (page: Page) => page.context().cookies().then((c) => c.find((x) => x.name === "lang")?.value);

test.describe("[I18N-02] shop language: English by default, remembered when changed", () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test("the bare address goes to English; unknown languages are not found", async ({ page }) => {
    await page.goto("/");
    await expect(page).toHaveURL(/\/en$/);
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Specialty coffee, roasted for you.");
    await page.goto("/coffee?q=guji");
    await expect(page).toHaveURL(/\/en\/coffee\?q=guji$/);
    await page.goto("/fr/coffee");
    await expect(page.getByText("This page could not be found.")).toBeVisible();
  });

  test("the language switcher keeps the page, the filters and the hash, and remembers the choice", async ({ page }) => {
    await page.goto("/en/coffee?q=guji&sort=price_asc");
    await page.getByRole("link", { name: "Bahasa Indonesia" }).click();
    await expect(page).toHaveURL(/\/id\/coffee\?q=guji&sort=price_asc$/);
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Semua kopi");
    expect(await cookie(page)).toBe("id");
    // The next visit without a language goes to the remembered one.
    await page.goto("/");
    await expect(page).toHaveURL(/\/id$/);
    await page.goto("/coffee");
    await expect(page).toHaveURL(/\/id\/coffee$/);
    // And back.
    await page.getByRole("link", { name: "English" }).click();
    await expect(page).toHaveURL(/\/en\/coffee$/);
    expect(await cookie(page)).toBe("en");
  });

  test("Indonesian pages are really Indonesian: copy, prices, and labels", async ({ page }) => {
    await page.goto("/id");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Kopi specialty, dipanggang untuk Anda.");
    await expect(page.getByRole("heading", { name: "Cara pesan" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Belanja kopi" })).toHaveAttribute("href", "/id/coffee");
    const first = (await (await page.request.get("/api/products?page_size=1")).json()).items[0];
    await page.goto(`/id/product/${first.slug}`);
    await expect(page.getByText(/^Rp \d{1,3}(\.\d{3})*$/).first()).toBeVisible();
    await page.goto(`/en/product/${first.slug}`);
    await expect(page.getByText(/^Rp \d{1,3}(,\d{3})*$/).first()).toBeVisible();
  });

  test("internal links stay inside the current language", async ({ page }) => {
    for (const lang of ["en", "id"]) {
      await page.goto(`/${lang}`);
      const hrefs = await page.locator("main a[href^='/'], header a[href^='/']:not([hreflang]), footer a[href^='/']").evaluateAll((as) => as.map((a) => a.getAttribute("href")!));
      const bad = hrefs.filter((h) => !h.startsWith(`/${lang}`) && !h.startsWith("#") && !h.startsWith("/admin"));
      expect(bad, `${lang} home links to another language: ${bad.join(", ")}`).toEqual([]);
    }
  });
});

test.describe("[I18N-02] admin language", () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test("the login page defaults to English and switches to Indonesian, and remembers it", async ({ page }) => {
    await page.goto("/admin/login");
    await expect(page.getByRole("heading", { name: "Admin sign in" })).toBeVisible();
    await page.getByRole("button", { name: "Bahasa Indonesia" }).click();
    await expect(page.getByRole("heading", { name: "Masuk admin" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Masuk" })).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    await page.reload();
    await expect(page.getByRole("heading", { name: "Masuk admin" })).toBeVisible();
    await page.getByRole("button", { name: "English" }).click();
    await expect(page.getByRole("heading", { name: "Admin sign in" })).toBeVisible();
  });

  test("a wrong password is reported in the chosen language", async ({ page }) => {
    await page.goto("/admin/login");
    await page.getByRole("button", { name: "Bahasa Indonesia" }).click();
    await page.getByLabel("Email").fill("nobody@example.com");
    await page.getByLabel("Password").fill("definitely-wrong");
    await page.getByRole("button", { name: "Masuk" }).click();
    await expect(page.locator("p[role=alert]")).toHaveText("Email atau password salah.");
  });
});

test.describe("[I18N-02] one choice for shop and console", () => {
  test("choosing Indonesian in the shop shows the console in Indonesian, and the console toggle changes the shop", async ({ page }) => {
    await page.goto("/en");
    await page.getByRole("link", { name: "Bahasa Indonesia" }).click();
    await expect(page).toHaveURL(/\/id$/);
    await page.goto("/admin");
    await expect(page.getByRole("heading", { name: "Ringkasan" })).toBeVisible();
    await expect(page.getByRole("navigation", { name: "Admin" }).getByRole("link", { name: "Produk" })).toBeVisible();
    await page.getByRole("button", { name: "English" }).click();
    await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible();
    await page.goto("/");
    await expect(page).toHaveURL(/\/en$/);
  });
});
