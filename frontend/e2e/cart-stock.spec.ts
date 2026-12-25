import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { createLot, postProduct, roastBatch, type Product } from "./seed";

// Own products with known roasted stock (grams): the limits follow stock, so the numbers matter. Runs on an API without DEMO_STOCK.
const SPEC = {
  low: { slug: "stk-e2e-low", roasted: 600 }, // both sizes in stock; room for 6 x 100 g or 2 x 250 g
  small: { slug: "stk-e2e-small", roasted: 180 }, // 100 g in stock, the 250 g size sold out
  mid: { slug: "stk-e2e-mid", roasted: 1500 }, // 1,500 g: the number must stay hidden
  big: { slug: "stk-e2e-big", roasted: 5100 }, // above the 5,000 g cap: neither number may show
} as const;
type Key = keyof typeof SPEC;
const P = {} as Record<Key, Product>;
const SHOTS = process.env.STOCK_SHOTS;

async function seed(request: APIRequestContext, key: Key) {
  const { slug, roasted } = SPEC[key];
  const res = await postProduct(request, slug, `Stock E2E ${key}`);
  expect([201, 409]).toContain(res.status());
  let p = (await (await request.get(`/api/products/${slug}`)).json()) as Product;
  if (!p.available) {
    await roastBatch(request, await createLot(request, "Stock E2E", 100_000), p.id, roasted + 200, roasted);
    p = (await (await request.get(`/api/products/${slug}`)).json()) as Product;
  }
  P[key] = p;
}

test.beforeAll(async ({ request }) => {
  for (const key of Object.keys(SPEC) as Key[]) await seed(request, key);
  expect(P.small.variants.find((v) => v.weight_g === 250), "fixture: the 250 g size of the small product must exist").toBeTruthy();
});

const variant = (p: Product, g: number) => p.variants.find((v) => v.weight_g === g)!;
const line = (p: Product, g: number, qty: number) => ({ variantId: variant(p, g).id, productSlug: p.slug, name: p.name, weight_g: g, unit_price_idr: variant(p, g).price_idr, qty });
async function withCart(page: Page, lines: ReturnType<typeof line>[]) {
  await page.addInitScript((raw) => {
    if (!sessionStorage.getItem("e2e-cart")) {
      localStorage.setItem("roastery.cart", raw);
      sessionStorage.setItem("e2e-cart", "1");
    }
  }, JSON.stringify({ v: 1, items: lines }));
}
const cartRaw = (page: Page) => page.evaluate(() => localStorage.getItem("roastery.cart"));
const cartQty = async (page: Page) => (JSON.parse((await cartRaw(page)) ?? "{}").items ?? []).map((i: { weight_g: number; qty: number }) => `${i.weight_g}x${i.qty}`);
const cartLink = (page: Page, n: number) => page.getByRole("link", { name: `Cart, ${n} ${n === 1 ? "item" : "items"}` });
const rows = (page: Page) => page.locator("main ul > li");
const stepper = (page: Page) => page.getByRole("group", { name: "Quantity" }).first();
const plus = (page: Page) => page.getByRole("button", { name: "Increase quantity" }).first();
const radio = (page: Page, g: number) => page.getByRole("radio", { name: new RegExp(`^${g} g`) });
const size = (page: Page, g: number) => page.locator("label", { hasText: `${g} g` });
const addButton = (page: Page) => page.getByRole("button", { name: /^(Add to cart|Tambah ke keranjang)$/ });
const result = (page: Page) => page.getByRole("status");

