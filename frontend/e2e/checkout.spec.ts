import { expect, test, type APIRequestContext, type Page, type Route } from "@playwright/test";
import { csrf, seedStocked, stubAreaPostal, type Product, type Variant } from "./seed";

// Runs against the real API in PROVIDER_MODE=fake. Real POST /api/orders calls are budgeted: the API allows 10 per IP per hour
// (CHK-08), so only the flows that need the real server use it; the rest mock the order response and say so.
test.describe.configure({ mode: "serial" });

const SHOTS = process.env.CHECKOUT_SHOTS;
const MOCK_TEXT = "SERVER TEXT MUST NOT SHOW";
let pool: Product[] = [];
const photos: Record<string, string> = {};

test.beforeAll(async ({ request }) => {
  pool = await seedStocked(request, "chk-e2e", 3, "Checkout E2E");
  expect(pool.every((p) => p.available)).toBe(true);
  for (const p of pool) photos[p.slug] = ((await (await request.get(`/api/products/${p.slug}`)).json()) as { image_paths: string[] }).image_paths[0];
});

const BASE_SETTINGS = {
  origin: { area_id: "FAKE-JKT-CILANDAK", address: "Jl. Kopi 1" },
  daily_order_cap: 20,
  store_open: true,
  announcement: "",
  whatsapp_number: "081234567890",
  flat_rate_fallback: { enabled: false, cost_idr: 0, label: "Tarif flat" },
  shipping_promise: {
    instant: { window_start: "08:00", window_end: "14:00", ship_days: [1, 2, 3, 4, 5, 6] },
    regular: { cutoff: "15:00", ship_days: [1, 2, 3, 4, 5, 6] },
  },
};

async function settings(request: APIRequestContext, patch: Record<string, unknown>) {
  const res = await request.put("/api/admin/settings", { headers: await csrf(request), data: patch });
  expect(res.status()).toBe(200);
}

test.beforeEach(async ({ request }) => {
  await settings(request, BASE_SETTINGS);
});

const variant = (p: Product, grams: number): Variant => p.variants.find((v) => v.weight_g === grams)!;
const line = (p: Product, grams: number, qty: number) => ({ variantId: variant(p, grams).id, productSlug: p.slug, name: p.name, weight_g: grams, unit_price_idr: variant(p, grams).price_idr, qty });
const withPhoto = (l: ReturnType<typeof line>) => ({ ...l, image: photos[l.productSlug] });

/** Seeds the cart once per browser session, so redirects after a cleared cart are not refilled. */
async function withCart(page: Page, lines: (ReturnType<typeof line> & { image?: string })[]) {
  await page.addInitScript((raw) => {
    if (!sessionStorage.getItem("e2e-cart")) {
      localStorage.setItem("roastery.cart", raw);
      sessionStorage.setItem("e2e-cart", "1");
    }
  }, JSON.stringify({ v: 1, items: lines }));
}

const T = {
  en: { prefix: "/en", name: "Name", phone: "WhatsApp number", email: "Email", address: "Full address", area: "District or postal code", verify: "I'm not a robot", submit: "Place order", choose: /^Choose Tebet/, note: "Note for the roaster (optional)", voucher: "Voucher code", apply: "Apply" },
  id: { prefix: "/id", name: "Nama", phone: "Nomor WhatsApp", email: "Email", address: "Alamat lengkap", area: "Kecamatan atau kode pos", verify: "Saya bukan robot", submit: "Buat Pesanan", choose: /^Pilih Tebet/, note: "Catatan untuk roaster (opsional)", voucher: "Kode voucher", apply: "Pakai" },
};
type Lang = keyof typeof T;

async function fillDetails(page: Page, lang: Lang = "en") {
  const t = T[lang];
  await page.getByLabel(t.name, { exact: true }).fill("Budi Santoso");
  await page.getByLabel(t.phone).fill("0812 3456 7890");
  await page.getByLabel(t.email).fill("budi@example.com");
  await page.getByLabel(t.address).fill("Jl. Tebet Raya No. 5, RT 3/RW 2");
}

async function pickArea(page: Page, lang: Lang = "en") {
  const t = T[lang];
  await page.getByLabel(t.area).fill("tebet");
  await page.getByRole("button", { name: t.choose }).first().click();
}

const radios = (page: Page) => page.getByRole("radio");
const firstOption = (page: Page) => page.locator("label").filter({ has: page.locator("input[type=radio]") }).first();
const verify = (page: Page, lang: Lang = "en") => page.getByRole("checkbox", { name: T[lang].verify });
const submit = (page: Page, lang: Lang = "en") => page.getByRole("button", { name: new RegExp(`^(${T[lang].submit}|Placing your order…|Membuat pesanan Anda…)$`) });
const errorBox = (page: Page) => page.locator('form [tabindex="-1"][role="alert"]');
const cartRaw = (page: Page) => page.evaluate(() => localStorage.getItem("roastery.cart"));

async function readyToOrder(page: Page, lang: Lang = "en") {
  await fillDetails(page, lang);
  await pickArea(page, lang);
  await expect(radios(page).first()).toBeVisible();
  await radios(page).first().check();
  await verify(page, lang).check();
}

