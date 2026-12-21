import { type APIRequestContext, type Page, expect, test } from "@playwright/test";

test.describe.configure({ mode: "serial" });

const json = (r: { headers: Record<string, string> }) => r;
void json;

async function csrf(request: APIRequestContext): Promise<string> {
  return (await (await request.get("/api/admin/me")).json()).csrf_token;
}

async function put(request: APIRequestContext, data: Record<string, unknown>) {
  return request.put("/api/admin/settings", { headers: { "X-CSRF-Token": await csrf(request) }, data });
}

const get = async (request: APIRequestContext) => (await request.get("/api/admin/settings")).json();

const ACCOUNT = { bank: "BCA", account_number: "5550012345", account_name: "Saipul" };

/** A known-good baseline so tests do not depend on what earlier runs left behind. */
test.beforeEach(async ({ request }) => {
  const res = await put(request, {
    bank_accounts: [ACCOUNT],
    origin: { area_id: "FAKE-JKT-CILANDAK", address: "Jl. Kopi 1" },
    daily_order_cap: 20,
    announcement: "",
    store_open: true,
    whatsapp_number: "081234567890",
    order_prefix: "RST",
    shipping_promise: {
      instant: { window_start: "08:00", window_end: "14:00", ship_days: [1, 2, 3, 4, 5, 6] },
      regular: { cutoff: "15:00", ship_days: [1, 2, 3, 4, 5, 6] },
    },
  });
  expect(res.status()).toBe(200);
});

const save = (page: Page) => page.getByRole("button", { name: "Save settings" });

