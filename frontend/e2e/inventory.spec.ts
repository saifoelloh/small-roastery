import { type APIRequestContext, type Page, expect, test } from "@playwright/test";

test.describe.configure({ mode: "serial" });

const SUPPLIER = "Kebun Jaya E2E";
const PRODUCT = "E2E Inventory Filter";
const today = new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Jakarta" });

async function csrf(request: APIRequestContext): Promise<string> {
  return (await (await request.get("/api/admin/me")).json()).csrf_token;
}
const lotId = async (request: APIRequestContext) => (await (await request.get(`/api/admin/green-lots?q=${encodeURIComponent(SUPPLIER)}`)).json()).items[0].id as string;
const lotNow = async (request: APIRequestContext) => (await (await request.get(`/api/admin/green-lots?q=${encodeURIComponent(SUPPLIER)}`)).json()).items[0];
const batches = async (request: APIRequestContext) => (await (await request.get("/api/admin/batches?page_size=100")).json()).items as { id: string; status: string; green_g: number; roasted_g: number | null; product_name: string }[];
const report = async (request: APIRequestContext) => (await request.get("/api/admin/inventory/report?include_empty=true")).json();
const myBatch = async (request: APIRequestContext) => (await report(request)).batches.find((b: { product_name: string }) => b.product_name === PRODUCT).batch_id as string;

/** Counts API writes so "sends nothing" can be asserted. */
function writes(page: Page, path: string) {
  const seen: string[] = [];
  page.on("request", (r) => r.method() !== "GET" && r.url().includes(path) && seen.push(r.method()));
  return seen;
}

const lotList = (page: Page) => page.getByRole("list", { name: "Recorded lots" });
const batchRow = (page: Page, text: string | RegExp) => page.getByRole("list", { name: "Batches" }).getByRole("listitem").filter({ hasText: text });
const summary = (page: Page) => page.getByRole("alert").filter({ hasText: /needs? attention/ });

test.beforeAll(async ({ request }) => {
  const res = await request.post("/api/admin/products", {
    headers: { "X-CSRF-Token": await csrf(request) },
    data: { slug: "e2e-inventory-filter", name: PRODUCT, type: "FILTER", series: "DAILY", origin: "Test", process: "Washed", tasting_notes: "Sweet", variants: [{ weight_g: 200, price_idr: 90000 }] },
  });
  expect([201, 409]).toContain(res.status());
});

test.describe("[ADM-04] inventory navigation", () => {
  test("the three stock items are links and mark the current page", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin");
    const nav = page.getByRole("navigation", { name: "Admin" });
    for (const [name, url, h1] of [
      ["Green bean lots", /\/admin\/green-lots$/, "Green bean lots"],
      ["Roast batches", /\/admin\/batches$/, "Roast batches"],
      ["Roasted stock", /\/admin\/stock$/, "Roasted stock"],
    ] as const) {
      await nav.getByRole("link", { name }).click();
      await expect(page).toHaveURL(url);
      await expect(nav.getByRole("link", { name })).toHaveAttribute("aria-current", "page");
      await expect(page.getByRole("heading", { level: 1, name: h1 })).toBeVisible();
    }
  });
});

