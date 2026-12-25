import { setTimeout as sleep } from "node:timers/promises";
import { expect, test, type Locator, type Page } from "@playwright/test";
import { addToCart, closeShop, createLot, createProduct, fillCheckout, goToCheckout, leftOpen, newBuyer, one, openShop, place, placeButton, roastBatch, RUN, variantOf } from "./flow";
import { noOverflow } from "./ui-checks";
import type { Product } from "./seed";

// F3: what the buyer sees after every press (NFR-09), while the server is slow (NFR-10), and how things move (NFR-11); the area search (SHP-17).
// Real API for products and orders; hung or failed answers are made with page.route, which is the only way to make a server not answer.
test.describe.configure({ timeout: 90_000 });
test.use({ viewport: { width: 390, height: 844 } });

const SHOTS = process.env.F3_SHOTS;
const shot = async (page: Page, name: string) => {
  if (!SHOTS) return;
  await page.waitForTimeout(350); // past the 200 ms fade-in
  await page.screenshot({ path: `${SHOTS}/${name}.png` });
};

let P: Product; // 1,000 g: a 250 g size stops at 4
let LOW: Product; // 350 g
let saved: Awaited<ReturnType<typeof openShop>>;

test.beforeAll(async ({ request }) => {
  saved = await openShop(request);
  P = await createProduct(request, `f3-${RUN}`, `F3 Main ${RUN}`, "FILTER");
  LOW = await createProduct(request, `f3-low-${RUN}`, `F3 Low ${RUN}`, "FILTER");
  const lot = await createLot(request, `F3 Lot ${RUN}`, 3000);
  await roastBatch(request, lot, P.id, 1200, 1000);
  await roastBatch(request, lot, LOW.id, 400, 350);
});
test.afterAll(async ({ request }) => {
  await closeShop(request, saved);
});

const cartLink = (page: Page, n: number) => page.getByRole("link", { name: `Cart, ${n} ${n === 1 ? "item" : "items"}` });
const addButton = (page: Page) => page.getByRole("button", { name: /^(Add to cart|In your cart)$/ });
const status = (page: Page) => page.getByRole("status");
const errorBox = (page: Page) => page.locator('form [tabindex="-1"][role="alert"]');
const size = (page: Page, g: number) => page.locator("label", { hasText: `${g} g` });
const plus = (page: Page) => page.getByRole("button", { name: "Increase quantity" }).first();
const box = async (l: Locator) => (await l.boundingBox())!;
const overlaps = (a: { x: number; y: number; width: number; height: number }, b: { x: number; y: number; width: number; height: number }) =>
  a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;

/** Starts a clock at the press and stops it when the control's text changes: how long the press looked ignored. */
async function armBusyClock(button: Locator) {
  await button.evaluate((el) => {
    const w = window as unknown as { __busyMs?: number };
    w.__busyMs = undefined;
    let t0 = 0;
    el.addEventListener("click", () => (t0 = performance.now()), { capture: true, once: true });
    const before = el.textContent;
    const mo = new MutationObserver(() => {
      if (t0 && w.__busyMs === undefined && el.textContent !== before) {
        w.__busyMs = performance.now() - t0;
        mo.disconnect();
      }
    });
    mo.observe(el, { childList: true, characterData: true, subtree: true });
  });
}
const busyMs = (page: Page) => page.evaluate(() => (window as unknown as { __busyMs?: number }).__busyMs);
const submitTwiceMore = (page: Page, form: string) =>
  page.evaluate((sel) => {
    const f = document.querySelector<HTMLFormElement>(sel)!;
    f.requestSubmit();
    f.requestSubmit();
  }, form);

async function patchStoreWhatsapp(page: Page) {
  await page.route("**/api/store", async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), whatsapp_number: "081234567890" } });
  });
}
const areaItem = (name: string) => ({ id: `F3-${name}`, name, city: "Jakarta Selatan", province: "DKI Jakarta", postal_code: "12810" });

