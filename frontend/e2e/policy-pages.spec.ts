import { expect, test, type APIRequestContext } from "@playwright/test";
import { csrf } from "./seed";

test.describe.configure({ mode: "serial" });

const PAGES = {
  en: [
    { path: "returns", title: "Returns and refunds" },
    { path: "terms", title: "Terms and conditions" },
    { path: "privacy", title: "Privacy policy" },
    { path: "contact", title: "Contact" },
  ],
  id: [
    { path: "returns", title: "Pengembalian dan refund" },
    { path: "terms", title: "Syarat dan ketentuan" },
    { path: "privacy", title: "Kebijakan privasi" },
    { path: "contact", title: "Kontak" },
  ],
} as const;

const BASE = {
  whatsapp_number: "081234567890",
  announcement: "",
  pirt_number: "",
  shipping_promise: {
    instant: { window_start: "08:00", window_end: "14:00", ship_days: [1, 2, 3, 4, 5, 6] },
    regular: { cutoff: "15:00", ship_days: [1, 2, 3, 4, 5, 6] },
  },
};

async function put(request: APIRequestContext, data: Record<string, unknown>) {
  return request.put("/api/admin/settings", { headers: await csrf(request), data });
}

test.beforeAll(async ({ request }) => expect((await put(request, BASE)).status()).toBe(200));
test.afterAll(async ({ request }) => expect((await put(request, BASE)).status()).toBe(200));

test.describe("[FE-41][NFR-06] policy pages", () => {
  for (const lang of ["en", "id"] as const) {
    for (const { path, title } of PAGES[lang]) {
      test(`[${lang}] /${path} is a clearly marked draft, noindex, and links back to its translation`, async ({ page, request }) => {
        const res = await page.goto(`/${lang}/${path}`);
        expect(res?.status()).toBe(200);
        await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
        await expect(page.getByRole("main").getByText(lang === "en" ? "Draft" : "Draf", { exact: true })).toBeVisible();
        await expect(page.getByRole("note")).toContainText(lang === "en" ? "not published" : "belum menerbitkan");
        await expect(page.locator('head meta[name="robots"]')).toHaveAttribute("content", /noindex/);
        await expect(page.locator(`head link[rel="alternate"][hreflang="${lang === "en" ? "id" : "en"}"]`)).toHaveAttribute("href", new RegExp(`/${lang === "en" ? "id" : "en"}/${path}$`));
        const html = await (await request.get(`/${lang}/${path}`, { headers: { "user-agent": "Googlebot/2.1 (+http://www.google.com/bot.html)" } })).text();
        expect(html).toMatch(/<meta name="robots" content="noindex/);
      });
    }
  }

  test("the footer links to all four pages in both languages", async ({ page }) => {
    for (const lang of ["en", "id"] as const) {
      await page.goto(`/${lang}`);
      const footer = page.getByRole("contentinfo");
      for (const { path, title } of PAGES[lang]) await expect(footer.getByRole("link", { name: title })).toHaveAttribute("href", `/${lang}/${path}`);
    }
  });

  test("the draft pages stay out of the sitemap and the footer link target is a real page", async ({ request, page }) => {
    const xml = await (await request.get("/sitemap.xml")).text();
    for (const p of ["returns", "terms", "privacy", "contact"]) expect(xml).not.toContain(`/${p}</loc>`);
    expect(xml).toContain("/en/coffee</loc>");
    await page.goto("/en");
    await page.getByRole("contentinfo").getByRole("link", { name: "Privacy policy" }).click();
    await expect(page).toHaveURL(/\/en\/privacy$/);
  });

  test("[NFR-06] contact shows the WhatsApp number from the settings as a link", async ({ page, request }) => {
    expect((await put(request, { whatsapp_number: "081298765432" })).status()).toBe(200);
    await page.goto("/en/contact");
    const link = page.getByRole("main").getByRole("link", { name: /81298765432/ });
    await expect(link).toHaveAttribute("href", "https://wa.me/6281298765432");
    await expect(page.getByRole("main")).not.toContainText("@");
    expect((await put(request, BASE)).status()).toBe(200);
  });

  test("[NFR-06] contact shows no number it was not given", async ({ page, request }) => {
    const res = await put(request, { whatsapp_number: "" });
    expect(res.status()).toBe(200);
    await page.goto("/en/contact");
    await expect(page.getByRole("heading", { level: 1, name: "Contact" })).toBeVisible();
    await expect(page.getByRole("main").locator('a[href^="https://wa.me"]')).toHaveCount(0);
    expect((await put(request, BASE)).status()).toBe(200);
  });
});

test.describe("[ADM-05] announcement banner", () => {
  test("a set announcement shows at the top of shop pages in both languages and disappears when cleared", async ({ page, request }) => {
    expect((await put(request, { announcement: "Closed on the 25th for a holiday" })).status()).toBe(200);
    for (const path of ["/en", "/id/coffee", "/en/contact"]) {
      await page.goto(path);
      await expect(page.getByRole("region", { name: path.startsWith("/id") ? "Pengumuman" : "Announcement" })).toContainText("Closed on the 25th for a holiday");
    }
    expect((await put(request, { announcement: "" })).status()).toBe(200);
    await page.goto("/en");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByRole("region", { name: "Announcement" })).toHaveCount(0);
  });

  test("the checkout page keeps its own banner, so the announcement is not shown twice there", async ({ page, request }) => {
    expect((await put(request, { announcement: "Only once please" })).status()).toBe(200);
    await page.goto("/en/checkout");
    await expect(page.getByRole("main")).toBeVisible();
    await expect(page.getByRole("region", { name: "Announcement" })).toHaveCount(0);
    await page.goto("/en/cart");
    await expect(page.getByRole("region", { name: "Announcement" })).toContainText("Only once please");
    expect((await put(request, { announcement: "" })).status()).toBe(200);
  });
});