test.describe("[INV-01] green lots", () => {
  test("a lot is recorded and listed with weight in kg, price, and what is left", async ({ page, request }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin/green-lots");
    await expect(page.getByLabel("Date received")).toHaveValue(today);
    await page.getByLabel("Supplier", { exact: true }).fill(SUPPLIER);
    await page.getByLabel("Weight (kg)").fill("60");
    await page.getByLabel("Price per kg (Rp)").fill("120000");
    await page.getByRole("button", { name: "Save lot" }).click();
    await expect(page.getByRole("status").filter({ hasText: "Lot saved." })).toBeVisible();
    const row = lotList(page).getByRole("listitem").filter({ hasText: SUPPLIER });
    await expect(row).toContainText("60,000 g");
    await expect(row).toContainText("Rp 120,000");
    await page.screenshot({ path: test.info().outputPath("green-lots-desktop.png"), fullPage: true });
    const stored = await lotNow(request);
    expect([stored.weight_g, stored.price_per_kg_idr, stored.remaining_g]).toEqual([60000, 120000, 60000]);
  });

  test("bad values show messages next to the fields, focus the first one, and send nothing", async ({ page }) => {
    await page.goto("/admin/green-lots");
    const posted = writes(page, "/api/admin/green-lots");
    await page.getByLabel("Supplier", { exact: true }).fill("   ");
    await page.getByLabel("Weight (kg)").fill("0");
    await page.getByRole("button", { name: "Save lot" }).click();
    await expect(summary(page)).toContainText("3 fields need attention");
    await expect(page.getByLabel("Supplier", { exact: true })).toBeFocused();
    await expect(page.getByLabel("Supplier", { exact: true })).toHaveAttribute("aria-invalid", "true");
    await expect(page.getByLabel("Price per kg (Rp)")).toHaveAttribute("aria-invalid", "true");
    expect(await page.getByLabel("Weight (kg)").getAttribute("aria-describedby")).toContain("weight_kg-err");
    // A dot cannot be entered in the kg field, so the refused value leaves the old one.
    await page.getByLabel("Weight (kg)").fill("1.0005");
    await expect(page.getByLabel("Weight (kg)")).toHaveValue("0");
    expect(posted).toEqual([]);
  });

  test("search runs on the server and an unknown name explains itself", async ({ page }) => {
    await page.goto("/admin/green-lots");
    const req = page.waitForRequest((r) => r.url().includes("/api/admin/green-lots?") && r.url().includes("q=Kebun"));
    await page.getByLabel("Search supplier").fill("Kebun");
    await req;
    await expect(lotList(page).getByRole("listitem")).toHaveCount(1);
    await page.getByLabel("Search supplier").fill("zzzz-none");
    await expect(page.getByText("No lot matches this search.")).toBeVisible();
    await expect(page).toHaveURL(/q=zzzz-none/);
  });
});

