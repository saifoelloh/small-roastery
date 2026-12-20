import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

const BULK = 80;

// 80 products so that, at 10 per page, there are 8 pages: enough for a gap in the page numbers.
async function seed(request: APIRequestContext) {
  const { csrf_token } = await (await request.get("/api/admin/me")).json();
  for (let i = 1; i <= BULK; i++) {
    const n = String(i).padStart(2, "0");
    const res = await request.post("/api/admin/products", {
      headers: { "X-CSRF-Token": csrf_token },
      data: { slug: `bulk-${n}`, name: `Bulk ${n}`, type: "FILTER", series: "DAILY", origin: "Bulkland", process: "Washed", roast_level: "Light", tasting_notes: "Sweet", variants: [{ weight_g: 100, price_idr: 1000 + i }] },
    });
    expect([201, 409]).toContain(res.status());
  }
}

const rows = (page: Page) => page.locator("main ul").filter({ has: page.locator("a[href^='/admin/products/']") }).locator("> li");
const pager = (page: Page) => page.getByRole("navigation", { name: "Pages" });
const status = (page: Page) => page.getByRole("status").filter({ hasText: /Showing|Menampilkan/ });

test.describe.serial("[ADM-09] back-office product list: server-side paging, search, and filters", () => {
  test.beforeAll(async ({ request }) => seed(request));

  test("only one page of products is requested from the API, not the whole catalog", async ({ page }) => {
    const response = page.waitForResponse((r) => r.url().includes("/api/admin/products?") && r.url().includes("page_size=10"));
    await page.goto("/admin/products?q=Bulk&size=10");
    const body = await (await response).json();
    expect(body.items).toHaveLength(10);
    expect(body.total).toBe(BULK);
    expect(body.summary.all).toBeGreaterThanOrEqual(BULK);
    await expect(rows(page)).toHaveCount(10);
    await expect(status(page)).toHaveText(`Showing 1–10 of ${BULK}`);
  });

  test("the page numbers collapse into a window with gaps, however many pages there are", async ({ page }) => {
    await page.goto("/admin/products?q=Bulk&size=10");
    await expect(rows(page)).toHaveCount(10);
    const numbers = pager(page).getByRole("list");
    // Page 1 of 8: 1 2 … 8
    await expect(numbers.getByRole("listitem")).toHaveText(["1", "2", "…", "8"]);
    await pager(page).getByRole("link", { name: "Page 8" }).click();
    await expect(page).toHaveURL(/page=8/);
    await expect(status(page)).toHaveText(`Showing 71–80 of ${BULK}`);
    await expect(numbers.getByRole("listitem")).toHaveText(["1", "…", "7", "8"]);
    await expect(pager(page).getByRole("link", { name: "Next" })).toHaveCount(0);
  });

  test("a middle page shows its neighbours and the first and last page", async ({ page }) => {
    await page.goto("/admin/products?q=Bulk&size=10&page=5");
    await expect(pager(page).getByRole("list").getByRole("listitem")).toHaveText(["1", "…", "4", "5", "6", "…", "8"]);
    await expect(pager(page).locator("[aria-current=page]:visible")).toHaveText("5");
  });

  test("go to page: type a number, keep the search, land on that page", async ({ page }) => {
    await page.goto("/admin/products?q=Bulk&size=10");
    await expect(rows(page)).toHaveCount(10);
    await pager(page).getByLabel("Go to page").fill("6");
    await pager(page).getByRole("button", { name: "Go" }).click();
    await expect(page).toHaveURL(/page=6/);
    await expect(page).toHaveURL(/q=Bulk/);
    await expect(page).toHaveURL(/size=10/);
    await expect(status(page)).toHaveText(`Showing 51–60 of ${BULK}`);
  });

  test("the jump box is hidden when the window already shows every page", async ({ page }) => {
    await page.goto("/admin/products?q=Bulk&size=50");
    await expect(rows(page)).toHaveCount(50);
    await expect(pager(page).getByLabel("Go to page")).toHaveCount(0);
  });

  test("a page past the end offers the last page instead of a blank screen", async ({ page }) => {
    await page.goto("/admin/products?q=Bulk&size=10&page=99");
    await expect(page.getByText("This page is empty.")).toBeVisible();
    await page.getByRole("link", { name: "Go to the last page" }).click();
    await expect(page).toHaveURL(/page=8/);
    await expect(rows(page)).toHaveCount(10);
  });

  test("searching is debounced into the URL, resets to page 1, and finds a single product", async ({ page }) => {
    await page.goto("/admin/products?q=Bulk&size=10&page=3");
    await expect(rows(page)).toHaveCount(10);
    await page.getByRole("searchbox", { name: "Search products" }).fill("Bulk 07");
    await expect(page).toHaveURL(/q=Bulk\+07/);
    await expect(page).not.toHaveURL(/page=/);
    await expect(rows(page)).toHaveCount(1);
    await expect(rows(page).first()).toContainText("Bulk 07");
    await page.getByRole("searchbox", { name: "Search products" }).fill("zzzz-nothing");
    await expect(page.getByText("No products match.")).toBeVisible();
    await page.getByRole("link", { name: "Clear search and filters" }).click();
    await expect(page).toHaveURL(/\/admin\/products$/);
  });

  test("status tabs and page size change the URL and the list", async ({ page }) => {
    await page.goto("/admin/products?q=Bulk");
    await expect(rows(page).first()).toBeVisible();
    await page.getByRole("link", { name: /^Archived/ }).click();
    await expect(page).toHaveURL(/status=archived/);
    await page.getByRole("link", { name: /^All/ }).click();
    await expect(page).not.toHaveURL(/status=/);
    await page.getByLabel("Per page").selectOption("10");
    await expect(page).toHaveURL(/size=10/);
    await expect(rows(page)).toHaveCount(10);
    await page.getByLabel("Sort").selectOption("name");
    await expect(page).toHaveURL(/sort=name/);
    await expect(rows(page).first()).toContainText("Bulk 01");
  });

  test("the state survives a reload and the back button", async ({ page }) => {
    await page.goto("/admin/products?q=Bulk&size=10&page=4");
    await expect(status(page)).toHaveText(`Showing 31–40 of ${BULK}`);
    await page.reload();
    await expect(status(page)).toHaveText(`Showing 31–40 of ${BULK}`);
    await pager(page).getByRole("link", { name: "Next" }).click();
    await expect(status(page)).toHaveText(`Showing 41–50 of ${BULK}`);
    await page.goBack();
    await expect(status(page)).toHaveText(`Showing 31–40 of ${BULK}`);
  });

  test("garbage in the URL falls back to defaults", async ({ page }) => {
    await page.goto("/admin/products?page=abc&size=7&status=deleted&sort=random");
    await expect(page.getByRole("heading", { name: "Products" })).toBeVisible();
    await expect(page.locator("p[role=alert]")).toHaveCount(0);
    await expect(rows(page).first()).toBeVisible();
  });

  test("Indonesian: labels, counts and paging follow the language", async ({ page, context, baseURL }) => {
    await context.addCookies([{ name: "lang", value: "id", url: baseURL! }]);
    await page.goto("/admin/products?q=Bulk&size=10");
    await expect(page.getByRole("heading", { name: "Produk" })).toBeVisible();
    await expect(status(page)).toHaveText(`Menampilkan 1–10 dari ${BULK}`);
    await expect(page.getByRole("navigation", { name: "Halaman" }).getByLabel("Ke halaman")).toBeVisible();
  });
});
