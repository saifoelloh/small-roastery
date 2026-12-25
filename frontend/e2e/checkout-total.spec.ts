import { expect, test, type APIRequestContext, type Page, type Route } from "@playwright/test";
import { csrf, seedStocked, type Product } from "./seed";

// [CHK-15]: the order request always carries the amounts on screen; when the server finds others, nothing is created and the
// buyer must agree to the new ones. The first cases use the real API; the rest mock only POST /api/orders to script the answers.
const SHOTS = process.env.TOTAL_SHOTS;
const CODE = "TOT-TYPED";
let pool: Product[] = [];

async function ensureVoucher(request: APIRequestContext) {
  const res = await request.post("/api/admin/vouchers", {
    headers: await csrf(request),
    data: { code: CODE, type: "FIXED", percent: null, amount_idr: 5000, max_discount_idr: null, min_spend_idr: 0, starts_at: null, ends_at: null, max_total_uses: null, max_per_buyer: null, is_active: true },
  });
  expect([201, 409]).toContain(res.status());
}

test.beforeAll(async ({ request }) => {
  pool = await seedStocked(request, "tot-e2e", 3, "Total E2E");
  expect(pool.every((p) => p.available)).toBe(true);
});

test.beforeEach(async ({ request }) => {
  const res = await request.put("/api/admin/settings", {
    headers: await csrf(request),
    data: {
      origin: { area_id: "FAKE-JKT-CILANDAK", address: "Jl. Kopi 1" },
      daily_order_cap: 50,
      store_open: true,
      announcement: "",
      whatsapp_number: "081234567890",
      flat_rate_fallback: { enabled: false, cost_idr: 0, label: "Tarif flat" },
    },
  });
  expect(res.status()).toBe(200);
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

const T = {
  en: { name: "Name", phone: "WhatsApp number", email: "Email", address: "Full address", area: "District or postal code", verify: "I'm not a robot", submit: "Place order", approve: "Agree and place order", choose: /^Choose Tebet/, voucher: "Voucher code", changed: "The total changed since you last saw it", robot: "Verify you're not a robot to place the order." },
  id: { name: "Nama", phone: "Nomor WhatsApp", email: "Email", address: "Alamat lengkap", area: "Kecamatan atau kode pos", verify: "Saya bukan robot", submit: "Buat Pesanan", approve: "Setuju dan buat pesanan", choose: /^Pilih Tebet/, voucher: "Kode voucher", changed: "Total pesanan berubah sejak terakhir Anda lihat", robot: "Verifikasi dulu bahwa Anda bukan robot untuk membuat pesanan." },
};
type Lang = keyof typeof T;

async function readyToOrder(page: Page, lang: Lang = "en") {
  const t = T[lang];
  await page.getByLabel(t.name, { exact: true }).fill("Budi Santoso");
  await page.getByLabel(t.phone).fill("0812 3456 7890");
  await page.getByLabel(t.email).fill("budi@example.com");
  await page.getByLabel(t.address).fill("Jl. Tebet Raya No. 5, RT 3/RW 2");
  await page.getByLabel(t.area).fill("tebet");
  await page.getByRole("button", { name: t.choose }).first().click();
  await expect(page.getByRole("radio").first()).toBeVisible();
  await page.getByRole("radio").first().check();
  await page.getByRole("checkbox", { name: t.verify }).check();
}
const verify = (page: Page, lang: Lang = "en") => page.getByRole("checkbox", { name: T[lang].verify });
const orderButton = (page: Page, lang: Lang = "en") => page.getByRole("button", { name: new RegExp(`^(${T[lang].submit}|${T[lang].approve}|Placing your order…|Membuat pesanan Anda…)$`) });
const panel = (page: Page) => page.locator('form [role="alert"][tabindex="-1"]').filter({ has: page.locator("#total-changed-h") });
const summary = (page: Page) => page.getByRole("complementary");
const rp = (n: number) => `Rp ${n.toLocaleString("en-US")}`;
const rupiah = (text: string) => Number(text.replace(/\D/g, ""));

async function shot(page: Page, name: string) {
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/${name}.png`, fullPage: true });
}
async function noOverflow(page: Page, label: string) {
  const over = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(over, `${label} overflows by ${over}px`).toBeLessThanOrEqual(0);
}

type Seen = { key: string; body: { expected?: Record<string, number>; voucher_code?: string; captcha_token?: string } };
/** Records every POST /api/orders and answers with `reply` when given; otherwise the real API answers. */
async function watchOrders(page: Page, reply?: { current: () => { status: number; body: unknown } }) {
  const seen: Seen[] = [];
  await page.route("**/api/orders", (route: Route) => {
    const req = route.request();
    if (req.method() !== "POST") return route.fallback();
    seen.push({ key: req.headers()["idempotency-key"], body: JSON.parse(req.postData() ?? "{}") });
    if (!reply) return route.fallback();
    const r = reply.current();
    return route.fulfill({ status: r.status, contentType: "application/json", body: JSON.stringify(r.body) });
  });
  return seen;
}
const changed = (totals: Record<string, number>) => ({ status: 409, body: { code: "total_changed", message: "SERVER TEXT MUST NOT SHOW", totals } });
const created = { status: 201, body: { tracking_token: "t".repeat(43), order_number: "RST-261222-ABCD", status: "AWAITING_PAYMENT", subtotal_idr: 85000, discount_idr: 0, shipping_cost_idr: 10000, unique_code: 123, transfer_amount_idr: 95123, bank_accounts: [], expires_at: "2026-12-23T10:00:00Z", est_ship_date: "2026-12-23" } };

test.describe("[CHK-15] the request carries what the buyer sees", () => {
  test("subtotal, discount and shipping on screen are sent as expected, and the real server agrees: no approval step", async ({ page }) => {
    await withCart(page, [line(pool[0], 100, 2)]);
    const seen = await watchOrders(page);
    await page.goto("/en/checkout");
    await readyToOrder(page);
    const shipping = rupiah(await summary(page).locator("div", { has: page.getByText("Shipping", { exact: true }) }).last().innerText());
    expect(shipping).toBeGreaterThan(0);
    await orderButton(page).click();
    await expect(page).toHaveURL(/\/en\/order\/[A-Za-z0-9_-]{20,}$/);
    expect(seen).toHaveLength(1);
    expect(seen[0].body.expected).toEqual({ subtotal_idr: 170000, discount_idr: 0, shipping_idr: shipping });
    await expect(panel(page)).toHaveCount(0);
  });

  test("a code typed but not applied is not a silent discount: nothing is created, the new total is shown, and only a clear OK places the order with the same key", async ({ page, request }) => {
    await ensureVoucher(request);
    const used = async () => ((await (await request.get(`/api/admin/vouchers?q=${CODE}&page_size=100`)).json()).items as { code: string; used_count: number }[]).find((v) => v.code === CODE)!.used_count;
    const usedBefore = await used();
    const code = CODE;

    await page.setViewportSize({ width: 390, height: 844 });
    await withCart(page, [line(pool[1], 100, 1)]);
    const seen = await watchOrders(page);
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await page.getByLabel("Voucher code").fill(code);
    await orderButton(page).click();

    await expect(panel(page)).toBeVisible();
    await expect(panel(page)).toContainText("The total changed since you last saw it");
    await expect(panel(page).locator("div", { has: page.getByText("Discount", { exact: true }) }).last()).toContainText("none");
    await expect(panel(page)).toContainText("−Rp 5,000");
    await expect(panel(page)).toContainText("New total");
    await expect(panel(page)).toContainText(`The code ${code} you typed hadn't been applied yet. It is now.`);
    await expect(panel(page), "NFR-09: the question is on screen without scrolling").toBeInViewport();
    await expect(panel(page)).toBeFocused();
    await expect(summary(page)).toContainText(`Code ${code} applied.`);
    await expect(summary(page)).toContainText("−Rp 5,000");
    expect(await cartRaw(page), "nothing was ordered, the cart is kept").not.toBeNull();
    await expect(page).toHaveURL(/\/en\/checkout$/);
    expect(await used(), "the voucher is untouched until the buyer agrees").toBe(usedBefore);
    expect(seen).toHaveLength(1);
    expect(seen[0].body.expected?.discount_idr).toBe(0);
    expect(seen[0].body.voucher_code).toBe(code);

    await expect(verify(page), "the captcha token was spent by the first try").not.toBeChecked();
    await expect(orderButton(page)).toBeDisabled();
    await expect(orderButton(page)).toHaveText("Agree and place order");
    await expect(page.getByText(T.en.robot)).toBeVisible();
    await noOverflow(page, "390 total changed");
    await shot(page, "390-total-changed-voucher");

    await verify(page).check();
    await expect(orderButton(page)).toBeEnabled();
    await orderButton(page).click();
    await expect(page).toHaveURL(/\/en\/order\/[A-Za-z0-9_-]{20,}$/);
    expect(seen).toHaveLength(2);
    expect(seen[1].key, "the retry reuses the Idempotency-Key").toBe(seen[0].key);
    expect(seen[1].body.expected?.discount_idr).toBe(5000);
    expect(seen[1].body.expected?.subtotal_idr).toBe(seen[0].body.expected?.subtotal_idr);
    expect(seen[1].body.captcha_token).toBe("dev-ok");
    expect(await used()).toBe(usedBefore + 1);
    expect(await cartRaw(page)).toBeNull();
  });

  test("a price that changed since the cart was saved: the question opens and the summary lines show the new price", async ({ page }) => {
    const price = variant(pool[0], 100).price_idr;
    await withCart(page, [{ ...line(pool[0], 100, 2), unit_price_idr: price - 5000 }]);
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await orderButton(page).click();
    await expect(panel(page)).toContainText(`${rp(2 * (price - 5000))} → ${rp(2 * price)}`);
    await expect(summary(page).getByRole("listitem")).toContainText(rp(2 * price));
    await expect(panel(page), "adopting the price does not close the question").toBeVisible();
  });

  test("a code that was applied first needs no approval", async ({ page, request }) => {
    await ensureVoucher(request);
    await withCart(page, [line(pool[2], 100, 1)]);
    const seen = await watchOrders(page);
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await page.getByLabel("Voucher code").fill(CODE);
    await page.getByRole("button", { name: "Apply" }).click();
    await expect(summary(page)).toContainText(`Code ${CODE} applied.`);
    await orderButton(page).click();
    await expect(page).toHaveURL(/\/en\/order\/[A-Za-z0-9_-]{20,}$/);
    expect(seen).toHaveLength(1);
    expect(seen[0].body.expected?.discount_idr).toBe(5000);
  });
});

