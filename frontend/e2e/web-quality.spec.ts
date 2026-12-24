import { expect, test, type Browser, type Page } from "@playwright/test";
import { postProduct, seedStocked, type Product } from "./seed";

const PREFIX = "webq";
let product: Product;

test.beforeAll(async ({ browser }) => {
  const context = await browser.newContext({ storageState: "e2e/.auth/admin.json" });
  [product] = await seedStocked(context.request, PREFIX, 1);
  for (let i = 2; i <= 6; i++) expect([201, 409]).toContain((await postProduct(context.request, `${PREFIX}-0${i}`, `${PREFIX} 0${i}`)).status());
  await context.close();
});

const phone = { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true };
const desktop = { viewport: { width: 1280, height: 800 } };

async function layoutShift(page: Page, path: string) {
  await page.goto(path, { waitUntil: "networkidle" });
  // The loading states have neither links nor fields.
  await expect(page.locator("main :is(a, input)").first()).toBeVisible();
  await page.waitForTimeout(300);
  return page.evaluate(() => (window as unknown as { cls: number }).cls);
}

async function visit(browser: Browser, options: typeof desktop) {
  const context = await browser.newContext({ ...options, storageState: { cookies: [], origins: [] } });
  return { context, page: await context.newPage() };
}

for (const [size, options] of [["phone", phone], ["desktop", desktop]] as const) {
  test(`[NFR-05] cart and checkout do not jump while the cart loads (${size})`, async ({ browser }) => {
    const { context, page } = await visit(browser, options);
    await page.addInitScript(() => {
      const w = window as unknown as { cls: number };
      w.cls = 0;
      new PerformanceObserver((l) => (l.getEntries() as unknown as { value: number; hadRecentInput: boolean }[]).forEach((e) => e.hadRecentInput || (w.cls += e.value))).observe({ type: "layout-shift", buffered: true });
    });
    // Hold the scripts back so the loading state is really painted, as on a slow phone. Chrome also discounts shifts
    // in the first half second after the emulated viewport is set, so the delay has to be longer than that.
    await page.route("**/_next/static/**/*.js", async (route) => {
      await new Promise((r) => setTimeout(r, 1000));
      await route.continue();
    });
    expect.soft(await layoutShift(page, "/en/cart"), "empty cart").toBeLessThanOrEqual(0.1);
    await page.goto(`/en/product/${product.slug}`);
    await page.getByRole("button", { name: "Add to cart" }).click();
    await expect(page.getByRole("link", { name: /View cart/ })).toBeVisible();
    expect.soft(await layoutShift(page, "/en/cart"), "cart").toBeLessThanOrEqual(0.1);
    expect.soft(await layoutShift(page, "/en/checkout"), "checkout").toBeLessThanOrEqual(0.1);
    await context.close();
  });
}

test("[NFR-05] the first catalogue photos load eagerly, the rest stay lazy", async ({ page }) => {
  await page.goto(`/en/coffee?q=${PREFIX}`);
  const photos = page.locator("main li img");
  await expect(photos).toHaveCount(6);
  for (const i of [0, 1]) {
    await expect(photos.nth(i)).toHaveAttribute("loading", "eager");
    await expect(photos.nth(i)).toHaveAttribute("fetchpriority", "high");
  }
  for (const i of [2, 3]) await expect(photos.nth(i)).toHaveAttribute("loading", "eager");
  for (const i of [4, 5]) await expect(photos.nth(i)).toHaveAttribute("loading", "lazy");
  await expect(page.locator('main li img[fetchpriority="high"]')).toHaveCount(2);
});

test("[NFR-05] the main photo of the product and home pages is fetched with high priority", async ({ page, request }) => {
  await page.goto(`/en/product/${product.slug}`);
  await expect(page.locator("main article img")).toHaveAttribute("fetchpriority", "high");
  const first = (await (await request.get("/api/products?sort=recommended")).json()).items[0] as { image_paths?: string[] };
  await page.goto("/en");
  await expect(page.locator('main img[fetchpriority="high"]')).toHaveCount(first.image_paths?.length ? 1 : 0);
});

