import { expect, test, type Page, type Route } from "@playwright/test";
import { Admin, getSettings, placeOrder, putSettings, track, type Buyer, type Placed, type Tracked } from "./order-flow";
import { seedStocked, type Product } from "./seed";

// Runs against the real API in PROVIDER_MODE=fake. POST /api/orders allows 10 per IP per hour (CHK-08) and checkout.spec already
// spends 8 of them, so this file places exactly two real orders (A and B). States the API cannot reach in a test run (EXPIRED needs a
// 1 h payment_ttl to pass; refunds need an EXPIRED order) are served by rewriting the real track response, and each test says so.
// POST /api/orders/lookup allows 20 per hour; the real 429 test runs last and no later spec may call lookup.
test.describe.configure({ mode: "serial" });

const SHOTS = process.env.ORDER_SHOTS;
const BANKS = [
  { bank: "BCA", account_number: "123 456 7890", account_name: "Small Roastery" },
  { bank: "Mandiri", account_number: "9876-5432-10", account_name: "Small Roastery Ops" },
];
const BUYER_A: Buyer = { name: "Budi Santoso", phone: "081234567890", email: "budi.order@example.com", address: "Jl. Tebet Raya No. 5, RT 3/RW 2" };
const BUYER_B: Buyer = { name: "Citra Lestari", phone: "081355554321", email: "citra.order@example.com", address: "Jl. Kebon Jeruk Utara No. 9" };

let pool: Product[] = [];
let A: Placed;
let B: Placed;
let undoSecondsBefore = 180;

const rp = (n: number) => `Rp ${n.toLocaleString("en-US")}`;
const rpId = (n: number) => `Rp ${n.toLocaleString("id-ID")}`;
const wibClock = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit", hour12: false });
const wibDate = (iso: string) => new Date(iso).toLocaleDateString("en-US", { timeZone: "Asia/Jakarta", day: "numeric", month: "short", year: "numeric" });
const wib = (iso: string) => `${wibDate(iso)}, ${wibClock(iso)} WIB`;