test.describe("[INV-02] roast batches", () => {
  test("planning shows the expected yield and adds no sellable stock (INV-03)", async ({ page, request }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin/batches");
    await page.getByLabel("Green lot").selectOption(await lotId(request));
    await expect(page.getByText("Left in this lot: 60,000 g")).toBeVisible();
    await page.getByLabel("Product").selectOption({ label: PRODUCT });
    await page.getByLabel("Green weight (g)").fill("5000");
    await page.getByLabel("Profile (optional)").fill("Light 9:30");
    await page.getByRole("button", { name: "Plan batch" }).click();
    await expect(page.getByRole("status").filter({ hasText: "Batch planned." })).toBeVisible();
    const row = batchRow(page, PRODUCT);
    await expect(row).toContainText("Planned");
    await expect(row).toContainText("5,000 g");
    await expect(row).toContainText("4,250 g"); // expected yield at the default 15% shrink
    await page.screenshot({ path: test.info().outputPath("batches-planned-desktop.png"), fullPage: true });
    const r = await report(request);
    expect(r.batches.filter((b: { product_name: string }) => b.product_name === PRODUCT)).toHaveLength(0);
    expect((await lotNow(request)).remaining_g).toBe(55000);
  });

  test("[INV-06] green above what the lot has left is refused before sending; a server refusal is shown too", async ({ page, request }) => {
    await page.goto("/admin/batches");
    const posted = writes(page, "/api/admin/batches");
    await page.getByLabel("Green lot").selectOption(await lotId(request));
    await page.getByLabel("Product").selectOption({ label: PRODUCT });
    await page.getByLabel("Green weight (g)").fill("55001");
    await page.getByRole("button", { name: "Plan batch" }).click();
    await expect(page.getByText("Only 55,000 g is left in this lot.")).toBeVisible();
    await expect(page.getByLabel("Green weight (g)")).toBeFocused();
    await expect(summary(page)).toContainText("1 field needs attention");
    expect(posted).toEqual([]);

    await page.route("**/api/admin/batches", (route) =>
      route.request().method() === "POST" ? route.fulfill({ status: 409, contentType: "application/json", body: JSON.stringify({ code: "conflict", message: "lot has only 100 g of green left" }) }) : route.continue(),
    );
    await page.getByLabel("Green weight (g)").fill("55000");
    await page.getByRole("button", { name: "Plan batch" }).click();
    const alert = page.getByRole("alert").filter({ hasText: "lot has only 100 g of green left" });
    await expect(alert).toBeVisible();
    await expect(alert).toBeFocused();
    await expect(page.getByLabel("Green weight (g)")).toHaveValue("55000");
  });

  test("[INV-04][INV-05] completing records the roasted weight, shows the shrink, and puts stock on hand", async ({ page, request }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin/batches");
    const row = batchRow(page, PRODUCT);
    const posted = writes(page, "/complete");
    await row.getByRole("button", { name: /^Complete batch/ }).click();
    await expect(page.getByLabel("Roast date")).toHaveValue(today);
    // Too much: refused locally.
    await page.getByLabel("Roasted weight (g)").fill("5001");
    await page.getByRole("button", { name: "Save result" }).click();
    await expect(page.getByText("Cannot be more than the green weight (5,000 g).")).toBeVisible();
    await expect(page.getByLabel("Roasted weight (g)")).toBeFocused();
    expect(posted).toEqual([]);
    // Valid: live shrink preview, then save.
    await page.getByLabel("Roasted weight (g)").fill("4250");
    await expect(page.getByRole("status").filter({ hasText: "Shrink 15%" })).toBeVisible();
    await page.screenshot({ path: test.info().outputPath("batches-complete-desktop.png"), fullPage: true });
    await page.getByRole("button", { name: "Save result" }).click();
    await expect(row).toContainText("Roasted");
    await expect(row).toContainText("Shrink 15%");
    await expect(row.getByRole("button", { name: /^Complete batch/ })).toHaveCount(0);
    expect(posted).toEqual(["POST"]);
    const b = (await batches(request)).find((x) => x.product_name === PRODUCT)!;
    expect([b.status, b.roasted_g]).toEqual(["ROASTED", 4250]);
    const r = await report(request);
    expect(r.batches.find((x: { product_name: string }) => x.product_name === PRODUCT).on_hand_g).toBe(4250);
  });

  test("a planned batch can be cancelled after a confirmation, which gives the green back to the lot", async ({ page, request }) => {
    await page.goto("/admin/batches");
    await page.getByLabel("Green lot").selectOption(await lotId(request));
    await page.getByLabel("Product").selectOption({ label: PRODUCT });
    await page.getByLabel("Green weight (g)").fill("1000");
    await page.getByLabel("Profile (optional)").fill("e2e-cancel");
    await page.getByRole("button", { name: "Plan batch" }).click();
    const row = batchRow(page, "e2e-cancel");
    await expect(row).toHaveCount(1);
    await expect(row).toContainText("Planned");
    expect((await lotNow(request)).remaining_g).toBe(54000);
    await row.getByRole("button", { name: /^Cancel batch/ }).click();
    await row.getByRole("button", { name: "Keep batch" }).click();
    await expect(row).toContainText("Planned");
    await row.getByRole("button", { name: /^Cancel batch/ }).click();
    await row.getByRole("button", { name: "Yes, cancel batch" }).click();
    await expect(row).toContainText("Cancelled");
    expect((await lotNow(request)).remaining_g).toBe(55000);
  });

  test("tabs filter by status through the URL", async ({ page }) => {
    await page.goto("/admin/batches");
    const tabs = page.getByRole("navigation", { name: "Batch status" });
    const rows = page.getByRole("list", { name: "Batches" }).getByRole("listitem");
    await tabs.getByRole("link", { name: "Cancelled" }).click();
    await expect(page).toHaveURL(/status=CANCELLED/);
    await expect(tabs.getByRole("link", { name: "Cancelled" })).toHaveAttribute("aria-current", "page");
    await expect(rows.first()).toBeVisible();
    await expect(rows.filter({ hasNotText: "Cancelled" })).toHaveCount(0);
    await tabs.getByRole("link", { name: "Roasted" }).click();
    await expect(rows.first()).toContainText("Roasted");
    await expect(rows.filter({ hasNotText: "Roasted" })).toHaveCount(0);
  });

  test("[INV-14][CR-06] batches show the server's green cost and cost per roasted kg; a planned batch has a dash for the second", async ({ page, request }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    const headers = { "X-CSRF-Token": await csrf(request) };
    const product = (await (await request.get("/api/admin/products?q=E2E%20Inventory")).json()).items[0].id;
    const planned = await request.post("/api/admin/batches", { headers, data: { green_lot_id: await lotId(request), product_id: product, green_g: 2000, profile: "e2e-cost-planned", planned_for: today } });
    expect(planned.status()).toBe(201);
    const plannedBatch = await planned.json();
    expect([plannedBatch.cost_idr, plannedBatch.cost_per_kg_roasted_idr]).toEqual([240000, null]);
    const fact = (row: ReturnType<typeof batchRow>, name: string) => row.getByText(name, { exact: true }).locator("xpath=following-sibling::dd");
    try {
      await page.goto("/admin/batches");
      // 5,000 g green at Rp 120,000/kg = Rp 600,000; 4,250 g roasted -> 5,000 x 120,000 / 4,250 = 141,176.47 -> Rp 141,176.
      const roasted = batchRow(page, PRODUCT).filter({ hasText: "Roasted out" });
      await expect(fact(roasted, "Green cost")).toHaveText("Rp 600,000");
      await expect(fact(roasted, "Cost per roasted kg")).toHaveText("Rp 141,176");
      const row = batchRow(page, "e2e-cost-planned");
      await expect(fact(row, "Green cost")).toHaveText("Rp 240,000");
      await expect(fact(row, "Cost per roasted kg")).toHaveText("–");
      await expect(row).not.toContainText("Rp 141,176");
    } finally {
      await request.post(`/api/admin/batches/${plannedBatch.id}/cancel`, { headers });
    }
  });

  test("[INV-02] the green lot is preselected as the oldest one that still has green, and the owner can still pick another", async ({ page, request }) => {
    const headers = { "X-CSRF-Token": await csrf(request) };
    const lot = async (supplier: string, received_at: string, weight_g: number) => (await (await request.post("/api/admin/green-lots", { headers, data: { supplier, weight_g, price_per_kg_idr: 100000, received_at } })).json()).id as string;
    const product = (await (await request.get("/api/admin/products?q=E2E%20Inventory")).json()).items[0].id;
    const emptyLot = await lot("E2E Oldest But Empty", "2000-01-01", 1000);
    const oldest = await lot("E2E Oldest With Green", "2000-01-02", 2000);
    await lot("E2E Newer With Green", "2000-01-03", 3000);
    const filled = await request.post("/api/admin/batches", { headers, data: { green_lot_id: emptyLot, product_id: product, green_g: 1000, profile: "e2e-fill", planned_for: today } });
    expect(filled.status()).toBe(201);
    const made: string[] = [(await filled.json()).id];
    try {
      await page.goto("/admin/batches");
      const select = page.getByLabel("Green lot");
      await expect(select).toHaveValue(oldest);
      await expect(select.locator(`option[value="${emptyLot}"]`)).toHaveCount(0);
      await expect(page.getByText("Left in this lot: 2,000 g")).toBeVisible();
      // A manual choice is kept; the default only applies until the owner picks.
      await select.selectOption(await lotId(request));
      await expect(page.getByText("Left in this lot: 55,000 g")).toBeVisible();
      await select.selectOption("");
      await expect(select).toHaveValue("");
      await page.reload();
      // Planning with the default lot takes green from it.
      await expect(select).toHaveValue(oldest);
      await page.getByLabel("Product").selectOption({ label: PRODUCT });
      await page.getByLabel("Green weight (g)").fill("500");
      await page.getByLabel("Profile (optional)").fill("e2e-default-lot");
      await page.getByRole("button", { name: "Plan batch" }).click();
      await expect(page.getByRole("status").filter({ hasText: "Batch planned." })).toBeVisible();
      const mine = (await (await request.get("/api/admin/batches?page_size=100")).json()).items.find((b: { profile: string }) => b.profile === "e2e-default-lot");
      made.push(mine.id);
      expect(mine.green_lot_id).toBe(oldest);
      await expect(select).toHaveValue(oldest);
      await expect(page.getByText("Left in this lot: 1,500 g")).toBeVisible();
    } finally {
      for (const id of made) await request.post(`/api/admin/batches/${id}/cancel`, { headers });
    }
  });
});

