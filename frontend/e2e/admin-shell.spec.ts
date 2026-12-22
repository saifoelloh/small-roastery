import { expect, test, type Page } from "@playwright/test";

const aside = (page: Page) => page.locator("#admin-sidebar");
const nav = (page: Page) => page.getByRole("navigation", { name: "Admin" });
const width = async (page: Page) => (await aside(page).boundingBox())!.width;

test.describe("[ADM-02][ADM-03] admin navigation and dashboard", () => {
  test("desktop: sidebar groups tasks, marks the current page, and shows planned modules as disabled", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/admin");
    await expect(nav(page).getByRole("link", { name: "Overview" })).toHaveAttribute("aria-current", "page");
    for (const group of ["Catalog", "Stock & roasting", "Sales", "Store"]) {
      await expect(nav(page).getByText(group, { exact: true })).toBeVisible();
    }
    const planned = nav(page).locator("[aria-disabled=true]");
    expect(await planned.count()).toBe(3); // payments, shipping, discounts; the stock modules and orders are links now
    await expect(planned.first()).toContainText("Soon");
    await expect(nav(page).getByRole("link", { name: "Orders" })).toBeVisible();
    for (const name of ["Green bean lots", "Roast batches", "Roasted stock"]) await expect(nav(page).getByRole("link", { name })).toBeVisible();

    await nav(page).getByRole("link", { name: "Products" }).click();
    await expect(page).toHaveURL(/\/admin\/products$/);
    await expect(nav(page).getByRole("link", { name: "Products" })).toHaveAttribute("aria-current", "page");
    await expect(nav(page).getByRole("link", { name: "Overview" })).not.toHaveAttribute("aria-current", "page");
  });

  test("[ADM-10] every menu item has an icon", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/admin");
    await expect(nav(page)).toBeVisible();
    const items = nav(page).locator("li");
    const count = await items.count();
    expect(count).toBeGreaterThanOrEqual(10);
    for (let i = 0; i < count; i++) await expect(items.nth(i).locator("svg").first()).toBeVisible();
  });

  test("[ADM-10] desktop: the sidebar collapses to icons, still works, and remembers its state", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/admin");
    const toggle = page.getByRole("button", { name: "Collapse sidebar" });
    await expect(toggle).toHaveAttribute("aria-expanded", "true");
    expect(await width(page)).toBeGreaterThan(220);

    await toggle.click();
    await expect(page.getByRole("button", { name: "Expand sidebar" })).toHaveAttribute("aria-expanded", "false");
    await expect(aside(page)).toHaveAttribute("data-collapsed", "true");
    await expect.poll(() => width(page)).toBeLessThan(100);
    // Labels are gone from sight but not from assistive tech, and each icon has a tooltip.
    const products = nav(page).getByRole("link", { name: "Products" });
    await expect(products).toHaveAttribute("title", "Products");
    expect((await products.locator("span").boundingBox())!.width).toBeLessThanOrEqual(1);
    await expect(nav(page).locator("[aria-disabled=true]").first()).toHaveAttribute("title", /\(Soon\)/);
    await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
    // The main area takes the freed space.
    expect((await page.locator("main").boundingBox())!.width).toBeGreaterThan(900);

    await products.click();
    await expect(page).toHaveURL(/\/admin\/products$/);
    await expect(aside(page)).toHaveAttribute("data-collapsed", "true");

    await page.reload();
    await expect(aside(page)).toHaveAttribute("data-collapsed", "true");

    await page.getByRole("button", { name: "Expand sidebar" }).click();
    await expect(aside(page)).toHaveAttribute("data-collapsed", "false");
    await expect.poll(() => width(page)).toBeGreaterThan(220);
    expect((await nav(page).getByRole("link", { name: "Products" }).locator("span").boundingBox())!.width).toBeGreaterThan(20);
  });

  test("[ADM-10] sign out and the language switch stay on screen on a short window, in both sidebar states", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 600 });
    await page.goto("/admin");
    await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
    for (const state of ["expanded", "collapsed"]) {
      for (const name of ["Sign out", "English"]) {
        const box = (await page.getByRole("button", { name }).boundingBox())!;
        expect(box.y + box.height, `${name} is below the fold when ${state}`).toBeLessThanOrEqual(600);
      }
      if (state === "expanded") await page.getByRole("button", { name: "Collapse sidebar" }).click();
    }
  });

  test("[ADM-10] the sidebar toggle works from the keyboard", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/admin");
    await page.getByRole("button", { name: "Collapse sidebar" }).focus();
    await page.keyboard.press("Enter");
    await expect(aside(page)).toHaveAttribute("data-collapsed", "true");
    await expect(page.getByRole("button", { name: "Expand sidebar" })).toBeFocused();
    await page.keyboard.press("Space");
    await expect(aside(page)).toHaveAttribute("data-collapsed", "false");
  });

  test("mobile: the menu opens, navigates, and closes (no collapse button there)", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto("/admin");
    await expect(page.getByRole("button", { name: "Menu" })).toBeVisible();
    await expect(nav(page)).toBeHidden();
    await expect(page.getByRole("button", { name: "Collapse sidebar" })).toBeHidden();
    const menu = page.getByRole("button", { name: "Menu" });
    await expect(menu).toHaveAttribute("aria-expanded", "false");
    await menu.click();
    await expect(page.getByRole("button", { name: "Close" })).toHaveAttribute("aria-expanded", "true");
    await expect(nav(page).getByText("Products", { exact: true })).toBeVisible();
    await nav(page).getByRole("link", { name: "Products" }).click();
    await expect(page).toHaveURL(/\/admin\/products$/);
    await expect(nav(page)).toBeHidden();
  });

  test("the dashboard tells the owner what to do next, from real data", async ({ page, request }) => {
    const { csrf_token } = await (await request.get("/api/admin/me")).json();
    const res = await request.post("/api/admin/products", {
      headers: { "X-CSRF-Token": csrf_token },
      data: { slug: "dash-no-photo", name: "Dash No Photo", type: "FILTER", series: "DAILY", origin: "Guji", process: "Washed", roast_level: "Light", tasting_notes: "Jasmine", variants: [{ weight_g: 100, price_idr: 1000 }] },
    });
    expect([201, 409]).toContain(res.status());
    await page.goto("/admin");
    const todo = page.locator("section", { hasText: "What needs doing" });
    await expect(todo.getByText(/products? (have|has) no photo/)).toBeVisible();
    await expect(todo.getByRole("link", { name: "Open product list" })).toBeVisible();
    await expect(todo.getByText("Soon").first()).toBeVisible();
    await expect(page.getByText("Daily workflow")).toBeVisible();
  });

  test("the product form is split into labelled sections with a clear save action", async ({ page }) => {
    await page.goto("/admin/products/new");
    for (const h of ["Basic information", "Photos", "Coffee details", "Price", "Status"]) {
      await expect(page.getByRole("heading", { name: h, exact: true })).toBeVisible();
    }
    await expect(page.getByRole("button", { name: "Save" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Cancel" })).toBeVisible();
  });
});
