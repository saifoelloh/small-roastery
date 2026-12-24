import { crc32, deflateSync } from "node:zlib";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

// The pool is created in bulk; the first STOCKED products get real roasted stock through the inventory API, the rest
// stay sold out, and the tests split the pool by `available`. Runs on an API without DEMO_STOCK.

const POOL = Array.from({ length: 14 }, (_, i) => `cart-e2e-${String(i + 1).padStart(2, "0")}`);
const STOCKED = 12;
const today = () => new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Jakarta" });
const SHOTS = process.env.CART_SHOTS;

type Variant = { id: string; weight_g: number; price_idr: number; is_active: boolean };
type Product = { id: string; slug: string; name: string; available: boolean; variants: Variant[] };

// A valid 3x1 RGB PNG whose grey level depends on n, so every seeded product gets its own photo (CAT-06 forbids repeats).
function png(n: number) {
  const chunk = (type: string, data: Buffer) => {
    const body = Buffer.concat([Buffer.from(type), data]);
    const len = Buffer.alloc(4);
    len.writeUInt32BE(data.length);
    const crc = Buffer.alloc(4);
    crc.writeUInt32BE(crc32(body));
    return Buffer.concat([len, body, crc]);
  };
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(3, 0);
  ihdr.writeUInt32BE(1, 4);
  ihdr[8] = 8;
  ihdr[9] = 2;
  const row = Buffer.concat([Buffer.from([0]), Buffer.alloc(9, 20 + n * 15)]);
  return Buffer.concat([Buffer.from("89504e470d0a1a0a", "hex"), chunk("IHDR", ihdr), chunk("IDAT", deflateSync(row)), chunk("IEND", Buffer.alloc(0))]);
}
const fields = (slug: string, image: string) => ({
  slug,
  name: `Cart E2E ${slug.slice(-2)}`,
  type: "FILTER",
  series: "DAILY",
  origin: "Cartland",
  process: "Washed",
  tasting_notes: "caramel, citrus",
  image_paths: [image],
});

async function csrf(request: APIRequestContext) {
  return { "X-CSRF-Token": (await (await request.get("/api/admin/me")).json()).csrf_token as string };
}

async function seedPool(request: APIRequestContext): Promise<Product[]> {
  const headers = await csrf(request);
  for (const [i, slug] of POOL.entries()) {
    const up = await request.post("/api/admin/uploads", { headers, multipart: { file: { name: "p.png", mimeType: "image/png", buffer: png(i) } } });
    const { path } = await up.json();
    const res = await request.post("/api/admin/products", {
      headers,
      data: { ...fields(slug, path), variants: [{ weight_g: 100, price_idr: 85000 }, { weight_g: 250, price_idr: 190000 }] },
    });
    expect([201, 409]).toContain(res.status());
  }
  const fetchAll = async () => {
    const out: Product[] = [];
    for (const slug of POOL) {
      const res = await request.get(`/api/products/${slug}`);
      expect(res.status()).toBe(200);
      out.push((await res.json()) as Product);
    }
    return out;
  };
  let found = await fetchAll();
  const unstocked = found.slice(0, STOCKED).filter((p) => !p.available);
  if (unstocked.length > 0) {
    const lot = await request.post("/api/admin/green-lots", {
      headers,
      data: { supplier: "Cart E2E", weight_g: 100_000, price_per_kg_idr: 150_000, received_at: today() },
    });
    expect(lot.status()).toBe(201);
    const lotId = ((await lot.json()) as { id: string }).id;
    for (const p of unstocked) {
      const plan = await request.post("/api/admin/batches", { headers, data: { green_lot_id: lotId, product_id: p.id, green_g: 2000, planned_for: today() } });
      expect(plan.status()).toBe(201);
      const done = await request.post(`/api/admin/batches/${((await plan.json()) as { id: string }).id}/complete`, { headers, data: { roasted_g: 1700, roast_date: today() } });
      expect(done.status()).toBe(200);
    }
    found = await fetchAll();
  }
  return found;
}