async function shot(page: Page, name: string) {
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/${name}.png`, fullPage: true });
}
async function fits(page: Page, label: string, controls = "main a, main button, main label") {
  const over = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(over, `${label} overflows by ${over}px`).toBeLessThanOrEqual(0);
  const small = await page.evaluate(
    (sel) =>
      [...document.querySelectorAll<HTMLElement>(sel)]
        .filter((el) => el.getBoundingClientRect().width > 0 && el.getBoundingClientRect().height < 44)
        .map((el) => el.outerHTML.slice(0, 80)),
    controls,
  );
  expect(small, `${label} has targets under 44px`).toEqual([]);
}

test.describe("[CAT-04][CAT-14] sizes that are out of stock", () => {
  test("a size without enough stock is marked sold out and cannot be picked; the others can", async ({ page }) => {
    await page.goto(`/en/product/${P.small.slug}`);
    await expect(radio(page, 250)).toBeDisabled();
    await expect(size(page, 250)).toContainText("Sold out");
    await expect(radio(page, 100)).toBeEnabled();
    await expect(radio(page, 100)).toBeChecked();
    await expect(size(page, 100)).not.toContainText("Sold out");
    await size(page, 250).click({ force: true });
    await expect(radio(page, 100), "a click on the sold-out size changes nothing").toBeChecked();
    await expect(radio(page, 250)).not.toBeChecked();
    await addButton(page).click();
    await expect(result(page)).toContainText("1 × 100 g");
    expect(await cartQty(page)).toEqual(["100x1"]);
  });

  test("when every size is in stock none is marked", async ({ page }) => {
    await page.goto(`/en/product/${P.low.slug}`);
    await expect(page.getByText("Sold out")).toHaveCount(0);
    await expect(radio(page, 250)).toBeEnabled();
  });

  test("390: sold-out size and its label fit without overflow, in both languages", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    for (const [lang, sold] of [["en", "Sold out"], ["id", "Habis"]] as const) {
      await page.goto(`/${lang}/product/${P.small.slug}`);
      await expect(size(page, 250)).toContainText(sold);
      await fits(page, `${lang} 390`);
    }
    await page.setViewportSize({ width: 320, height: 700 });
    await fits(page, "id 320");
    await shot(page, "product-soldout-size-320");
  });
});

test.describe("[CHK-14][CAT-14] the stepper stops at the stock and says why", () => {
  test("under 1,000 g the reason names the grams left, shared by every size", async ({ page }) => {
    await page.goto(`/en/product/${P.small.slug}`);
    await expect(plus(page)).toBeDisabled();
    await expect(page.getByText("Only 180 g of this coffee is left, shared by all sizes.")).toBeVisible();
  });

  test("from 1,000 g up the reason says maximum reached and no number leaks", async ({ page }) => {
    await page.goto(`/en/product/${P.mid.slug}`);
    await size(page, 250).click();
    for (let i = 0; i < 4; i++) await plus(page).click();
    await expect(plus(page), "5 x 250 g still fits 1,500 g").toBeEnabled();
    await expect(page.getByText("Maximum quantity reached for this coffee.")).toHaveCount(0);
    await plus(page).click();
    await expect(stepper(page).locator("[aria-live=polite]")).toHaveText("6");
    await expect(plus(page)).toBeDisabled();
    await expect(page.getByText("Maximum quantity reached for this coffee.")).toBeVisible();
    const text = await page.locator("main").innerText();
    expect(text).not.toMatch(/1,?500/);
    expect(text).not.toContain("Only 1500 g");
  });

  test("above the 5,000 g cap the limit is 20 per size and the real stock stays hidden", async ({ page }) => {
    await page.goto(`/en/product/${P.big.slug}`);
    for (let i = 0; i < 19; i++) await plus(page).click();
    await expect(plus(page)).toBeDisabled();
    await expect(page.getByText("At most 20 of one size.")).toBeVisible();
    await size(page, 250).click();
    await expect(plus(page), "20 x 250 g = 5,000 g exactly, so the size limit is what stops it").toBeDisabled();
    await expect(page.getByText("At most 20 of one size.")).toBeVisible();
    await expect(page.getByText("Maximum quantity reached for this coffee.")).toHaveCount(0);
    expect(await page.locator("main").innerText()).not.toMatch(/5,?100/);
  });
});

test.describe("[CHK-14] Add to cart puts in what still fits", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("the rest is dropped and the result says how many went in, then nothing more fits", async ({ page }) => {
    await page.goto(`/en/product/${P.low.slug}`);
    await size(page, 250).click();
    await plus(page).click();
    await addButton(page).click();
    await expect(result(page)).toContainText("Added to cart");
    await expect(result(page)).toContainText("2 × 250 g");
    await expect(cartLink(page, 2)).toBeVisible();

    await size(page, 100).click();
    await plus(page).click();
    await plus(page).click();
    await addButton(page).click();
    await expect(result(page)).toContainText("1 × 100 g");
    await expect(result(page)).toContainText("Only 1 added: that's all the stock left (you picked 3).");
    await expect(result(page), "NFR-09: the outcome is on screen without scrolling").toBeInViewport();
    await expect(cartLink(page, 3)).toBeVisible();
    expect(await cartQty(page)).toEqual(["250x2", "100x1"]);
    await shot(page, "add-partial-390");

    await addButton(page).click();
    await expect(result(page)).toContainText("Nothing was added");
    await expect(result(page)).toContainText("Your cart already holds all the stock of this coffee.");
    await expect(result(page)).not.toContainText("Added to cart");
    await expect(cartLink(page, 3)).toBeVisible();
    expect(await cartQty(page)).toEqual(["250x2", "100x1"]);
  });

  test("a request that fits is added whole, with no stock note", async ({ page }) => {
    await page.goto(`/en/product/${P.low.slug}`);
    await plus(page).click();
    await addButton(page).click();
    await expect(result(page)).toContainText("2 × 100 g");
    await expect(result(page)).not.toContainText("that's all the stock left");
  });

  test("two tabs: an add trims against what the other tab put in meanwhile", async ({ context }) => {
    const a = await context.newPage();
    const b = await context.newPage();
    await a.goto(`/en/product/${P.low.slug}`);
    await plus(a).click();
    await plus(a).click(); // 3 x 100 g chosen in tab A, nothing added yet
    await b.goto(`/en/product/${P.low.slug}`);
    await size(b, 250).click();
    await plus(b).click();
    await addButton(b).click();
    await expect(cartLink(b, 2)).toBeVisible(); // 500 g taken
    await addButton(a).click();
    await expect(result(a)).toContainText("Only 1 added");
    expect(await cartQty(a)).toEqual(["250x2", "100x1"]);
  });
});

test.describe("[CHK-14] the cart", () => {
  test("sizes of one coffee share the stock: a + stops at what the others leave, with the reason, and frees up when one goes down", async ({ page }) => {
    await withCart(page, [line(P.low, 250, 1), line(P.low, 100, 3)]); // 550 g of 600 g
    await page.goto("/en/cart");
    const big = rows(page).filter({ hasText: "250 g" });
    const small = rows(page).filter({ hasText: "100 g" });
    await expect(big.getByRole("button", { name: "Increase quantity" })).toBeDisabled();
    await expect(small.getByRole("button", { name: "Increase quantity" })).toBeDisabled();
    await expect(big).toContainText("Only 600 g of this coffee is left, shared by all sizes.");
    await expect(page.getByRole("complementary").getByRole("link", { name: "Continue to checkout" })).toBeVisible();
    await expect(page.getByRole("button", { name: /^Remove / }).first()).toBeEnabled();

    await small.getByRole("button", { name: "Decrease quantity" }).click();
    await small.getByRole("button", { name: "Decrease quantity" }).click();
    await expect(big.getByRole("button", { name: "Increase quantity" })).toBeEnabled();
    await expect(big).not.toContainText("Only 600 g");
    await big.getByRole("button", { name: "Increase quantity" }).click();
    expect(await cartQty(page)).toEqual(["250x2", "100x1"]);
    await expect(big.getByRole("button", { name: "Increase quantity" })).toBeDisabled();
  });

  test("a cart exactly at the stock has no flag and checkout stays open", async ({ page }) => {
    await withCart(page, [line(P.low, 250, 2), line(P.low, 100, 1)]);
    await page.goto("/en/cart");
    await expect(page.getByRole("complementary").getByRole("link", { name: "Continue to checkout" })).toBeVisible();
    await expect(page.getByText("Over stock")).toHaveCount(0);
  });

  test("opening the cart flags a line over the stock, changes nothing by itself, and checkout waits until it is set", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await withCart(page, [line(P.low, 250, 5)]); // 1,250 g against 600 g
    await page.goto("/en/cart");
    const row = rows(page).first();
    await expect(row).toContainText("Over stock");
    await expect(row).toContainText("Only 2 available, but your cart has 5.");
    await expect(page.getByRole("complementary").getByRole("button", { name: "Continue to checkout" })).toBeDisabled();
    await expect(page.getByRole("complementary")).toContainText("Adjust the flagged items to continue.");
    expect(await cartQty(page), "the quantity is not changed silently").toEqual(["250x5"]);
    await expect(row.getByRole("button", { name: "Decrease quantity" })).toBeEnabled();
    await expect(row.getByRole("button", { name: /^Remove / })).toBeEnabled();
    await fits(page, "flagged cart 390");
    await shot(page, "cart-overstock-390");

    await row.getByRole("button", { name: "Set to 2" }).click();
    await expect(row).not.toContainText("Over stock");
    expect(await cartQty(page)).toEqual(["250x2"]);
    await expect(page.getByRole("complementary").getByRole("link", { name: "Continue to checkout" })).toBeVisible();
  });

  test("lines of one coffee are judged in order: the one that tips the total over is flagged with what fits it", async ({ page }) => {
    await withCart(page, [line(P.low, 250, 2), line(P.low, 100, 3)]); // 500 g, then 300 g more
    await page.goto("/en/cart");
    await expect(rows(page).filter({ hasText: "250 g" })).not.toContainText("Over stock");
    await expect(rows(page).filter({ hasText: "100 g" })).toContainText("Only 1 available, but your cart has 3.");
  });

  test("a size with nothing left is flagged without a Set to button, and it can be removed", async ({ page }) => {
    await withCart(page, [line(P.small, 250, 1)]); // the 250 g size is sold out
    await page.goto("/en/cart");
    const row = rows(page).first();
    await expect(row).toContainText("Not enough in stock for this size right now.");
    await expect(row.getByRole("button", { name: /^Set to/ })).toHaveCount(0);
    await expect(page.getByRole("complementary").getByRole("button", { name: "Continue to checkout" })).toBeDisabled();
    await row.getByRole("button", { name: /^Remove / }).click();
    await expect(page.getByRole("heading", { name: "Your cart is empty" })).toBeVisible();
  });

  test("Indonesian, 320: flag, button and reason fit", async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 });
    await withCart(page, [line(P.low, 250, 5)]);
    await page.goto("/id/cart");
    const row = rows(page).first();
    await expect(row).toContainText("Hanya tersedia 2, tetapi keranjang Anda berisi 5.");
    await expect(row.getByRole("button", { name: "Ubah jadi 2" })).toBeVisible();
    await expect(page.getByRole("complementary")).toContainText("Sesuaikan item yang ditandai untuk melanjutkan.");
    await fits(page, "id flagged cart 320");
  });
});

test.describe("[CHK-14] checkout opens with the same check", () => {
  test("a line over the stock is marked in the summary, the order button stays off and nothing is sent", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await withCart(page, [line(P.low, 250, 5)]);
    const posts: string[] = [];
    await page.route("**/api/orders", (route) => {
      if (route.request().method() === "POST") posts.push("x");
      return route.fallback();
    });
    await page.goto("/en/checkout");
    const summary = page.getByRole("complementary");
    await expect(summary).toContainText("Only 2 available");
    await expect(page.getByRole("button", { name: "Place order" })).toBeDisabled();
    await expect(page.getByText("Some items are over what's in stock. Change your cart to continue.")).toBeVisible();
    await expect(page.getByRole("link", { name: "Change your cart" })).toHaveAttribute("href", "/en/cart");
    expect(await cartQty(page), "the cart is not changed here").toEqual(["250x5"]);
    expect(posts).toEqual([]);
    await fits(page, "flagged checkout 390", "main a, main button");
    await shot(page, "checkout-overstock-390");
  });

  test("a line that is no longer sold is marked too, and nothing is sent", async ({ page }) => {
    await withCart(page, [line(P.low, 100, 1), { ...line(P.low, 100, 1), variantId: "00000000-0000-4000-8000-00000000dead", productSlug: "stk-e2e-gone" }]);
    await page.goto("/en/checkout");
    await expect(page.getByRole("complementary")).toContainText("No longer sold");
    await expect(page.getByRole("button", { name: "Place order" })).toBeDisabled();
    await expect(page.getByRole("link", { name: "Change your cart" })).toBeVisible();
  });

  test("a cart that fits leaves the order button to the usual rules", async ({ page }) => {
    await withCart(page, [line(P.low, 250, 2)]);
    await page.goto("/en/checkout");
    await expect(page.getByText("Verify you're not a robot to place the order."), "the stock check is done once this reason shows").toBeVisible();
    await expect(page.getByRole("complementary")).not.toContainText("available");
    await expect(page.getByText("Some items are over what's in stock.")).toHaveCount(0);
  });
});
