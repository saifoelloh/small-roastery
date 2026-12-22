import { expect, test, type Page } from "@playwright/test";
import type { Dashboard } from "../lib/api/admin";
import { seedStocked } from "./seed";
import { noOverflow, textContrast, touchTargets } from "./ui-checks";

// Real API for counts, quota and stock. The API cannot make an order late, a product low or the quota full within one run
// (shipping promises are dates, the cap is a setting shared with other specs), so those states rewrite the real response.
const SHOTS = process.env.ADMIN_DASH_SHOTS;
const num = (n: number) => n.toLocaleString("en-US");
const region = (page: Page, name: string) => page.getByRole("region", { name });
const live = async (page: Page): Promise<Dashboard> => (await page.request.get("/api/admin/dashboard")).json();

async function shots(page: Page, name: string) {
  if (!SHOTS) return;
  for (const w of [1280, 390]) {
    await page.setViewportSize({ width: w, height: w === 1280 ? 900 : 844 });
    await page.screenshot({ path: `${SHOTS}/${w}-${name}.png`, fullPage: true });
  }
}

async function rewrite(page: Page, edit: (d: Dashboard) => Dashboard) {
  await page.route("**/api/admin/dashboard", async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: edit((await res.json()) as Dashboard) });
  });
}

test.beforeAll(async ({ request }) => {
  await seedStocked(request, "dash-stk", 2, "Dash Stock");
});