async function shot(page: Page, name: string) {
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/${name}.png`, fullPage: true });
}

/** Screenshots of the current state at 390, 320 and 1280, then back to 390. */
async function shots(page: Page, name: string, widths: number[] = [390, 320, 1280]) {
  if (!SHOTS) return;
  for (const w of widths) {
    await page.setViewportSize({ width: w, height: w === 1280 ? 900 : 844 });
    await shot(page, `${w}-${name}`);
  }
  await page.setViewportSize({ width: 390, height: 844 });
}

const open = async (page: Page, o: { tracking_token: string }, lang = "en") => {
  await page.goto(`/${lang}/order/${o.tracking_token}`);
  await expect(page.getByTestId("status")).toBeVisible();
};
const status = (page: Page) => page.getByTestId("status");

/** Serves the real track response with a change applied; claim and undo calls are left alone. */
async function rewriteTrack(page: Page, edit: (o: Tracked) => Tracked) {
  await page.route(/\/api\/orders\/track\/[^/]+$/, async (route: Route) => {
    if (route.request().method() !== "GET") return route.fallback();
    const res = await route.fetch();
    return route.fulfill({ response: res, json: edit((await res.json()) as Tracked) });
  });
}

async function overflow(page: Page, label: string) {
  const over = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(over, `${label} overflows by ${over}px`).toBeLessThanOrEqual(0);
}

async function targets(page: Page, label: string) {
  const small = await page.evaluate(() =>
    [...document.querySelectorAll<HTMLElement>("main a, main button, main input:not([type=radio]):not([type=hidden]), main select, main textarea, main label:has(input[type=radio])")]
      .filter((el) => el.getBoundingClientRect().width > 0)
      .map((el) => ({ html: el.outerHTML.slice(0, 90), h: Math.round(el.getBoundingClientRect().height) }))
      .filter((x) => x.h < 44),
  );
  expect(small, `${label} has targets under 44px`).toEqual([]);
}

/** WCAG AA text contrast for every element that owns visible text (4.5, or 3 for large text). */
async function contrast(page: Page, label: string) {
  const bad = await page.evaluate(() => {
    const rgb = (c: string) => {
      const o = document.createElement("canvas").getContext("2d")!;
      o.fillStyle = c;
      o.fillRect(0, 0, 1, 1);
      const d = o.getImageData(0, 0, 1, 1).data;
      return [d[0], d[1], d[2], d[3] / 255];
    };
    const lum = ([r, g, b]: number[]) => {
      const f = (v: number) => ((v /= 255) <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
      return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
    };
    const mix = (t: number[], b: number[]) => [0, 1, 2].map((i) => t[i] * t[3] + b[i] * (1 - t[3]));
    const out: string[] = [];
    for (const el of document.querySelectorAll<HTMLElement>("main *")) {
      const own = [...el.childNodes].some((n) => n.nodeType === 3 && n.textContent!.trim());
      if (!own || el.getBoundingClientRect().width === 0) continue;
      let bg = [250, 246, 239];
      const chain: number[][] = [];
      for (let e: Element | null = el; e; e = e.parentElement) {
        const c = rgb(getComputedStyle(e).backgroundColor);
        if (c[3] > 0) chain.push(c);
        if (c[3] === 1) break;
      }
      for (const c of chain.reverse()) bg = mix(c, bg);
      const cs = getComputedStyle(el);
      const fg = mix(rgb(cs.color), bg);
      const [a, b] = [lum(fg), lum(bg)];
      const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
      const px = parseFloat(cs.fontSize);
      const large = px >= 24 || (px >= 18.66 && Number(cs.fontWeight) >= 700);
      if (ratio < (large ? 3 : 4.5) && !(el as HTMLButtonElement).disabled) out.push(`${el.tagName} "${el.textContent!.trim().slice(0, 40)}" ${ratio.toFixed(2)}`);
    }
    return out;
  });
  expect(bad, `${label} text contrast`).toEqual([]);
}

test.beforeAll(async ({ request }) => {
  pool = await seedStocked(request, "ord-e2e", 2, "Order E2E");
  await putSettings(request, {
    bank_accounts: BANKS,
    origin: { area_id: "FAKE-JKT-CILANDAK", address: "Jl. Kopi 1" },
    daily_order_cap: 50,
    store_open: true,
    announcement: "",
    whatsapp_number: "081234567890",
    flat_rate_fallback: { enabled: false, cost_idr: 0, label: "Tarif flat" },
  });
  undoSecondsBefore = (await getSettings(request)).claim_undo_seconds;
  A = await placeOrder(request, pool[0], BUYER_A);
});

test.afterAll(async ({ request }) => {
  await putSettings(request, { claim_undo_seconds: undoSecondsBefore });
});

test.describe("[PAY-06] payment page: what the buyer must transfer", () => {
  test("the exact amount from the API is the biggest text, in mono, with copy; the sum of the breakdown equals it", async ({ page, context }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    await expect(page.getByRole("heading", { name: "Your order", level: 1 })).toHaveClass(/font-serif/);
    await expect(page.getByTestId("order-number")).toHaveText(A.order_number);
    await expect(page.getByTestId("order-number")).toHaveClass(/font-mono/);
    await expect(status(page)).toHaveText("Awaiting payment");

    const amount = page.getByTestId("transfer-amount");
    await expect(amount).toHaveText(rp(A.transfer_amount_idr));
    await expect(amount).toHaveClass(/font-mono/);
    await expect(amount).toHaveClass(/tabular-nums/);
    const box = (await amount.boundingBox())!;
    expect(box.y + box.height, "amount is visible without scrolling at 390x844").toBeLessThanOrEqual(844);
    const sizes = await page.evaluate(() => {
      const px = (e: Element) => parseFloat(getComputedStyle(e).fontSize);
      const amountEl = document.querySelector('[data-testid="transfer-amount"]')!;
      const section = amountEl.closest("section")!;
      return { amount: px(amountEl), others: [...section.querySelectorAll("*")].filter((e) => e !== amountEl && e.textContent?.trim()).map(px) };
    });
    expect(sizes.amount).toBeGreaterThan(Math.max(...sizes.others));

    const rows = await page.getByTestId("breakdown").locator("div").evaluateAll((els) => els.map((e) => [e.querySelector("dt")!.textContent!, e.querySelector("dd")!.textContent!]));
    const num = (s: string) => Number(s.replace(/[^\d]/g, "")) * (s.includes("−") ? -1 : 1);
    const byLabel = Object.fromEntries(rows.map(([k, v]) => [k, num(v)]));
    expect(byLabel["Subtotal"]).toBe(A.subtotal_idr);
    expect(byLabel["Shipping"]).toBe(A.shipping_cost_idr);
    expect(byLabel["Unique code"]).toBe(A.unique_code);
    expect(rows.map(([k]) => k)).not.toContain("Discount");
    const parts = rows.filter(([k]) => k !== "Total to transfer").reduce((s, [, v]) => s + num(v), 0);
    expect(parts).toBe(A.transfer_amount_idr);
    expect(byLabel["Total to transfer"]).toBe(A.transfer_amount_idr);
    await expect(page.getByTestId("breakdown")).toContainText("Only used to recognise your transfer.");

    await page.getByRole("button", { name: "Copy amount" }).click();
    await expect(page.getByRole("button", { name: "Copied" })).toBeVisible();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(String(A.transfer_amount_idr));
    await shot(page, "390-awaiting-top");
  });

  test("[PAY-06] the bank accounts are listed with bank, number in mono and holder; each number can be copied", async ({ page, context }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    const list = page.getByRole("list", { name: "Transfer to" });
    await expect(list.getByRole("listitem")).toHaveCount(BANKS.length);
    for (const [i, b] of BANKS.entries()) {
      const item = list.getByRole("listitem").nth(i);
      await expect(item).toContainText(b.bank);
      await expect(item.getByText(b.account_number, { exact: true })).toHaveClass(/font-mono/);
      await expect(item).toContainText(`Account name: ${b.account_name}`);
      const number = (await item.getByText(b.account_number, { exact: true }).boundingBox())!;
      const copy = (await item.getByRole("button").boundingBox())!;
      expect(copy.x, "the copy button sits beside the number, not under it").toBeGreaterThan(number.x + number.width - 1);
    }
    await list.getByRole("button", { name: "Copy account number, BCA" }).click();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("1234567890");
    await expect(list.getByRole("button", { name: "Copy account number, Mandiri" })).toBeVisible();
    await list.scrollIntoViewIfNeeded();
    await shot(page, "390-awaiting-accounts");
  });

  test("[PAY-05] the deadline is the server's expires_at in WIB, with a countdown that runs and shows no negative number", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    await expect(page.getByTestId("deadline")).toContainText(`Pay before ${wib(A.expires_at)}`);
    const first = await page.getByTestId("countdown").innerText();
    expect(first).toMatch(/^\d{2}:\d{2}:\d{2}$/);
    await expect.poll(async () => page.getByTestId("countdown").innerText(), { timeout: 4000 }).not.toBe(first);
    const hours = Number(first.slice(0, 2));
    expect(hours).toBeGreaterThanOrEqual(23);
    await expect(page.getByTestId("countdown")).toHaveClass(/font-mono/);
  });

  test("[PAY-05] a deadline that has passed shows 00:00:00 and says it is being checked, never a negative time (response rewritten)", async ({ page }) => {
    await rewriteTrack(page, (o) => ({ ...o, expires_at: "2020-01-01T00:00:00Z" }));
    await open(page, A);
    await expect(page.getByTestId("countdown")).toHaveText("00:00:00");
    await expect(page.getByText("The payment window has ended. We're checking the order status.")).toBeVisible();
    await expect(page.locator("main")).not.toContainText(/-\d{1,2}:\d{2}/);
  });

  test("[PAY-15] the extension notice follows claim.extended, not the number of claims (response rewritten)", async ({ page }) => {
    const notice = page.getByText(/Your deadline was extended after your first claim/);
    // A claim that did not extend (made when the order was already expired, for example) must not claim an extension.
    await rewriteTrack(page, (o) => ({ ...o, claim: { ...o.claim, claim_count: 1, extended: false } }));
    await open(page, A);
    await expect(page.getByTestId("deadline")).toBeVisible();
    await expect(notice).toHaveCount(0);
    await page.unroute(/\/api\/orders\/track\/[^/]+$/);
    await rewriteTrack(page, (o) => ({ ...o, claim: { ...o.claim, claim_count: 1, extended: true } }));
    await page.reload();
    await expect(page.getByText(`Your deadline was extended after your first claim. New deadline: ${wib(A.expires_at)}.`)).toBeVisible();
    // No claim yet: nothing to say.
    await page.unroute(/\/api\/orders\/track\/[^/]+$/);
    await rewriteTrack(page, (o) => ({ ...o, claim: { ...o.claim, claim_count: 0, extended: false } }));
    await page.reload();
    await expect(page.getByTestId("deadline")).toBeVisible();
    await expect(notice).toHaveCount(0);
  });

  test("[ORD-06] the page is noindex, the token never appears in visible text and no admin contact leaks", async ({ page }) => {
    await open(page, A);
    await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
    const text = await page.locator("body").innerText();
    expect(text).not.toContain(A.tracking_token);
    expect(text).not.toMatch(/e2e@roastery\.id/);
  });

  test("[PAY-06] the payment page copies its own link and offers WhatsApp for a wrong amount", async ({ page, context, request }) => {
    const before = await getSettings(request);
    await putSettings(request, { whatsapp_number: "081234567890" });
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await open(page, A, "id");
    await page.getByRole("button", { name: "Salin tautan halaman" }).click();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(page.url());
    const href = await page.getByRole("link", { name: "Salah nominal? Chat kami" }).getAttribute("href");
    expect(href).toContain("https://wa.me/6281234567890");
    expect(decodeURIComponent(href!)).toContain(A.order_number);
    expect(decodeURIComponent(href!), "the secret order link never leaves for WhatsApp").not.toContain(A.tracking_token);
    await putSettings(request, { whatsapp_number: before.whatsapp_number });
  });

  test("[I18N-01] the Indonesian page has the same facts in Indonesian", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A, "id");
    await expect(page.getByRole("heading", { name: "Pesanan Anda", level: 1 })).toBeVisible();
    await expect(status(page)).toHaveText("Menunggu pembayaran");
    await expect(page.getByTestId("transfer-amount")).toHaveText(rpId(A.transfer_amount_idr));
    await expect(page.getByRole("button", { name: "Salin nominal" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Saya sudah bayar" })).toBeVisible();
    await expect(page.getByLabel("Nama pengirim (opsional)")).toBeVisible();
    await expect(page.getByTestId("deadline")).toContainText("Bayar sebelum");
    await overflow(page, "390 id awaiting");
    await shot(page, "390-id-awaiting");
  });

  test("[NFR-05] 320 / 390 / 1280: no horizontal scroll, 44px targets, AA contrast; two columns on desktop inside max-w-5xl", async ({ page }) => {
    for (const w of [320, 390]) {
      await page.setViewportSize({ width: w, height: 844 });
      await open(page, A);
      await overflow(page, `${w} awaiting`);
      await targets(page, `${w} awaiting`);
      const claim = (await page.getByRole("button", { name: "I've paid" }).boundingBox())!;
      expect(claim.height).toBeGreaterThanOrEqual(48);
      const amount = (await page.getByTestId("transfer-amount").boundingBox())!;
      expect(amount.x + amount.width).toBeLessThanOrEqual(w);
      await shots(page, "awaiting", [w]);
    }
    await page.setViewportSize({ width: 1280, height: 900 });
    await open(page, A);
    await expect(page.locator("main")).toHaveCSS("max-width", "1024px");
    const main = (await page.getByTestId("pay-column").boundingBox())!;
    const aside = (await page.getByTestId("order-aside").boundingBox())!;
    expect(aside.x).toBeGreaterThan(main.x + main.width - 1);
    await contrast(page, "1280 awaiting");
    await shot(page, "1280-awaiting");
  });
});

test.describe("[PAY-13][PAY-15][PAY-17] claim, review and undo on the real API", () => {
  test("[PAY-13] 'I've paid' with the optional fields sends them, moves the order to review and keeps the transfer details visible; the extension is real", async ({ page, request }) => {
    await putSettings(request, { claim_undo_seconds: 2 });
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    await expect(page.getByLabel("Sender name (optional)")).toBeVisible();
    await expect(page.getByLabel("Transfer time (optional)")).toBeVisible();
    await page.getByLabel("Sender name (optional)").fill("Budi S");
    await page.getByLabel("Transfer time (optional)").fill("2026-12-22T14:05");
    const sent = page.waitForRequest((r) => r.url().endsWith("/claim-payment") && r.method() === "POST");
    await page.getByRole("button", { name: "I've paid" }).click();
    expect(JSON.parse((await sent).postData() ?? "{}")).toEqual({ sender_name: "Budi S", transferred_at: "2026-12-22T14:05:00+07:00" });
    await expect(status(page)).toHaveText("Being checked");
    await expect(page.getByRole("heading", { name: "We're checking your payment" })).toBeFocused();
    await expect(page.getByRole("button", { name: "I've paid" })).toHaveCount(0);
    await expect(page.getByTestId("transfer-amount")).toHaveText(rp(A.transfer_amount_idr));
    await expect(page.getByRole("list", { name: "Transfer to" })).toBeVisible();

    const after = await track(request, A.tracking_token);
    const hours = (await getSettings(request)).claim_extension_hours;
    expect(Date.parse(after.expires_at) - Date.parse(A.expires_at)).toBe(hours * 3600_000);
    await expect(page.getByText(`Your deadline was extended after your first claim. New deadline: ${wib(after.expires_at)}.`)).toBeVisible();
    await expect(page.getByTestId("deadline")).toContainText(wib(after.expires_at));
  });

  test("[PAY-17] once the undo window has passed the button is gone, and the API agrees", async ({ page, request }) => {
    await open(page, A);
    await expect(page.getByRole("button", { name: "Undo claim" })).toHaveCount(0, { timeout: 6000 });
    const t = await track(request, A.tracking_token);
    expect(t.claim.can_undo).toBe(false);
    expect(t.status).toBe("PAYMENT_REVIEW");
    await page.reload();
    await expect(status(page)).toHaveText("Being checked");
    await expect(page.getByRole("button", { name: "Undo claim" })).toHaveCount(0);
    await shots(page, "review-undo-expired");
  });

  test("[PAY-18][PAY-14] after the admin returns it with a note, the note shows above the actions and the next claim time is shown instead of the button", async ({ page, request }) => {
    await new Admin(request, A.order_number).act("return-to-pending", { note: "Transfer not found yet, please check the amount" });
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    await expect(status(page)).toHaveText("Awaiting payment");
    const note = page.getByTestId("admin-note");
    await expect(note).toContainText("Admin note");
    await expect(note).toContainText("Transfer not found yet, please check the amount");
    const t = await track(request, A.tracking_token);
    expect(t.claim.can_claim).toBe(false);
    await expect(page.getByText(`You can claim again at ${wibClock(t.claim.next_claim_at!)} WIB.`)).toBeVisible();
    await expect(page.getByRole("button", { name: "I've paid" })).toHaveCount(0);
    const noteY = (await note.boundingBox())!.y;
    const waitY = (await page.getByText(/You can claim again at/).boundingBox())!.y;
    expect(noteY).toBeLessThan(waitY);
    await expect(page.getByRole("button", { name: "Undo claim" })).toHaveCount(0);
    await shots(page, "awaiting-admin-note");
  });

  test("[PAY-14] three claims: the button stays off with its reason (response rewritten; real claims are 10 minutes apart)", async ({ page }) => {
    await rewriteTrack(page, (o) => ({ ...o, claim: { ...o.claim, can_claim: false, claim_count: 3, next_claim_at: null } }));
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    await expect(page.getByText("You've used all 3 claims for this order. If you've paid, contact us on WhatsApp.")).toBeVisible();
    await expect(page.getByRole("button", { name: "I've paid" })).toHaveCount(0);
    await shot(page, "390-claim-limit");
  });

  test("[PAY-14][E-11] claim errors map from the API code: too soon, limit, rate limit, offline (responses rewritten)", async ({ page }) => {
    await rewriteTrack(page, (o) => ({ ...o, claim: { ...o.claim, can_claim: true, next_claim_at: null } }));
    await open(page, A);
    const cases: [number, string, string][] = [
      [409, "claim_too_soon", "Please wait a little before claiming again."],
      [409, "claim_limit", "You've used all 3 claims for this order."],
      [409, "claim_not_allowed", "This order can't be claimed right now. The page was refreshed."],
      [429, "rate_limited", "Too many attempts from this connection. Wait a moment, then try again."],
    ];
    for (const [status, code, text] of cases) {
      await page.route("**/claim-payment", (route) => route.fulfill({ status, json: { code, message: "SERVER TEXT MUST NOT SHOW" } }));
      await page.getByRole("button", { name: "I've paid" }).click();
      await expect(page.locator("main").getByRole("alert")).toContainText(text);
      await expect(page.locator("body")).not.toContainText("SERVER TEXT MUST NOT SHOW");
      await page.unroute("**/claim-payment");
    }
    await page.route("**/claim-payment", (route) => route.abort("connectionreset"));
    await page.getByRole("button", { name: "I've paid" }).click();
    await expect(page.locator("main").getByRole("alert")).toContainText("We couldn't reach the store.");
    await expect(page.getByRole("button", { name: "I've paid" })).toBeEnabled();
  });

  test("[PAY-08][ORD-11] approve: the page turns into tracking with a timeline from the log, oldest first, and no bank accounts", async ({ page, request }) => {
    await new Admin(request, A.order_number).act("approve");
    const t = await track(request, A.tracking_token);
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    await expect(status(page)).toHaveText("Paid");
    await expect(page.getByRole("list", { name: "Transfer to" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "I've paid" })).toHaveCount(0);
    await expect(page.getByTestId("countdown")).toHaveCount(0);
    const entries = page.getByRole("list", { name: "Progress" }).getByRole("listitem");
    await expect(entries).toHaveCount(t.timeline.length);
    const expected = ["Order placed", "Payment claimed, being checked", "Back to awaiting payment", "Payment confirmed"];
    expect(t.timeline.map((e) => e.to_status)).toEqual(["AWAITING_PAYMENT", "PAYMENT_REVIEW", "AWAITING_PAYMENT", "PAID"]);
    for (const [i, e] of t.timeline.entries()) {
      await expect(entries.nth(i)).toContainText(expected[i]);
      await expect(entries.nth(i)).toContainText(wib(e.created_at));
    }
    await expect(entries.last()).toContainText("Payment confirmed");
    await expect(entries.first()).toContainText("Order placed");
    expect(t.timeline.map((e) => e.created_at)).toEqual([...t.timeline.map((e) => e.created_at)].sort());
    for (const actor of ["ADMIN", "SYSTEM", "BUYER"]) await expect(page.getByRole("list", { name: "Progress" })).not.toContainText(actor);
    await expect(page.getByText(`Estimated ship date: `)).toBeVisible();
    const hint = (await page.getByText("Estimated ship date: ").boundingBox())!;
    expect(hint.y, "the ship date is part of the status block at the top").toBeLessThan(400);
    await expect(page.getByText("Tracking number not available yet")).toBeVisible();
    await shots(page, "paid");
  });

  test("[ORD-05] buyer data is exactly what the API masked: name, masked phone, masked email, masked address; nothing in full", async ({ page, request }) => {
    const t = await track(request, A.tracking_token);
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    const delivery = page.getByTestId("delivery");
    expect(t.address_masked, "district and city, never the street").toBe("Tebet, Jakarta Selatan 12810");
    for (const v of [t.customer_name, t.phone_masked, t.email_masked, t.address_masked]) await expect(delivery).toContainText(v);
    const text = await page.locator("body").innerText();
    expect(text).not.toContain(BUYER_A.email);
    expect(text).not.toContain(BUYER_A.phone);
    expect(text).not.toContain("081234567890".slice(0, 8));
    expect(text).not.toContain("Jl. Tebet Raya");
    expect(text).not.toContain(BUYER_B.name);
    expect(text).not.toContain(A.tracking_token);
  });

  test("[ORD-11] items, amounts with the unique code, and the shipping promise come from the API", async ({ page, request }) => {
    const t = await track(request, A.tracking_token);
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    const aside = page.getByTestId("order-aside");
    for (const it of t.items) {
      await expect(aside).toContainText(it.name);
      await expect(aside).toContainText(`${it.weight_g} g`);
      await expect(aside).toContainText(`× ${it.quantity}`);
      await expect(aside).toContainText(rp(it.line_total_idr));
    }
    const pay = page.getByTestId("breakdown");
    await expect(pay).toContainText(rp(t.subtotal_idr));
    await expect(pay).toContainText(rp(t.shipping_cost_idr));
    await expect(pay).toContainText(String(t.unique_code));
    await expect(pay).toContainText(rp(t.transfer_amount_idr));
    await expect(aside).toContainText(`${t.shipping.courier} ${t.shipping.service}`);
    await expect(aside).toContainText(t.shipping.class === "INSTANT" ? "Instant" : "Regular");
    await expect(aside).toContainText(t.shipping.etd_text);
    await expect(page.getByText(`Estimated ship date: `)).toContainText(new Date(`${t.est_ship_date}T00:00:00Z`).toLocaleDateString("en-US", { weekday: "long", day: "numeric", month: "short", year: "numeric", timeZone: "UTC" }));
  });

  test("[ORD-11] process then ship with a tracking number: courier, service, number (mono, selectable) and shipped time appear", async ({ page, request }) => {
    const admin = new Admin(request, A.order_number);
    await admin.act("process");
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    await expect(status(page)).toHaveText("Preparing");
    await expect(page.getByText("Tracking number not available yet")).toBeVisible();
    await shot(page, "390-processing");
    await admin.ship("JNE0000123456789");
    const t = await track(request, A.tracking_token);
    await page.reload();
    await expect(status(page)).toHaveText("Shipped");
    const resi = page.getByTestId("tracking-number");
    await expect(resi).toHaveText("JNE0000123456789");
    await expect(resi).toHaveClass(/font-mono/);
    expect(await resi.evaluate((e) => getComputedStyle(e).userSelect)).not.toBe("none");
    const block = page.getByTestId("shipment");
    await expect(block).toContainText("JNE REG");
    await expect(block).toContainText(`Shipped ${wib(t.shipment!.shipped_at)}`);
    await expect(page.getByText("Tracking number not available yet")).toHaveCount(0);
    await expect(page.getByRole("list", { name: "Progress" }).getByRole("listitem").last()).toContainText("Shipped");
    await shots(page, "shipped");
    await page.setViewportSize({ width: 1280, height: 900 });
    const left = (await page.getByTestId("track-column").boundingBox())!;
    const right = (await page.getByTestId("order-aside").boundingBox())!;
    expect(right.x).toBeGreaterThan(left.x + left.width - 1);
    await contrast(page, "1280 shipped");
    await open(page, A, "id");
    await expect(status(page)).toHaveText("Dikirim");
    await expect(page.getByText("Nomor resi")).toBeVisible();
    await page.setViewportSize({ width: 390, height: 844 });
    await shot(page, "390-id-shipped");
  });

  test("[NFR-05] a very long tracking number wraps inside the page at 320 (response rewritten)", async ({ page }) => {
    await rewriteTrack(page, (o) => ({ ...o, shipment: { ...o.shipment!, tracking_number: "JNE".padEnd(95, "0123456789ABCDEF") } }));
    await page.setViewportSize({ width: 320, height: 844 });
    await open(page, A);
    await overflow(page, "320 long resi");
    await targets(page, "320 shipped");
    await shot(page, "320-shipped-long-resi");
  });

  test("[ORD-07] complete: the timeline ends at Completed", async ({ page, request }) => {
    await new Admin(request, A.order_number).act("complete");
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    await expect(status(page)).toHaveText("Completed");
    await expect(page.getByRole("list", { name: "Progress" }).getByRole("listitem").last()).toContainText("Completed");
    await expect(page.getByTestId("tracking-number")).toBeVisible();
    await shots(page, "completed", [390]);
  });

  test("[PAY-10][PAY-11] refund states have their own label and sentence (response rewritten: an EXPIRED order cannot be reached in a run)", async ({ page }) => {
    for (const [s, label, hint] of [
      ["REFUND_REQUIRED", "Refund in progress", "We're arranging a refund for your payment."],
      ["REFUNDED", "Refunded", "Your payment has been refunded."],
    ] as const) {
      await page.unrouteAll({ behavior: "ignoreErrors" });
      await rewriteTrack(page, (o) => ({ ...o, status: s, shipment: null, timeline: [...o.timeline, { from_status: "COMPLETED", to_status: s, actor: "ADMIN", created_at: new Date().toISOString() }] }));
      await page.setViewportSize({ width: 390, height: 844 });
      await open(page, A);
      await expect(status(page)).toHaveText(label);
      await expect(page.getByText(hint)).toBeVisible();
      await expect(page.getByRole("list", { name: "Progress" }).getByRole("listitem").last()).toContainText(label);
      await expect(page.getByRole("list", { name: "Transfer to" })).toHaveCount(0);
      await shot(page, `390-${s.toLowerCase()}`);
    }
  });
});

test.describe("[PAY-17] undo on a second real order", () => {
  test("claim, then undo inside the window: back to awaiting payment, once only", async ({ page, request }) => {
    await putSettings(request, { claim_undo_seconds: undoSecondsBefore });
    B = await placeOrder(request, pool[1], BUYER_B);
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, B);
    await page.getByRole("button", { name: "I've paid" }).click();
    await expect(status(page)).toHaveText("Being checked");
    const undo = page.getByRole("button", { name: "Undo claim" });
    await expect(undo).toBeVisible();
    expect((await undo.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await expect(page.getByText(/Changed your mind\? You can undo this for \d:\d\d more\./)).toBeVisible();
    await shot(page, "390-review-undo-active");
    await shots(page, "review", [320, 1280]);

    await undo.click();
    await expect(status(page)).toHaveText("Awaiting payment");
    await expect(undo).toHaveCount(0);
    await expect(page.getByRole("button", { name: "I've paid" })).toHaveCount(0);
    const t = await track(request, B.tracking_token);
    await expect(page.getByText(`You can claim again at ${wibClock(t.claim.next_claim_at!)} WIB.`)).toBeVisible();
    expect(t.claim.can_undo).toBe(false);
    expect(t.claim.claim_count).toBe(1);

    const again = await request.post(`/api/orders/track/${B.tracking_token}/claim-payment/undo`);
    expect(again.status()).toBe(409);
    expect((await again.json()).code).toBe("undo_not_allowed");
    await shot(page, "390-awaiting-after-undo");
  });

  test("[PAY-17] a stale undo button that the API refuses explains it and refreshes (undo response rewritten)", async ({ page }) => {
    let calls = 0;
    await rewriteTrack(page, (o) => (calls++ === 0 ? { ...o, status: "PAYMENT_REVIEW", claim: { ...o.claim, can_undo: true, can_claim: false, undo_deadline: new Date(Date.now() + 120_000).toISOString() } } : o));
    await page.route("**/claim-payment/undo", (route) => route.fulfill({ status: 409, json: { code: "undo_not_allowed", message: "SERVER TEXT MUST NOT SHOW" } }));
    await open(page, B);
    await page.getByRole("button", { name: "Undo claim" }).click();
    await expect(page.locator("main").getByRole("alert")).toContainText("The undo window has passed.");
    await expect(page.getByRole("button", { name: "Undo claim" })).toHaveCount(0);
    await expect(page.locator("body")).not.toContainText("SERVER TEXT MUST NOT SHOW");
  });

  test("[ORD-06] each order shows only its own buyer; the other's name and number never appear", async ({ page }) => {
    await open(page, B);
    const text = await page.locator("body").innerText();
    expect(text).toContain(B.order_number);
    expect(text).not.toContain(A.order_number);
    expect(text).not.toContain(BUYER_A.name);
    expect(text).not.toContain("Budi");
    expect(text).not.toContain(rp(A.transfer_amount_idr));
  });

  test("[PAY-08] the page picks up the admin's approval by itself while it is open", async ({ page, request }) => {
    await page.clock.install();
    await open(page, B);
    await expect(status(page)).toHaveText("Awaiting payment");
    await new Admin(request, B.order_number).act("approve");
    await page.clock.runFor(31_000);
    await expect(status(page)).toHaveText("Paid");
    await expect(page.getByRole("list", { name: "Transfer to" })).toHaveCount(0);
  });
});

test.describe("[PAY-13] EXPIRED (response rewritten: payment_ttl_hours has a 1 hour minimum, so no order can expire in a test run)", () => {
  const expire = (o: Tracked): Tracked => ({ ...o, status: "EXPIRED", paid_at: null, claim: { ...o.claim, can_claim: true, claim_count: 0, next_claim_at: null }, timeline: [...o.timeline, { from_status: "AWAITING_PAYMENT", to_status: "EXPIRED", actor: "SYSTEM", created_at: new Date().toISOString() }] });

  test("badge, no countdown, no bank accounts, the WhatsApp contact from the store setting, and the late-transfer alert button", async ({ page }) => {
    await rewriteTrack(page, (o) => expire({ ...o, bank_accounts: BANKS }));
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, A);
    await expect(status(page)).toHaveText("Expired");
    await expect(page.getByRole("heading", { name: "This order expired" })).toBeVisible();
    await expect(page.getByTestId("countdown")).toHaveCount(0);
    await expect(page.getByRole("list", { name: "Transfer to" })).toHaveCount(0);
    await expect(page.locator("main")).not.toContainText(BANKS[0].account_number);
    await expect(page.getByTestId("transfer-amount")).toHaveCount(0);
    const wa = page.getByRole("link", { name: "Ask us on WhatsApp" });
    await expect(wa).toHaveAttribute("href", new RegExp(`^https://wa\\.me/6281234567890\\?text=.*${A.order_number}`));
    expect((await wa.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await expect(page.getByRole("button", { name: "I've paid" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "I already transferred" })).toBeVisible();
    await shot(page, "390-expired");
    await shots(page, "expired", [320, 1280]);
  });

  test("the late-transfer button reports to the API and then says it was heard; the status stays Expired", async ({ page }) => {
    let claimed = false;
    await rewriteTrack(page, (o) => (claimed ? { ...expire(o), claim: { ...o.claim, can_claim: false, claim_count: 1, next_claim_at: new Date(Date.now() + 600_000).toISOString() } } : expire(o)));
    await page.route("**/claim-payment", async (route) => {
      claimed = true;
      const real = await page.request.get(`/api/orders/track/${A.tracking_token}`);
      return route.fulfill({ json: { ...expire((await real.json()) as Tracked), claim: { can_claim: false, can_undo: false, undo_deadline: null, claim_count: 1, next_claim_at: new Date(Date.now() + 600_000).toISOString(), admin_note: null } } });
    });
    await open(page, A);
    await page.getByRole("button", { name: "I already transferred" }).click();
    await expect(page.getByText("We've been told about your transfer and will check it.")).toBeVisible();
    await expect(status(page)).toHaveText("Expired");
    await expect(page.getByRole("button", { name: "I already transferred" })).toHaveCount(0);
  });
});

