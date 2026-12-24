import { expect, test, type Page } from "@playwright/test";
import { getSettings, putSettings } from "./order-flow";
import { seedStocked, type Product } from "./seed";

// The other specs set only `announcement` and then read /en, so afterAll must leave announcement_en empty.
test.describe.configure({ mode: "serial" });

const ID = "Libur tanggal 25";
const EN = "Closed on the 25th";
const en = (page: Page) => page.getByRole("region", { name: "Announcement" });
const id = (page: Page) => page.getByRole("region", { name: "Pengumuman" });

let before: { announcement: string; announcement_en: string };
let product: Product;

test.beforeAll(async ({ request }) => {
  const s = await getSettings(request);
  before = { announcement: s.announcement, announcement_en: s.announcement_en };
  [product] = await seedStocked(request, "annc-en-e2e", 1, "Announcement EN E2E");
  // Saving the settings form needs a bank and an origin, which a fresh database does not have.
  await putSettings(request, { bank_accounts: [{ bank: "BCA", account_name: "Roastery", account_number: "1234567890" }], origin: { area_id: "FAKE-JKT-CILANDAK", address: "Jl. Kopi 1" } });
});

test.afterAll(async ({ request }) => {
  await putSettings(request, before);
});

test.describe("[ADM-05] English announcement banner", () => {
  test("/en shows the English text and /id keeps the Indonesian one", async ({ page, request }) => {
    await putSettings(request, { announcement: ID, announcement_en: EN });
    await page.goto("/en");
    await expect(en(page)).toContainText(EN);
    await expect(en(page).getByText(EN), "[NFR-05] English text carries no other language mark").not.toHaveAttribute("lang");
    await expect(en(page)).not.toContainText(ID);
    await page.goto("/id/coffee");
    await expect(id(page)).toContainText(ID);
    await expect(id(page)).not.toContainText(EN);
  });

  test("an empty English text makes /en fall back to the Indonesian one", async ({ page, request }) => {
    await putSettings(request, { announcement: ID, announcement_en: "" });
    await page.goto("/en/contact");
    await expect(en(page)).toContainText(ID);
    await expect(en(page).getByText(ID), "[NFR-05] marked as Indonesian on an English page").toHaveAttribute("lang", "id");
    await page.goto("/id/contact");
    await expect(id(page)).toContainText(ID);
  });

  test("with only the English text set, /en shows it and /id shows no banner", async ({ page, request }) => {
    await putSettings(request, { announcement: "", announcement_en: EN });
    await page.goto("/en");
    await expect(en(page)).toContainText(EN);
    await page.goto("/id");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(id(page)).toHaveCount(0);
  });

  test("the checkout page's own store banner follows the language too", async ({ page, request }) => {
    await putSettings(request, { announcement: ID, announcement_en: EN });
    const v = product.variants.find((x) => x.weight_g === 100)!;
    const cart = JSON.stringify({ v: 1, items: [{ variantId: v.id, productSlug: product.slug, name: product.name, weight_g: 100, unit_price_idr: v.price_idr, qty: 1 }] });
    await page.addInitScript((raw) => localStorage.setItem("roastery.cart", raw), cart);
    await page.goto("/en/checkout");
    await expect(page.locator("#store-banner")).toContainText(EN);
    await expect(page.locator("#store-banner")).not.toContainText(ID);
    await expect(en(page), "the site-wide banner steps aside on checkout").toHaveCount(0);
    await page.goto("/id/checkout");
    await expect(page.locator("#store-banner")).toContainText(ID);
    await expect(page.locator("#store-banner")).not.toContainText(EN);
  });

  test("the admin form saves the English text in its own field and leaves the Indonesian one alone", async ({ page, request }) => {
    await putSettings(request, { announcement: ID, announcement_en: "" });
    await page.goto("/admin/settings");
    await page.getByLabel("English banner text").fill("  Back on the 26th ");
    await page.getByRole("button", { name: "Save settings" }).click();
    await expect(page.getByText("Settings saved.")).toBeVisible();
    const stored = await getSettings(request);
    expect([stored.announcement, stored.announcement_en]).toEqual([ID, "Back on the 26th"]);
    await page.reload();
    await expect(page.getByLabel("English banner text")).toHaveValue("Back on the 26th");
    await expect(page.getByLabel("Announcement", { exact: true })).toHaveValue(ID);
  });
});
