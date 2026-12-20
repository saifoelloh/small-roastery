import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

const viewports = {
  desktop: { width: 1280, height: 800 },
  mobile: { width: 390, height: 844 },
};
const slug = "responsive-check";

async function seed(request: APIRequestContext) {
  const { csrf_token } = await (await request.get("/api/admin/me")).json();
  const png = Buffer.from(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
    "base64",
  );
  const up = await request.post("/api/admin/uploads", {
    headers: { "X-CSRF-Token": csrf_token },
    multipart: { file: { name: "p.png", mimeType: "image/png", buffer: png } },
  });
  const { path } = await up.json();
  const res = await request.post("/api/admin/products", {
    headers: { "X-CSRF-Token": csrf_token },
    data: {
      slug, name: "Responsive Check Blend with a Rather Long Name to Test Wrapping", type: "FILTER", series: "LIMITED",
      origin: "Somewhere Very Far Away, Indonesia", process: "Washed", roast_level: "Light", tasting_notes: "A long list of tasting notes, caramel, citrus, jasmine, dark chocolate",
      image_paths: [path], variants: [{ weight_g: 100, price_idr: 85000 }, { weight_g: 200, price_idr: 160000 }],
    },
  });
  expect([201, 409]).toContain(res.status()); // 409: already seeded by an earlier run
}

async function assertSound(page: Page, url: string) {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("console", (m) => m.type() === "error" && errors.push(m.text()));
  await page.goto(url, { waitUntil: "networkidle" });
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(overflow, `${url} overflows horizontally by ${overflow}px`).toBeLessThanOrEqual(0);
  const broken = await page.evaluate(() =>
    [...document.images].filter((i) => !(i.complete && i.naturalWidth > 0)).map((i) => i.currentSrc || i.src),
  );
  expect(broken, `${url} has images that failed to load`).toEqual([]);
  const small = await page.evaluate(() =>
    [...document.querySelectorAll<HTMLElement>("button, a, input, select, textarea")]
      // The skip link is visually hidden until focused; a11y.spec.ts checks it is visible and usable then.
      .filter((el) => el.offsetParent !== null && el.getBoundingClientRect().width > 0 && el.getAttribute("href") !== "#konten")
      .filter((el) => el.getBoundingClientRect().height < 24 && !el.closest("li > a, p, dd, article"))
      .map((el) => el.outerHTML.slice(0, 80)),
  );
  expect(small, `${url} has tiny tap targets`).toEqual([]);
  expect(errors, `${url} logged errors`).toEqual([]);
}

test.describe("[NFR-05][ADM-02] layout is sound on desktop and mobile", () => {
  test.beforeAll(async ({ request }) => {
    await seed(request);
  });

  for (const [vname, viewport] of Object.entries(viewports)) {
    test.describe(vname, () => {
      test.use({ viewport });

      for (const path of ["/en", "/id", "/en/coffee", "/id/coffee?q=check&sort=price_asc", "/en/coffee?q=zzzz-nothing", `/en/product/${slug}`, `/id/product/${slug}`]) {
        test(`public ${path}`, async ({ page }) => {
          await assertSound(page, path);
        });
      }

      test("admin login page", async ({ browser }) => {
        const ctx = await browser.newContext({ storageState: { cookies: [], origins: [] }, viewport });
        await assertSound(await ctx.newPage(), "/admin/login");
      });

      test("admin pages after login", async ({ page }) => {
        const items = (await (await page.request.get("/api/admin/products?q=responsive-check")).json()).items;
        const id = items.find((p: { slug: string }) => p.slug === slug).id;
        for (const path of ["/admin", "/admin/products", "/admin/products?size=10&page=2", "/admin/products?q=zzzz-nothing", "/admin/products/new", `/admin/products/${id}`]) {
          await assertSound(page, path);
        }
      });
    });
  }
});

test.describe("[NFR-05] the shop header fits the narrowest phones in both languages", () => {
  for (const width of [320, 360, 390]) {
    for (const lang of ["en", "id"]) {
      test(`${lang} at ${width}px`, async ({ page }) => {
        await page.setViewportSize({ width, height: 700 });
        await page.goto(`/${lang}`);
        await expect(page.locator("header")).toBeVisible();
        const over = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
        expect(over, `overflows by ${over}px`).toBeLessThanOrEqual(0);
        const right = await page.locator("header a[hreflang]").last().evaluate((el) => el.getBoundingClientRect().right);
        expect(right).toBeLessThanOrEqual(width - 8);
      });
    }
  }
});
