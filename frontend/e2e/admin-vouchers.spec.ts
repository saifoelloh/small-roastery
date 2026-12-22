import { expect, request as pwRequest, test, type APIRequestContext, type Page, type Route } from "@playwright/test";
import type { Voucher, VoucherInput } from "../lib/voucher-form";
import { placeOrder, putSettings, type Buyer } from "./order-flow";
import { csrf, seedStocked } from "./seed";
import { noOverflow, textContrast, touchTargets } from "./ui-checks";

// Real API in PROVIDER_MODE=fake. One real order (placed on the API over ::1, its own rate-limit bucket) uses a voucher so the
// "used" rules come from the server. The one race (a voucher looking unused in the list while the server knows better) rewrites the list response.
const SHOTS = process.env.ADMIN_VOUCHER_SHOTS;
const BUYER: Buyer = { name: "Rina Voucher", phone: "081377788899", email: "rina.voucher@example.com", address: "Jl. Tebet Barat Dalam No. 3, RT 1/RW 2" };
const USED = "E2EUSED";

let api: APIRequestContext;

const base = (over: Partial<VoucherInput> & { code: string }): VoucherInput => ({
  type: "FIXED", percent: null, amount_idr: 5000, max_discount_idr: null, min_spend_idr: 0, starts_at: null, ends_at: null, max_total_uses: null, max_per_buyer: null, is_active: true, ...over,
});
async function make(request: APIRequestContext, over: Partial<VoucherInput> & { code: string }): Promise<Voucher> {
  const res = await request.post("/api/admin/vouchers", { headers: await csrf(request), data: base(over) });
  expect(res.status(), await res.text()).toBe(201);
  return res.json();
}
const find = async (request: APIRequestContext, code: string): Promise<Voucher | undefined> =>
  ((await (await request.get(`/api/admin/vouchers?q=${code}&page_size=100`)).json()).items as Voucher[]).find((v) => v.code === code);

const list = (page: Page) => page.getByRole("list", { name: "Voucher" });
const row = (page: Page, code: string) => list(page).getByRole("listitem").filter({ hasText: code });
const alert = (page: Page) => page.getByRole("main").getByRole("alert");
const said = (page: Page, text: string) => page.getByRole("main").getByRole("status").filter({ hasText: text });

async function shots(page: Page, name: string) {
  if (!SHOTS) return;
  for (const w of [1280, 390]) {
    await page.setViewportSize({ width: w, height: w === 1280 ? 900 : 844 });
    await page.screenshot({ path: `${SHOTS}/${w}-${name}.png`, fullPage: true });
  }
}
async function checks(page: Page, label: string) {
  for (const w of [1280, 390]) {
    await page.setViewportSize({ width: w, height: w === 1280 ? 900 : 844 });
    await noOverflow(page, `${label} ${w}`);
    await touchTargets(page, `${label} ${w}`);
    await textContrast(page, `${label} ${w}`);
  }
}
/** Counts voucher writes so "sends nothing" can be asserted. */
function writes(page: Page) {
  const seen: string[] = [];
  page.on("request", (r) => r.method() !== "GET" && r.url().includes("/api/admin/vouchers") && seen.push(r.method()));
  return seen;
}

test.beforeAll(async ({ request }, info) => {
  const [product] = await seedStocked(request, "vch", 1, "Voucher Coffee");
  await putSettings(request, {
    bank_accounts: [{ bank: "BCA", account_number: "123 456 7890", account_name: "Small Roastery" }],
    origin: { area_id: "FAKE-JKT-CILANDAK", address: "Jl. Kopi 1" },
    daily_order_cap: 50,
    store_open: true,
    flat_rate_fallback: { enabled: false, cost_idr: 0, label: "Tarif flat" },
  });
  const origin = new URL(process.env.API_ORIGIN ?? String(info.project.use.baseURL));
  if (process.env.API_ORIGIN) origin.hostname = "[::1]";
  api = await pwRequest.newContext({ baseURL: origin.origin });
  // A failing test restarts the worker and reruns this hook; the used voucher and its one order must not be made twice.
  if (!(await find(request, USED))) {
    await make(request, { code: USED, amount_idr: 5000, max_total_uses: 5 });
    const order = await placeOrder(api, product, BUYER, { voucher: USED });
    expect(order.discount_idr).toBe(5000);
  }
  expect((await find(request, USED))?.used_count).toBe(1);
});
test.afterAll(async () => {
  await api?.dispose();
});