test.describe("[CHK-15] a changed total (answers scripted)", () => {
  const sub = 85000;
  const ship = 10000;
  const first = { subtotal_idr: sub + 10000, discount_idr: 0, shipping_idr: ship + 3000 };

  async function open(page: Page, lang: Lang, answers: { status: number; body: unknown }[]) {
    await withCart(page, [line(pool[0], 100, 1)]);
    const queue = [...answers];
    const seen = await watchOrders(page, { current: () => queue.shift() ?? created });
    await page.goto(`/${lang}/checkout`);
    await readyToOrder(page, lang);
    return seen;
  }

  test("up, then down: each answer lists only what moved, from what the buyer saw to the new figure; the third try is the order", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    // the real shipping cost varies, so the scripted totals are built on the cost on screen
    await withCart(page, [line(pool[0], 100, 1)]);
    const queue: { status: number; body: unknown }[] = [];
    const seen = await watchOrders(page, { current: () => queue.shift() ?? created });
    await page.goto("/en/checkout");
    await readyToOrder(page);
    const shown = rupiah(await summary(page).locator("div", { has: page.getByText("Shipping", { exact: true }) }).last().innerText());
    const one = { subtotal_idr: sub + 10000, discount_idr: 0, shipping_idr: shown + 3000 };
    const two = { subtotal_idr: sub - 5000, discount_idr: 0, shipping_idr: shown + 3000 };
    queue.push(changed(one), changed(two));

    await orderButton(page).click();
    await expect(panel(page)).toContainText("The total changed since you last saw it");
    await expect(panel(page)).toContainText(`${rp(sub)} → ${rp(one.subtotal_idr)}`);
    await expect(panel(page)).toContainText(`${rp(shown)} → ${rp(one.shipping_idr)}`);
    await expect(panel(page).getByText("Discount", { exact: true }), "discount did not move, so it is not listed").toHaveCount(0);
    await expect(panel(page)).toContainText(`New total`);
    await expect(panel(page)).toContainText(rp(one.subtotal_idr + one.shipping_idr));
    await expect(page.locator("body")).not.toContainText("SERVER TEXT MUST NOT SHOW");
    await expect(summary(page)).toContainText(rp(one.subtotal_idr));
    expect(await cartRaw(page)).not.toBeNull();

    await verify(page).check();
    await orderButton(page).click();
    await expect(panel(page)).toContainText(`${rp(one.subtotal_idr)} → ${rp(two.subtotal_idr)}`);
    await expect(panel(page).getByText("Shipping", { exact: true }), "shipping stayed where the buyer last saw it").toHaveCount(0);
    await shot(page, "390-total-changed-down");

    await verify(page).check();
    await orderButton(page).click();
    await expect(page).toHaveURL(new RegExp(`/en/order/${"t".repeat(43)}$`));
    expect(seen).toHaveLength(3);
    expect(new Set(seen.map((s) => s.key)).size, "one Idempotency-Key for all three").toBe(1);
    expect(seen[0].body.expected).toEqual({ subtotal_idr: sub, discount_idr: 0, shipping_idr: shown });
    expect(seen[1].body.expected).toEqual(one);
    expect(seen[2].body.expected).toEqual(two);
    expect(await cartRaw(page)).toBeNull();
  });

  test("changing the courier while the question is open drops it: the usual button is back and the new choice is what gets sent", async ({ page }) => {
    const queue = [changed(first)];
    await withCart(page, [line(pool[0], 100, 1)]);
    const seen = await watchOrders(page, { current: () => queue.shift() ?? created });
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await orderButton(page).click();
    await expect(panel(page)).toBeVisible();
    await page.getByRole("radio").nth(1).check();
    await expect(panel(page)).toHaveCount(0);
    await expect(orderButton(page)).toHaveText("Place order");
    await verify(page).check();
    await orderButton(page).click();
    await expect(page).toHaveURL(new RegExp(`/en/order/${"t".repeat(43)}$`));
    expect(seen[1].body.expected, "what is on screen after the change, not the answer for the old courier").not.toEqual(first);
  });

  test("a total_changed without usable amounts is not turned into a question", async ({ page }) => {
    const seen = await open(page, "en", [{ status: 409, body: { code: "total_changed", message: "m" } }]);
    await orderButton(page).click();
    await expect(page.locator('form [role="alert"][tabindex="-1"]')).toContainText("can't tell if the order was placed");
    await expect(panel(page)).toHaveCount(0);
    expect(seen).toHaveLength(1);
  });

  test("Indonesian, 320: the question, the amounts and the button fit", async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 });
    await withCart(page, [line(pool[0], 100, 10)]);
    const queue = [changed({ subtotal_idr: 950_000, discount_idr: 85_000, shipping_idr: 123_000 })];
    await watchOrders(page, { current: () => queue.shift() ?? created });
    await page.goto("/id/checkout");
    await readyToOrder(page, "id");
    await orderButton(page, "id").click();
    await expect(panel(page)).toContainText(T.id.changed);
    await expect(panel(page)).toContainText("Total baru");
    await expect(panel(page)).toContainText("tidak ada");
    await expect(orderButton(page, "id")).toHaveText(T.id.approve);
    await expect(orderButton(page, "id")).toBeDisabled();
    await expect(page.getByText(T.id.robot)).toBeVisible();
    await noOverflow(page, "id 320 total changed");
    await shot(page, "320-id-total-changed");
  });
});