async function shot(page: Page, name: string) {
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/${name}.png`, fullPage: true });
}

type Reply = { status: number; body: unknown; headers?: Record<string, string> };
/** Answers POST /api/orders with whatever `reply.current` holds; every request is recorded. */
async function mockOrders(page: Page, reply: { current: Reply }) {
  const seen: { key: string; body: Record<string, unknown> }[] = [];
  await page.route("**/api/orders", (route: Route) => {
    const req = route.request();
    if (req.method() !== "POST") return route.fallback();
    seen.push({ key: req.headers()["idempotency-key"], body: JSON.parse(req.postData() ?? "{}") });
    return route.fulfill({ status: reply.current.status, contentType: "application/json", headers: reply.current.headers, body: JSON.stringify(reply.current.body) });
  });
  return seen;
}

test.describe("[CHK-01] guest checkout against the real API", () => {
  test("[CHK-02][CHK-05][E-04] product page to a placed order: one request for a double click, cart cleared, redirect to the order page", async ({ page }) => {
    const p = pool[0];
    const posts: { key: string; body: string }[] = [];
    await page.route("**/api/orders", async (route) => {
      if (route.request().method() !== "POST") return route.fallback();
      posts.push({ key: route.request().headers()["idempotency-key"], body: route.request().postData() ?? "" });
      const res = await route.fetch();
      await new Promise((r) => setTimeout(r, 600));
      await route.fulfill({ response: res });
    });

    await page.goto(`/en/product/${p.slug}`);
    await page.getByRole("button", { name: "Add to cart" }).click();
    await page.getByRole("link", { name: "View cart" }).click();
    await page.getByRole("link", { name: "Continue to checkout" }).click();
    await expect(page).toHaveURL(/\/en\/checkout$/);
    await expect(page.getByRole("heading", { name: "Checkout", level: 1 })).toBeVisible();

    await fillDetails(page);
    await pickArea(page);
    await expect(page.getByLabel("Postal code"), "[CHK-13] the area supplies it, so the field is hidden").toHaveCount(0);
    await expect(radios(page).first()).toBeVisible();
    await radios(page).first().check();
    await expect(submit(page)).toBeDisabled();
    await expect(page.getByText("Verify you're not a robot to place the order.")).toBeVisible();
    await verify(page).check();
    await expect(submit(page)).toBeEnabled();

    await submit(page).dblclick();
    await expect(submit(page)).toBeDisabled();
    await expect(page.getByRole("button", { name: "Placing your order…" })).toBeVisible();
    await expect(page).toHaveURL(/\/en\/order\/[A-Za-z0-9_-]{20,}$/);
    await expect(page.getByRole("heading", { name: "Your order", level: 1 })).toBeVisible();

    expect(posts).toHaveLength(1);
    expect(posts[0].key).toMatch(/^[A-Za-z0-9_-]{16,128}$/);
    const body = JSON.parse(posts[0].body);
    expect(body.items).toEqual([{ variant_id: variant(p, 100).id, qty: 1 }]);
    expect(body.captcha_token).toBe("dev-ok");
    expect(body.customer).toEqual({ name: "Budi Santoso", phone: "081234567890", email: "budi@example.com" });
    expect(body.address.destination_area_id).toMatch(/^FAKE-/);
    expect(body.address.postal_code, "[CHK-13] hidden, but still sent").toBe("12810");
    expect(body.address).not.toHaveProperty("dest_lat");
    // `expected` is what the buyer saw, only compared by the server (CHK-15); nothing else may carry money.
    const { expected, ...rest } = body;
    expect(Object.keys(expected).sort()).toEqual(["discount_idr", "shipping_idr", "subtotal_idr"]);
    expect(JSON.stringify(rest)).not.toMatch(/price|cost|total|discount/);
    expect(await cartRaw(page)).toBeNull();
    const token = new URL(page.url()).pathname.split("/").pop()!;
    expect(await page.locator("body").innerText()).not.toContain(token);
  });

  test("[CHK-05] a lost response is retried with the same Idempotency-Key and the server replays the same order", async ({ page }) => {
    await withCart(page, [line(pool[1], 100, 1)]);
    const keys: string[] = [];
    let n = 0;
    await page.route("**/api/orders", async (route) => {
      if (route.request().method() !== "POST") return route.fallback();
      keys.push(route.request().headers()["idempotency-key"]);
      if (n++ === 0) {
        await route.fetch(); // the server creates the order, the browser never sees the answer
        return route.abort("connectionreset");
      }
      return route.fallback();
    });
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await submit(page).click();
    await expect(errorBox(page)).toContainText("can't tell if the order was placed");
    await expect(errorBox(page)).toBeFocused();
    expect(await cartRaw(page)).not.toBeNull();
    await expect(submit(page)).toBeEnabled();

    const replay = page.waitForResponse((r) => r.url().endsWith("/api/orders") && r.request().method() === "POST");
    await submit(page).click();
    expect((await replay).status()).toBe(200);
    await expect(page).toHaveURL(/\/en\/order\/[A-Za-z0-9_-]{20,}$/);
    expect(keys).toHaveLength(2);
    expect(keys[1]).toBe(keys[0]);
    expect(await cartRaw(page)).toBeNull();
  });

  test("[CHK-06] out_of_stock: the shortages are listed by name with what is left, and the cart is kept", async ({ page, request }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const [p] = await seedStocked(request, "chk-short", 1, "Checkout Short");
    await withCart(page, [line(p, 250, 6)]); // 1,500 g fits the 1,700 g on hand
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await expect(submit(page)).toBeEnabled();
    // The stock goes after the page checked it, so only the server can tell.
    const report = await (await request.get("/api/admin/inventory/report?include_empty=true")).json();
    const batch = (report.batches as { batch_id: string; product_name: string; on_hand_g: number }[]).find((b) => b.product_name === p.name)!;
    const adjusted = await request.post("/api/admin/stock/adjust", { headers: await csrf(request), data: { batch_id: batch.batch_id, grams: 500 - batch.on_hand_g, reason: "sold at the counter" } });
    expect(adjusted.ok(), await adjusted.text()).toBe(true);
    const answer = page.waitForResponse((r) => r.url().endsWith("/api/orders") && r.request().method() === "POST");
    await submit(page).click();
    expect((await answer).status()).toBe(409);
    const box = errorBox(page);
    await expect(box).toContainText("Some coffee ran out while you were checking out.");
    await expect(box.getByRole("listitem")).toHaveCount(1);
    await expect(box).toContainText(`${p.name}, 250 g: you asked for 6, 2 left.`);
    await expect(box.getByRole("link", { name: "Change your cart" })).toHaveAttribute("href", "/en/cart");
    await expect(box).toBeFocused();
    expect(await cartRaw(page)).toContain(variant(p, 250).id);
    await expect(page).toHaveURL(/\/en\/checkout$/);
    await expect(page.locator("body")).not.toContainText(MOCK_TEXT);
    await shot(page, "390-error-out-of-stock");
  });

  test("[CHK-02] the typed form and area survive a reload, not the captcha, and are forgotten once the order is placed", async ({ page }) => {
    await withCart(page, [line(pool[1], 100, 1)]);
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await page.reload();
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Budi Santoso");
    await expect(page.getByLabel("Full address")).toHaveValue("Jl. Tebet Raya No. 5, RT 3/RW 2");
    await expect(page.getByLabel("District or postal code"), "the area is still chosen").toHaveCount(0);
    await expect(page.getByLabel("Postal code"), "[CHK-13] still hidden after the reload").toHaveCount(0);
    await expect(verify(page)).not.toBeChecked();
    await radios(page).first().check();
    await verify(page).check();
    await submit(page).click();
    await expect(page).toHaveURL(/\/en\/order\//);
    expect(await page.evaluate(() => sessionStorage.getItem("roastery.checkout"))).toBeNull();
  });

  test("[CHK-09] store closed: banner and disabled submit when it is known; the server refusal also turns into the banner", async ({ page, request }) => {
    await withCart(page, [line(pool[1], 100, 1)]);
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await expect(submit(page)).toBeEnabled();
    await settings(request, { store_open: false, announcement: "Closed for the holidays" });
    await submit(page).click();
    await expect(errorBox(page)).toContainText("The store is closed right now, so the order can't be placed.");
    await expect(page.locator("#store-banner")).toContainText("Closed for the holidays");
    await expect(submit(page)).toBeDisabled();
    expect(await cartRaw(page)).not.toBeNull();

    await page.setViewportSize({ width: 1280, height: 900 });
    await page.reload();
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Budi Santoso");
    await expect(radios(page).first()).toBeVisible();
    await verify(page).check();
    await expect(submit(page)).toBeDisabled();
    await expect(page.getByText("Orders can't be placed until it opens again.")).toBeVisible();
    await shot(page, "1280-store-closed");
  });

  test("[CAP-03] daily quota full: known from the store info, and a server refusal says it too", async ({ page, request }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await withCart(page, [line(pool[1], 100, 1)]);
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await settings(request, { daily_order_cap: 1 });
    await submit(page).click();
    await expect(errorBox(page)).toContainText("Today's order quota is full. Please try again tomorrow.");
    await expect(page.locator("#store-banner")).toBeVisible();
    await expect(submit(page)).toBeDisabled();
    expect(await cartRaw(page)).not.toBeNull();
    await expect(page.locator("body")).not.toContainText(/\b\d+ of \d+\b/);
    await shot(page, "390-error-quota-full");
    await page.reload();
    await expect(page.locator("#store-banner")).toBeVisible();
  });

  test("[DSC-03] a code typed without a preview reaches the server, which refuses it with the specific reason", async ({ page }) => {
    await withCart(page, [line(pool[1], 100, 1)]);
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await page.getByLabel("Voucher code").fill("nope-code");
    await submit(page).click();
    const box = errorBox(page);
    await expect(box).toContainText("The voucher can't be used.");
    await expect(box).toContainText("This code doesn't exist.");
    expect(await cartRaw(page)).not.toBeNull();
  });

  test("[CHK-08] a rejected captcha token clears the verification and blocks submit until it is done again", async ({ page }) => {
    await withCart(page, [line(pool[1], 100, 1)]);
    await page.route("**/api/orders", async (route) => {
      if (route.request().method() !== "POST") return route.fallback();
      return route.continue({ postData: JSON.stringify({ ...JSON.parse(route.request().postData() ?? "{}"), captcha_token: "bad-token" }) });
    });
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await submit(page).click();
    await expect(errorBox(page)).toContainText("Verification failed. Verify again, then place the order.");
    await expect(verify(page)).not.toBeChecked();
    await expect(submit(page)).toBeDisabled();
    await expect(page.getByText("Verify you're not a robot to place the order.")).toBeVisible();
    await verify(page).check();
    await expect(submit(page)).toBeEnabled();
  });
});

const CASES: { code: string; status: number; extra?: Record<string, unknown>; en: string[]; id: string[] }[] = [
  { code: "validation", status: 400, en: ["Some details weren't accepted"], id: ["Sebagian data tidak diterima"] },
  { code: "captcha_failed", status: 403, en: ["Verification failed"], id: ["Verifikasi gagal"] },
  { code: "store_closed", status: 409, en: ["The store is closed right now, so the order can't be placed."], id: ["Toko sedang tutup, jadi pesanan belum bisa dibuat."] },
  { code: "daily_cap_full", status: 409, en: ["Today's order quota is full. Please try again tomorrow."], id: ["Kuota pesanan hari ini penuh. Silakan coba lagi besok."] },
  {
    code: "out_of_stock",
    status: 409,
    extra: { shortages: [{ product_id: "p", variant_id: "v", product_name: "Mock Coffee", weight_g: 250, requested_qty: 5, available_qty: 2 }] },
    en: ["Some coffee ran out", "Mock Coffee, 250 g: you asked for 5, 2 left."],
    id: ["Sebagian kopi habis", "Mock Coffee, 250 g: Anda minta 5, sisa 2."],
  },
  { code: "voucher_invalid", status: 422, extra: { voucher_reason: "expired" }, en: ["The voucher can't be used.", "This code has expired."], id: ["Voucher tidak bisa dipakai.", "Kode ini sudah kedaluwarsa."] },
  { code: "unique_code_exhausted", status: 503, en: ["We couldn't reserve a payment code"], id: ["Kode pembayaran belum bisa disiapkan"] },
  { code: "internal", status: 500, en: ["can't tell if the order was placed"], id: ["tidak bisa memastikan pesanan sudah dibuat"] },
  { code: "idempotency_conflict", status: 409, en: ["Your details changed after the first try"], id: ["Data Anda berubah setelah percobaan pertama"] },
  { code: "shipping_unavailable", status: 422, en: ["no longer available"], id: ["sudah tidak tersedia"] },
];

test.describe("[CHK-04] every documented order error becomes a message from its code (order response mocked)", () => {
  for (const lang of ["en", "id"] as const) {
    test(`${lang}: all codes, error summary focused, server text never shown, cart kept, one key reused until a conflict`, async ({ page }) => {
      if (lang === "id") await page.setViewportSize({ width: 390, height: 844 });
      await withCart(page, [line(pool[0], 100, 1)]);
      const reply = { current: { status: 500, body: {} } as Reply };
      const seen = await mockOrders(page, reply);
      await page.goto(`/${lang}/checkout`);
      await readyToOrder(page, lang);
      for (const c of CASES) {
        reply.current = { status: c.status, body: { code: c.code, message: MOCK_TEXT, ...c.extra } };
        if (!(await verify(page, lang).isChecked())) await verify(page, lang).check();
        if (c.code === "shipping_unavailable") await radios(page).nth(1).check();
        await submit(page, lang).click();
        const box = errorBox(page);
        for (const text of c[lang]) await expect(box, `${c.code} ${lang}`).toContainText(text);
        await expect(box).toBeFocused();
        await expect(page.locator("body")).not.toContainText(MOCK_TEXT);
        expect(await cartRaw(page)).not.toBeNull();
        if (lang === "id" && c.code === "out_of_stock") await shot(page, "390-id-error-out-of-stock");
        if (c.code === "shipping_unavailable") {
          await expect(radios(page).first(), "[CHK-12] the refused choice is dropped and the fresh list preselects the cheapest").toBeChecked();
          await expect(radios(page).nth(1)).not.toBeChecked();
        }
        if (!(await submit(page, lang).isEnabled())) await verify(page, lang).check();
      }
      expect(seen.map((s) => s.key)).toHaveLength(CASES.length);
      const conflictAt = CASES.findIndex((c) => c.code === "idempotency_conflict");
      const keys = seen.map((s) => s.key);
      expect(new Set(keys.slice(0, conflictAt + 1)).size).toBe(1);
      expect(keys[conflictAt + 1]).not.toBe(keys[conflictAt]);
      expect(keys[conflictAt + 1]).toMatch(/^[A-Za-z0-9_-]{16,128}$/);
    });
  }

  test("[CHK-08] rate_limited shows the wait, disables submit until it passes, then allows another try", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    const reply = { current: { status: 429, headers: { "Retry-After": "3" }, body: { code: "rate_limited", message: MOCK_TEXT } } as Reply };
    await mockOrders(page, reply);
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await submit(page).click();
    await expect(errorBox(page)).toContainText("Too many orders from this connection. Try again in 3 seconds.");
    await expect(submit(page)).toBeDisabled();
    await expect(page.getByText(/You can try again in \d+ seconds?\./)).toBeVisible();
    await expect(submit(page)).toBeEnabled({ timeout: 8000 });
    reply.current = { status: 429, body: { code: "rate_limited", message: MOCK_TEXT, retry_after_seconds: 3600 } };
    await submit(page).click();
    await expect(errorBox(page)).toContainText("Try again in 60 minutes.");
    await expect(submit(page)).toBeDisabled();
  });

  test("[CHK-05] a 201 from the server (mocked) clears the cart and redirects; a 4xx before it never does", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    const reply = { current: { status: 409, body: { code: "store_closed", message: MOCK_TEXT } } as Reply };
    await mockOrders(page, reply);
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await submit(page).click();
    await expect(errorBox(page)).toBeVisible();
    expect(await cartRaw(page)).not.toBeNull();
    reply.current = {
      status: 201,
      body: { tracking_token: "t".repeat(43), order_number: "RST-261222-ABCD", status: "AWAITING_PAYMENT", subtotal_idr: 85000, discount_idr: 0, shipping_cost_idr: 10000, unique_code: 123, transfer_amount_idr: 95123, bank_accounts: [], expires_at: "2026-12-23T10:00:00Z", est_ship_date: "2026-12-23" },
    };
    await submit(page).click();
    await expect(page).toHaveURL(new RegExp(`/en/order/${"t".repeat(43)}$`));
    expect(await cartRaw(page)).toBeNull();
  });
});

test.describe("[DSC-07] voucher preview (reasons and a valid code are mocked; the unknown-code case hits the real API)", () => {
  const REASONS: Record<string, string> = {
    not_found: "This code doesn't exist.",
    inactive: "This code is not active.",
    not_started: "This code isn't valid yet.",
    expired: "This code has expired.",
    min_spend: "Your cart is below the minimum spend for this code.",
    quota_exhausted: "This code has been fully used.",
    per_buyer_limit: "You've already used this code the maximum number of times.",
  };

  test("[DSC-03] each of the seven reasons is shown for an invalid code, and no discount row appears", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await withCart(page, [line(pool[0], 100, 1)]);
    let reason = "not_found";
    await page.route("**/api/vouchers/validate", (route) => route.fulfill({ json: { valid: false, reason, discount_idr: 0 } }));
    await page.goto("/en/checkout");
    for (const [r, text] of Object.entries(REASONS)) {
      reason = r;
      await page.getByLabel("Voucher code").fill(`CODE-${r}`);
      await page.getByRole("button", { name: "Apply" }).click();
      await expect(page.locator("#voucher-status")).toContainText(text);
      await expect(page.getByText("Discount", { exact: true })).toHaveCount(0);
      if (r === "min_spend") await shot(page, "390-voucher-invalid");
    }
  });

  test("a valid code adds a discount row from the API and lowers the total; removing it puts both back", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await withCart(page, [line(pool[0], 100, 2)]);
    const bodies: Record<string, unknown>[] = [];
    await page.route("**/api/vouchers/validate", (route) => {
      bodies.push(JSON.parse(route.request().postData() ?? "{}"));
      return route.fulfill({ json: { valid: true, discount_idr: 17000 } });
    });
    await page.goto("/en/checkout");
    const summary = page.getByRole("complementary");
    await expect(summary).toContainText("Rp 170,000");
    await page.getByLabel("Voucher code").fill("HELLO10");
    await page.getByLabel("Voucher code").press("Enter");
    await expect(summary).toContainText("Code HELLO10 applied.");
    await expect(summary.getByText("Discount", { exact: true })).toBeVisible();
    await expect(summary).toContainText("−Rp 17,000");
    await expect(summary.locator("div", { has: page.getByText("Total", { exact: true }) }).last()).toContainText("Rp 153,000");
    expect(bodies[0]).toMatchObject({ code: "HELLO10", items: [{ qty: 2 }] });
    expect(bodies[0]).not.toHaveProperty("email");
    await shot(page, "390-voucher-valid");
    await page.getByRole("button", { name: "Remove code" }).click();
    await expect(summary.getByText("Discount", { exact: true })).toHaveCount(0);
    await expect(page.getByLabel("Voucher code")).toHaveValue("");
  });

  test("with the real endpoint an unknown code is reported as not found and adds no discount", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/en/checkout");
    await page.getByLabel("Voucher code").fill("NO-SUCH-CODE");
    await page.getByRole("button", { name: "Apply" }).click();
    await expect(page.locator("#voucher-status")).toContainText("This code doesn't exist.");
    await expect(page.locator("#voucher-status")).not.toContainText("Can't check the code right now.");
    await expect(page.getByRole("complementary").getByText("Discount", { exact: true })).toHaveCount(0);
  });
});

test.describe("[SHP-06] shipping options", () => {
  test("[SHP-11][SHP-13][SHP-16] every option carries courier, class, cost, etd, the API ship date and the class promise; the packaging note is visible", async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 });
    await withCart(page, [line(pool[0], 250, 2)]);
    await page.goto("/en/checkout");
    await expect(page.getByText(/already includes 100 g of packaging/)).toBeVisible();
    await expect(page.getByText("Choose your area first to see shipping options.")).toBeVisible();
    const rates = page.waitForResponse((r) => r.url().includes("/api/shipping/rates"));
    await pickArea(page);
    const data = (await (await rates).json()) as { rates: { courier: string; service: string; class: string; cost_idr: number; est_ship_date: string }[] };
    expect(data.rates.length).toBeGreaterThan(0);
    await expect(page.getByRole("group", { name: "Choose a courier" })).toBeVisible();
    await expect(radios(page)).toHaveCount(data.rates.length);
    const first = data.rates[0];
    const option = firstOption(page);
    await expect(option).toContainText(`${first.courier} ${first.service}`);
    await expect(option).toContainText(`Rp ${first.cost_idr.toLocaleString("en-US")}`);
    await expect(option).toContainText("Regular");
    await expect(option).toContainText("Arrives in");
    const date = new Date(`${first.est_ship_date}T00:00:00Z`).toLocaleDateString("en-US", { weekday: "long", day: "numeric", month: "short", year: "numeric", timeZone: "UTC" });
    await expect(option).toContainText(`Ships ${date}`);
    await expect(option).toContainText("Regular couriers ship Mon–Sat. Paid by 15:00: ships that day; later: the next ship day.");
    await expect(option.locator(".font-mono")).toContainText("Rp");
    await radios(page).first().check();
    await expect(page.getByRole("complementary")).toContainText(`Rp ${first.cost_idr.toLocaleString("en-US")}`);
    await shot(page, "320-shipping-options");
  });

  test("[SHP-16] the ship date shown is the one the API sent, never a client calculation", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.route("**/api/shipping/rates", (route) =>
      route.fulfill({ json: { total_weight_g: 200, need_manual_confirmation: false, rates: [{ courier: "Mock", service: "Slow", class: "REGULAR", cost_idr: 12000, etd_text: "9 days", est_ship_date: "2031-02-03", is_fallback: false }] } }),
    );
    await page.goto("/en/checkout");
    await pickArea(page);
    await expect(page.getByRole("radio")).toHaveCount(1);
    await expect(firstOption(page)).toContainText("Ships Monday, Feb 3, 2031");
  });

  test("[SHP-10] an INSTANT option appears only after a pin, its window text is shown, and coordinates are sent only for it", async ({ page, context }) => {
    await context.grantPermissions(["geolocation"]);
    await context.setGeolocation({ latitude: -6.3, longitude: 106.81 });
    await withCart(page, [line(pool[0], 100, 1)]);
    const reply = { current: { status: 409, body: { code: "store_closed", message: MOCK_TEXT } } as Reply };
    const seen = await mockOrders(page, reply);
    await page.goto("/en/checkout");
    await fillDetails(page);
    await pickArea(page);
    await expect(radios(page).first()).toBeVisible();
    await expect(page.locator("label", { hasText: "Instant" })).toHaveCount(0);
    await page.getByRole("button", { name: "Use my location" }).click();
    await expect(page.getByText("Location pinned")).toBeVisible();
    const instant = page.locator("label", { hasText: "Instant" }).first();
    await expect(instant).toBeVisible();
    await expect(instant).toContainText("Instant couriers ship Mon–Sat, 08:00–14:00.");
    await expect(page.locator("body")).not.toContainText(/-6\.3|106\.81/);
    await verify(page).check();

    await radios(page).first().check();
    await submit(page).click();
    await expect(errorBox(page)).toBeVisible();
    expect(seen[0].body.shipping).toMatchObject({ class: "REGULAR" });
    expect(seen[0].body.address).not.toHaveProperty("dest_lat");

    await instant.locator("input").check();
    await submit(page).click();
    await expect.poll(() => seen.length).toBe(2);
    expect(seen[1].body.shipping).toMatchObject({ class: "INSTANT" });
    expect(seen[1].body.address).toMatchObject({ dest_lat: -6.3, dest_lng: 106.81 });

    await page.getByRole("button", { name: "Remove pin" }).click();
    await expect(page.locator("label", { hasText: "Instant" })).toHaveCount(0);
    const chosen = page.locator("input[type=radio]:checked");
    await expect(chosen, "[CHK-12] the instant choice is gone, so the cheapest regular option is preselected instead").toHaveCount(1);
    await expect(page.locator("label", { has: chosen })).toContainText("Regular");
  });

  test("[SHP-06] a backup rate carries its label from the settings; with no rate at all, submit is off and WhatsApp is offered", async ({ page, request }) => {
    await settings(request, { origin: { area_id: "NO-SUCH-ORIGIN", address: "Jl. Kopi 1" }, flat_rate_fallback: { enabled: true, cost_idr: 20000, label: "Flat cadangan" } });
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/en/checkout");
    await fillDetails(page);
    await pickArea(page);
    await expect(radios(page)).toHaveCount(1);
    const option = firstOption(page);
    await expect(option).toContainText("Flat cadangan");
    await expect(option).toContainText("Backup rate");
    await expect(option).toContainText("Rp 20,000");

    await settings(request, { flat_rate_fallback: { enabled: false, cost_idr: 0, label: "Tarif flat" } });
    await page.reload();
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Budi Santoso");
    await expect(page.getByText("We can't quote shipping automatically")).toBeVisible();
    await expect(radios(page)).toHaveCount(0);
    const wa = page.getByRole("link", { name: "Ask on WhatsApp" });
    await expect(wa).toHaveAttribute("href", /^https:\/\/wa\.me\/6281234567890\?text=/);
    await verify(page).check();
    await expect(submit(page)).toBeDisabled();
    await expect(page.getByText("Shipping needs manual confirmation, so the order can't be placed here.")).toBeVisible();
  });

  test("a failed or rate-limited rates call says so and can be retried", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    let mode: "fail" | "limit" | "ok" = "fail";
    await page.route("**/api/shipping/rates", (route) =>
      mode === "ok" ? route.fallback() : route.fulfill({ status: mode === "fail" ? 503 : 429, json: { code: mode === "fail" ? "shipping_unavailable" : "rate_limited", message: MOCK_TEXT } }),
    );
    await page.goto("/en/checkout");
    await pickArea(page);
    await expect(page.getByText("Couldn't load shipping options. Try again.")).toBeVisible();
    mode = "limit";
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(page.getByText("Too many requests. Wait a moment and try again.")).toBeVisible();
    mode = "ok";
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(radios(page).first()).toBeVisible();
    await expect(page.locator("body")).not.toContainText(MOCK_TEXT);
  });
});

test.describe("[SHP-02] area search", () => {
  test("needs three characters, lists name, city, province and postal code, and says so when nothing matches", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await withCart(page, [line(pool[0], 100, 1)]);
    const calls: string[] = [];
    page.on("request", (r) => r.url().includes("/api/shipping/areas") && calls.push(r.url()));
    await page.goto("/en/checkout");
    await expect(page.getByText("Type at least 3 letters or digits to search.")).toBeVisible();
    await page.getByLabel("District or postal code").fill("te");
    await page.waitForTimeout(600);
    expect(calls).toHaveLength(0);
    await page.getByLabel("District or postal code").fill("tebet");
    const row = page.getByRole("button", { name: /^Choose Tebet/ }).first();
    await expect(row).toBeVisible();
    await expect(row).toContainText("Jakarta Selatan");
    await expect(row).toContainText("DKI Jakarta");
    await expect(row).toContainText("12810");
    await expect(page.locator("#area-status")).toContainText(/\d+ areas? found/);
    await shot(page, "390-area-results");
    await page.getByLabel("District or postal code").fill("zzzzzz");
    await expect(page.getByText("No area matches. Check the spelling or try the postal code.")).toBeVisible();
    await expect(page.getByRole("button", { name: /^Choose / })).toHaveCount(0);
    await shot(page, "390-area-empty");
  });

  test("at most 20 results are listed even if the API sent more", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    const items = Array.from({ length: 25 }, (_, i) => ({ id: `X-${i}`, name: `Area ${i}`, city: "Kota", province: "Provinsi", postal_code: "10000" }));
    await page.route("**/api/shipping/areas*", (route) => route.fulfill({ json: { items } }));
    await page.goto("/en/checkout");
    await page.getByLabel("District or postal code").fill("area");
    await expect(page.getByRole("button", { name: /^Choose Area/ })).toHaveCount(20);
    await expect(page.locator("#area-status")).toContainText("20 areas found");
  });

  test("a failed search is explained, not shown as an empty list", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.route("**/api/shipping/areas*", (route) => route.fulfill({ status: 503, json: { code: "shipping_unavailable", message: MOCK_TEXT } }));
    await page.goto("/en/checkout");
    await page.getByLabel("District or postal code").fill("tebet");
    await expect(page.getByText("Area search isn't available right now.")).toBeVisible();
    await expect(page.getByText("No area matches")).toHaveCount(0);
  });
});

const mockRate = (courier: string, cls: "REGULAR" | "INSTANT", cost: number) => ({ courier, service: "Svc", class: cls, cost_idr: cost, etd_text: "2 days", est_ship_date: "2031-02-03", is_fallback: false });
type MockRate = ReturnType<typeof mockRate>;
const FAKE_AREAS = [
  { id: "FAKE-JKT-TEBET", name: "Tebet, Jakarta Selatan, DKI Jakarta. 12810", city: "Jakarta Selatan", province: "DKI Jakarta", postal_code: "12810" },
  { id: "FAKE-BDG-COBLONG", name: "Coblong, Bandung, Jawa Barat. 40132", city: "Bandung", province: "Jawa Barat", postal_code: "40132" },
];
/** Answers the rates call with whatever `list.current` holds at that moment. Areas are mocked too: the real search allows 30 a minute. */
async function mockRates(page: Page, list: { current: MockRate[] }) {
  await page.route("**/api/shipping/areas*", (route) => {
    const q = (new URL(route.request().url()).searchParams.get("q") ?? "").toLowerCase();
    return route.fulfill({ json: { items: FAKE_AREAS.filter((a) => a.name.toLowerCase().includes(q)) } });
  });
  await page.route("**/api/shipping/rates", (route) => route.fulfill({ json: { total_weight_g: 200, need_manual_confirmation: false, rates: list.current } }));
}
const chosen = (page: Page) => page.locator("label", { has: page.locator("input[type=radio]:checked") });
const summaryOf = (page: Page) => page.getByRole("complementary");

test.describe("[CHK-10] how to pay is explained before ordering", () => {
  const note = (page: Page) => summaryOf(page).locator("dl + p");

  test("en: manual bank transfer and a unique code (usually Rp 101-999) are explained right under the total, and the old vague line is gone", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/en/checkout");
    await expect(note(page)).toContainText("Payment is by manual bank transfer.");
    await expect(note(page)).toContainText("When you place the order, a unique code (usually Rp 101-999) is added to the total");
    await expect(summaryOf(page)).not.toContainText("final amount");
    const total = await summaryOf(page).locator("dl > div").last().boundingBox();
    const text = await note(page).boundingBox();
    expect(text!.y - (total!.y + total!.height), "the note sits right under the Total row").toBeLessThan(40);
    expect(text!.y).toBeGreaterThan(total!.y);
    await expect(summaryOf(page)).not.toContainText(/account number|bank account/i);
  });

  test("id: the same explanation in Indonesian", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/id/checkout");
    await expect(note(page)).toContainText("Pembayaran lewat transfer bank manual.");
    await expect(note(page)).toContainText("Saat pesanan dibuat, kode unik (biasanya Rp 101-999) ditambahkan ke total");
    await expect(summaryOf(page)).not.toContainText("Nominal akhir");
  });

  test("the range comes from the shop settings, not from the page, and the fallback range never shows", async ({ page, request }) => {
    const defaults = { min: 101, max: 999, extended_min: 1001, extended_max: 1999 };
    await settings(request, { unique_code_range: { min: 201, max: 899, extended_min: 1201, extended_max: 1899 } });
    try {
      await withCart(page, [line(pool[0], 100, 1)]);
      await page.goto("/en/checkout");
      await expect(note(page)).toContainText("a unique code (usually Rp 201-899) is added");
      await expect(note(page)).not.toContainText(/101|999|1,?201|1,?899/);
    } finally {
      await settings(request, { unique_code_range: defaults });
    }
  });

  test("without store data the sentence stays but carries no numbers", async ({ page }) => {
    await page.route("**/api/store", (route) => route.fulfill({ status: 503, json: { code: "internal", message: MOCK_TEXT } }));
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/en/checkout");
    await expect(note(page)).toContainText("a unique code is added to the total");
    await expect(note(page)).not.toContainText(/\d|Rp|\(/);
  });
});

test.describe("[CHK-11] a small photo for every line of the summary", () => {
  test("a line with a saved photo shows it; a line from an older cart gets a placeholder; both keep name and price", async ({ page }) => {
    await withCart(page, [withPhoto(line(pool[0], 100, 1)), line(pool[1], 250, 2)]);
    await page.goto("/en/checkout");
    const rows = summaryOf(page).getByRole("listitem");
    await expect(rows).toHaveCount(2);
    const photo = rows.nth(0).locator("img");
    await expect(photo).toHaveCount(1);
    await expect(photo, "the name is already beside it, so the photo is decorative").toHaveAttribute("alt", "");
    expect(decodeURIComponent((await photo.getAttribute("src"))!)).toContain(photos[pool[0].slug]);
    await expect.poll(() => photo.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0);
    await expect(rows.nth(1).locator("img")).toHaveCount(0);
    for (const row of [rows.nth(0), rows.nth(1)]) {
      const box = (await row.locator(".aspect-square").boundingBox())!;
      expect(box.width).toBeGreaterThanOrEqual(40);
      expect(box.width).toBeLessThanOrEqual(64);
      expect(Math.abs(box.width - box.height)).toBeLessThan(1);
    }
    await expect(rows.nth(0)).toContainText("Checkout E2E 01, 100 g × 1");
    await expect(rows.nth(0)).toContainText("Rp 85,000");
    await expect(rows.nth(1)).toContainText("Checkout E2E 02, 250 g × 2");
    await expect(rows.nth(1)).toContainText("Rp 380,000");
  });
});

test.describe("[CHK-12] the cheapest regular courier is preselected", () => {
  test("real API: picking the area selects the cheapest regular option without a click, the totals follow, and the order goes out with it", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    const reply = { current: { status: 409, body: { code: "store_closed", message: MOCK_TEXT } } as Reply };
    const seen = await mockOrders(page, reply);
    await page.goto("/en/checkout");
    await fillDetails(page);
    const rates = page.waitForResponse((r) => r.url().includes("/api/shipping/rates"));
    await pickArea(page);
    const data = (await (await rates).json()) as { rates: { courier: string; service: string; class: string; cost_idr: number }[] };
    expect(data.rates.length).toBeGreaterThan(1);
    const cheapest = data.rates.filter((r) => r.class === "REGULAR").reduce((a, r) => (r.cost_idr < a.cost_idr ? r : a));
    await expect(page.locator("input[type=radio]:checked")).toHaveCount(1);
    await expect(chosen(page)).toContainText(`${cheapest.courier} ${cheapest.service}`);
    await expect(summaryOf(page)).toContainText(`Rp ${cheapest.cost_idr.toLocaleString("en-US")}`);
    const total = (variant(pool[0], 100).price_idr + cheapest.cost_idr).toLocaleString("en-US");
    await expect(summaryOf(page).locator("div", { has: page.getByText("Total", { exact: true }) }).last()).toContainText(`Rp ${total}`);
    await verify(page).check();
    await submit(page).click();
    await expect.poll(() => seen.length).toBe(1);
    expect(seen[0].body.shipping).toEqual({ courier: cheapest.courier, service: cheapest.service, class: "REGULAR" });
  });

  test("a cheaper instant option or an unsorted list does not change it; with no regular option the cheapest of all is chosen", async ({ page }) => {
    const list = { current: [mockRate("Pricey", "REGULAR", 30000), mockRate("Bike", "INSTANT", 9000), mockRate("Cheap", "REGULAR", 12000), mockRate("Mid", "REGULAR", 20000)] };
    await mockRates(page, list);
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/en/checkout");
    await pickArea(page);
    await expect(chosen(page)).toContainText("Cheap Svc");
    await expect(chosen(page)).toContainText("Regular");
    await expect(summaryOf(page)).toContainText("Rp 12,000");

    list.current = [mockRate("Car", "INSTANT", 40000), mockRate("Bike", "INSTANT", 25000)];
    await page.getByRole("button", { name: "Change area" }).click();
    await pickArea(page);
    await expect(chosen(page)).toContainText("Bike Svc");
    await expect(summaryOf(page)).toContainText("Rp 25,000");
  });

  test("[SHP-10] a pin belongs to the area it was set for: after the area changes it is neither kept nor sent", async ({ page, context }) => {
    await context.grantPermissions(["geolocation"]);
    await context.setGeolocation({ latitude: -6.3, longitude: 106.81 });
    const list = { current: [mockRate("Bike", "INSTANT", 9000), mockRate("A", "REGULAR", 10000)] };
    await mockRates(page, list);
    const sent: { destination_area_id?: string; dest_lat?: number }[] = [];
    page.on("request", (r) => {
      if (r.url().includes("/api/shipping/rates")) sent.push(r.postDataJSON());
    });
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/en/checkout");
    await pickArea(page);
    await page.getByRole("button", { name: "Use my location" }).click();
    await expect.poll(() => sent.at(-1)?.dest_lat).toBe(-6.3);
    const first = sent[0].destination_area_id;

    await page.getByRole("button", { name: "Change area" }).click();
    await page.getByLabel("District or postal code").fill("coblong");
    await page.getByRole("button", { name: /^Choose Coblong/ }).first().click();
    await expect.poll(() => sent.at(-1)?.destination_area_id).not.toBe(first);
    expect(sent.at(-1)).not.toHaveProperty("dest_lat");
    await expect(page.getByRole("button", { name: "Use my location" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Remove pin" })).toHaveCount(0);
  });

  test("the buyer's own choice is kept while it is still offered (pin, area change); once it is gone the cheapest regular is picked again, and an automatic pick keeps following the cheapest", async ({ page, context }) => {
    await context.grantPermissions(["geolocation"]);
    await context.setGeolocation({ latitude: -6.3, longitude: 106.81 });
    const a = mockRate("A", "REGULAR", 10000);
    const b = mockRate("B", "REGULAR", 20000);
    const list = { current: [a, b] };
    await mockRates(page, list);
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/en/checkout");
    await pickArea(page);
    await expect(chosen(page)).toContainText("A Svc");

    await page.locator("label", { hasText: "B Svc" }).locator("input").check();
    await expect(summaryOf(page)).toContainText("Rp 20,000");
    list.current = [a, b, mockRate("C", "INSTANT", 5000)];
    await page.getByRole("button", { name: "Use my location" }).click();
    await expect(page.locator("label", { hasText: "C Svc" })).toBeVisible();
    await expect(chosen(page), "a cheaper instant option appearing does not move the buyer's choice").toContainText("B Svc");

    await page.getByRole("button", { name: "Change area" }).click();
    await page.getByLabel("District or postal code").fill("coblong");
    await page.getByRole("button", { name: /^Choose Coblong/ }).first().click();
    await expect(chosen(page), "a new area keeps the choice when the same option exists there").toContainText("B Svc");
    await expect(summaryOf(page)).toContainText("Rp 20,000");

    const d = mockRate("D", "REGULAR", 15000);
    // A pin far from the area is not used, so go back to Jakarta, where the buyer's location is valid.
    await page.getByRole("button", { name: "Change area" }).click();
    const moved = page.waitForResponse("**/api/shipping/rates");
    await pickArea(page);
    await moved;
    await expect(chosen(page), "still offered in the area, so still chosen").toContainText("B Svc");
    list.current = [a, d];
    await page.getByRole("button", { name: "Use my location" }).click();
    await expect(page.locator("label", { hasText: "B Svc" })).toHaveCount(0);
    await expect(chosen(page), "the choice is gone, so the cheapest regular option is picked").toContainText("A Svc");
    await expect(summaryOf(page)).toContainText("Rp 10,000");

    list.current = [mockRate("Z", "REGULAR", 5000), a, d];
    await page.getByRole("button", { name: "Remove pin" }).click();
    await expect(chosen(page), "nothing was chosen by the buyer, so the pick follows the cheapest").toContainText("Z Svc");
    await expect(summaryOf(page)).toContainText("Rp 5,000");
  });
});

test.describe("[CHK-13] the postal code field", () => {
  const postal = (page: Page) => page.getByLabel("Postal code", { exact: true });
  const reply = () => ({ current: { status: 409, body: { code: "store_closed", message: MOCK_TEXT } } as Reply });
  async function changeArea(page: Page) {
    await page.getByRole("button", { name: "Change area" }).click();
    await pickArea(page);
  }

  test("hidden before an area is chosen and while the area gives a 5-digit code; that code is still sent", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    const seen = await mockOrders(page, reply());
    await page.goto("/en/checkout");
    await expect(postal(page)).toHaveCount(0);
    await readyToOrder(page);
    await expect(postal(page)).toHaveCount(0);
    await submit(page).click();
    await expect.poll(() => seen.length).toBe(1);
    expect(seen[0].body.address).toMatchObject({ postal_code: "12810" });
  });

  test("shown and empty when the area has no code; it is checked, listed in the error summary with a working link, digits only, and sent", async ({ page }) => {
    await stubAreaPostal(page, { current: null });
    await withCart(page, [line(pool[0], 100, 1)]);
    const seen = await mockOrders(page, reply());
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await expect(postal(page)).toBeVisible();
    await expect(postal(page)).toHaveValue("");
    await submit(page).click();
    await expect(errorBox(page)).toBeFocused();
    const link = errorBox(page).getByRole("link", { name: "Postal code: enter the 5-digit code." });
    await expect(link).toHaveCount(1);
    await link.click();
    await expect(postal(page)).toBeFocused();
    expect(seen).toHaveLength(0);
    await postal(page).pressSequentially("1a0-1b10");
    await expect(postal(page)).toHaveValue("10110");
    await expect(page.locator("#postal-err")).toHaveCount(0);
    await submit(page).click();
    await expect.poll(() => seen.length).toBe(1);
    expect(seen[0].body.address).toMatchObject({ postal_code: "10110" });
  });

  test("an area whose code is not 5 digits counts as having none", async ({ page }) => {
    await stubAreaPostal(page, { current: "1281" });
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/en/checkout");
    await pickArea(page);
    await expect(postal(page)).toBeVisible();
    await expect(postal(page)).toHaveValue("");
  });

  test("changing the area swaps the code: an area with one hides the field and sends its code, one without starts empty again, and a stale error goes away", async ({ page }) => {
    const code = { current: null as string | null };
    await stubAreaPostal(page, code);
    await withCart(page, [line(pool[0], 100, 1)]);
    const seen = await mockOrders(page, reply());
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await submit(page).click();
    await expect(errorBox(page).getByRole("link", { name: /^Postal code/ })).toHaveCount(1);

    code.current = "12810";
    await changeArea(page);
    await expect(postal(page)).toHaveCount(0);
    await expect(errorBox(page), "the error for the hidden field is gone").toHaveCount(0);
    await expect(radios(page).first()).toBeVisible();
    await submit(page).click();
    await expect.poll(() => seen.length).toBe(1);
    expect(seen[0].body.address).toMatchObject({ postal_code: "12810" });

    code.current = null;
    await changeArea(page);
    await expect(postal(page)).toBeVisible();
    await expect(postal(page), "the earlier area's code is not carried over").toHaveValue("");
  });

  test("after a reload the field is back with what was typed when the area has no code", async ({ page }) => {
    await stubAreaPostal(page, { current: null });
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await postal(page).fill("10110");
    await page.reload();
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Budi Santoso");
    await expect(postal(page)).toHaveValue("10110");
  });
});

test.describe("[CHK-02] form validation", () => {
  test("an empty form sends nothing, lists every problem in page order with links, focuses the summary and marks the fields", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    let posts = 0;
    page.on("request", (r) => r.method() === "POST" && r.url().endsWith("/api/orders") && posts++);
    await page.goto("/en/checkout");
    await verify(page).check();
    await submit(page).click();
    const box = errorBox(page);
    await expect(box).toBeFocused();
    await expect(box).toContainText("Please fix the following");
    const links = box.getByRole("link");
    await expect(links).toHaveText([
      "Name: enter your name.",
      "WhatsApp number: enter your number.",
      "Email: enter your email address.",
      "Area: search and choose your district.",
      "Full address: enter your address.",
    ]);
    await expect(page.locator("#postal"), "[CHK-13] no area yet, so no postal field and no postal error").toHaveCount(0);
    await expect(page.getByLabel("Name", { exact: true })).toHaveAttribute("aria-invalid", "true");
    await expect(page.locator("#name-err")).toHaveText("Name: enter your name.");
    await links.nth(1).click();
    await expect(page.getByLabel("WhatsApp number")).toBeFocused();
    expect(posts).toBe(0);
    expect(await cartRaw(page)).not.toBeNull();
    await page.getByLabel("Name", { exact: true }).fill("B");
    await expect(page.locator("#name-err")).toHaveCount(0);
  });

  test("bad phone, email, postal code, short address and a 501-character note each name their field", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 1)]);
    await stubAreaPostal(page, { current: null });
    await page.goto("/en/checkout");
    await pickArea(page);
    await expect(radios(page).first()).toBeVisible();
    await radios(page).first().check();
    await verify(page).check();
    await page.getByLabel("Name", { exact: true }).fill("Budi");
    await page.getByLabel("WhatsApp number").fill("12345");
    await page.getByLabel("Email").fill("not-an-email");
    await page.getByLabel("Full address").fill("short");
    await page.getByLabel("Postal code").fill("12a45");
    await page.getByLabel("Note for the roaster (optional)").fill("n".repeat(501));
    await submit(page).click();
    await expect(page.locator("#phone-err")).toHaveText("WhatsApp number: use 08xx or +62, for example 0812 3456 7890.");
    await expect(page.locator("#email-err")).toHaveText("Email: enter a valid address, for example name@example.com.");
    await expect(page.locator("#address-err")).toHaveText("Full address: use between 10 and 500 characters.");
    await expect(page.locator("#postal-err")).toHaveText("Postal code: use exactly 5 digits.");
    await expect(page.getByLabel("Note for the roaster (optional)"), "the note stops at 500").toHaveValue("n".repeat(500));
    await expect(page.locator("#name-err")).toHaveCount(0);
    await expect(page.getByLabel("WhatsApp number")).toHaveAttribute("type", "tel");
    await expect(page.getByText("08xx or +62", { exact: true })).toBeVisible();
  });
});

test.describe("[CHK-01] layout, labels and states", () => {
  async function audit(page: Page, label: string) {
    const over = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(over, `${label} overflows by ${over}px`).toBeLessThanOrEqual(0);
    const small = await page.evaluate(() =>
      [...document.querySelectorAll<HTMLElement>("a, button, label:not([for]), input:not([type=radio]):not([type=checkbox]), textarea")]
        .filter((el) => el.getAttribute("href") !== "#konten" && el.getBoundingClientRect().width > 0)
        .map((el) => ({ html: el.outerHTML.slice(0, 80), h: Math.round(el.getBoundingClientRect().height) }))
        .filter((x) => x.h < 44),
    );
    expect(small, `${label} has targets under 44px`).toEqual([]);
    const unlabeled = await page.evaluate(() => [...document.querySelectorAll<HTMLInputElement>("main form input:not([type=hidden]), main form textarea")].filter((el) => (el.labels?.length ?? 0) === 0).map((el) => el.outerHTML.slice(0, 80)));
    expect(unlabeled, `${label} has unlabeled fields`).toEqual([]);
  }

  test("1280: two columns inside max-w-5xl, the summary sticky on the right, numbered mono sections without icons, mono prices", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await withCart(page, [line(pool[0], 100, 1), line(pool[1], 250, 2)]);
    await page.goto("/en/checkout");
    await fillDetails(page);
    await pickArea(page);
    await expect(radios(page).first()).toBeVisible();
    await radios(page).first().check();
    const form = await page.locator("main form").boundingBox();
    const aside = await page.getByRole("complementary").boundingBox();
    const main = await page.locator("main").boundingBox();
    expect(main!.width).toBeLessThanOrEqual(1024);
    expect(aside!.x).toBeGreaterThan(form!.x + 600);
    expect(Math.round(aside!.width)).toBe(320);
    await expect(page.getByRole("complementary")).toHaveCSS("position", "sticky");
    for (const [id, n] of [["sec-customer", "01"], ["sec-address", "02"], ["sec-shipping", "03"]] as const) {
      const h = page.locator(`#${id}`);
      await expect(h.locator("span").first()).toHaveText(n);
      await expect(h.locator("span").first()).toHaveClass(/font-mono/);
      await expect(h.locator("svg")).toHaveCount(0);
    }
    await expect(page.locator("section[aria-labelledby=sec-customer]")).toHaveCSS("border-top-width", "1px");
    await expect(page.getByRole("heading", { level: 1 })).toHaveClass(/font-serif/);
    const summary = page.getByRole("complementary");
    await expect(summary).toContainText("Checkout E2E 01, 100 g × 1");
    await expect(summary).toContainText("Checkout E2E 02, 250 g × 2");
    await expect(summary.locator("dd").first()).toHaveClass(/font-mono/);
    const text = await page.locator("main").innerText();
    expect(text).not.toMatch(/account number|bank account/i);
    expect(text, "[CHK-10] the payment note gives the code as a range").toContain("a unique code (usually Rp 101-999)");
    await audit(page, "1280");
    await shot(page, "1280-normal");
  });

  for (const w of [390, 320]) {
    test(`${w}: one column, no horizontal scroll, labels, 44px targets, summary above the submit button`, async ({ page }) => {
      await page.setViewportSize({ width: w, height: 844 });
      await withCart(page, [line(pool[0], 100, 1), line(pool[1], 250, 2)]);
      await page.goto("/en/checkout");
      await fillDetails(page);
      await pickArea(page);
      await expect(radios(page).first()).toBeVisible();
      await radios(page).first().check();
      await verify(page).check();
      const summary = await page.getByRole("complementary").boundingBox();
      const button = await submit(page).boundingBox();
      const captcha = await page.locator("#captcha-label").boundingBox();
      const note = await page.getByLabel("Note for the roaster (optional)").boundingBox();
      expect(summary!.y).toBeGreaterThan(note!.y);
      expect(captcha!.y).toBeGreaterThan(summary!.y + summary!.height - 1);
      expect(button!.y).toBeGreaterThan(captcha!.y);
      expect(Math.round(button!.width)).toBeGreaterThan(w - 40);
      expect(button!.height).toBeGreaterThanOrEqual(48);
      await audit(page, `${w}`);
      await submit(page).scrollIntoViewIfNeeded();
      await shot(page, `${w}-normal`);
    });
  }

  test("[CHK-11] 320: photos beside long names and prices cause no overflow and no small targets", async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 844 });
    await withCart(page, [withPhoto(line(pool[0], 100, 1)), withPhoto(line(pool[1], 250, 2))]);
    await page.goto("/en/checkout");
    await expect(summaryOf(page).locator("img")).toHaveCount(2);
    await audit(page, "320 photos");
  });

  test("390 in Indonesian: labels, hints and error messages fit without overflow", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await stubAreaPostal(page, { current: null });
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/id/checkout");
    await expect(page.getByRole("heading", { name: "Checkout", level: 1 })).toBeVisible();
    for (const label of ["Nama", "Nomor WhatsApp", "Email", "Alamat lengkap", "Kecamatan atau kode pos", "Kode voucher"]) {
      await expect(page.getByLabel(label, { exact: true })).toBeVisible();
    }
    await expect(page.getByLabel("Kode pos", { exact: true }), "[CHK-13] no postal field before an area is chosen").toHaveCount(0);
    await expect(page.getByText("08xx atau +62")).toBeVisible();
    await expect(page.getByText("Ketik minimal 3 huruf atau angka untuk mencari.")).toBeVisible();
    await expect(page.getByText(/Berat paket sudah termasuk kemasan/)).toBeVisible();
    await pickArea(page, "id");
    await expect(page.getByLabel("Kode pos", { exact: true }), "[CHK-13] the area has no code, so the field appears").toBeVisible();
    await verify(page, "id").check();
    await submit(page, "id").click();
    await expect(errorBox(page)).toContainText("Mohon perbaiki yang berikut");
    await expect(errorBox(page)).toContainText("Nomor WhatsApp: isi nomor Anda.");
    await page.getByLabel("Nomor WhatsApp").fill("123");
    await page.getByLabel("Alamat lengkap").fill("pendek");
    await submit(page, "id").click();
    await expect(page.locator("#phone-err")).toHaveText("Nomor WhatsApp: pakai 08xx atau +62, misalnya 0812 3456 7890.");
    await expect(page.locator("#address-err")).toHaveText("Alamat lengkap: isi antara 10 dan 500 karakter.");
    await audit(page, "390 id");
    await shot(page, "390-id-errors");
  });

  test("an empty cart shows no form, a message and a link to the coffee list", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/en/checkout");
    await expect(page.getByRole("heading", { name: "Your cart is empty" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Browse coffee" })).toHaveAttribute("href", "/en/coffee");
    await expect(page.locator("main form")).toHaveCount(0);
    await shot(page, "1280-empty-cart");
    await page.goto("/id/checkout");
    await expect(page.getByRole("link", { name: "Lihat kopi" })).toHaveAttribute("href", "/id/coffee");
  });

  test("[CHK-09] the closed banner shows before anything is typed, with submit off and the reason given", async ({ page, request }) => {
    await settings(request, { store_open: false, announcement: "" });
    await page.setViewportSize({ width: 1280, height: 900 });
    await withCart(page, [line(pool[0], 100, 1)]);
    await page.goto("/en/checkout");
    await expect(page.locator("#store-banner")).toBeVisible();
    await verify(page).check();
    await expect(submit(page)).toBeDisabled();
    await expect(page.locator("#submit-reason")).toHaveText("The store is closed right now");
    await settings(request, { store_open: true });
    await page.reload();
    await expect(page.getByText("The store is closed right now")).toHaveCount(0);
  });

  test("the server HTML carries the no-JavaScript notice in both languages, and the page is noindex", async ({ request }) => {
    const en = await (await request.get("/en/checkout")).text();
    expect(/<noscript>(?:\s|<!-- -->)*Checkout needs JavaScript\./.test(en), "en noscript notice").toBe(true);
    expect(/<meta name="robots" content="noindex/.test(en), "noindex").toBe(true);
    const id = await (await request.get("/id/checkout")).text();
    expect(/<noscript>(?:\s|<!-- -->)*Checkout butuh JavaScript\./.test(id), "id noscript notice").toBe(true);
    const order = await request.get("/en/order/some-token-value");
    expect(order.status()).toBe(200);
  });
});