let sellable: Product[] = [];
let soldOut: Product[] = [];

test.beforeAll(async ({ request }) => {
  const pool = await seedPool(request);
  sellable = pool.filter((p) => p.available);
  soldOut = pool.filter((p) => !p.available);
  expect(sellable.length, "need >= 6 sellable products").toBeGreaterThanOrEqual(6);
  expect(soldOut.length, "need >= 1 sold-out product").toBeGreaterThanOrEqual(1);
});

const size = (v: Variant) => v.weight_g;
const v100 = (p: Product) => p.variants.find((v) => size(v) === 100)!;
const v250 = (p: Product) => p.variants.find((v) => size(v) === 250)!;
const cartLink = (page: Page, n: number) => page.getByRole("link", { name: `Cart, ${n} ${n === 1 ? "item" : "items"}` });
const addButton = (page: Page) => page.getByRole("button", { name: "Add to cart" });
const rows = (page: Page) => page.locator("main ul > li");

async function shot(page: Page, name: string) {
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/${name}.png`, fullPage: true });
}

async function putVariant(request: APIRequestContext, id: string, body: object) {
  const res = await request.put(`/api/admin/variants/${id}`, { headers: await csrf(request), data: body });
  expect(res.status()).toBe(200);
}

test.describe("[CHK-01] the buyer cart, end to end", () => {
  test("add from the product page, see the count, change qty, remove, and end up with an empty cart", async ({ page }) => {
    const p = sellable[0];
    await page.goto(`/en/product/${p.slug}`);
    await expect(cartLink(page, 0)).toBeVisible();
    await page.locator("label", { hasText: "250 g" }).click();
    await page.getByRole("button", { name: "Increase quantity" }).click();
    await addButton(page).click();
    const status = page.getByRole("status");
    await expect(status).toContainText("Added to cart");
    await expect(status).toContainText("2 × 250 g");
    await shot(page, "product-added-desktop");
    await expect(cartLink(page, 2)).toBeVisible();

    await status.getByRole("link", { name: "View cart" }).click();
    await expect(page).toHaveURL(/\/en\/cart$/);
    await expect(page.getByRole("heading", { name: "Your cart", level: 1 })).toBeVisible();
    await expect(rows(page)).toHaveCount(1);
    await expect(rows(page).first()).toContainText(p.name);
    await expect(rows(page).first()).toContainText("250 g");
    await expect(rows(page).first()).toContainText("Rp 380,000");
    const panel = page.getByRole("complementary");
    await expect(panel).toContainText("Rp 380,000");
    await expect(panel).toContainText("final price is calculated at checkout");
    await expect(panel.getByRole("link", { name: "Continue to checkout" })).toHaveAttribute("href", "/en/checkout");
    await shot(page, "cart-desktop");

    await rows(page).first().getByRole("button", { name: "Increase quantity" }).click();
    await expect(cartLink(page, 3)).toBeVisible();
    await expect(panel).toContainText("Rp 570,000");

    await page.reload();
    await expect(cartLink(page, 3)).toBeVisible();
    await expect(rows(page)).toHaveCount(1);
    await expect(panel).toContainText("Rp 570,000");

    await rows(page).first().getByRole("button", { name: "Decrease quantity" }).click();
    await expect(panel).toContainText("Rp 380,000");

    await rows(page).first().getByRole("button", { name: /^Remove / }).click();
    await expect(page.getByRole("heading", { name: "Your cart is empty" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Browse coffee" })).toHaveAttribute("href", "/en/coffee");
    await expect(panel).toHaveCount(0); // nothing to sum, so no subtotal and no dead button (UX A3)
    await expect(page.getByRole("button", { name: "Continue to checkout" })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "Continue to checkout" })).toHaveCount(0);
    await expect(cartLink(page, 0)).toBeVisible();
    await shot(page, "cart-empty-desktop");
  });

  test("adding the same size twice merges into one line; another size is a second line", async ({ page }) => {
    const p = sellable[1];
    await page.goto(`/en/product/${p.slug}`);
    await addButton(page).click();
    await expect(cartLink(page, 1)).toBeVisible();
    await addButton(page).click();
    await expect(cartLink(page, 2)).toBeVisible();
    await page.locator("label", { hasText: "250 g" }).click();
    await addButton(page).click();
    await expect(cartLink(page, 3)).toBeVisible();
    await page.goto("/en/cart");
    await expect(rows(page)).toHaveCount(2);
    await expect(rows(page).filter({ hasText: "100 g" })).toContainText("Rp 170,000");
    await expect(rows(page).filter({ hasText: "250 g" })).toContainText("Rp 190,000");
    await expect(page.getByRole("complementary")).toContainText("Rp 360,000");
  });

  test("the quantity limit is 20 per size: the stepper stops at 20 and a further add says so", async ({ page }) => {
    await page.goto(`/en/product/${sellable[2].slug}`);
    const inc = page.getByRole("button", { name: "Increase quantity" });
    for (let i = 0; i < 19; i++) await inc.click();
    await expect(page.getByRole("group", { name: "Quantity" }).locator("[aria-live=polite]")).toHaveText("20");
    await expect(inc).toBeDisabled();
    await addButton(page).click();
    await expect(cartLink(page, 20)).toBeVisible();
    await addButton(page).click();
    await expect(page.getByRole("status")).toContainText("at most 20");
    await expect(cartLink(page, 20)).toBeVisible();
    await page.goto("/en/cart");
    await expect(rows(page).first().getByRole("button", { name: "Increase quantity" })).toBeDisabled();
  });

  test("a cart with 20 different lines refuses a 21st", async ({ page }) => {
    const lines = Array.from({ length: 20 }, (_, i) => ({
      variantId: `00000000-0000-4000-8000-${String(i + 1).padStart(12, "0")}`,
      productSlug: `ghost-${i}`,
      name: `Ghost ${i}`,
      weight_g: 250,
      unit_price_idr: 1000,
      qty: 1,
    }));
    await page.addInitScript((raw) => localStorage.setItem("roastery.cart", raw), JSON.stringify({ v: 1, items: lines }));
    await page.goto(`/en/product/${sellable[3].slug}`);
    await expect(cartLink(page, 20)).toBeVisible();
    await addButton(page).click();
    await expect(page.getByRole("status")).toContainText("Your cart is full");
    await expect(cartLink(page, 20)).toBeVisible();
  });

  test("a corrupt stored cart is ignored instead of breaking the page", async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem("roastery.cart", "{not json"));
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(e.message));
    await page.goto("/en/cart");
    await expect(page.getByRole("heading", { name: "Your cart is empty" })).toBeVisible();
    expect(errors).toEqual([]);
  });

  test("the count follows the cart across tabs", async ({ context }) => {
    const a = await context.newPage();
    const b = await context.newPage();
    await b.goto("/en");
    await expect(cartLink(b, 0)).toBeVisible();
    await a.goto(`/en/product/${sellable[4].slug}`);
    await addButton(a).click();
    await expect(cartLink(b, 1)).toBeVisible();
  });

  test("the Indonesian pages use Indonesian labels", async ({ page }) => {
    await page.goto(`/id/product/${sellable[4].slug}`);
    await page.getByRole("button", { name: "Tambah ke keranjang" }).click();
    await expect(page.getByRole("status")).toContainText("Ditambahkan ke keranjang");
    await expect(page.getByRole("link", { name: "Keranjang, 1 item" })).toBeVisible();
    await page.getByRole("link", { name: "Lihat keranjang" }).click();
    await expect(page.getByRole("heading", { name: "Keranjang", level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: "Lanjut ke checkout" })).toHaveAttribute("href", "/id/checkout");
  });

  // Reads the server HTML: the product page reveals its content with a script, so this cannot prove visibility without JS.
  test("the server HTML carries the no-JavaScript notice, the add button and the cart link", async ({ request }) => {
    const html = async (path: string) => {
      const res = await request.get(path);
      expect(res.status()).toBe(200);
      expect(res.headers()["content-type"]).toContain("text/html");
      return res.text();
    };
    const en = await html(`/en/product/${sellable[4].slug}`);
    expect(en).toMatch(/<noscript><p[^>]*>Adding to the cart needs JavaScript\./);
    expect(en).toMatch(/<a aria-label="Cart, \d+ items?"[^>]*href="\/en\/cart"/);
    expect(en).toMatch(/<button[^>]*>Add to cart<\/button>/);
    const id = await html(`/id/product/${sellable[4].slug}`);
    expect(id).toMatch(/<noscript><p[^>]*>Menambah ke keranjang butuh JavaScript\./);
    expect(id).toMatch(/<a aria-label="Keranjang, \d+ item"[^>]*href="\/id\/cart"/);
    expect(id).not.toContain("Adding to the cart needs JavaScript");
    const missing = await request.get("/en/product/no-such-coffee");
    expect(await missing.text()).not.toContain("Adding to the cart needs JavaScript");
  });
});

test.describe("[CHK-04] the cart re-checks the public catalog when it opens", () => {
  test("a size the admin deactivated is flagged, left out of the subtotal, and can be removed", async ({ page, request }) => {
    const p = sellable[5];
    await page.goto(`/en/product/${p.slug}`);
    await page.locator("label", { hasText: "100 g" }).click();
    await addButton(page).click();
    await expect(cartLink(page, 1)).toBeVisible();
    await page.locator("label", { hasText: "250 g" }).click();
    await addButton(page).click();
    await expect(cartLink(page, 2)).toBeVisible();

    await putVariant(request, v250(p).id, { is_active: false });
    try {
      await page.goto("/en/cart");
      const gone = rows(page).filter({ hasText: "250 g" });
      await expect(gone).toContainText("Unavailable");
      await expect(gone).toContainText("This size is no longer sold.");
      await expect(gone.getByRole("button", { name: "Increase quantity" })).toHaveCount(0);
      await expect(rows(page).filter({ hasText: "100 g" })).not.toContainText("Unavailable");
      const panel = page.getByRole("complementary");
      await expect(panel).toContainText("Rp 85,000");
      await expect(panel).not.toContainText("Rp 275,000");
      await expect(page.getByRole("status")).toContainText("not counted in the subtotal");
      await expect(panel.getByRole("button", { name: "Continue to checkout" })).toBeDisabled();
      await expect(panel).toContainText("Remove unavailable items to continue");
      await shot(page, "cart-unavailable-desktop");

      await page.getByRole("button", { name: "Remove unavailable items" }).click();
      await expect(rows(page)).toHaveCount(1);
      await expect(panel.getByRole("link", { name: "Continue to checkout" })).toBeVisible();
    } finally {
      await putVariant(request, v250(p).id, { is_active: true });
    }
  });

  test("a price change is adopted, announced once, and kept", async ({ page, request }) => {
    const p = sellable[0];
    await page.goto(`/en/product/${p.slug}`);
    await addButton(page).click();
    await expect(cartLink(page, 1)).toBeVisible();
    await putVariant(request, v100(p).id, { price_idr: 90000 });
    try {
      await page.goto("/en/cart");
      await expect(page.getByRole("status")).toContainText(`${p.name} 100 g went from Rp 85,000 to Rp 90,000`);
      await expect(page.getByRole("complementary")).toContainText("Rp 90,000");
      await page.reload();
      await expect(rows(page).first()).toContainText("Rp 90,000");
      await expect(page.getByText("Price updated")).toHaveCount(0);
    } finally {
      await putVariant(request, v100(p).id, { price_idr: 85000 });
    }
  });

  test("a coffee archived after it was added is flagged as no longer sold", async ({ page, request }) => {
    const p = sellable[3];
    await page.goto(`/en/product/${p.slug}`);
    await addButton(page).click();
    await expect(cartLink(page, 1)).toBeVisible();
    const headers = await csrf(request);
    const admin = await (await request.get(`/api/admin/products?q=${p.slug}`)).json();
    const full = admin.items.find((x: { slug: string }) => x.slug === p.slug);
    const { id, variants, ...rest } = full;
    void variants;
    const put = (archived: boolean) => request.put(`/api/admin/products/${id}`, { headers, data: { ...rest, is_archived: archived } });
    expect((await put(true)).status()).toBe(200);
    try {
      await page.goto("/en/cart");
      await expect(rows(page).first()).toContainText("This coffee is archived and no longer sold.");
      await expect(page.getByRole("complementary").getByRole("button", { name: "Continue to checkout" })).toBeDisabled();
    } finally {
      expect((await put(false)).status()).toBe(200);
    }
  });

  test("a coffee that is sold out cannot be added: the button is disabled and says why", async ({ page }) => {
    const p = soldOut[0];
    await page.goto(`/en/product/${p.slug}`);
    const btn = addButton(page);
    await expect(btn).toBeDisabled();
    await expect(page.getByText("Sold out, so it can't be added to the cart right now.")).toBeVisible();
    await expect(btn).toHaveAccessibleDescription(/Sold out/);
    await expect(page.getByRole("radio")).toHaveCount(0);
    await expect(cartLink(page, 0)).toBeVisible();
    await shot(page, "product-soldout-desktop");
  });
});

test.describe("[NFR-05] mobile 390px", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  async function audit(page: Page, label: string) {
    const over = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(over, `${label} overflows by ${over}px`).toBeLessThanOrEqual(0);
    const small = await page.evaluate(() =>
      [...document.querySelectorAll<HTMLElement>("a, button, label")]
        .filter((el) => el.getAttribute("href") !== "#konten" && el.getBoundingClientRect().width > 0)
        .map((el) => {
          const r = el.getBoundingClientRect();
          const iconOnly = !el.innerText.trim();
          return { html: el.outerHTML.slice(0, 90), h: Math.round(r.height), w: Math.round(r.width), bad: r.height < 44 || (iconOnly && r.width < 44) };
        })
        .filter((x) => x.bad),
    );
    expect(small, `${label} has targets under 44px`).toEqual([]);
  }

  test("product page and cart fit and every target is at least 44px", async ({ page }) => {
    const p = sellable[2];
    await page.goto(`/en/product/${p.slug}`);
    await expect(addButton(page)).toBeVisible();
    await audit(page, "product");
    await shot(page, "product-mobile");
    await addButton(page).click();
    await expect(page.getByRole("status")).toContainText("Added to cart");
    await audit(page, "product after add");
    await shot(page, "product-added-mobile");

    await page.getByRole("link", { name: "View cart" }).click();
    await expect(rows(page)).toHaveCount(1);
    await expect(page.getByRole("link", { name: "Continue to checkout" })).toBeVisible();
    await audit(page, "cart");
    await shot(page, "cart-mobile");

    await rows(page).first().getByRole("button", { name: /^Remove / }).click();
    await expect(page.getByRole("heading", { name: "Your cart is empty" })).toBeVisible();
    await audit(page, "empty cart");
    await shot(page, "cart-empty-mobile");
  });

  test("the header with the cart icon still fits at 320px", async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 });
    await page.goto(`/en/product/${sellable[2].slug}`);
    await addButton(page).click();
    await expect(cartLink(page, 1)).toBeVisible();
    const over = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(over).toBeLessThanOrEqual(0);
    const right = await cartLink(page, 1).evaluate((el) => el.getBoundingClientRect().right);
    expect(right).toBeLessThanOrEqual(320);
    const header = await page.locator("header").boundingBox();
    expect(header!.height, "header should stay on one row plus the nav row").toBeLessThan(110);
    await shot(page, "header-320");
  });
});
