import { expect, test, type Locator, type Page } from "@playwright/test";
import { Admin, placeOrder, putSettings } from "./order-flow";
import { seedStocked, type Product } from "./seed";

let product: Product;
test.beforeAll(async ({ request }) => {
  product = (await seedStocked(request, "ux-b", 1, "UX Forms"))[0];
  // Placing an order needs a bank and an origin, which a fresh database does not have.
  await putSettings(request, { bank_accounts: [{ bank: "BCA", account_name: "Roastery", account_number: "1234567890" }], origin: { area_id: "FAKE-JKT-CILANDAK", address: "Jl. Kopi 1" } });
});

/** Contrast of a computed colour painted on white, which is what the shop's fields sit on. */
const onWhite = (field: Locator, prop: "borderTopColor" | "color", pseudo?: "::placeholder") =>
  field.evaluate(
    (el, [prop, pseudo]) => {
      const ctx = document.createElement("canvas").getContext("2d")!;
      const lum = (colour: string) => {
        ctx.fillStyle = "#fff";
        ctx.fillRect(0, 0, 1, 1);
        ctx.fillStyle = colour;
        ctx.fillRect(0, 0, 1, 1);
        const [r, g, b] = [...ctx.getImageData(0, 0, 1, 1).data].map((v) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4));
        return 0.2126 * r + 0.7152 * g + 0.0722 * b;
      };
      return 1.05 / (lum(getComputedStyle(el, pseudo || null)[prop as "color"]) + 0.05);
    },
    [prop, pseudo ?? ""],
  );

async function fillCart(page: Page) {
  await page.goto(`/en/product/${product.slug}`);
  await page.getByRole("button", { name: "Add to cart" }).click();
  await expect(page.getByRole("status").getByText("Added to cart")).toBeVisible();
}

test.describe("[NFR-05] form controls", () => {
  test("field borders reach 3:1 and placeholders 4.5:1", async ({ page }) => {
    await page.goto("/en/coffee");
    const search = page.getByRole("main").getByPlaceholder(/./).first();
    expect(await onWhite(search, "borderTopColor"), "shop search border").toBeGreaterThanOrEqual(3);
    expect(await onWhite(search, "color", "::placeholder"), "shop search placeholder").toBeGreaterThanOrEqual(4.5);
    await fillCart(page);
    await page.goto("/en/checkout");
    expect(await onWhite(page.getByLabel("District or postal code"), "borderTopColor"), "checkout border").toBeGreaterThanOrEqual(3);
    await page.goto("/admin/settings");
    expect(await onWhite(page.getByLabel("Orders per day"), "borderTopColor"), "admin border").toBeGreaterThanOrEqual(3);
  });

  test("a refused field keeps its red border", async ({ page }) => {
    await page.goto("/admin/green-lots");
    await page.getByRole("button", { name: "Save lot" }).click();
    const bad = page.locator("main input[aria-invalid=true]").first();
    await expect(bad).toHaveCSS("border-top-color", /^lab\(40\.\d+ 67/); // red-700
  });

  test("in forced colours the chosen size and ship day still look chosen", async ({ page }) => {
    await page.emulateMedia({ forcedColors: "active" });
    await page.goto(`/en/product/${product.slug}`);
    const size = (g: string) => page.locator("label", { hasText: g });
    await expect(size("100 g")).not.toHaveCSS("outline-style", "none");
    await expect(size("250 g")).toHaveCSS("outline-style", "none");
    await page.goto("/admin/settings");
    await expect(page.locator("label:has(input.sr-only:checked)").first()).not.toHaveCSS("outline-style", "none");
  });
});

test("[NFR-05] with text at 200% nothing scrolls sideways on a phone", async ({ page, request }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const order = await placeOrder(request, product, { name: "Siti Nurhaliza Anggraini", phone: "081234567890", email: "siti.nurhaliza.anggraini@example.com", address: "Jl. Tebet Raya No. 1, RT 02 RW 03" });
  await fillCart(page);
  const paths = ["/en", "/en/coffee", `/en/product/${product.slug}`, "/en/cart", "/en/checkout", `/en/order/${order.tracking_token}`, "/admin", "/admin/orders", "/admin/products", "/admin/vouchers"];
  const wide: string[] = [];
  for (const path of paths) {
    await page.goto(path);
    await expect(page.locator("main h1").first()).toBeVisible();
    await page.waitForLoadState("networkidle");
    await page.addStyleTag({ content: "html { font-size: 200% }" });
    const over = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    const culprits = () =>
      page.evaluate(() =>
        [...document.querySelectorAll("body *")]
          .filter((el) => el.getBoundingClientRect().right > window.innerWidth + 1 && ![...el.children].some((c) => c.getBoundingClientRect().right > window.innerWidth + 1))
          .slice(0, 4)
          .map((el) => `${el.tagName.toLowerCase()}.${el.getAttribute("class")?.slice(0, 60)} "${el.textContent?.trim().slice(0, 30)}"`),
      );
    if (over > 0) wide.push(`${path.replace(order.tracking_token, "<token>")} +${over}px ${(await culprits()).join(" | ")}`);
  }
  expect(wide).toEqual([]);

  // Finish the order: the admin queue specs that run later expect no order left awaiting payment.
  const admin = new Admin(request, order.order_number);
  await admin.act("approve");
  await admin.act("process");
  await admin.ship("UXFORMS1");
  await admin.act("complete");
});

test.describe("[NFR-05][ADM-02] titles and focus", () => {
  test("tab titles are clear and in one language", async ({ page }) => {
    await page.goto("/en/no-such-page");
    await expect(page).toHaveTitle(/^Page not found/);
    await page.goto("/id/no-such-page");
    await expect(page).toHaveTitle(/^Halaman tidak ditemukan \|/);
    for (const [path, title] of [["/admin", "Overview"], ["/admin/products/new", "New product"]]) {
      await page.goto(path);
      await expect(page).toHaveTitle(`${title} | Admin`);
    }
  });

  test("the collapsed sidebar has no invisible focus stop", async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem("admin.sidebar", "collapsed"));
    await page.goto("/admin");
    const brand = page.locator("#admin-sidebar").getByRole("link", { name: "Admin", exact: true });
    await brand.focus();
    await expect(brand, "a focused link must be on screen, not clipped for screen readers only").not.toHaveCSS("position", "absolute");
  });
});