test.describe("[NFR-09] add to cart shows its result on screen", () => {
  test("button label, header count and a floating message with a cart link, all in view with no scrolling; the message goes by itself", async ({ page }) => {
    await page.goto(`/en/product/${P.slug}`);
    await expect(cartLink(page, 0)).toBeVisible();
    await addButton(page).scrollIntoViewIfNeeded();
    const scrolled = await page.evaluate(() => window.scrollY);
    await addButton(page).click();
    await expect(page.getByRole("button", { name: "In your cart" }), "the button says it happened").toBeVisible({ timeout: 500 });
    await expect(cartLink(page, 1), "the number on the cart icon went up").toBeInViewport();
    const toast = status(page);
    await expect(toast).toContainText("Added to cart");
    await expect(toast.getByRole("link", { name: "View cart" })).toBeInViewport();
    await expect(toast).toBeInViewport();
    await shot(page, "toast-added-390");
    expect(await page.evaluate(() => window.scrollY), "nothing scrolled to show it").toBe(scrolled);
    expect(overlaps(await box(toast.locator("> *").first()), await box(addButton(page))), "the message does not sit on the add button").toBe(false);
    await expect(page.getByRole("status"), "one live region, so it is read out once").toHaveCount(1);

    await expect(page.getByRole("button", { name: "Add to cart" }), "the label comes back").toBeVisible({ timeout: 4000 });
    await expect(toast.getByText("Added to cart"), "a plain success clears itself").toHaveCount(0, { timeout: 8000 });
    await expect(page.getByRole("status")).toHaveCount(1);
  });

  test("'Only N added' stays until the buyer closes it, and closing it leaves the live region in place", async ({ page }) => {
    await page.goto(`/en/product/${LOW.slug}`);
    await size(page, 250).click();
    await addButton(page).click();
    await expect(status(page)).toContainText("Added to cart");
    await size(page, 100).click();
    await plus(page).click();
    await plus(page).click();
    await addButton(page).click();
    const toast = status(page);
    await expect(toast).toContainText("Only 1 added: that's all the stock left (you picked 3).");
    await expect(toast).toBeInViewport();
    await shot(page, "toast-partial-390");
    await page.waitForTimeout(7_000);
    await expect(toast, "still there after a plain message would have gone").toContainText("Only 1 added");
    await expect(toast).toBeInViewport();
    await toast.getByRole("button", { name: "Close" }).click();
    await expect(toast.getByText("Only 1 added")).toHaveCount(0);
    await expect(page.getByRole("status")).toHaveCount(1);
  });

  test("closing the message at once also resets the button label and puts focus back on it", async ({ page }) => {
    await page.goto(`/en/product/${P.slug}`);
    await addButton(page).click();
    await status(page).getByRole("button", { name: "Close" }).click();
    const button = page.getByRole("button", { name: "Add to cart" });
    await expect(button).toBeVisible({ timeout: 1000 });
    await expect(button).toBeFocused();
  });

  test("the message never covers the add button, also on a 320 px screen, and nothing overflows", async ({ page }) => {
    for (const vp of [{ width: 390, height: 844 }, { width: 320, height: 568 }]) {
      await page.setViewportSize(vp);
      await page.goto(`/en/product/${P.slug}`);
      await addButton(page).evaluate((el) => {
        const r = el.getBoundingClientRect();
        window.scrollTo(0, window.scrollY + r.bottom - (window.innerHeight - 16));
      });
      const before = await box(addButton(page));
      expect(before.y + before.height, `${vp.width}: the page is long enough to put the button at the bottom edge`).toBeGreaterThan(vp.height - 80);
      await addButton(page).click();
      const toast = status(page);
      await expect(toast).toContainText("Added to cart");
      const t = await box(toast.locator("> *").first());
      expect(overlaps(t, await box(addButton(page))), `${vp.width}: message over the add button`).toBe(false);
      expect(t.x).toBeGreaterThanOrEqual(0);
      expect(t.x + t.width).toBeLessThanOrEqual(vp.width);
      await expect(toast.getByRole("link", { name: "View cart" })).toBeInViewport();
      await noOverflow(page, `product ${vp.width}`);
      await page.evaluate(() => localStorage.clear());
    }
  });
});

