import { expect, test } from "@playwright/test";

const bot = { "user-agent": "Googlebot/2.1 (+http://www.google.com/bot.html)" };

test.describe("[CAT-06][CAT-11] landing page and search-engine / AI readiness", () => {
  test("the landing page explains the shop and leads to the catalog", async ({ page }) => {
    await page.goto("/en");
    await expect(page).toHaveTitle(/Freshly roasted specialty coffee/);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: "Shop coffee" })).toHaveAttribute("href", "/en/coffee");
    await expect(page.getByRole("heading", { name: "How to order" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Common questions" })).toBeVisible();
  });

  test("FAQ items open and close", async ({ page }) => {
    await page.goto("/en");
    const q = page.getByText("Do I need an account?");
    const answer = page.getByText("You can check out as a guest");
    await expect(answer).toBeHidden();
    await q.click();
    await expect(answer).toBeVisible();
    await q.click();
    await expect(answer).toBeHidden();
  });

  test("the landing page carries Organization and WebSite structured data in its own language", async ({ page }) => {
    await page.goto("/id");
    const raw = await page.locator('script[type="application/ld+json"]').first().textContent();
    const data = JSON.parse(raw!);
    const list = Array.isArray(data) ? data : [data];
    expect(list.map((d) => d["@type"])).toEqual(expect.arrayContaining(["Organization", "WebSite"]));
    expect(list.find((d) => d["@type"] === "WebSite").inLanguage).toBe("id");
    expect(list.find((d) => d["@type"] === "WebSite").potentialAction.target.urlTemplate).toContain("/id/coffee?q=");
  });

  test("robots.txt blocks admin and API and points at the sitemap", async ({ request }) => {
    const text = await (await request.get("/robots.txt")).text();
    expect(text).toMatch(/Disallow: \/admin/);
    expect(text).toMatch(/Disallow: \/api\//);
    expect(text).toMatch(/Sitemap: .*\/sitemap\.xml/);
  });

  test("the sitemap lists every page in both languages, linked as translations, never admin pages", async ({ request }) => {
    const xml = await (await request.get("/sitemap.xml")).text();
    expect(xml).not.toContain("/admin");
    for (const path of ["/en</loc>", "/id</loc>", "/en/coffee</loc>", "/id/coffee</loc>"]) expect(xml).toContain(path);
    const first = (await (await request.get("/api/products?page_size=1")).json()).items[0];
    expect(xml).toContain(`/en/product/${first.slug}</loc>`);
    expect(xml).toContain(`/id/product/${first.slug}</loc>`);
    expect(xml).toMatch(/hreflang="id" href="[^"]*\/id\/coffee"/);
    expect(xml).toMatch(/hreflang="x-default" href="[^"]*\/en\/coffee"/);
  });

  test("every page links its translations (hreflang) and canonicalises to its own language", async ({ request }) => {
    const first = (await (await request.get("/api/products?page_size=1")).json()).items[0];
    for (const path of ["/en", "/id/coffee", `/en/product/${first.slug}`]) {
      const h = await (await request.get(path, { headers: bot })).text();
      const rest = path.replace(/^\/(en|id)/, "");
      const lang = path.startsWith("/id") ? "id" : "en";
      expect(h, path).toMatch(new RegExp(`<link rel="canonical" href="[^"]*/${lang}${rest}"`));
      expect(h, path).toMatch(new RegExp(`<link rel="alternate" hrefLang="en" href="[^"]*/en${rest}"`, "i"));
      expect(h, path).toMatch(new RegExp(`<link rel="alternate" hrefLang="id" href="[^"]*/id${rest}"`, "i"));
      expect(h, path).toMatch(new RegExp(`<link rel="alternate" hrefLang="x-default" href="[^"]*/en${rest}"`, "i"));
      expect(h, path).toContain(`<html lang="${lang}"`);
    }
  });

  test("llms.txt is plain Markdown that links to English product pages", async ({ request }) => {
    const res = await request.get("/llms.txt");
    expect(res.headers()["content-type"]).toContain("text/plain");
    const text = await res.text();
    expect(text.startsWith("# ")).toBe(true);
    expect(text).toMatch(/\]\(https?:\/\/[^)]+\/en\/product\//);
    expect(text).toMatch(/\/id\)/);
  });

  for (const lang of ["en", "id"] as const) {
    test(`[${lang}] a product page has Open Graph, breadcrumbs, and Product JSON-LD whose price matches the page`, async ({ page, request }) => {
      const first = (await (await request.get("/api/products?page_size=1")).json()).items[0];
      await page.goto(`/${lang}/product/${first.slug}`);
      await expect(page.locator('meta[property="og:title"]')).toHaveAttribute("content", first.name);
      await expect(page.locator('meta[property="og:locale"]')).toHaveAttribute("content", lang === "en" ? "en_US" : "id_ID");
      await expect(page.getByRole("navigation", { name: "Breadcrumb" })).toContainText(lang === "en" ? "Coffee" : "Kopi");

      const blocks = await page.locator('script[type="application/ld+json"]').allTextContents();
      const all = blocks.flatMap((b) => JSON.parse(b));
      const group = all.find((d) => d["@type"] === "ProductGroup");
      const crumbs = all.find((d) => d["@type"] === "BreadcrumbList");
      expect(group.name).toBe(first.name);
      expect(group.inLanguage).toBe(lang);
      expect(group.url).toContain(`/${lang}/product/${first.slug}`);
      expect(crumbs.itemListElement).toHaveLength(3);
      expect(group.hasVariant.length).toBe(first.variants.filter((v: { is_active: boolean }) => v.is_active).length);
      for (const v of group.hasVariant) {
        expect(v.offers.priceCurrency).toBe("IDR");
        // Markup must match what shoppers see (Google policy): the visible list shows the same rupiah amount.
        const visible = new Intl.NumberFormat(lang === "en" ? "en-US" : "id-ID").format(Number(v.offers.price));
        await expect(page.getByText(`Rp ${visible}`, { exact: true }).first()).toBeVisible();
      }
    });
  }
});