test.describe("[ADM-04][DSC-01][DSC-02] admin vouchers: create and edit", () => {
  test("creates a percent voucher with every attribute; the API stores Jakarta time as UTC", async ({ page, request }) => {
    await page.goto("/admin/vouchers/new");
    await expect(page.getByRole("heading", { level: 1, name: "New voucher" })).toBeVisible();
    await page.getByLabel("Code").fill("e2e-pct10");
    await page.getByLabel("Type").selectOption("PERCENT");
    await page.getByLabel("Percent", { exact: true }).fill("10");
    await page.getByLabel("Maximum discount (Rp)").fill("20000");
    await page.getByLabel("Minimum spend (Rp)").fill("100000");
    await page.getByLabel("Total quota").fill("50");
    await page.getByLabel("Limit per buyer").fill("2");
    await page.getByLabel("Starts").fill("2030-01-01T10:00");
    await page.getByLabel("Ends").fill("2030-02-01T10:00");
    await shots(page, "form-filled");
    await page.getByRole("button", { name: "Create voucher" }).click();
    await expect(page).toHaveURL(/\/admin\/vouchers\/[0-9a-f-]{36}\?created=1$/);
    await expect(said(page, "Voucher created")).toBeVisible();
    const v = (await find(request, "E2E-PCT10"))!;
    expect(v).toMatchObject({ type: "PERCENT", percent: 10, amount_idr: null, max_discount_idr: 20000, min_spend_idr: 100000, max_total_uses: 50, max_per_buyer: 2, is_active: true, used_count: 0 });
    expect(Date.parse(v.starts_at!)).toBe(Date.parse("2030-01-01T03:00:00Z")); // the API may answer in +07:00
    expect(Date.parse(v.ends_at!)).toBe(Date.parse("2030-02-01T03:00:00Z"));
    await expect(page.getByLabel("Code")).toHaveValue("E2E-PCT10");
    await expect(page.getByLabel("Starts")).toHaveValue("2030-01-01T10:00");
  });

  test("shows only the fields that belong to the chosen type, and sends the rest as null", async ({ page, request }) => {
    await page.goto("/admin/vouchers/new");
    const percent = page.getByLabel("Percent", { exact: true });
    const amount = page.getByLabel("Amount (Rp)");
    const cap = page.getByLabel("Maximum discount (Rp)");
    await page.getByLabel("Type").selectOption("FIXED");
    await expect(amount).toBeVisible();
    await expect(percent).toHaveCount(0);
    await expect(cap).toHaveCount(0);
    await page.getByLabel("Type").selectOption("SHIPPING");
    await expect(cap).toBeVisible();
    await expect(amount).toHaveCount(0);
    await expect(percent).toHaveCount(0);
    await page.getByLabel("Type").selectOption("PERCENT");
    await expect(percent).toBeVisible();
    await expect(cap).toBeVisible();
    await expect(amount).toHaveCount(0);
    await page.getByLabel("Type").selectOption("FIXED");
    await page.getByLabel("Code").fill("E2E-FIX15");
    await amount.fill("15000");
    await page.getByRole("button", { name: "Create voucher" }).click();
    await expect(page).toHaveURL(/\/admin\/vouchers\/[0-9a-f-]{36}\?created=1$/);
    expect(await find(request, "E2E-FIX15")).toMatchObject({ type: "FIXED", percent: null, amount_idr: 15000, max_discount_idr: null });
  });

  test("creates a shipping voucher without a cap", async ({ page, request }) => {
    await page.goto("/admin/vouchers/new");
    await page.getByLabel("Code").fill("E2E-SHIP");
    await page.getByLabel("Type").selectOption("SHIPPING");
    await page.getByRole("button", { name: "Create voucher" }).click();
    await expect(page).toHaveURL(/\/admin\/vouchers\/[0-9a-f-]{36}\?created=1$/);
    expect(await find(request, "E2E-SHIP")).toMatchObject({ type: "SHIPPING", max_discount_idr: null, percent: null, amount_idr: null });
  });

  test("validation: bad input is explained field by field, focus goes to the first problem, and nothing is sent", async ({ page }) => {
    const seen = writes(page);
    await page.goto("/admin/vouchers/new");
    await page.getByRole("button", { name: "Create voucher" }).click();
    await expect(alert(page)).toContainText("Fix 2 fields below"); // code, and the amount of the default type
    await expect(page.getByLabel("Code")).toBeFocused();
    await expect(page.getByLabel("Code")).toHaveAttribute("aria-invalid", "true");
    await expect(page.getByLabel("Code")).toHaveAccessibleDescription(/Enter a code/);

    await page.getByLabel("Code").fill("bad code!");
    await page.getByLabel("Type").selectOption("PERCENT");
    await page.getByLabel("Percent", { exact: true }).fill("101");
    await page.getByLabel("Total quota").fill("1.5");
    await expect(page.getByLabel("Total quota"), "a decimal cannot be entered").toHaveValue("");
    await page.getByLabel("Total quota").fill("0");
    await page.getByLabel("Starts").fill("2030-02-01T10:00");
    await page.getByLabel("Ends").fill("2030-01-01T10:00");
    await page.getByRole("button", { name: "Create voucher" }).click();
    await expect(alert(page)).toContainText("Fix 4 fields below");
    await expect(page.getByLabel("Code")).toBeFocused();
    await expect(page.getByLabel("Code")).toHaveAccessibleDescription(/letters, numbers/i);
    await expect(page.getByLabel("Percent", { exact: true })).toHaveAccessibleDescription(/between 1 and 100/);
    await expect(page.getByLabel("Total quota")).toHaveAccessibleDescription(/between 1 and/i);
    await expect(page.getByLabel("Ends")).toHaveAccessibleDescription(/after the start/i);
    await shots(page, "form-errors");

    await page.getByLabel("Code").fill("ok-code");
    await expect(page.getByLabel("Code")).not.toHaveAttribute("aria-invalid", "true");
    expect(seen).toEqual([]);
  });

  test("a code that already exists is refused by the server with a clear message", async ({ page, request }) => {
    await make(request, { code: "E2E-DUP" });
    await page.goto("/admin/vouchers/new");
    await page.getByLabel("Code").fill("e2e-dup");
    await page.getByLabel("Amount (Rp)").fill("1000");
    await page.getByRole("button", { name: "Create voucher" }).click();
    await expect(alert(page)).toContainText("A voucher with this code already exists");
    await expect(page).toHaveURL(/\/admin\/vouchers\/new$/);
  });

  test("an unused voucher can change code and type", async ({ page, request }) => {
    const v = await make(request, { code: "E2E-EDIT", amount_idr: 3000 });
    await page.goto(`/admin/vouchers/${v.id}`);
    await expect(page.getByRole("heading", { level: 1, name: "Edit voucher" })).toBeVisible();
    await expect(page.getByLabel("Code")).toBeEditable();
    await expect(page.getByLabel("Type")).toBeEnabled();
    await page.getByLabel("Code").fill("E2E-EDITED");
    await page.getByLabel("Type").selectOption("PERCENT");
    await page.getByLabel("Percent", { exact: true }).fill("5");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(said(page, "Changes saved")).toBeVisible();
    expect(await find(request, "E2E-EDITED")).toMatchObject({ id: v.id, type: "PERCENT", percent: 5, amount_idr: null });
  });

  test("a used voucher keeps its code and type, still lets other fields change, and explains why", async ({ page, request }) => {
    const v = (await find(request, USED))!;
    await page.goto(`/admin/vouchers/${v.id}`);
    await expect(page.getByLabel("Code")).toHaveAttribute("readonly", "");
    await expect(page.getByLabel("Type")).toBeDisabled();
    await expect(page.getByText("used 1 time", { exact: false })).toBeVisible();
    await page.getByLabel("Amount (Rp)").fill("6000");
    await page.getByLabel("Total quota").fill("9");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(said(page, "Changes saved")).toBeVisible();
    expect(await find(request, USED)).toMatchObject({ code: USED, type: "FIXED", amount_idr: 6000, max_total_uses: 9, used_count: 1 });
    await shots(page, "form-used");
  });

  test("a quota below what was already used is caught before sending", async ({ page, request }) => {
    const v = await make(request, { code: "E2E-BELOW", max_total_uses: 5 });
    await page.route(`**/api/admin/vouchers/${v.id}`, async (route: Route) => {
      if (route.request().method() !== "GET") return route.fallback();
      const res = await route.fetch();
      await route.fulfill({ response: res, json: { ...(await res.json()), used_count: 3 } });
    });
    const seen = writes(page);
    await page.goto(`/admin/vouchers/${v.id}`);
    await page.getByLabel("Total quota").fill("2");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(page.getByLabel("Total quota")).toHaveAccessibleDescription(/at least 3/);
    expect(seen).toEqual([]);
  });

  test("an unknown voucher says so and offers the way back", async ({ page }) => {
    await page.goto("/admin/vouchers/00000000-0000-4000-8000-000000000000");
    await expect(page.getByRole("main")).toContainText("Voucher not found");
    await expect(page.getByRole("link", { name: "Back to vouchers" })).toHaveAttribute("href", "/admin/vouchers");
  });
});