test.describe("[ADM-05] admin settings page", () => {
  test("the sidebar item is a real link now, and the page has the six groups", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin");
    const nav = page.getByRole("navigation", { name: "Admin" });
    await expect(nav.getByRole("link", { name: "Settings" })).toBeVisible();
    await nav.getByRole("link", { name: "Settings" }).click();
    await expect(page).toHaveURL(/\/admin\/settings$/);
    await expect(nav.getByRole("link", { name: "Settings" })).toHaveAttribute("aria-current", "page");
    await expect(page.getByRole("heading", { level: 1, name: "Settings" })).toBeVisible();
    for (const h of ["Shop", "Bank accounts", "Shipping", "Shipping schedule", "Payment", "Contact"]) {
      await expect(page.getByRole("heading", { level: 2, name: h, exact: true })).toBeVisible();
    }
  });

  test("every control has a label and the controls are at least 44px tall", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin/settings");
    await expect(page.getByLabel("Orders per day")).toHaveValue("20");
    const controls = page.locator("form input:not([type=hidden]):not(.sr-only), form textarea, form button");
    const n = await controls.count();
    expect(n).toBeGreaterThan(30);
    for (let i = 0; i < n; i++) {
      const c = controls.nth(i);
      const isCheckbox = (await c.getAttribute("type")) === "checkbox";
      const target = isCheckbox ? c.locator("xpath=ancestor::label[1]") : c; // a checkbox is tapped through its label
      const box = await target.boundingBox();
      if (!box) {
        expect(isCheckbox, `checkbox ${i} has no label to tap`).toBe(false);
        continue; // hidden control
      }
      const name = await c.evaluate((el) => (el as HTMLInputElement).labels?.length || el.getAttribute("aria-label") || el.textContent?.trim() || el.id);
      expect(name, `control ${i} has no accessible name`).toBeTruthy();
      expect(box.height, `control ${i} (${await c.getAttribute("name")}) is shorter than 44px`).toBeGreaterThanOrEqual(43.5);
    }
    for (const pill of await page.locator("fieldset label:has(input[type=checkbox].sr-only)").all()) {
      const box = (await pill.boundingBox())!;
      expect(box.height).toBeGreaterThanOrEqual(43.5);
      expect(box.width).toBeGreaterThanOrEqual(43.5);
    }
  });

  test("a bad value shows a message next to the field, focuses it, and sends nothing", async ({ page, request }) => {
    await page.goto("/admin/settings");
    let puts = 0;
    page.on("request", (r) => r.method() === "PUT" && r.url().includes("/api/admin/settings") && puts++);
    const cap = page.getByLabel("Orders per day");
    await cap.fill("0");
    await page.getByLabel("Order number prefix").fill("A1");
    await save(page).click();
    await expect(cap).toHaveAttribute("aria-invalid", "true");
    await expect(page.getByText("Enter a value between 1 and 1000.")).toBeVisible();
    await expect(page.getByText("Use 2 to 6 capital letters, no digits or spaces.")).toBeVisible();
    await expect(page.getByRole("alert").filter({ hasText: "2 fields need attention" })).toBeVisible();
    await expect(page.getByLabel("Order number prefix")).toBeFocused(); // first invalid field in page order
    // The message is tied to the field for screen readers.
    const described = await cap.getAttribute("aria-describedby");
    expect(described).toContain("daily_order_cap-err");
    expect(puts).toBe(0);
    expect((await get(request)).daily_order_cap).toBe(20);
    // Fixing the field clears its error on the next save.
    await cap.fill("25");
    await page.getByLabel("Order number prefix").fill("kopi");
    await save(page).click();
    await expect(page.getByText("Settings saved.")).toBeVisible();
    await expect(cap).not.toHaveAttribute("aria-invalid", "true");
    expect(puts).toBe(1);
    const stored = await get(request);
    expect([stored.daily_order_cap, stored.order_prefix]).toEqual([25, "KOPI"]);
  });

  test("cross-field rules: the instant window and the unique code ranges", async ({ page }) => {
    await page.goto("/admin/settings");
    await page.getByLabel("Window opens").fill("15:00");
    await page.getByLabel("Window closes").fill("09:00");
    await page.getByLabel("Normal range to").fill("2000");
    await save(page).click();
    await expect(page.getByText("The window must close after it opens.")).toBeVisible();
    await expect(page.getByText("The extended range must sit above the normal range.")).toBeVisible();
    await expect(page.getByLabel("Window closes")).toBeFocused();
  });

  test("a ship day group needs at least one day", async ({ page }) => {
    await page.goto("/admin/settings");
    const group = page.getByRole("group", { name: "Days that parcels ship" }).nth(1);
    for (const d of ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat"]) await group.getByText(d, { exact: true }).click();
    await save(page).click();
    await expect(page.getByText("Pick at least one day.")).toBeVisible();
    await expect(group.getByRole("checkbox").first()).toBeFocused();
  });

  test("saving persists everything, normalizes the WhatsApp number, and the public store stays free of bank details", async ({ page, request }) => {
    await page.goto("/admin/settings");
    await page.getByLabel("Announcement").fill("Closed on the 25th");
    await page.getByLabel("WhatsApp number").fill("0812-3456 7890");
    await page.getByLabel("PIRT / food permit number").fill("P-IRT 123");
    await page.getByLabel("Shop is open").uncheck();
    await save(page).click();
    await expect(page.getByText("Settings saved.")).toBeVisible();
    await expect(save(page)).toBeFocused();
    // The form now shows what the server stored.
    await expect(page.getByLabel("WhatsApp number")).toHaveValue("+6281234567890");
    await page.reload();
    await expect(page.getByLabel("Announcement")).toHaveValue("Closed on the 25th");
    await expect(page.getByLabel("Shop is open")).not.toBeChecked();
    await expect(page.getByLabel("PIRT / food permit number")).toHaveValue("P-IRT 123");

    const store = await request.get("/api/store");
    expect(store.status()).toBe(200);
    const body = await store.text();
    expect(body).not.toContain("bank_accounts");
    expect(body).not.toContain(ACCOUNT.account_number);
    const s = JSON.parse(body);
    expect([s.store_open, s.announcement, s.whatsapp_number]).toEqual([false, "Closed on the 25th", "+6281234567890"]);
  });

  test("bank accounts: add up to five, remove, and keep at least one", async ({ page, request }) => {
    await page.goto("/admin/settings");
    const add = page.getByRole("button", { name: "Add account" });
    await expect(page.getByRole("button", { name: "Remove account 1" })).toBeDisabled();
    for (let i = 2; i <= 5; i++) await add.click();
    await expect(add).toBeDisabled();
    await expect(page.getByText("Maximum of 5 accounts reached.")).toBeVisible();
    await expect(page.getByRole("group", { name: /^Account \d$/ })).toHaveCount(5);

    // Fill account 2 and leave 3..5 blank: blank rows are ignored.
    await page.getByLabel("Bank", { exact: true }).nth(1).fill("Mandiri");
    await page.getByLabel("Account number").nth(1).fill("987 654 321");
    await page.getByLabel("Account holder").nth(1).fill("Saipul Roastery");
    // Half-filled row 3 is an error, pointing at the missing parts.
    await page.getByLabel("Bank", { exact: true }).nth(2).fill("BNI");
    await save(page).click();
    await expect(page.getByText("This field is required.").first()).toBeVisible();
    await expect(page.getByLabel("Account holder").nth(2)).toBeFocused(); // first invalid field in reading order
    await expect(page.getByLabel("Account number").nth(2)).toHaveAttribute("aria-invalid", "true");
    await page.getByRole("button", { name: "Remove account 3" }).click();
    await expect(page.getByRole("group", { name: /^Account \d$/ })).toHaveCount(4);
    await expect(add).toBeEnabled();
    await page.getByRole("button", { name: "Remove account 3" }).click();
    await page.getByRole("button", { name: "Remove account 3" }).click();
    await save(page).click();
    await expect(page.getByText("Settings saved.")).toBeVisible();
    const stored = await get(request);
    expect(stored.bank_accounts).toEqual([ACCOUNT, { bank: "Mandiri", account_number: "987 654 321", account_name: "Saipul Roastery" }]);
    await expect(page.getByRole("group", { name: /^Account \d$/ })).toHaveCount(2);
    await put(request, { bank_accounts: [ACCOUNT] });
  });

  test("the origin area is found by search and stored by id", async ({ page, request }) => {
    await page.goto("/admin/settings");
    await expect(page.getByText("Chosen: FAKE-JKT-CILANDAK")).toBeVisible();
    await page.getByLabel("Search area (3+ letters)").fill("ab");
    await page.getByRole("button", { name: "Search", exact: true }).click();
    await expect(page.getByText("Type at least 3 characters.")).toBeVisible();
    await page.getByLabel("Search area (3+ letters)").fill("tebet");
    await page.keyboard.press("Enter"); // Enter searches; it must not submit the whole form
    await expect(page.getByRole("list", { name: "Matching areas" })).toBeVisible();
    await expect(page.getByText("Settings saved.")).toHaveCount(0);
    await page.getByRole("button", { name: /Use this area/ }).first().click();
    await expect(page.getByText(/^Chosen: Tebet/)).toBeVisible();
    await save(page).click();
    await expect(page.getByText("Settings saved.")).toBeVisible();
    expect((await get(request)).origin.area_id).toBe("FAKE-JKT-TEBET");
    // Rates now come from the new origin: the server accepted the id and the shop still quotes.
    await page.getByLabel("Search area (3+ letters)").fill("cilandak");
    await page.getByRole("button", { name: "Search", exact: true }).click();
    await page.getByRole("button", { name: /Use this area/ }).first().click();
    await save(page).click();
    await expect(page.getByText("Settings saved.")).toBeVisible();
  });

  test("a server-side rejection shows the message and keeps what was typed", async ({ page }) => {
    await page.goto("/admin/settings");
    await page.route("**/api/admin/settings", (route) =>
      route.request().method() === "PUT"
        ? route.fulfill({ status: 400, contentType: "application/json", body: JSON.stringify({ code: "validation", message: "daily_order_cap must be between 1 and 1000" }) })
        : route.continue(),
    );
    await page.getByLabel("Orders per day").fill("30");
    await save(page).click();
    const alert = page.getByRole("alert").filter({ hasText: "daily_order_cap must be between 1 and 1000" });
    await expect(alert).toBeVisible();
    await expect(alert).toBeFocused();
    await expect(page.getByLabel("Orders per day")).toHaveValue("30");
    await expect(save(page)).toBeEnabled();
  });

  test("Indonesian: labels, hints, and errors switch language", async ({ page }) => {
    await page.context().addCookies([{ name: "lang", value: "id", url: page.url() === "about:blank" ? "http://127.0.0.1:3191" : page.url() }]);
    await page.goto("/admin/settings");
    await expect(page.getByRole("heading", { level: 1, name: "Pengaturan" })).toBeVisible();
    for (const h of ["Toko", "Rekening", "Pengiriman", "Jadwal kirim", "Pembayaran", "Kontak"]) {
      await expect(page.getByRole("heading", { level: 2, name: h, exact: true })).toBeVisible();
    }
    await page.getByLabel("Pesanan per hari").fill("0");
    await page.getByRole("button", { name: "Simpan pengaturan" }).click();
    await expect(page.getByText("Masukkan nilai antara 1 dan 1000.")).toBeVisible();
    await page.context().clearCookies({ name: "lang" });
  });

  test("screenshots: desktop and mobile render tidily", async ({ page }, testInfo) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin/settings");
    await expect(page.getByLabel("Orders per day")).toBeVisible();
    await page.screenshot({ path: testInfo.outputPath("settings-desktop.png"), fullPage: true });
    // No horizontal scroll at either width.
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.reload();
    await expect(page.getByLabel("Orders per day")).toBeVisible();
    await page.screenshot({ path: testInfo.outputPath("settings-mobile.png"), fullPage: true });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    console.log("SCREENSHOTS", testInfo.outputPath("settings-desktop.png"), testInfo.outputPath("settings-mobile.png"));
  });
});

test("[ADM-05] the settings API needs a session and a CSRF token", async ({ playwright, baseURL }) => {
  const anon = await playwright.request.newContext({ baseURL, storageState: { cookies: [], origins: [] } });
  expect((await anon.get("/api/admin/settings")).status()).toBe(401);
  expect((await anon.put("/api/admin/settings", { data: { daily_order_cap: 5 } })).status()).toBe(401);
  await anon.dispose();
});

test("[ADM-05] PUT without CSRF is refused and an unknown key is a 400 that changes nothing", async ({ request }) => {
  expect((await request.put("/api/admin/settings", { data: { daily_order_cap: 5 } })).status()).toBe(403);
  expect((await put(request, { daily_order_cap: 5, nope: 1 })).status()).toBe(400);
  expect((await get(request)).daily_order_cap).toBe(20);
});
