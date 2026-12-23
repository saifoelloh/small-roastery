import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

const PREFIX = "Pagetest";
const processes = ["Washed", "Natural", "Honey"];

// 14 products: more than one page of 12, with different processes and prices.
async function seed(request: APIRequestContext) {
  const { csrf_token } = await (await request.get("/api/admin/me")).json();
  for (let i = 1; i <= 14; i++) {
    const n = String(i).padStart(2, "0");
    const res = await request.post("/api/admin/products", {
      headers: { "X-CSRF-Token": csrf_token },
      data: {
        slug: `pagetest-${n}`, name: `${PREFIX} ${n}`, type: i % 2 ? "FILTER" : "ESPRESSO", series: "DAILY",
        origin: "Testland", process: processes[i % 3], tasting_notes: `note ${n}`,
        variants: [{ weight_g: 100, price_idr: 50000 + i * 1000 }],
      },
    });
    expect([201, 409]).toContain(res.status());
  }
}

const cards = (page: Page) => page.locator("main ul > li").filter({ has: page.locator("h2") });
const sidebar = (page: Page) => page.getByRole("complementary", { name: "Filters" });

test.describe.serial("[CAT-10] search, filter, sort, and paging", () => {
  test.beforeAll(async ({ request }) => seed(request));

  test("search matches by text and shows the count", async ({ page }) => {
    await page.goto(`/en/coffee?q=${PREFIX.toLowerCase()}`);
    await expect(page.getByRole("status")).toHaveText("Showing 1–12 of 14");
    await expect(cards(page)).toHaveCount(12);
    await page.goto("/en/coffee?q=pagetest+07");
    await expect(cards(page)).toHaveCount(1);
    await expect(cards(page).first()).toContainText(`${PREFIX} 07`);
  });

  test("[CAT-10] there is no roast level filter, and a roast_level left in an old URL is ignored", async ({ page }) => {
    await page.goto(`/en/coffee?q=${PREFIX.toLowerCase()}&roast_level=Medium`);
    await expect(page.getByRole("status")).toHaveText("Showing 1–12 of 14");
    await expect(sidebar(page).getByText("Process", { exact: true })).toBeVisible();
    await expect(sidebar(page).getByText("Roast level")).toHaveCount(0);
  });

  test("paging: page 2 holds the rest, the current page is marked, and previous/next work", async ({ page }) => {
    await page.goto(`/en/coffee?q=${PREFIX}`);
    const nav = page.getByRole("navigation", { name: "Pages" });
    await expect(nav.locator("[aria-current=page]:visible")).toHaveText("1");
    await nav.getByRole("link", { name: "Next" }).click();
    await expect(page).toHaveURL(/page=2/);
    await expect(page.getByRole("status")).toHaveText("Showing 13–14 of 14");
    await expect(cards(page)).toHaveCount(2);
    await expect(nav.locator("[aria-current=page]:visible")).toHaveText("2");
    await expect(nav.getByRole("link", { name: "Next" })).toHaveCount(0);
    await nav.getByRole("link", { name: "Previous" }).click();
    await expect(cards(page)).toHaveCount(12);
  });

  test("a page past the end explains itself instead of showing a blank page", async ({ page }) => {
    await page.goto(`/en/coffee?q=${PREFIX}&page=9`);
    await expect(page.getByText("This page is empty.").first()).toBeVisible();
    await page.getByRole("link", { name: "Go to the last page" }).click();
    await expect(cards(page).first()).toBeVisible();
    await expect(page).toHaveURL(new RegExp(`q=${PREFIX}`));
  });

  test("sort by price orders the cards both ways, from the sort menu", async ({ page }) => {
    const prices = async () => {
      await expect(cards(page).first()).toBeVisible();
      return (await cards(page).locator("p", { hasText: /^From Rp/ }).allTextContents()).map((t) => Number(t.replace(/\D/g, "")));
    };
    await page.goto(`/en/coffee?q=${PREFIX}`);
    await expect(page.locator("select[name=sort][data-hydrated=true]")).toBeVisible();
    await page.getByLabel("Sort by").selectOption("price_asc");
    await expect(page).toHaveURL(/sort=price_asc/);
    const asc = await prices();
    expect(asc).toEqual([...asc].sort((a, b) => a - b));
    expect(asc[0]).toBe(51000);
    await page.getByLabel("Sort by").selectOption("price_desc");
    await expect(page).toHaveURL(/sort=price_desc/);
    const desc = await prices();
    expect(desc).toEqual([...desc].sort((a, b) => b - a));
    expect(desc[0]).toBe(64000);
    await expect(page.getByLabel("Sort by")).toHaveValue("price_desc");
  });

  test("sidebar filters toggle with one click, show removable chips, and reset", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(`/en/coffee?q=${PREFIX}`);
    await sidebar(page).getByRole("link", { name: "Espresso" }).click();
    await expect(page).toHaveURL(/type=ESPRESSO/);
    await expect(page.getByRole("status")).toHaveText("Showing 1–7 of 7");
    await expect(sidebar(page).getByRole("link", { name: "Espresso" })).toHaveAttribute("aria-current", "true");
    const chips = page.getByRole("list", { name: "Active filters" });
    await chips.getByRole("link", { name: /Remove filter Espresso/ }).click();
    await expect(page.getByRole("status")).toHaveText("Showing 1–12 of 14");
    // Clicking a selected option again turns it off.
    await sidebar(page).getByRole("link", { name: "Espresso" }).click();
    await sidebar(page).getByRole("link", { name: "Espresso" }).click();
    await expect(page).not.toHaveURL(/type=/);
    await sidebar(page).getByRole("link", { name: "Espresso" }).click();
    await page.getByRole("link", { name: "Clear all" }).last().click();
    await expect(page).toHaveURL(/\/en\/coffee$/);
  });

  test("filters combine, and the process facet filters exactly", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(`/en/coffee?q=${PREFIX}&process=Natural`);
    await expect(cards(page).first()).toBeVisible();
    const natural = await cards(page).count();
    expect(natural).toBeGreaterThan(0);
    expect(natural).toBeLessThan(14);
    await sidebar(page).getByRole("link", { name: "Filter", exact: true }).click();
    await expect(page).toHaveURL(/type=FILTER/);
    await expect(page).toHaveURL(/process=Natural/);
    expect(await cards(page).count()).toBeLessThan(natural + 1);
  });

  test("no result: says so and offers a way back", async ({ page }) => {
    await page.goto("/en/coffee?q=zzzz-no-such-coffee");
    await expect(page.getByRole("status")).toHaveText("No coffee matches.");
    await expect(page.getByRole("link", { name: "View all coffee" })).toBeVisible();
  });

  test("phone: filters open as a sheet, picking one applies it and closes the sheet", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(`/en/coffee?q=${PREFIX}`);
    await expect(sidebar(page)).toBeHidden();
    await page.getByRole("button", { name: /^Filters/ }).click();
    const sheet = page.getByRole("dialog", { name: "Filters" });
    await expect(sheet).toBeVisible();
    await sheet.getByRole("link", { name: "Espresso" }).click();
    await expect(page).toHaveURL(/type=ESPRESSO/);
    await expect(sheet).toBeHidden();
    await expect(page.getByRole("button", { name: "Filters (1)" })).toBeVisible();
    await expect(page.getByRole("status")).toHaveText("Showing 1–7 of 7");
  });

  test("phone: the toolbar takes two rows, not three (search + button, then filters + sort)", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(`/en/coffee?q=${PREFIX}`);
    const y = async (loc: ReturnType<Page["getByRole"]>) => (await loc.boundingBox())!.y;
    const input = page.getByRole("searchbox", { name: "Search coffee" }).last();
    const submit = page.getByRole("button", { name: "Search", exact: true });
    const filters = page.getByRole("button", { name: /^Filters/ });
    const sort = page.getByLabel("Sort by");
    expect(Math.abs((await y(input)) - (await y(submit)))).toBeLessThan(12);
    expect(Math.abs((await y(filters)) - (await y(sort)))).toBeLessThan(12);
    expect(await y(filters)).toBeGreaterThan(await y(input) + 30);
  });

  test("phone: the sheet closes with its X button and with Escape", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(`/en/coffee?q=${PREFIX}`);
    const sheet = page.getByRole("dialog", { name: "Filters" });
    await page.getByRole("button", { name: /^Filters/ }).click();
    await sheet.getByRole("button", { name: "Close" }).first().click();
    await expect(sheet).toBeHidden();
    await page.getByRole("button", { name: /^Filters/ }).click();
    await page.keyboard.press("Escape");
    await expect(sheet).toBeHidden();
  });

  test("garbage params never break the page", async ({ page }) => {
    const res = await page.goto("/en/coffee?page=abc&sort=hax&type=%27%3Cscript%3E&q=%25%27--");
    expect(res?.status()).toBe(200);
    await expect(page.getByRole("heading", { name: "All coffee" })).toBeVisible();
  });

  test("search and later pages are noindex for crawlers, the plain listing is indexable, all canonical to the language's /coffee", async ({ request }) => {
    const html = async (path: string) =>
      (await request.get(path, { headers: { "user-agent": "Googlebot/2.1 (+http://www.google.com/bot.html)" } })).text();
    for (const path of [`/en/coffee?q=${PREFIX}`, "/en/coffee?page=2"]) {
      const h = await html(path);
      expect(h, path).toMatch(/<meta name="robots" content="noindex, follow"/);
      expect(h, path).toMatch(/<link rel="canonical" href="[^"]*\/en\/coffee"/);
    }
    const plain = await html("/id/coffee");
    expect(plain).not.toMatch(/<meta name="robots"[^>]*noindex/);
    expect(plain).toMatch(/<link rel="canonical" href="[^"]*\/id\/coffee"/);
  });

  test("the header search box takes you to results (desktop)", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/en");
    await page.getByRole("search").first().getByRole("searchbox").fill("pagetest 03");
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/en\/coffee\?q=pagetest\+03/);
    await expect(cards(page)).toHaveCount(1);
  });

  test("the Indonesian catalog speaks Indonesian and keeps working", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(`/id/coffee?q=${PREFIX}`);
    await expect(page.getByRole("status")).toHaveText("Menampilkan 1–12 dari 14");
    await expect(page.getByLabel("Urutkan")).toBeVisible();
    await page.getByRole("complementary", { name: "Filter" }).getByRole("link", { name: "Espresso" }).click();
    await expect(page).toHaveURL(/\/id\/coffee\?.*type=ESPRESSO/);
    await expect(page.getByRole("status")).toHaveText("Menampilkan 1–7 dari 7");
    await expect(cards(page).first()).toContainText("Mulai Rp");
  });
});