test.describe("[ADM-04][DSC-03][ADM-09] admin vouchers: list", () => {
  test("shows the offer, conditions, usage and state of each voucher in words", async ({ page, request }) => {
    await make(request, { code: "E2E-LST1", type: "PERCENT", percent: 15, amount_idr: null, max_discount_idr: 25000, min_spend_idr: 120000, max_total_uses: 40, max_per_buyer: 1, starts_at: "2030-01-01T03:00:00Z", ends_at: "2030-03-01T03:00:00Z" });
    await make(request, { code: "E2E-LST2", type: "SHIPPING", amount_idr: null, is_active: false });
    await make(request, { code: "E2E-LST3", type: "FIXED", amount_idr: 7000, ends_at: "2020-01-01T00:00:00Z" });
    await make(request, { code: "E2E-LST4", type: "FIXED", amount_idr: 7000, max_total_uses: 1 });
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin/vouchers?q=E2E-LST");
    const a = row(page, "E2E-LST1");
    await expect(a).toContainText("15% off, up to Rp 25,000");
    await expect(a).toContainText("Min. spend Rp 120,000");
    await expect(a).toContainText("Used 0 of 40");
    await expect(a).toContainText("1 per buyer");
    await expect(a).toContainText(/1 Jan 2030.*10:00/);
    await expect(a).toContainText("Not started");
    await expect(row(page, "E2E-LST2")).toContainText("Free shipping");
    await expect(row(page, "E2E-LST2")).toContainText("Switched off");
    await expect(row(page, "E2E-LST2")).toContainText("No minimum");
    await expect(row(page, "E2E-LST3")).toContainText("Rp 7,000 off");
    await expect(row(page, "E2E-LST3")).toContainText("Expired");
    await expect(row(page, "E2E-LST4")).toContainText("Active");
    const used = row(page, USED);
    await page.goto(`/admin/vouchers?q=${USED}`);
    await expect(used).toContainText(/Used 1 of (5|9)/);
    await shots(page, "list");
  });

  test("filters by status, searches by code, and keeps its state in the URL", async ({ page, request }) => {
    await make(request, { code: "E2E-FLT-ON" });
    await make(request, { code: "E2E-FLT-OFF", is_active: false });
    await page.goto("/admin/vouchers?q=E2E-FLT");
    await expect(row(page, "E2E-FLT-ON")).toBeVisible();
    await expect(row(page, "E2E-FLT-OFF")).toBeVisible();
    const tabs = page.getByRole("navigation", { name: "Voucher status" });
    await expect(tabs.getByRole("link", { name: "All" })).toHaveAttribute("aria-current", "page");
    await tabs.getByRole("link", { name: "Inactive", exact: true }).click();
    await expect(page).toHaveURL(/status=inactive/);
    await expect(page).toHaveURL(/q=E2E-FLT/);
    await expect(row(page, "E2E-FLT-OFF")).toBeVisible();
    await expect(row(page, "E2E-FLT-ON")).toHaveCount(0);
    await page.reload();
    await expect(tabs.getByRole("link", { name: "Inactive", exact: true })).toHaveAttribute("aria-current", "page");
    await tabs.getByRole("link", { name: "Active", exact: true }).click();
    await expect(row(page, "E2E-FLT-ON")).toBeVisible();
    await expect(row(page, "E2E-FLT-OFF")).toHaveCount(0);

    await page.getByRole("searchbox", { name: "Search vouchers" }).fill("no-such-code-xyz");
    await page.getByRole("button", { name: "Search", exact: true }).click();
    await expect(page).toHaveURL(/q=no-such-code-xyz/);
    await expect(page.getByRole("main")).toContainText("No vouchers match");
    await page.getByRole("link", { name: "Clear search" }).click();
    await expect(page).not.toHaveURL(/q=/);
  });

  test("pages in the database: page size, numbered pages, and an out-of-range page offers the last one", async ({ page, request }) => {
    for (let i = 1; i <= 12; i++) await make(request, { code: `E2E-PG${String(i).padStart(2, "0")}` });
    await page.goto("/admin/vouchers?q=E2E-PG&size=10");
    await expect(page.getByRole("main").getByRole("status")).toContainText("Showing 1–10 of 12");
    await expect(list(page).getByRole("listitem")).toHaveCount(10);
    await page.getByRole("navigation", { name: "Pages" }).getByRole("link", { name: "Page 2", exact: true }).click();
    await expect(page).toHaveURL(/page=2/);
    await expect(list(page).getByRole("listitem")).toHaveCount(2);
    await page.goto("/admin/vouchers?q=E2E-PG&size=10&page=9");
    await expect(page.getByRole("main")).toContainText("past the end");
    await page.getByRole("link", { name: "Go to the last page" }).click();
    await expect(page).toHaveURL(/page=2/);
    await expect(list(page).getByRole("listitem")).toHaveCount(2);
  });

  test("deactivate and activate from the list change the real voucher", async ({ page, request }) => {
    await make(request, { code: "E2E-TOG" });
    await page.goto("/admin/vouchers?q=E2E-TOG");
    await row(page, "E2E-TOG").getByRole("button", { name: "Deactivate E2E-TOG" }).click();
    await expect(said(page, "E2E-TOG deactivated")).toBeVisible();
    await expect(row(page, "E2E-TOG")).toContainText("Switched off");
    expect((await find(request, "E2E-TOG"))?.is_active).toBe(false);
    await row(page, "E2E-TOG").getByRole("button", { name: "Activate E2E-TOG" }).click();
    await expect(said(page, "E2E-TOG activated")).toBeVisible();
    await expect(row(page, "E2E-TOG")).toContainText("Active");
    expect((await find(request, "E2E-TOG"))?.is_active).toBe(true);
  });

  test("an unused voucher is deleted only after a confirmation that can be cancelled", async ({ page, request }) => {
    await make(request, { code: "E2E-DEL" });
    await page.goto("/admin/vouchers?q=E2E-DEL");
    const r = row(page, "E2E-DEL");
    await r.getByRole("button", { name: "Delete E2E-DEL" }).click();
    await expect(r).toContainText("Delete E2E-DEL? This cannot be undone.");
    await expect(r.getByRole("button", { name: "Cancel" })).toBeFocused();
    await shots(page, "list-confirm");
    await r.getByRole("button", { name: "Cancel" }).click();
    await expect(r.getByRole("button", { name: "Delete E2E-DEL" })).toBeFocused();
    expect(await find(request, "E2E-DEL")).toBeTruthy();
    await r.getByRole("button", { name: "Delete E2E-DEL" }).click();
    await r.getByRole("button", { name: "Yes, delete" }).click();
    await expect(said(page, "E2E-DEL deleted")).toBeVisible();
    await expect(r).toHaveCount(0);
    expect(await find(request, "E2E-DEL")).toBeUndefined();
  });

  test("a used voucher offers no delete, only deactivate; the server's 409 is explained if it is attempted anyway", async ({ page, request }) => {
    await page.goto(`/admin/vouchers?q=${USED}`);
    const r = row(page, USED);
    await expect(r.getByRole("button", { name: `Delete ${USED}` })).toHaveCount(0);
    await expect(r).toContainText("Used vouchers cannot be deleted");
    await expect(r.getByRole("button", { name: `Deactivate ${USED}` })).toBeVisible();

    // The list is made to claim the voucher is unused; the delete itself still goes to the real API and gets its real 409.
    await page.route(/\/api\/admin\/vouchers\?/, async (route: Route) => {
      const res = await route.fetch();
      const body = await res.json();
      await route.fulfill({ response: res, json: { ...body, items: body.items.map((v: Voucher) => ({ ...v, used_count: 0 })) } });
    });
    await page.reload();
    await row(page, USED).getByRole("button", { name: `Delete ${USED}` }).click();
    await row(page, USED).getByRole("button", { name: "Yes, delete" }).click();
    await expect(alert(page)).toContainText("has been used, so it cannot be deleted");
    expect(await find(request, USED)).toBeTruthy();

    await page.unrouteAll({ behavior: "wait" });
    await page.reload();
    await row(page, USED).getByRole("button", { name: `Deactivate ${USED}` }).click();
    await expect(said(page, `${USED} deactivated`)).toBeVisible();
    expect(await find(request, USED)).toMatchObject({ is_active: false, used_count: 1 });
    await row(page, USED).getByRole("button", { name: `Activate ${USED}` }).click();
    await expect(said(page, `${USED} activated`)).toBeVisible();
  });

  test("an empty list and a failed load are explained", async ({ page }) => {
    await page.route(/\/api\/admin\/vouchers\?/, (route) => route.fulfill({ json: { items: [], total: 0, page: 1, page_size: 20 } }));
    await page.goto("/admin/vouchers");
    await expect(page.getByRole("main")).toContainText("No vouchers yet");
    const add = page.getByRole("main").getByRole("link", { name: "New voucher" });
    await expect(add).toHaveCount(2); // the header button and the empty state
    for (const i of [0, 1]) await expect(add.nth(i)).toHaveAttribute("href", "/admin/vouchers/new");
    await shots(page, "list-empty");
    await page.unrouteAll({ behavior: "wait" });
    let fail = true;
    await page.route(/\/api\/admin\/vouchers\?/, (route) => (fail ? route.fulfill({ status: 500, json: { code: "internal", message: "boom" } }) : route.fallback()));
    await page.goto("/admin/vouchers");
    await expect(alert(page)).toContainText("Could not load vouchers");
    fail = false;
    await alert(page).getByRole("button", { name: "Try again" }).click();
    await expect(list(page)).toBeVisible();
  });

  test("the Indonesian console labels the voucher screens", async ({ page, context, baseURL }) => {
    await context.addCookies([{ name: "lang", value: "id", url: baseURL! }]);
    await page.goto("/admin/vouchers?q=E2E-LST");
    await expect(page.getByRole("heading", { level: 1, name: "Diskon" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Voucher baru" })).toBeVisible();
    await expect(row(page, "E2E-LST2")).toContainText("Gratis ongkir");
    await expect(row(page, "E2E-LST2")).toContainText("Dimatikan");
    await page.goto("/admin/vouchers/new");
    await expect(page.getByRole("button", { name: "Buat voucher" })).toBeVisible();
    await context.clearCookies({ name: "lang" });
  });
});

test.describe("[ADM-02] admin vouchers: layout at 1280 and 390", () => {
  test("list, new form and edit form: no overflow, 44px targets, AA contrast", async ({ page, request }) => {
    const v = (await find(request, USED))!;
    await page.goto("/admin/vouchers?q=E2E");
    await expect(list(page)).toBeVisible();
    await checks(page, "list");
    await page.getByRole("button", { name: /^Delete E2E-/ }).first().click();
    await checks(page, "list confirm");
    await page.goto("/admin/vouchers/new");
    await page.getByLabel("Type").selectOption("PERCENT");
    await page.getByRole("button", { name: "Create voucher" }).click();
    await expect(alert(page)).toBeVisible();
    await checks(page, "new with errors");
    await page.goto(`/admin/vouchers/${v.id}`);
    await expect(page.getByLabel("Code")).toHaveValue(USED);
    await checks(page, "edit used");
  });
});