test.describe("[SHP-11][ADM-05] footer: delivery promise and permit number from the store settings", () => {
  test("the footer states the shipping promise in the page language and follows the settings", async ({ page, request }) => {
    await page.goto("/en");
    const footer = page.getByRole("contentinfo");
    await expect(footer).toContainText("Instant couriers ship Mon–Sat, 08:00–14:00. Paid by 14:00: ships that day; later: the next ship day.");
    await expect(footer).toContainText("Regular couriers ship Mon–Sat. Paid by 15:00: ships that day; later: the next ship day.");
    await page.goto("/id");
    await expect(page.getByRole("contentinfo")).toContainText("Kurir instan berangkat Sen–Sab, 08:00–14:00.");

    const res = await put(request, { shipping_promise: { instant: { window_start: "09:00", window_end: "12:00", ship_days: [2, 4] }, regular: { cutoff: "13:30", ship_days: [1, 3, 5] } } });
    expect(res.status()).toBe(200);
    await page.goto("/en");
    await expect(page.getByRole("contentinfo")).toContainText("Instant couriers ship Tue, Thu, 09:00–12:00. Paid by 12:00");
    await expect(page.getByRole("contentinfo")).toContainText("Regular couriers ship Mon, Wed, Fri. Paid by 13:30");
    await expect(page.getByRole("contentinfo")).not.toContainText("08:00–14:00");
  });

  test("the PIRT number shows when filled in and the line is gone when it is empty", async ({ page, request }) => {
    expect((await put(request, { pirt_number: "P-IRT 2093374010999-27" })).status()).toBe(200);
    await page.goto("/en");
    await expect(page.getByRole("contentinfo")).toContainText("PIRT: P-IRT 2093374010999-27");
    expect((await put(request, { pirt_number: "" })).status()).toBe(200);
    await page.goto("/en");
    await expect(page.getByRole("contentinfo")).toContainText("Instant couriers");
    await expect(page.getByRole("contentinfo")).not.toContainText("PIRT");
  });
});