test("[CR-15] shop and admin pages refuse framing and type sniffing, without touching the API headers", async ({ request }) => {
  for (const path of ["/en", "/id/checkout", "/admin/login"]) {
    const h = (await request.get(path)).headers();
    expect(h["content-security-policy"], path).toContain("frame-ancestors 'none'");
    expect(h["x-frame-options"], path).toBe("DENY");
    expect(h["x-content-type-options"], path).toBe("nosniff");
    expect(h["referrer-policy"], path).toBe("strict-origin-when-cross-origin");
    expect(h["permissions-policy"], path).toContain("geolocation=(self)");
    expect(h["permissions-policy"], path).toContain("camera=()");
    expect(h["x-powered-by"], path).toBeUndefined();
  }
  const api = (await request.get("/api/health")).headers();
  expect(api["referrer-policy"]).toBe("no-referrer");
  expect(api["content-security-policy"]).toContain("default-src 'none'");
  // Headers only the pages set; the ones the Go server also sends would hide a leak.
  for (const path of ["/api/health", "/uploads/none.jpg"]) {
    const h = (await request.get(path)).headers();
    expect(h["x-frame-options"], path).toBeUndefined();
    expect(h["permissions-policy"], path).toBeUndefined();
  }
});

// iOS zooms the page when a focused control has text under 16px.
test("[NFR-05] phone form controls have text of at least 16px", async ({ browser }) => {
  const admin = await browser.newContext({ ...phone, storageState: "e2e/.auth/admin.json" });
  const guest = await visit(browser, phone);
  const pages: [Page, string][] = [[guest.page, "/admin/login"], [guest.page, "/en/coffee"]];
  await guest.page.goto(`/en/product/${product.slug}`);
  await guest.page.getByRole("button", { name: "Add to cart" }).click();
  await expect(guest.page.getByRole("link", { name: /View cart/ })).toBeVisible();
  pages.push([guest.page, "/en/checkout"]);
  const adminPage = await admin.newPage();
  for (const path of ["/admin/products", "/admin/orders", "/admin/vouchers", "/admin/green-lots"]) pages.push([adminPage, path]);
  for (const [page, path] of pages) {
    await page.goto(path, { waitUntil: "networkidle" });
    const controls = page.locator("input:not([type=hidden],[type=radio],[type=checkbox],[type=file]),select,textarea").filter({ visible: true });
    await expect(controls.first(), path).toBeVisible();
    const small = await controls.evaluateAll((all) => all.filter((e) => parseFloat(getComputedStyle(e).fontSize) < 16).map((e) => (e as HTMLInputElement).name || e.getAttribute("aria-label")));
    expect(small, path).toEqual([]);
  }
  await admin.close();
  await guest.context.close();
});

test("[NFR-05] the page behind the phone filter sheet does not scroll", async ({ browser }) => {
  const { context, page } = await visit(browser, phone);
  await page.goto(`/en/coffee?q=${PREFIX}`);
  const scrollDown = async () => {
    await page.mouse.move(195, 60);
    await page.mouse.wheel(0, 600);
    await page.waitForTimeout(300);
    return page.evaluate(() => window.scrollY);
  };
  await page.getByRole("button", { name: "Filters" }).click();
  expect(await scrollDown()).toBe(0);
  await page.getByRole("button", { name: "Show results" }).click();
  expect(await scrollDown()).toBeGreaterThan(0);

  // Turning the phone hides the sheet; it must not leave the page locked.
  await page.evaluate(() => window.scrollTo(0, 0));
  await page.getByRole("button", { name: "Filters" }).click();
  await page.setViewportSize({ width: 900, height: 420 });
  await expect(page.locator("main dialog")).not.toHaveAttribute("open");
  expect(await scrollDown()).toBeGreaterThan(0);
  await context.close();
});