test.describe("[ORD-06][E-11] unknown tokens", () => {
  test("a random token and a malformed one give the same not-found page with no order data, and it is not indexable", async ({ page }) => {
    const texts: string[] = [];
    for (const token of ["x".repeat(43), "short"]) {
      await page.goto(`/en/order/${token}`);
      await expect(page.getByRole("heading", { name: "Order not found", level: 1 })).toBeVisible();
      await expect(page.getByRole("link", { name: "Check order" }).first()).toHaveAttribute("href", "/en/cek-pesanan");
      await expect(page.getByRole("link", { name: "Browse coffee" })).toHaveAttribute("href", "/en/coffee");
      await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
      const body = await page.locator("main").innerText();
      expect(body).not.toContain(token);
      expect(body).not.toMatch(/Rp|RST-/);
      texts.push(body);
    }
    expect(texts[0]).toBe(texts[1]);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(`/en/order/${"x".repeat(43)}`);
    await expect(page.getByRole("heading", { name: "Order not found" })).toBeVisible();
    await shot(page, "390-not-found");
    await page.goto(`/id/order/${"x".repeat(43)}`);
    await expect(page.getByRole("heading", { name: "Pesanan tidak ditemukan" })).toBeVisible();
  });

  test("a network failure says so with a retry button; a 429 gets its own message (responses rewritten)", async ({ page }) => {
    let mode: "abort" | "limit" | "ok" = "abort";
    await page.route(/\/api\/orders\/track\/[^/]+$/, (route) => (mode === "abort" ? route.abort("connectionreset") : mode === "limit" ? route.fulfill({ status: 429, json: { code: "rate_limited", message: "x" } }) : route.fallback()));
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(`/en/order/${A.tracking_token}`);
    await expect(page.getByText("We couldn't load your order. Check your connection and try again.")).toBeVisible();
    await shot(page, "390-network-error");
    mode = "limit";
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(page.getByText("Too many requests from this connection. Wait a moment, then try again.")).toBeVisible();
    await expect(page.getByRole("heading", { name: "Order not found" })).toHaveCount(0);
    mode = "ok";
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(status(page)).toHaveText("Completed");
  });

  test("while loading the page holds its height with a visible loading text (response delayed)", async ({ page }) => {
    await page.route(/\/api\/orders\/track\/[^/]+$/, async (route) => {
      await new Promise((r) => setTimeout(r, 1200));
      return route.fallback();
    });
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(`/en/order/${A.tracking_token}`);
    await expect(page.getByText("Loading your order…")).toBeVisible();
    const h = await page.locator("main").evaluate((e) => e.getBoundingClientRect().height);
    expect(h).toBeGreaterThan(300);
    await shot(page, "390-loading");
    await expect(status(page)).toBeVisible();
  });

  test("the HTML of an order page is noindex and carries a no-JavaScript notice before any script runs, without any order data", async ({ request }) => {
    const html = await (await request.get(`/en/order/${A.tracking_token}`)).text();
    expect(/<meta name="robots" content="noindex/.test(html), "noindex").toBe(true);
    expect(/<noscript>(?:\s|<!-- -->)*<p[^>]*>This page needs JavaScript to show your order\./.test(html), "noscript notice").toBe(true);
    expect(html).not.toContain(BUYER_A.email);
    expect(html).not.toContain(A.order_number);
  });
});

const LOOKUP = {
  en: { path: "/en/cek-pesanan", title: "Check order", number: "Order number", email: "Email used for the order", phone: "Last 4 digits of your phone number", submit: "Check order", byEmail: "Email", byPhone: "Last 4 digits of phone" },
  id: { path: "/id/cek-pesanan", title: "Cek Pesanan", number: "Nomor pesanan", email: "Email yang dipakai saat memesan", phone: "4 digit terakhir nomor HP Anda", submit: "Cek Pesanan", byEmail: "Email", byPhone: "4 digit terakhir HP" },
};
const NOT_FOUND_EN = "We couldn't find an order with those details. Check them and try again.";

test.describe("[ORD-10] Cek Pesanan", () => {
  test("[ORD-10] the page: serif title, one instruction line, labelled number field with the format example, one verification field at a time", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(LOOKUP.en.path);
    await expect(page.getByRole("heading", { name: "Check order", level: 1 })).toHaveClass(/font-serif/);
    await expect(page.getByText("Enter the order number from your confirmation email, then the email or phone number you ordered with.")).toBeVisible();
    await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", /noindex/);
    const number = page.getByLabel("Order number");
    await expect(number).toHaveAttribute("placeholder", "RST-YYMMDD-XXXX");
    const group = page.getByRole("group", { name: "Verify with" });
    await expect(group.getByRole("radio")).toHaveCount(2);
    await expect(group.getByRole("radio", { name: "Email" })).toBeChecked();
    await expect(page.getByLabel(LOOKUP.en.email)).toBeVisible();
    await expect(page.getByLabel(LOOKUP.en.phone)).toBeHidden();
    await shot(page, "390-lookup-empty");
    await group.getByRole("radio", { name: "Last 4 digits of phone" }).check();
    await expect(page.getByLabel(LOOKUP.en.phone)).toBeVisible();
    await expect(page.getByLabel(LOOKUP.en.email)).toBeHidden();
    await expect(page.getByLabel(LOOKUP.en.phone)).toHaveAttribute("inputmode", "numeric");
    await shot(page, "390-lookup-phone");
    expect((await page.getByRole("button", { name: "Check order" }).boundingBox())!.height).toBeGreaterThanOrEqual(48);
    expect(JSON.stringify(await page.locator("main").innerText())).not.toMatch(/RST-\d{6}-/);
  });

  test("[ORD-10] a correct number with the email opens the tracking page of that order; the lookup page lists nothing", async ({ page }) => {
    await page.goto(LOOKUP.en.path);
    await page.getByLabel("Order number").fill(` ${A.order_number.toLowerCase()} `);
    await page.getByLabel(LOOKUP.en.email).fill(BUYER_A.email);
    await page.getByRole("button", { name: "Check order" }).click();
    await expect(page).toHaveURL(new RegExp(`/en/order/${A.tracking_token}$`));
    await expect(page.getByTestId("order-number")).toHaveText(A.order_number);
  });

  test("[ORD-10] the last 4 digits of the phone work as well, in Indonesian too, and Enter in the field submits", async ({ page }) => {
    await page.goto(LOOKUP.id.path);
    await page.getByLabel("Nomor pesanan").fill(B.order_number);
    await page.getByRole("radio", { name: "4 digit terakhir HP" }).check();
    await page.getByLabel(LOOKUP.id.phone).fill("4321");
    await page.getByLabel(LOOKUP.id.phone).press("Enter");
    await expect(page).toHaveURL(new RegExp(`/id/order/${B.tracking_token}$`));
    await expect(page.getByRole("heading", { name: "Pesanan Anda", level: 1 })).toBeVisible();
  });

  test("[ORD-10][E-11] a wrong number and a wrong email show the identical message in the identical place", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const seen: { text: string; y: number; x: number }[] = [];
    for (const [number, email] of [
      ["RST-000000-ZZZZ", BUYER_A.email],
      [A.order_number, "someone.else@example.com"],
      ["RST-000000-ZZZZ", "someone.else@example.com"],
    ]) {
      await page.goto(LOOKUP.en.path);
      await page.getByLabel("Order number").fill(number);
      await page.getByLabel(LOOKUP.en.email).fill(email);
      await page.getByRole("button", { name: "Check order" }).click();
      const alert = page.locator("main").getByRole("alert");
      await expect(alert).toHaveText(NOT_FOUND_EN);
      const b = (await alert.boundingBox())!;
      seen.push({ text: await alert.innerText(), y: Math.round(b.y), x: Math.round(b.x) });
      await expect(page).toHaveURL(/cek-pesanan$/);
      await expect(page.getByLabel("Order number")).toHaveValue(number);
      if (seen.length === 2) await shot(page, "390-lookup-wrong-email");
      if (seen.length === 1) await shot(page, "390-lookup-wrong-number");
    }
    expect(new Set(seen.map((s) => `${s.text}|${s.x}|${s.y}`)).size).toBe(1);
    const t = seen[0].text.toLowerCase();
    expect(t).not.toMatch(/email|registered|terdaftar|phone|number/);
  });

  test("[ORD-10] a wrong last-4 is the same outcome as a wrong number", async ({ page }) => {
    await page.goto(LOOKUP.en.path);
    await page.getByLabel("Order number").fill(A.order_number);
    await page.getByRole("radio", { name: "Last 4 digits of phone" }).check();
    await page.getByLabel(LOOKUP.en.phone).fill("0000");
    await page.getByRole("button", { name: "Check order" }).click();
    await expect(page.locator("main").getByRole("alert")).toHaveText(NOT_FOUND_EN);
  });

  test("[ORD-10] format problems are listed under their own field and reveal nothing about any order", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(LOOKUP.en.path);
    await page.getByRole("button", { name: "Check order" }).click();
    await expect(page.locator("#order-number-err")).toHaveText("Order number: enter the number from your email.");
    await expect(page.locator("#email-err")).toHaveText("Email: enter the email you ordered with.");
    await expect(page.getByLabel("Order number")).toHaveAttribute("aria-invalid", "true");
    await expect(page.locator("main").getByRole("alert")).toHaveCount(0);
    await shot(page, "390-lookup-validation");

    await page.getByLabel("Order number").fill("12");
    await page.getByLabel(LOOKUP.en.email).fill("nope");
    await page.getByRole("button", { name: "Check order" }).click();
    await expect(page.locator("#order-number-err")).toHaveText("Order number: use the format RST-YYMMDD-XXXX.");
    await expect(page.locator("#email-err")).toHaveText("Email: enter a valid address, for example name@example.com.");

    await page.getByRole("radio", { name: "Last 4 digits of phone" }).check();
    await page.getByLabel(LOOKUP.en.phone).fill("12a");
    await page.getByRole("button", { name: "Check order" }).click();
    await expect(page.locator("#phone-err")).toHaveText("Phone: use exactly 4 digits.");
    await expect(page.locator("#email-err")).toHaveCount(0);
    await page.setViewportSize({ width: 320, height: 800 });
    await overflow(page, "320 lookup errors");
    await shot(page, "320-lookup-errors");
  });

  test("[ORD-10] Indonesian errors and labels at 390", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(LOOKUP.id.path);
    await expect(page.getByRole("heading", { name: "Cek Pesanan", level: 1 })).toBeVisible();
    await page.getByRole("button", { name: "Cek Pesanan" }).click();
    await expect(page.locator("#order-number-err")).toHaveText("Nomor pesanan: isi nomor dari email Anda.");
    await page.getByLabel("Nomor pesanan").fill("RST-000000-ZZZZ");
    await page.getByLabel(LOOKUP.id.email).fill("a@b.co");
    await page.getByRole("button", { name: "Cek Pesanan" }).click();
    await expect(page.locator("main").getByRole("alert")).toHaveText("Pesanan dengan data tersebut tidak ditemukan. Periksa datanya lalu coba lagi.");
    await overflow(page, "390 id lookup");
    await shot(page, "390-id-lookup-error");
  });

  test("[NFR-05] focus order is number, verification choice, field, button; focus is visible; layout at 1280, 390, 320", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(LOOKUP.en.path);
    await expect(page.locator("main")).toHaveCSS("max-width", "1024px");
    const input = (await page.getByLabel("Order number").boundingBox())!;
    expect(input.width).toBeLessThanOrEqual(28 * 16 + 1);
    await shot(page, "1280-lookup-empty");
    await page.getByLabel("Order number").focus();
    await expect(page.getByLabel("Order number")).toBeFocused();
    const outline = await page.getByLabel("Order number").evaluate((e) => getComputedStyle(e).outlineStyle + getComputedStyle(e).outlineWidth);
    expect(outline).toContain("2px");
    await page.keyboard.press("Tab");
    await expect(page.getByRole("radio", { name: "Email" })).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(page.getByLabel(LOOKUP.en.email)).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(page.getByRole("button", { name: "Check order" })).toBeFocused();
    for (const w of [390, 320]) {
      await page.setViewportSize({ width: w, height: 844 });
      await page.goto(LOOKUP.en.path);
      await overflow(page, `${w} lookup`);
      await targets(page, `${w} lookup`);
      const button = (await page.getByRole("button", { name: "Check order" }).boundingBox())!;
      expect(button.width).toBeGreaterThan(w - 40);
    }
    await contrast(page, "320 lookup");
    await page.goto(LOOKUP.en.path);
    await page.getByRole("button", { name: "Check order" }).click();
    await contrast(page, "lookup with errors");
  });

  test("[ORD-10] without JavaScript the form still submits and lands on the order", async ({ browser }) => {
    const ctx = await browser.newContext({ javaScriptEnabled: false, baseURL: test.info().project.use.baseURL });
    const page = await ctx.newPage();
    await page.goto(LOOKUP.en.path);
    await page.getByLabel("Order number").fill(A.order_number);
    await page.getByLabel(LOOKUP.en.email).fill(BUYER_A.email);
    await page.getByRole("button", { name: "Check order" }).click();
    await expect(page).toHaveURL(new RegExp(`/en/order/${A.tracking_token}$`));
    await page.goto(LOOKUP.en.path);
    await page.getByLabel("Order number").fill(A.order_number);
    await page.getByLabel(LOOKUP.en.email).fill("wrong@example.com");
    await page.getByRole("button", { name: "Check order" }).click();
    await expect(page.locator("main").getByRole("alert")).toHaveText(NOT_FOUND_EN);
    await page.goto(LOOKUP.en.path);
    await page.getByRole("radio", { name: "Last 4 digits of phone" }).check();
    await expect(page.getByLabel(LOOKUP.en.phone)).toBeVisible();
    await expect(page.getByLabel(LOOKUP.en.email)).toBeHidden();
    await ctx.close();
  });

  test("[ORD-10] after the real per-IP limit the page says so with its own message, different from not-found (runs last: it uses up the 20 lookups of the hour)", async ({ page, request }) => {
    let limited = false;
    for (let i = 0; i < 30 && !limited; i++) {
      const res = await request.post("/api/orders/lookup", { data: { order_number: "RST-000000-ZZZZ", email: "x@example.com" } });
      limited = res.status() === 429;
    }
    expect(limited, "the API rate-limits lookups").toBe(true);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(LOOKUP.en.path);
    await page.getByLabel("Order number").fill(A.order_number);
    await page.getByLabel(LOOKUP.en.email).fill(BUYER_A.email);
    await page.getByRole("button", { name: "Check order" }).click();
    await expect(page.locator("main").getByRole("alert")).toHaveText("Too many attempts from this connection. Wait a while, then try again.");
    await expect(page).toHaveURL(/cek-pesanan$/);
    await shot(page, "390-lookup-429");
  });
});

test("[ORD-10] the footer links to Check order in both languages", async ({ page }) => {
  await page.goto("/en");
  await expect(page.getByRole("contentinfo").getByRole("link", { name: "Check order" })).toHaveAttribute("href", "/en/cek-pesanan");
  await page.goto("/id");
  await expect(page.getByRole("contentinfo").getByRole("link", { name: "Cek Pesanan" })).toHaveAttribute("href", "/id/cek-pesanan");
});