test.describe("[NFR-09] a stepper that stops says why, to a screen reader, without losing focus", () => {
  test("product page: the reason is spoken from a live region that already exists; focus and layout stay", async ({ page }) => {
    await page.goto(`/en/product/${P.slug}`);
    await size(page, 250).click();
    const reason = page.locator("#qty-stop");
    await expect(reason, "the region exists before anything is said, or it is not announced").toHaveAttribute("aria-live", "polite");
    await expect(reason).toHaveText("");
    const inc = plus(page);
    const docY = () => inc.evaluate((el) => el.getBoundingClientRect().top + window.scrollY);
    await inc.focus();
    const before = await docY();
    for (let i = 0; i < 3; i++) await page.keyboard.press("Enter");
    await expect(page.getByRole("group", { name: "Quantity" }).locator("[aria-live=polite]")).toHaveText("4");
    await expect(reason).toContainText("Maximum quantity reached for this coffee.");
    await expect(inc, "focus is still on the button that stopped").toBeFocused();
    await expect(inc).toHaveAttribute("aria-disabled", "true");
    expect(await docY(), "the stepper did not move").toBe(before);
    await page.keyboard.press("Enter");
    await expect(page.getByRole("group", { name: "Quantity" }).locator("[aria-live=polite]"), "a press at the limit changes nothing").toHaveText("4");
    await page.getByRole("button", { name: "Decrease quantity" }).click();
    await expect(reason, "the reason goes when the stepper can move again").toHaveText("");
    await expect(inc).not.toHaveAttribute("aria-disabled", "true");
  });

  test("cart page: same", async ({ page }) => {
    const v = variantOf(P, 250);
    const line = { variantId: v.id, productSlug: P.slug, name: P.name, weight_g: 250, unit_price_idr: v.price_idr, qty: 3 };
    await page.addInitScript((raw) => localStorage.setItem("roastery.cart", raw), JSON.stringify({ v: 1, items: [line] }));
    await page.goto("/en/cart");
    const reason = page.locator(`#stop-${v.id}`);
    await expect(reason).toHaveAttribute("aria-live", "polite");
    await expect(reason).toHaveText("");
    const inc = plus(page);
    await inc.focus();
    await page.keyboard.press("Enter");
    await expect(reason).toContainText("Maximum quantity reached for this coffee.");
    await expect(inc).toBeFocused();
    await expect(inc).toHaveAttribute("aria-disabled", "true");
  });
});