test.describe("[INV-13] roasted stock report and [INV-08] adjustments", () => {
  test("the report shows grams per product, shrink and the server's cost per batch, and green left per lot (CR-06, INV-14)", async ({ page, request }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin/stock");
    await expect(page.getByRole("heading", { level: 1, name: "Roasted stock" })).toBeVisible();
    const perProduct = page.getByRole("table", { name: "Stock per product" }).getByRole("row").filter({ hasText: PRODUCT });
    await expect(perProduct).toContainText("4,250");
    const batches = page.getByRole("table", { name: "Batches, oldest first" });
    const batch = batches.getByRole("row").filter({ hasText: PRODUCT });
    await expect(batch).toContainText("5,000");
    await expect(batch).toContainText("15%");
    // Lot at Rp 120,000/kg: 5,000 g green = Rp 600,000; one roasted kg = 5,000 x 120,000 / 4,250 = 141,176.47 -> 141,176 (INV-14).
    await expect(batches.getByRole("columnheader", { name: "Green cost (Rp)" })).toBeVisible();
    await expect(batches.getByRole("columnheader", { name: "Cost per roasted kg (Rp)" })).toBeVisible();
    await expect(batch.getByRole("cell", { name: "600,000" })).toHaveCount(1);
    await expect(batch.getByRole("cell", { name: "141,176" })).toHaveCount(1);
    const api = (await report(request)).batches.find((b: { product_name: string }) => b.product_name === PRODUCT);
    expect([api.cost_idr, api.cost_per_kg_roasted_idr]).toEqual([600000, 141176]);
    await expect(page.getByText(/display estimate|accounting figure/i)).toHaveCount(0);
    const lots = page.getByRole("table", { name: "Green left per lot" }).getByRole("row").filter({ hasText: SUPPLIER });
    await expect(lots).toContainText("55,000 g");
    await page.screenshot({ path: test.info().outputPath("stock-desktop.png"), fullPage: true });
  });

  test("[INV-08] damaged roasted stock is removed with a reason, and the new numbers show", async ({ page, request }) => {
    await page.goto("/admin/stock");
    await page.getByLabel("Batch", { exact: true }).selectOption(await myBatch(request));
    await page.getByRole("radio", { name: "Remove" }).check();
    await page.getByLabel("Amount (g)").fill("300");
    await page.getByLabel("Reason").fill("Damaged bag, moisture");
    await page.getByRole("button", { name: "Record adjustment" }).click();
    await expect(page.getByRole("status").filter({ hasText: "Stock updated. On hand 3,950 g, available 3,950 g." })).toBeVisible();
    const batch = page.getByRole("table", { name: "Batches, oldest first" }).getByRole("row").filter({ hasText: PRODUCT });
    await expect(batch).toContainText("3,950");
    await expect(page.getByLabel("Reason")).toHaveValue("");
    expect((await report(request)).batches.find((b: { product_name: string }) => b.product_name === PRODUCT).on_hand_g).toBe(3950);
  });

  test("[INV-08] no reason, too little reason, more than on hand, zero: all refused, nothing sent", async ({ page, request }) => {
    await page.goto("/admin/stock");
    const posted = writes(page, "/api/admin/stock/adjust");
    await page.getByLabel("Batch", { exact: true }).selectOption(await myBatch(request));
    await page.getByRole("radio", { name: "Remove" }).check();
    await page.getByLabel("Amount (g)").fill("100");
    await page.getByRole("button", { name: "Record adjustment" }).click();
    await expect(page.getByText("This field is required.")).toBeVisible();
    await expect(page.getByLabel("Reason")).toBeFocused();
    await expect(page.getByLabel("Reason")).toHaveAttribute("aria-invalid", "true");
    await page.getByLabel("Reason").fill("ab");
    await page.getByLabel("Amount (g)").fill("3951");
    await page.getByRole("button", { name: "Record adjustment" }).click();
    await expect(page.getByText("Enter a value between 3 and 300 characters.")).toBeVisible();
    await expect(page.getByText("Only 3,950 g is on hand in this batch.")).toBeVisible();
    await expect(summary(page)).toContainText("2 fields need attention");
    await page.getByLabel("Amount (g)").fill("0");
    await page.getByRole("button", { name: "Record adjustment" }).click();
    await expect(page.getByLabel("Amount (g)")).toHaveAttribute("aria-invalid", "true");
    expect(posted).toEqual([]);
  });

  test("[INV-08] adding stock works and a server refusal keeps what was typed", async ({ page, request }) => {
    await page.goto("/admin/stock");
    await page.getByLabel("Batch", { exact: true }).selectOption(await myBatch(request));
    await page.getByRole("radio", { name: "Add" }).check();
    await page.getByLabel("Amount (g)").fill("50");
    await page.getByLabel("Reason").fill("Recount found extra");
    await page.getByRole("button", { name: "Record adjustment" }).click();
    await expect(page.getByRole("status").filter({ hasText: "On hand 4,000 g" })).toBeVisible();
    expect((await report(request)).batches.find((b: { product_name: string }) => b.product_name === PRODUCT).on_hand_g).toBe(4000);

    await page.route("**/api/admin/stock/adjust", (route) => route.fulfill({ status: 409, contentType: "application/json", body: JSON.stringify({ code: "conflict", message: "adjustment would leave less than reserved" }) }));
    await page.getByLabel("Batch", { exact: true }).selectOption(await myBatch(request));
    await page.getByRole("radio", { name: "Remove" }).check();
    await page.getByLabel("Amount (g)").fill("10");
    await page.getByLabel("Reason").fill("Spilled");
    await page.getByRole("button", { name: "Record adjustment" }).click();
    const alert = page.getByRole("alert").filter({ hasText: "adjustment would leave less than reserved" });
    await expect(alert).toBeVisible();
    await expect(alert).toBeFocused();
    await expect(page.getByLabel("Reason")).toHaveValue("Spilled");
  });

  test("empty batches are hidden until asked for", async ({ page, request }) => {
    const batch = page.getByRole("table", { name: "Batches, oldest first" }).getByRole("row").filter({ hasText: PRODUCT });
    await page.goto("/admin/stock");
    await page.getByLabel("Batch", { exact: true }).selectOption(await myBatch(request));
    await page.getByRole("radio", { name: "Remove" }).check();
    await page.getByLabel("Amount (g)").fill("4000");
    await page.getByLabel("Reason").fill("Written off, stale");
    await page.getByRole("button", { name: "Record adjustment" }).click();
    await expect(page.getByRole("status").filter({ hasText: "On hand 0 g" })).toBeVisible();
    await expect(batch).toHaveCount(0);
    await page.getByLabel("Show empty batches").check();
    await expect(batch).toHaveCount(1);
    await expect(batch).toContainText("15%");
    await expect(batch).not.toContainText("Rp");
  });
});