test.describe("[ADM-03] admin dashboard", () => {
  test("shows the real counts and each one links to its orders tab", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin");
    const d = await live(page);
    const todo = region(page, "Needs action");
    for (const [name, count, status] of [
      ["Needs checking", d.payment_review_count, "PAYMENT_REVIEW"],
      ["Awaiting payment", d.awaiting_payment_count, "AWAITING_PAYMENT"],
      ["Paid, to process", d.to_process_count, "PAID"],
    ] as const) {
      const link = todo.getByRole("link", { name: new RegExp(name) });
      await expect(link).toHaveText(new RegExp(`${count}\\s*${name}`));
      await expect(link).toHaveAttribute("href", `/admin/orders?status=${status}`);
    }
    await shots(page, "dashboard");
  });

  test("[ADM-03] there is no setup checklist or coming-soon notice any more", async ({ page }) => {
    await page.goto("/admin");
    await expect(region(page, "Needs action")).toBeVisible();
    for (const text of ["What needs doing", "Add your first product", "Daily workflow", "coming soon"]) await expect(page.getByRole("main").getByText(text)).toHaveCount(0);
  });

  test("[ADM-03][CR-14] one warning names how many active products have no photo and links to the product list", async ({ page }) => {
    await rewrite(page, (d) => ({ ...d, products_without_photo: 3 }));
    await page.goto("/admin");
    await expect(page.getByRole("main").getByText("3 active products have no photo")).toHaveCount(1);
    await expect(page.getByRole("main").getByRole("link", { name: "Add photos" })).toHaveAttribute("href", "/admin/products");
    await page.unroute("**/api/admin/dashboard");
    await rewrite(page, (d) => ({ ...d, products_without_photo: 1 }));
    await page.goto("/admin");
    await expect(page.getByRole("main").getByText("1 active product has no photo")).toHaveCount(1);
    await shots(page, "no-photo");
  });

  test("[ADM-03][CR-14] no warning and no link when every active product has a photo", async ({ page }) => {
    await rewrite(page, (d) => ({ ...d, products_without_photo: 0 }));
    await page.goto("/admin");
    await expect(region(page, "Needs action")).toBeVisible();
    await expect(page.getByRole("main").getByText(/have no photo|has no photo/)).toHaveCount(0);
    await expect(page.getByRole("main").getByRole("link", { name: "Add photos" })).toHaveCount(0);
  });

  test("[ADM-03][CR-14] the warning shows the API's own count", async ({ page }) => {
    await page.goto("/admin");
    await expect(region(page, "Needs action")).toBeVisible();
    const d = await live(page);
    expect(Number.isInteger(d.products_without_photo)).toBe(true);
    const text = page.getByRole("main").getByText(/active products? ha(ve|s) no photo/);
    if (d.products_without_photo === 0) await expect(text).toHaveCount(0);
    else await expect(text).toHaveText(new RegExp(`^${d.products_without_photo} active products? ha(ve|s) no photo`));
  });

  test("[ADM-03][CR-14][I18N-01] the Indonesian console words the warning too", async ({ page, context, baseURL }) => {
    await context.addCookies([{ name: "lang", value: "id", url: baseURL! }]);
    await rewrite(page, (d) => ({ ...d, products_without_photo: 2 }));
    await page.goto("/admin");
    await expect(page.getByRole("main").getByText("2 produk aktif belum punya foto")).toHaveCount(1);
    await expect(page.getByRole("main").getByRole("link", { name: "Tambah foto" })).toHaveAttribute("href", "/admin/products");
    await context.clearCookies({ name: "lang" });
  });

  test("[ADM-03][CAP-01] today's usage shows used of cap with a labelled bar", async ({ page }) => {
    await page.goto("/admin");
    const d = await live(page);
    const q = region(page, "Today's orders");
    await expect(q).toContainText(`${d.today_quota.used} of ${d.today_quota.cap} orders`);
    const bar = q.getByRole("progressbar", { name: "Daily order quota" });
    await expect(bar).toHaveAttribute("aria-valuenow", String(d.today_quota.used));
    await expect(bar).toHaveAttribute("aria-valuemax", String(d.today_quota.cap));
    await expect(q.getByText("Full", { exact: true })).toHaveCount(d.today_quota.used >= d.today_quota.cap ? 1 : 0);
  });

  test("[ADM-03][CAP-01] a full quota is stated in words, not only by the bar", async ({ page }) => {
    await rewrite(page, (d) => ({ ...d, today_quota: { ...d.today_quota, used: 20, cap: 20 } }));
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto("/admin");
    const q = region(page, "Today's orders");
    await expect(q).toContainText("20 of 20 orders");
    await expect(q.getByText("Full", { exact: true })).toBeVisible();
    await shots(page, "quota-full");
  });

  test("[ADM-03] roasted stock lists each product's available grams from the API", async ({ page }) => {
    await page.goto("/admin");
    const d = await live(page);
    const stock = region(page, "Roasted stock");
    const seeded = d.roasted_stock.filter((s) => s.product_name.startsWith("Dash Stock"));
    expect(seeded.length).toBe(2);
    for (const s of seeded) {
      const row = stock.getByRole("listitem").filter({ hasText: s.product_name });
      await expect(row).toContainText(`${num(s.available_g)} g available`);
      await expect(row).toContainText(`${num(s.on_hand_g)} g on hand`);
      await expect(row).toContainText(`${num(s.reserved_g)} g reserved`);
      await expect(row.getByText(/Low|Out of stock/)).toHaveCount(0);
    }
  });

  test("[ADM-03] zero and low stock are marked in words, derived from the API's available grams only", async ({ page }) => {
    await rewrite(page, (d) => ({
      ...d,
      roasted_stock: [
        { product_id: "00000000-0000-4000-8000-000000000001", product_name: "Zero Coffee", on_hand_g: 300, reserved_g: 300, available_g: 0 },
        { product_id: "00000000-0000-4000-8000-000000000002", product_name: "Low Coffee", on_hand_g: 450, reserved_g: 0, available_g: 450 },
        { product_id: "00000000-0000-4000-8000-000000000003", product_name: "Fine Coffee", on_hand_g: 5000, reserved_g: 100, available_g: 4900 },
      ],
    }));
    await page.goto("/admin");
    const rows = region(page, "Roasted stock").getByRole("listitem");
    await expect(rows.filter({ hasText: "Zero Coffee" })).toContainText("Out of stock");
    await expect(rows.filter({ hasText: "Zero Coffee" })).toContainText("0 g available");
    await expect(rows.filter({ hasText: "Low Coffee" })).toContainText("Low");
    await expect(rows.filter({ hasText: "Fine Coffee" }).getByText(/Low|Out of stock/)).toHaveCount(0);
    await shots(page, "stock-levels");
  });

  test("[ADM-03] no roasted stock yet says so", async ({ page }) => {
    await rewrite(page, (d) => ({ ...d, roasted_stock: [] }));
    await page.goto("/admin");
    await expect(region(page, "Roasted stock")).toContainText("No roasted stock yet");
    await expect(region(page, "Roasted stock").getByRole("link", { name: "Manage stock" })).toHaveAttribute("href", "/admin/stock");
  });

  test("[SHP-12] late shipments link to the order and show the promised date", async ({ page }) => {
    const id = "11111111-1111-4111-8111-111111111111";
    await rewrite(page, (d) => ({
      ...d,
      late_shipping_count: 1,
      late_shipping: [{ id, order_number: "RST-LATE-1", status: "PAID", paid_at: "2026-12-01T03:00:00Z", promised_ship_date: "2026-12-03" }],
    }));
    await page.goto("/admin");
    const late = region(page, "Late shipments");
    const link = late.getByRole("link", { name: /RST-LATE-1/ });
    await expect(link).toHaveAttribute("href", `/admin/orders/${id}`);
    await expect(late).toContainText("Promised 3 Dec 2026");
    await expect(late).toContainText("Paid");
    await shots(page, "late");
  });

  test("[SHP-12] no late shipments is a calm empty state; a long list says it is cut", async ({ page }) => {
    await rewrite(page, (x) => ({ ...x, late_shipping_count: 0, late_shipping: [] }));
    await page.goto("/admin");
    await expect(region(page, "Late shipments")).toContainText("No late shipments");
    await expect(region(page, "Late shipments").getByRole("link")).toHaveCount(0);
    await page.unrouteAll({ behavior: "wait" });
    await rewrite(page, (x) => ({
      ...x,
      late_shipping_count: 60,
      late_shipping: Array.from({ length: 50 }, (_, i) => ({ id: `22222222-2222-4222-8222-${String(i).padStart(12, "0")}`, order_number: `RST-L-${i}`, status: "PAID" as const, paid_at: null, promised_ship_date: "2026-12-03" })),
    }));
    await page.goto("/admin");
    const late = region(page, "Late shipments");
    await expect(late).toContainText("Showing the oldest 50 of 60");
    await expect(late.getByRole("link")).toHaveCount(50);
  });

  test("[ADM-03] a failed load is announced and Try again reloads", async ({ page }) => {
    let fail = true;
    await page.route("**/api/admin/dashboard", (route) => (fail ? route.fulfill({ status: 500, json: { code: "internal", message: "boom" } }) : route.fallback()));
    await page.goto("/admin");
    const alert = page.getByRole("main").getByRole("alert");
    await expect(alert).toContainText("Could not load the overview");
    fail = false;
    await alert.getByRole("button", { name: "Try again" }).click();
    await expect(region(page, "Needs action")).toBeVisible();
    await expect(alert).toHaveCount(0);
  });

  test("[ADM-03][I18N-01] the Indonesian console names the same sections", async ({ page, context, baseURL }) => {
    await context.addCookies([{ name: "lang", value: "id", url: baseURL! }]);
    await page.goto("/admin");
    for (const name of ["Perlu ditindak", "Pesanan hari ini", "Stok roasted", "Pengiriman terlambat"]) await expect(region(page, name)).toBeVisible();
    await context.clearCookies({ name: "lang" });
  });

  for (const [w, h] of [[1280, 900], [390, 844]] as const) {
    test(`[ADM-02][CR-14] ${w}px with the photo warning: no overflow, 44px targets, AA contrast`, async ({ page }) => {
      await rewrite(page, (d) => ({ ...d, products_without_photo: 12 }));
      await page.setViewportSize({ width: w, height: h });
      await page.goto("/admin");
      await expect(page.getByRole("main").getByText("12 active products have no photo")).toBeVisible();
      await noOverflow(page, `dashboard warning ${w}`);
      await touchTargets(page, `dashboard warning ${w}`);
      await textContrast(page, `dashboard warning ${w}`);
    });
  }

  for (const [w, h] of [[1280, 900], [390, 844]] as const) {
    test(`[ADM-02] ${w}px: no overflow, 44px targets, AA contrast`, async ({ page }) => {
      await rewrite(page, (d) => ({
        ...d,
        late_shipping_count: 1,
        late_shipping: [{ id: "11111111-1111-4111-8111-111111111111", order_number: "RST-LATE-1", status: "PAID", paid_at: "2026-12-01T03:00:00Z", promised_ship_date: "2026-12-03" }],
        roasted_stock: [...d.roasted_stock, { product_id: "00000000-0000-4000-8000-000000000001", product_name: "Zero Coffee", on_hand_g: 0, reserved_g: 0, available_g: 0 }, { product_id: "00000000-0000-4000-8000-000000000002", product_name: "Low Coffee", on_hand_g: 450, reserved_g: 0, available_g: 450 }],
      }));
      await page.setViewportSize({ width: w, height: h });
      await page.goto("/admin");
      await expect(region(page, "Late shipments").getByRole("link")).toHaveCount(1);
      await noOverflow(page, `dashboard ${w}`);
      await touchTargets(page, `dashboard ${w}`);
      await textContrast(page, `dashboard ${w}`);
    });
  }
});
