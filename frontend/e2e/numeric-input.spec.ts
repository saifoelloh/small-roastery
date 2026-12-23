import { expect, test, type Page } from "@playwright/test";
import { seedStocked, stubAreaPostal } from "./seed";

// Numeric fields refuse bad characters while typing or pasting (fill() inserts text like a paste).

test.describe("[CAT-13][INV-01] amounts refuse non-numeric input", () => {
  test("a price: dots and letters typed are dropped, a grouped paste becomes digits, a decimal paste is refused", async ({ page }) => {
    await page.goto("/admin/products/new");
    const price = page.getByLabel("100 g (Rp)");
    await price.pressSequentially("50.000");
    await expect(price).toHaveValue("50000");
    await price.fill("");
    await price.pressSequentially("ab5c0");
    await expect(price).toHaveValue("50");
    await price.fill("1.500.000");
    await expect(price).toHaveValue("1500000");
    for (const bad of ["12,5", "12.5", "abc", "1e3", "075.000"]) {
      await price.fill(bad);
      await expect(price, `pasting ${bad}`).toHaveValue("1500000");
    }
  });

  test("rest days stays a native number input that cannot take e, minus or a dot", async ({ page }) => {
    await page.goto("/admin/products/new");
    const days = page.getByLabel("Ready to brew (days after roasting)");
    await expect(days).toHaveAttribute("type", "number");
    await expect(days).toHaveAttribute("inputmode", "numeric");
    await days.pressSequentially("1e-.5+");
    await expect(days).toHaveValue("15");
    await days.fill("1e3");
    await expect(days).toHaveValue("15");
  });

  test("green lot weight: digits and one decimal mark, 3 decimals at most, and the value is shown as understood", async ({ page }) => {
    await page.goto("/admin/green-lots");
    const kg = page.getByLabel("Weight (kg)");
    await kg.pressSequentially("12.5");
    await expect(kg, "a dot is the decimal mark, never dropped").toHaveValue("12,5");
    await expect(page.getByText("= 12.5 kg", { exact: true })).toBeVisible();
    await kg.fill("1,5");
    await expect(kg).toHaveValue("1,5");
    await expect(page.getByText("= 1.5 kg", { exact: true })).toBeVisible();
    for (const bad of ["1,2345", "1,5,2", "1.2.3", "abc", "1e3", ",5"]) {
      await kg.fill(bad);
      await expect(kg, `pasting ${bad}`).toHaveValue("1,5");
    }
    await expect(page.getByLabel("Price per kg (Rp)")).toHaveAttribute("inputmode", "numeric");
    await page.getByLabel("Price per kg (Rp)").pressSequentially("12ab.3,4");
    await expect(page.getByLabel("Price per kg (Rp)")).toHaveValue("1234");
  });
});

test("[INV-01] after a save clears the form, a refused keystroke does not bring the old weight back", async ({ page }) => {
  await page.goto("/admin/green-lots");
  await page.getByLabel("Supplier", { exact: true }).fill(`Numeric ${Date.now()}`);
  await page.getByLabel("Price per kg (Rp)").fill("120000");
  const kg = page.getByLabel("Weight (kg)");
  await kg.fill("2");
  await kg.press("Enter");
  await expect(page.getByRole("status").filter({ hasText: "Lot saved." })).toBeVisible();
  await expect(kg).toHaveValue("");
  await kg.press("a");
  await expect(kg).toHaveValue("");
});

test.describe("[CHK-03] phone and digit fields", () => {
  test("checkout: the phone keeps digits and + ( ) . - space; the postal code keeps digits", async ({ page, request }) => {
    const [product] = await seedStocked(request, "numin-e2e", 1, "Numeric Input E2E");
    const v = product.variants[0];
    const cart = JSON.stringify({ v: 1, items: [{ variantId: v.id, productSlug: product.slug, name: product.name, weight_g: v.weight_g, unit_price_idr: v.price_idr, qty: 1 }] });
    await page.addInitScript((raw) => localStorage.setItem("roastery.cart", raw), cart);
    await stubAreaPostal(page, { current: null });
    await page.goto("/en/checkout");
    const phone = page.getByLabel("WhatsApp number");
    await phone.pressSequentially("08ab12-3 (4)5.6#7,8");
    await expect(phone).toHaveValue("0812-3 (4)5.678");
    await phone.fill("+62 812 abc 3456");
    await expect(phone).toHaveValue("+62 812  3456");
    const postal = page.getByLabel("Postal code", { exact: true });
    await expect(postal, "[CHK-13] no area yet, so no postal field").toHaveCount(0);
    await page.getByLabel("District or postal code").fill("tebet");
    await page.getByRole("button", { name: /^Choose Tebet/ }).first().click();
    await postal.pressSequentially("1a2-3b45");
    await expect(postal).toHaveValue("12345");
  });

  test("order lookup: the last 4 digits take digits only", async ({ page }) => {
    await page.goto("/en/cek-pesanan");
    await page.locator("input[name=method][value=phone]").check();
    const last4 = page.locator("input[name=phone_last4]");
    await last4.pressSequentially("9a8b7c6d5");
    await expect(last4).toHaveValue("9876");
  });
});

// Every control on the main forms is named, labelled, and free text has a length limit.
const FORMS: { path: string; ready: string; cart?: boolean }[] = [
  { path: "/admin/products/new", ready: "form input[name=name]" },
  { path: "/admin/green-lots", ready: "form input[name=weight_kg]" },
  { path: "/admin/batches", ready: "form input[name=green_g]" },
  { path: "/admin/stock", ready: "form input[name=grams]" },
  { path: "/admin/vouchers/new", ready: "form input[name=code]" },
  { path: "/admin/settings", ready: "form input[name=order_prefix]" },
  { path: "/en/cek-pesanan", ready: "form input[name=order_number]" },
  { path: "/en/checkout", ready: "form input[name=name]", cart: true },
];

async function audit(page: Page) {
  return page.evaluate(() => {
    const bad: string[] = [];
    for (const el of document.querySelectorAll<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>("input, select, textarea")) {
      if (el instanceof HTMLInputElement && el.type === "hidden") continue;
      const id = `${el.tagName.toLowerCase()}[name=${el.getAttribute("name")}]`;
      if (!el.getAttribute("name")) bad.push(`${id} has no name`);
      const named = (el.labels?.length ?? 0) > 0 || el.getAttribute("aria-label") || el.getAttribute("aria-labelledby");
      if (!named) bad.push(`${id} has no accessible label`);
      const text = el instanceof HTMLTextAreaElement || (el instanceof HTMLInputElement && ["text", "search", "email"].includes(el.type));
      if (text && !el.hasAttribute("maxlength")) bad.push(`${id} has no maxlength`);
    }
    return bad;
  });
}

test.describe("[NFR-05][CAT-13] every control is named, labelled, and free text is limited", () => {
  for (const form of FORMS) {
    test(form.path, async ({ page, request }) => {
      if (form.cart) {
        const [product] = await seedStocked(request, "numin-audit-e2e", 1, "Numeric Audit E2E");
        const v = product.variants[0];
        const raw = JSON.stringify({ v: 1, items: [{ variantId: v.id, productSlug: product.slug, name: product.name, weight_g: v.weight_g, unit_price_idr: v.price_idr, qty: 1 }] });
        await page.addInitScript((r) => localStorage.setItem("roastery.cart", r), raw);
      }
      await page.goto(form.path);
      await expect(page.locator(form.ready).first()).toBeVisible();
      expect(await audit(page)).toEqual([]);
    });
  }
});