test.describe("[CHK-14] a shortage answered by the server marks its row", () => {
  async function run(page: Page, shortageVariant: (p: Product) => string) {
    const p = pool[0];
    await withCart(page, [line(p, 100, 3)]);
    const queue = [
      {
        status: 409,
        body: { code: "out_of_stock", message: "m", shortages: [{ product_id: p.id, variant_id: shortageVariant(p), product_name: p.name, weight_g: 100, requested_qty: 3, available_qty: 1 }] },
      },
    ];
    await watchOrders(page, { current: () => queue.shift() ?? created });
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await orderButton(page).click();
    await expect(page.locator('form [role="alert"][tabindex="-1"]')).toContainText("Some coffee ran out");
  }

  test("the line named in the shortage is flagged with what is left, the order button waits, and the form is kept", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await run(page, (p) => variant(p, 100).id);
    await expect(summary(page)).toContainText("Only 1 available");
    await expect(orderButton(page)).toBeDisabled();
    await expect(page.getByText("Some items are over what's in stock. Change your cart to continue.")).toBeVisible();
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Budi Santoso");
    expect(await cartRaw(page)).not.toBeNull();
    await noOverflow(page, "390 server shortage");
    await shot(page, "390-server-shortage-marked");
  });

  test("two sizes that only run short together: the fresh stock decides which line is flagged", async ({ page }) => {
    const p = pool[0];
    let stock: number | null = null;
    await page.route(`**/api/products/${p.slug}`, (route) => (stock === null ? route.fallback() : route.fulfill({ json: { ...p, available_g: stock } })));
    await withCart(page, [line(p, 100, 3), line(p, 250, 1)]); // 550 g
    // the server rates each line against the whole 500 g, so neither looks short on its own
    const short = (g: number, qty: number, left: number) => ({ product_id: p.id, variant_id: variant(p, g).id, product_name: p.name, weight_g: g, requested_qty: qty, available_qty: left });
    await watchOrders(page, { current: () => ((stock = 500), { status: 409, body: { code: "out_of_stock", message: "m", shortages: [short(100, 3, 5), short(250, 1, 2)] } }) });
    await page.goto("/en/checkout");
    await readyToOrder(page);
    await orderButton(page).click();
    const lines = summary(page).getByRole("listitem");
    await expect(lines.nth(1)).toContainText("Not enough in stock");
    await expect(lines.nth(0)).not.toContainText("available");
    await expect(orderButton(page)).toBeDisabled();
  });

  test("a shortage that names no line of this cart marks nothing and does not block", async ({ page }) => {
    await run(page, () => "00000000-0000-4000-8000-00000000dead");
    await expect(summary(page)).not.toContainText("available");
    await expect(orderButton(page)).toBeEnabled();
  });
});