test.describe("[ADM-02] responsive, accessible, Indonesian", () => {
  for (const path of ["/admin/green-lots", "/admin/batches", "/admin/stock"]) {
    test(`${path}: controls are labelled and 44px tall, and nothing scrolls sideways at 390px`, async ({ page }) => {
      await page.setViewportSize({ width: 390, height: 844 });
      await page.goto(path);
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      await expect(page.locator("main form")).not.toHaveCount(0);
      const controls = page.locator("main input:not([type=hidden]):not([type=radio]):not([type=checkbox]), main select, main textarea, main button");
      await expect.poll(() => controls.count()).toBeGreaterThan(3);
      for (const c of await controls.all()) {
        const box = await c.boundingBox();
        if (!box) continue;
        const name = await c.evaluate((el) => (el as HTMLInputElement).labels?.length || el.getAttribute("aria-label") || el.textContent?.trim());
        expect(name, "control without accessible name").toBeTruthy();
        expect(box.height).toBeGreaterThanOrEqual(43.5);
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      await expect(page.locator("main"), "dates are written out, not ISO (UX A13)").toContainText(/\d{1,2} [A-Z][a-z]{2} \d{4}/);
      await expect(page.locator("main")).not.toContainText(/\d{4}-\d{2}-\d{2}/);
      await page.screenshot({ path: test.info().outputPath(`${path.split("/").pop()}-mobile.png`), fullPage: true });
    });
  }

  test("mobile screenshots of the states with data", async ({ page, request }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto("/admin/batches");
    await expect(batchRow(page, PRODUCT).first()).toBeVisible();
    await page.screenshot({ path: test.info().outputPath("batches-data-mobile.png"), fullPage: true });
    await page.goto("/admin/stock");
    await page.getByLabel("Show empty batches").check();
    await expect(page.getByRole("table", { name: "Batches, oldest first" })).toBeVisible();
    await page.screenshot({ path: test.info().outputPath("stock-data-mobile.png"), fullPage: true });
    await page.goto("/admin/green-lots");
    await expect(lotList(page).getByRole("listitem").first()).toBeVisible();
    await page.screenshot({ path: test.info().outputPath("green-lots-data-mobile.png"), fullPage: true });
    // Open inline forms at mobile width, on a fresh planned batch.
    const product = (await (await request.get("/api/admin/products?q=E2E%20Inventory")).json()).items[0].id;
    const planned = await request.post("/api/admin/batches", { headers: { "X-CSRF-Token": await csrf(request) }, data: { green_lot_id: await lotId(request), product_id: product, green_g: 800, profile: "e2e-mobile", planned_for: today } });
    expect(planned.status()).toBe(201);
    await page.goto("/admin/batches?status=PLANNED");
    const row = batchRow(page, "e2e-mobile");
    await row.getByRole("button", { name: /^Complete batch/ }).click();
    await page.getByLabel("Roasted weight (g)").fill("900");
    await page.getByRole("button", { name: "Save result" }).click();
    await expect(page.getByText("Cannot be more than the green weight (800 g).")).toBeVisible();
    await page.screenshot({ path: test.info().outputPath("batches-complete-error-mobile.png"), fullPage: true });
    await page.getByRole("button", { name: "Close" }).click();
    await row.getByRole("button", { name: /^Cancel batch/ }).click();
    await page.screenshot({ path: test.info().outputPath("batches-cancel-mobile.png"), fullPage: true });
    await row.getByRole("button", { name: "Yes, cancel batch" }).click();
    await expect(batchRow(page, "e2e-mobile")).toHaveCount(0);
    await page.goto("/admin/green-lots");
    await page.getByRole("button", { name: "Save lot" }).click();
    await expect(summary(page)).toBeVisible();
    await page.screenshot({ path: test.info().outputPath("green-lots-errors-mobile.png"), fullPage: true });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  });

  test("Indonesian labels on all three pages and a translated error", async ({ page, baseURL }) => {
    await page.context().addCookies([{ name: "lang", value: "id", url: baseURL! }]);
    await page.goto("/admin/green-lots");
    await expect(page.getByRole("heading", { level: 1, name: "Lot green bean" })).toBeVisible();
    await page.getByRole("button", { name: "Simpan lot" }).click();
    await expect(page.getByText("Wajib diisi.").first()).toBeVisible();
    await page.goto("/admin/batches");
    await expect(page.getByRole("heading", { level: 1, name: "Batch roasting" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Rencanakan batch" })).toBeVisible();
    await page.goto("/admin/stock");
    await expect(page.getByRole("heading", { level: 1, name: "Stok roasted" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Catat penyesuaian" })).toBeVisible();
    await page.context().clearCookies({ name: "lang" });
  });
});

test("[ADM-01] the inventory API needs a session and a CSRF token", async ({ playwright, baseURL, request }) => {
  const anon = await playwright.request.newContext({ baseURL, storageState: { cookies: [], origins: [] } });
  expect((await anon.get("/api/admin/inventory/report")).status()).toBe(401);
  expect((await anon.post("/api/admin/stock/adjust", { data: { batch_id: "x", grams: -1, reason: "abc" } })).status()).toBe(401);
  await anon.dispose();
  expect((await request.post("/api/admin/stock/adjust", { data: { batch_id: "x", grams: -1, reason: "abc" } })).status()).toBe(403);
});