test.describe("[NFR-10] the pressed control is busy at once, cannot fire twice, and a missing answer ends in 'no answer yet'", () => {
  test("Place order: busy under 100 ms, one request per press, 'no answer' only after 10 s with the form intact, the retry uses the same key", async ({ page }) => {
    const seen: string[] = [];
    await page.route("**/api/orders", (route) => {
      if (route.request().method() !== "POST") return route.fallback();
      seen.push(route.request().headers()["idempotency-key"]);
      if (seen.length > 1) return route.fallback(); // the first press is never answered
    });
    const buyer = newBuyer("f3order");
    await addToCart(page, P, 100, 1);
    await goToCheckout(page);
    await fillCheckout(page, buyer);
    const btn = placeButton(page);
    await armBusyClock(btn);
    const t0 = Date.now();
    await btn.click();
    await expect.poll(() => busyMs(page)).toBeLessThan(100);
    await expect(btn).toBeDisabled();
    await expect(btn).toHaveText("Placing your order…");
    await submitTwiceMore(page, "form[aria-busy]");
    await page.waitForTimeout(8_000 - (Date.now() - t0));
    expect(seen, "three submits, one request").toHaveLength(1);
    await expect(errorBox(page), "no message before 10 s").toHaveCount(0);
    await expect(btn).toBeDisabled();

    await expect(errorBox(page)).toContainText("No answer yet", { timeout: 6_000 });
    const waited = Date.now() - t0;
    expect(waited).toBeGreaterThanOrEqual(9_800);
    expect(waited).toBeLessThan(12_000);
    await expect(errorBox(page)).toContainText("can't tell if the order was placed");
    await expect(errorBox(page)).not.toContainText(/failed|wasn't placed|went wrong/i);
    await expect(errorBox(page), "the message and the button are on screen together").toBeInViewport();
    await expect(btn).toBeInViewport();
    await shot(page, "no-answer-order-390");
    await expect(btn).toBeEnabled();
    await expect(btn).toHaveText("Place order");
    await expect(page.getByLabel("Name", { exact: true })).toHaveValue(buyer.name);
    await expect(page.getByLabel("WhatsApp number")).toHaveValue(buyer.phone);
    await expect(page.getByLabel("Email")).toHaveValue(buyer.email);
    await expect(page.getByLabel("Full address")).toHaveValue(buyer.address);
    await expect(page.locator("#area-chosen")).toContainText("Tebet");
    await expect(page.getByRole("radio").first()).toBeChecked();

    await btn.click();
    await expect(page).toHaveURL(/\/en\/order\/[A-Za-z0-9_-]{20,}$/);
    expect(seen).toHaveLength(2);
    expect(seen[1], "the retry is the same order request").toBe(seen[0]);
    expect(seen[0]).toMatch(/^[A-Za-z0-9_-]{16,128}$/);
    leftOpen((await page.getByTestId("order-number").textContent())!.trim());
  });

  test("shipping options and the voucher: busy at once, 'no answer yet' after 10 s, the field keeps its text, the next press asks again", async ({ page }) => {
    let rates = 0;
    let vouchers = 0;
    let hang = true;
    await page.route("**/api/shipping/rates", (route) => {
      rates++;
      if (!hang) return route.fallback();
    });
    await page.route("**/api/vouchers/validate", (route) => {
      vouchers++;
      if (!hang) return route.fallback();
    });
    await addToCart(page, P, 100, 1);
    await page.goto("/en/checkout");
    await page.getByLabel("District or postal code").fill("tebet");
    const t0 = Date.now();
    await page.getByRole("button", { name: /^Choose Tebet/ }).first().click();
    await page.getByLabel("Voucher code").fill("F3NOPE");
    const apply = page.getByRole("button", { name: /^(Apply|Checking…)$/ });
    await armBusyClock(apply);
    await apply.click();
    await expect.poll(() => busyMs(page)).toBeLessThan(100);
    await expect(apply).toBeDisabled();
    await page.getByLabel("Voucher code").press("Enter");
    await page.waitForTimeout(300);
    expect(vouchers, "Enter cannot send a second check while one is running").toBe(1);
    await expect(page.getByText("Finding shipping options…")).toBeVisible();
    await page.waitForTimeout(6_000);
    await expect(page.getByText("Finding shipping options…"), "still waiting at 6 s, no verdict yet").toBeVisible();

    await expect(page.getByText(/No answer yet/).first()).toBeVisible({ timeout: 8_000 });
    expect(Date.now() - t0).toBeGreaterThanOrEqual(9_800);
    await expect(page.getByText("Couldn't load shipping options")).toHaveCount(0);
    await expect(page.getByText("No answer yet. Press Apply to try again.")).toBeVisible();
    await expect(page.getByText("Can't check the code right now")).toHaveCount(0);
    await expect(apply).toBeEnabled();
    await expect(page.getByLabel("Voucher code")).toHaveValue("F3NOPE");
    await expect(page.locator("#area-chosen")).toContainText("Tebet");

    hang = false;
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(page.getByRole("radio").first()).toBeVisible();
    await apply.click();
    await expect.poll(() => vouchers).toBe(2);
    expect(rates).toBe(2);
  });

  test("I've paid: busy under 100 ms, one request, 'no answer yet' after 10 s, the typed name stays, the button works again", async ({ page, request }) => {
    const order = await place(request, one(P, 100, 1), "f3claim");
    let posts = 0;
    await page.route("**/claim-payment", () => {
      posts++; // never answered
    });
    await page.goto(`/en/order/${order.tracking_token}`);
    await page.getByLabel(/^Sender name/).fill("Budi Santoso");
    const btn = page.getByRole("button", { name: /^(I've paid|Sending…)$/ });
    await armBusyClock(btn);
    const t0 = Date.now();
    await btn.click();
    await expect.poll(() => busyMs(page)).toBeLessThan(100);
    await expect(btn).toBeDisabled();
    await submitTwiceMore(page, "main form");
    await page.waitForTimeout(8_000 - (Date.now() - t0));
    expect(posts).toBe(1);
    const msg = page.getByRole("alert").filter({ hasText: "No answer yet" });
    await expect(msg).toHaveCount(0);

    await expect(msg).toBeVisible({ timeout: 6_000 });
    expect(Date.now() - t0).toBeGreaterThanOrEqual(9_800);
    await expect(msg).not.toContainText(/failed|went wrong/i);
    await expect(btn).toBeEnabled();
    await expect(btn).toHaveText("I've paid");
    await expect(page.getByLabel(/^Sender name/)).toHaveValue("Budi Santoso");
    await btn.click();
    await expect.poll(() => posts).toBe(2);
  });

  test("an order page that does not load after 10 s says 'no answer yet' with a retry, and shows no pulsing placeholder meanwhile", async ({ page }) => {
    let gets = 0;
    await page.route(/\/api\/orders\/track\/[^/]+$/, () => {
      gets++;
    });
    await page.goto(`/en/order/${"t".repeat(43)}`);
    await expect(page.getByText("Loading your order…")).toBeVisible();
    const animated = await page.evaluate(() => [...document.querySelectorAll("main *")].filter((e) => getComputedStyle(e).animationName !== "none").map((e) => e.className));
    expect(animated, "[NFR-11] nothing pulses while waiting").toEqual([]);
    await page.waitForTimeout(8_000);
    await expect(page.getByText("No answer yet")).toHaveCount(0);
    await expect(page.getByRole("alert").filter({ hasText: "No answer yet" })).toBeVisible({ timeout: 4_000 });
    await page.getByRole("button", { name: "Try again" }).click();
    await expect.poll(() => gets).toBe(2);
  });
});

test.describe("[SHP-17] area search reacts from the first keystroke", () => {
  async function open(page: Page) {
    await addToCart(page, P, 100, 1);
    await patchStoreWhatsapp(page);
    await page.goto("/en/checkout");
  }

  test("under 3 letters it says how many more; then 'Searching…' at once; the count; an empty result suggests what to try", async ({ page }) => {
    await open(page);
    let q = "";
    await page.route("**/api/shipping/areas*", async (route) => {
      q = new URL(route.request().url()).searchParams.get("q") ?? "";
      await sleep(900);
      await route.fulfill({ json: { items: q.startsWith("zz") ? [] : [areaItem("Tebet A"), areaItem("Tebet B")] } }).catch(() => {});
    });
    const input = page.getByLabel("District or postal code");
    const area = page.locator("#area-status");
    await input.fill("t");
    await expect(area).toHaveText("Type 2 more letters or digits.");
    await input.fill("te");
    await expect(area).toHaveText("Type 1 more letter or digit.");
    await input.fill("teb");
    await expect(area, "no waiting for a pause in typing before the first sign of work").toHaveText("Searching…", { timeout: 200 });
    await expect(area).toHaveText("2 areas found");
    await expect(page.getByRole("button", { name: /^Choose Tebet/ })).toHaveCount(2);
    await input.fill("zzzz");
    await expect(area).toHaveText("Searching…", { timeout: 200 });
    await expect(area).toContainText("district");
    await expect(area).toContainText("postal code");
    await expect(page.getByRole("button", { name: /^Choose / })).toHaveCount(0);
    await input.fill("zz");
    await expect(area, "back under 3 letters, the old answer is gone").toHaveText("Type 1 more letter or digit.");
  });

  test("an answer to an old keystroke never replaces the answer to the new one", async ({ page }) => {
    await open(page);
    await page.route("**/api/shipping/areas*", async (route) => {
      const q = new URL(route.request().url()).searchParams.get("q");
      if (q === "tebet") await sleep(2_000);
      await route.fulfill({ json: { items: [areaItem(q === "tebet" ? "Old Answer" : "New Answer")] } }).catch(() => {});
    });
    const input = page.getByLabel("District or postal code");
    await input.fill("tebet");
    await page.waitForTimeout(450);
    await input.fill("tebu");
    await expect(page.getByRole("button", { name: /^Choose New Answer/ })).toBeVisible();
    await page.waitForTimeout(2_300);
    await expect(page.getByRole("button", { name: /^Choose Old Answer/ })).toHaveCount(0);
    await expect(page.getByRole("button", { name: /^Choose New Answer/ })).toBeVisible();
  });

  test("a failed search offers 'Try again' and WhatsApp; Try again searches again with the text kept", async ({ page }) => {
    await open(page);
    let ok = false;
    let calls = 0;
    await page.route("**/api/shipping/areas*", (route) => {
      calls++;
      return ok ? route.fulfill({ json: { items: [areaItem("Tebet Ok")] } }) : route.fulfill({ status: 503, json: { code: "shipping_unavailable", message: "x" } });
    });
    const input = page.getByLabel("District or postal code");
    await input.fill("tebet");
    await expect(page.getByText("Area search isn't available right now.")).toBeVisible();
    await expect(page.getByRole("link", { name: "Ask on WhatsApp" })).toHaveAttribute("href", /^https:\/\/wa\.me\/6281234567890/);
    ok = true;
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(page.getByRole("button", { name: /^Choose Tebet Ok/ })).toBeVisible();
    await expect(page.getByRole("link", { name: "Ask on WhatsApp" })).toHaveCount(0);
    await expect(input).toHaveValue("tebet");
    expect(calls).toBe(2);
    await page.setViewportSize({ width: 320, height: 568 });
    await noOverflow(page, "checkout 320");
  });

  test("no answer after 10 s: 'No answer yet', Try again, WhatsApp; the text stays", async ({ page }) => {
    await open(page);
    await page.route("**/api/shipping/areas*", () => {});
    const input = page.getByLabel("District or postal code");
    const t0 = Date.now();
    await input.fill("tebet");
    await page.waitForTimeout(5_000);
    await expect(page.locator("#area-status")).toHaveText("Searching…");
    await expect(page.locator("#area-status")).toContainText("No answer yet", { timeout: 8_000 });
    expect(Date.now() - t0).toBeGreaterThanOrEqual(9_800);
    await expect(page.locator("#area-status")).not.toContainText(/failed|isn't available/i);
    await expect(page.getByRole("button", { name: "Try again" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Ask on WhatsApp" })).toBeVisible();
    await shot(page, "no-answer-area-390");
    await expect(input).toHaveValue("tebet");
  });
});

test.describe("[NFR-11] motion is short, CSS only, and off for reduced motion", () => {
  const cardDuration = (page: Page) => page.locator('main a[href*="coffee?type=FILTER"]').first().evaluate((el) => getComputedStyle(el).transitionDuration);

  test("hover colour change is 150 ms normally and none with reduced motion", async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "no-preference" });
    await page.goto("/en");
    expect(await cardDuration(page)).toBe("0.15s");
    await page.emulateMedia({ reducedMotion: "reduce" });
    expect(await cardDuration(page)).toBe("0s");
  });

  test("the floating message eases in for 150-250 ms, or not at all with reduced motion; the words and the label are the same", async ({ page }) => {
    await page.goto(`/en/product/${P.slug}`);
    await addButton(page).click();
    const inner = status(page).locator("> *").first();
    const anim = () => inner.evaluate((el) => ({ name: getComputedStyle(el).animationName, ms: parseFloat(getComputedStyle(el).animationDuration) * 1000 }));
    const normal = await anim();
    expect(normal.name).not.toBe("none");
    expect(normal.ms).toBeGreaterThanOrEqual(150);
    expect(normal.ms).toBeLessThanOrEqual(250);

    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.reload();
    await addButton(page).click();
    await expect(page.getByRole("button", { name: "In your cart" })).toBeVisible();
    await expect(status(page)).toContainText("Added to cart");
    expect((await anim()).ms).toBe(0);
  });
});
