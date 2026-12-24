import { expect, request as pwRequest, test, type APIRequestContext, type Page, type Route } from "@playwright/test";
import type { components } from "../lib/api/schema";
import { getSettings, placeOrder, putSettings, track, type Buyer, type Placed } from "./order-flow";
import { seedStocked, type Product } from "./seed";
import { noOverflow, textContrast, touchTargets } from "./ui-checks";

// Runs against the real API in PROVIDER_MODE=fake. The public order route allows 10 POSTs per IP per hour and checkout.spec and
// order.spec already spend all 10 from 127.0.0.1, so this file places its one real order straight on the API over IPv6 loopback
// (::1 is its own rate-limit bucket; the harness API listens on both). That one order walks the whole lifecycle through the UI.
// States the API cannot reach in a run (EXPIRED/refund need a 1 h TTL to pass, amount duplicates need a unique-code collision,
// 45 orders for paging) are served by rewriting the real admin responses; each test says so.
test.describe.configure({ mode: "serial" });

type Detail = components["schemas"]["AdminOrder"];
type Summary = components["schemas"]["AdminOrderSummary"];

const SHOTS = process.env.ADMIN_ORDER_SHOTS;
const BUYER: Buyer = { name: "Dewi Anggraini", phone: "081298765432", email: "dewi.admin@example.com", address: "Jl. Tebet Barat Dalam No. 12, RT 4/RW 1" };
const BUYER_NOTE = "Please grind medium for V60";
const BANKS = [{ bank: "BCA", account_number: "123 456 7890", account_name: "Small Roastery" }];

let O: Placed;
let id = "";
let api: APIRequestContext;

const rp = (n: number) => `Rp ${n.toLocaleString("en-US")}`;
const detail = (request: APIRequestContext) => request.get(`/api/admin/orders/${id}`).then((r) => r.json() as Promise<Detail>);
const open = async (page: Page) => {
  await page.goto(`/admin/orders/${id}`);
  await expect(page.getByRole("heading", { level: 1, name: O.order_number })).toBeVisible();
};
const badge = (page: Page) => page.getByTestId("order-status");
const buttons = async (page: Page) => (await page.getByRole("region", { name: "Actions" }).getByRole("button").allTextContents()).map((t) => t.trim());
const actions = (page: Page) => page.getByRole("region", { name: "Actions" });
const row = (page: Page, text: string) => page.getByRole("list", { name: "Orders" }).getByRole("listitem").filter({ hasText: text });
const alert = (page: Page) => page.getByRole("main").getByRole("alert");

async function shot(page: Page, name: string) {
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/${name}.png`, fullPage: true });
}
async function shots(page: Page, name: string) {
  if (!SHOTS) return;
  for (const w of [1280, 390]) {
    await page.setViewportSize({ width: w, height: w === 1280 ? 900 : 844 });
    await shot(page, `${w}-${name}`);
  }
}

/** Counts API writes so "sends nothing" can be asserted. */
function writes(page: Page) {
  const seen: string[] = [];
  page.on("request", (r) => r.method() !== "GET" && r.url().includes("/api/admin/orders") && seen.push(`${r.method()} ${new URL(r.url()).pathname.split("/").pop()}`));
  return seen;
}

/** Serves the real admin order response with a change applied. */
async function rewriteDetail(page: Page, edit: (o: Detail) => Detail) {
  await page.route(/\/api\/admin\/orders\/[^/?]+$/, async (route: Route) => {
    if (route.request().method() !== "GET") return route.fallback();
    const res = await route.fetch();
    return route.fulfill({ response: res, json: edit((await res.json()) as Detail) });
  });
}

const fakeSummary = (i: number): Summary => ({
  id: `00000000-0000-4000-8000-${String(i).padStart(12, "0")}`,
  order_number: `RST-261222-T${String(i).padStart(3, "0")}`,
  status: "AWAITING_PAYMENT",
  customer_name: `Mock Buyer ${i}`,
  transfer_amount_idr: 100_000 + i,
  item_count: 1,
  created_at: "2026-12-22T03:00:00Z",
  expires_at: "2026-12-23T03:00:00Z",
  payment_claimed_at: null,
  amount_duplicates: [],
});

test.beforeAll(async ({ request }, info) => {
  const pool: Product[] = await seedStocked(request, "adm-ord", 1, "Admin Order");
  await putSettings(request, {
    bank_accounts: BANKS,
    origin: { area_id: "FAKE-JKT-CILANDAK", address: "Jl. Kopi 1" },
    daily_order_cap: 50,
    store_open: true,
    flat_rate_fallback: { enabled: false, cost_idr: 0, label: "Tarif flat" },
  });
  expect((await getSettings(request)).store_open).toBe(true);
  const origin = new URL(process.env.API_ORIGIN ?? String(info.project.use.baseURL));
  if (process.env.API_ORIGIN) origin.hostname = "[::1]";
  api = await pwRequest.newContext({ baseURL: origin.origin });
  O = await placeOrder(api, pool[0], BUYER, { note: BUYER_NOTE });
  const claim = await api.post(`/api/orders/track/${O.tracking_token}/claim-payment`, { data: { sender_name: "Dewi A" } });
  expect(claim.status(), await claim.text()).toBe(200);
  const found = await request.get(`/api/admin/orders?q=${encodeURIComponent(O.order_number)}`);
  id = ((await found.json()).items as Summary[]).find((o) => o.order_number === O.order_number)!.id;
});

test.afterAll(async () => {
  await api?.dispose();
});

test.describe("[ADM-04][ADM-09] order queue", () => {
  test("lists orders with number, buyer, exact amount and status; the tabs filter and mark the current one", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin/orders");
    await expect(page.getByRole("heading", { level: 1, name: "Orders" })).toBeVisible();
    const tabs = page.getByRole("navigation", { name: "Order status" });
    await expect(tabs.getByRole("link", { name: "All" })).toHaveAttribute("aria-current", "page");
    await expect(tabs.getByRole("link")).toHaveCount(10);
    const mine = row(page, O.order_number);
    await expect(mine).toBeVisible();
    await expect(mine).toContainText(BUYER.name);
    await expect(mine).toContainText(rp(O.transfer_amount_idr));
    await expect(mine.getByTestId("order-status")).toHaveText("Needs checking");

    await tabs.getByRole("link", { name: "Needs checking" }).click();
    await expect(page).toHaveURL(/status=PAYMENT_REVIEW/);
    await expect(tabs.getByRole("link", { name: "Needs checking" })).toHaveAttribute("aria-current", "page");
    await expect(row(page, O.order_number)).toBeVisible();

    await tabs.getByRole("link", { name: "Awaiting payment" }).click();
    await expect(page).toHaveURL(/status=AWAITING_PAYMENT/);
    await expect(row(page, O.order_number)).toHaveCount(0);
    await expect(page.getByText("No orders with this status.")).toBeVisible();
    await page.goto("/admin/orders?status=PAYMENT_REVIEW");
    await shots(page, "queue");
  });

  test("[PAY-07] an exact transfer amount finds exactly that order; one rupiah off finds nothing", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin/orders");
    const search = page.getByRole("searchbox", { name: "Search orders" });
    await search.fill(String(O.transfer_amount_idr));
    await search.press("Enter");
    await expect(page).toHaveURL(new RegExp(`amount=${O.transfer_amount_idr}`));
    await expect(row(page, O.order_number)).toBeVisible();
    await search.fill(String(O.transfer_amount_idr + 1));
    await search.press("Enter");
    await expect(page).toHaveURL(new RegExp(`amount=${O.transfer_amount_idr + 1}`));
    await expect(row(page, O.order_number)).toHaveCount(0);
    await expect(page.getByText("No orders match your search.")).toBeVisible();
    await page.getByRole("link", { name: "Clear search" }).click();
    await expect(page).toHaveURL(/\/admin\/orders$/);
  });

  test("[ADM-09] text search by name and order number keeps its state in the URL and survives a reload", async ({ page }) => {
    await page.goto("/admin/orders");
    const search = page.getByRole("searchbox", { name: "Search orders" });
    await search.fill("Anggraini");
    await search.press("Enter");
    await expect(page).toHaveURL(/q=Anggraini/);
    await expect(row(page, O.order_number)).toBeVisible();
    await page.reload();
    await expect(search).toHaveValue("Anggraini");
    await expect(row(page, O.order_number)).toBeVisible();
    await page.goto(`/admin/orders?q=${O.order_number}`);
    await expect(row(page, O.order_number)).toBeVisible();
    await page.goto("/admin/orders?q=nobody-by-this-name");
    await expect(row(page, O.order_number)).toHaveCount(0);
  });

  test("[ADM-09] paging: window of numbers, size selector, page in URL, out-of-range offers the last page (list served by a rewritten response)", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.route(/\/api\/admin\/orders\?/, async (route) => {
      const u = new URL(route.request().url());
      const size = Number(u.searchParams.get("page_size"));
      const pageNo = Number(u.searchParams.get("page"));
      const total = 45;
      const from = (pageNo - 1) * size;
      const items = Array.from({ length: Math.max(0, Math.min(size, total - from)) }, (_, i) => fakeSummary(from + i + 1));
      await route.fulfill({ json: { items, total, page: pageNo, page_size: size } });
    });
    await page.goto("/admin/orders?page=2&size=10");
    await expect(page.getByText("Showing 11–20 of 45")).toBeVisible();
    await expect(row(page, "RST-261222-T011")).toBeVisible();
    await expect(page.getByRole("navigation", { name: "Pages" }).getByRole("link", { name: "Page 3" })).toBeVisible();
    await page.getByRole("link", { name: "Next" }).click();
    await expect(page).toHaveURL(/page=3/);
    await expect(row(page, "RST-261222-T021")).toBeVisible();
    await page.getByLabel("Per page").selectOption("50");
    await expect(page).toHaveURL(/size=50/);
    await expect(page).not.toHaveURL(/page=3/);
    await expect(page.getByText("Showing 1–45 of 45")).toBeVisible();
    await page.getByLabel("Per page").selectOption("20"); // the default size leaves the URL short
    await expect(page.getByText("Showing 1–20 of 45")).toBeVisible();
    await expect(page).not.toHaveURL(/size=/);
    await page.goto("/admin/orders?page=9&size=10");
    await expect(page.getByText("This page is past the end of the list.")).toBeVisible();
    await page.getByRole("link", { name: "Go to the last page" }).click();
    await expect(page).toHaveURL(/page=5/);
    await expect(page.getByText("Showing 41–45 of 45")).toBeVisible();
    await shots(page, "queue-paging");
  });

  test("[PAY-09] a repeated transfer amount is flagged in the queue and on the order, naming the other order (responses rewritten)", async ({ page }) => {
    const dup = { id: "00000000-0000-4000-8000-0000000000aa", order_number: "RST-261101-OLDX", status: "EXPIRED" as const, created_at: "2026-11-01T03:00:00Z" };
    await page.route(/\/api\/admin\/orders\?/, async (route) => {
      const res = await route.fetch();
      const body = await res.json();
      body.items = body.items.map((o: Summary) => (o.id === id ? { ...o, amount_duplicates: [dup] } : o));
      await route.fulfill({ response: res, json: body });
    });
    await rewriteDetail(page, (o) => ({ ...o, amount_duplicates: [dup] }));
    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto("/admin/orders");
    await expect(row(page, O.order_number)).toContainText("Same amount as 1 other order");
    await open(page);
    const warn = page.getByRole("region", { name: "Same transfer amount" });
    await expect(warn).toContainText("RST-261101-OLDX");
    await expect(warn).toContainText("Expired");
    await expect(warn.getByRole("link", { name: /RST-261101-OLDX/ })).toHaveAttribute("href", `/admin/orders/${dup.id}`);
    await shots(page, "detail-duplicate");
  });

  test("[PAY-09] no warning when the amount is unique", async ({ page }) => {
    await page.goto("/admin/orders");
    await expect(row(page, O.order_number)).toBeVisible();
    await expect(row(page, O.order_number)).not.toContainText("Same amount");
    await open(page);
    await expect(page.getByRole("region", { name: "Same transfer amount" })).toHaveCount(0);
  });
});

test.describe("[ADM-04] order detail", () => {
  test("shows buyer, buyer note, address, items, the payment breakdown that sums to the transfer amount, and the timeline", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await open(page);
    await expect(badge(page)).toHaveText("Needs checking");
    const buyer = page.getByRole("region", { name: "Buyer" });
    await expect(buyer).toContainText(BUYER.name);
    const d = await detail(page.request);
    expect(d.customer.phone).toBe("6281298765432");
    await expect(buyer).toContainText(d.customer.phone);
    await expect(buyer).toContainText(BUYER.email);
    await expect(buyer.getByText(BUYER_NOTE)).toBeVisible();
    await expect(page.getByRole("region", { name: "Delivery address" })).toContainText(BUYER.address);
    await expect(page.getByTestId("transfer-amount")).toHaveText(rp(d.transfer_amount_idr));
    expect(d.subtotal_idr - d.discount_idr + d.shipping_cost_idr + d.unique_code).toBe(d.transfer_amount_idr);
    const pay = page.getByRole("region", { name: "Payment" });
    await expect(pay).toContainText(rp(d.subtotal_idr));
    await expect(pay).toContainText(rp(d.shipping_cost_idr));
    await expect(pay).toContainText(String(d.unique_code));
    await expect(pay).toContainText("Dewi A");
    await expect(page.getByRole("region", { name: "Items" })).toContainText(d.items[0].name);
    const tl = page.getByRole("list", { name: "Timeline" }).getByRole("listitem");
    expect(await tl.count()).toBe(d.timeline.length);
    await expect(tl.last()).toContainText("Needs checking");
    await shots(page, "detail-review");
  });

  test("[ADM-04] the buttons are exactly what the API allows for this status", async ({ page }) => {
    await open(page);
    const d = await detail(page.request);
    expect(d.allowed_actions.sort()).toEqual(["approve", "edit_address", "return_to_pending"]);
    expect((await buttons(page)).sort()).toEqual(["Mark as paid", "Return to awaiting payment"].sort());
    for (const name of ["Start processing", "Enter tracking number", "Mark completed", "Recover late payment", "Mark refund needed", "Mark refunded"]) {
      await expect(actions(page).getByRole("button", { name })).toHaveCount(0);
    }
  });

  test("[ADM-04] the UI never derives transitions: whatever allowed_actions says is what renders (response rewritten)", async ({ page }) => {
    await rewriteDetail(page, (o) => ({ ...o, allowed_actions: ["complete"] }));
    await open(page);
    expect(await buttons(page)).toEqual(["Mark completed"]);
    await page.unroute(/\/api\/admin\/orders\/[^/?]+$/);
    await rewriteDetail(page, (o) => ({ ...o, allowed_actions: [] }));
    await page.reload();
    await expect(badge(page)).toBeVisible();
    expect(await buttons(page)).toEqual([]);
    await expect(actions(page).getByText("No action is available for this status.")).toBeVisible();
  });

  test("[ORD-12][SHP-15] the address and tracking edit buttons follow allowed_actions, not the status (response rewritten)", async ({ page }) => {
    const route = /\/api\/admin\/orders\/[^/?]+$/;
    const changeAddress = page.getByRole("region", { name: "Delivery address" }).getByRole("button", { name: "Change address" });
    const editTracking = page.getByRole("region", { name: "Shipping" }).getByRole("button", { name: "Edit tracking number" });
    const shipment = { courier: "JNE", service: "REG", tracking_number: "ALLOWED-1", shipped_at: new Date().toISOString() };

    await open(page);
    await expect(changeAddress).toBeVisible();
    await expect(editTracking).toHaveCount(0);

    // The status is unchanged (PAYMENT_REVIEW): only allowed_actions moves.
    await rewriteDetail(page, (o) => ({ ...o, shipment, allowed_actions: o.allowed_actions.filter((a) => a !== "edit_address").concat("edit_shipment") }));
    await page.reload();
    await expect(badge(page)).toHaveText("Needs checking");
    await expect(changeAddress).toHaveCount(0);
    await expect(editTracking).toBeVisible();

    await page.unroute(route);
    await rewriteDetail(page, (o) => ({ ...o, shipment, allowed_actions: o.allowed_actions.filter((a) => a !== "edit_address" && a !== "edit_shipment") }));
    await page.reload();
    await expect(badge(page)).toBeVisible();
    await expect(changeAddress).toHaveCount(0);
    await expect(editTracking).toHaveCount(0);
  });

  test("an unknown order shows a not-found message with a way back", async ({ page }) => {
    await page.goto("/admin/orders/00000000-0000-4000-8000-00000000dead");
    await expect(page.getByText("Order not found.")).toBeVisible();
    await expect(page.getByRole("link", { name: "Back to orders" })).toHaveAttribute("href", "/admin/orders");
  });
});

test.describe("[PAY-18] return to pending", () => {
  test("a confirmation asks for a note: blank is refused without any request, cancel sends nothing", async ({ page }) => {
    await open(page);
    const seen = writes(page);
    await actions(page).getByRole("button", { name: "Return to awaiting payment" }).click();
    const form = page.getByRole("form", { name: "Return to awaiting payment" });
    await expect(form).toBeVisible();
    await expect(form.getByLabel("Note")).toBeFocused();
    await shots(page, "confirm-return");
    await form.getByRole("button", { name: "Confirm" }).click();
    await expect(alert(page).filter({ hasText: "needs attention" })).toBeVisible();
    await expect(form.getByText("This field is required.")).toBeVisible();
    await expect(form.getByLabel("Note")).toBeFocused();
    expect(seen).toEqual([]);
    await form.getByRole("button", { name: "Cancel" }).click();
    await expect(form).toHaveCount(0);
    await expect(actions(page).getByRole("button", { name: "Return to awaiting payment" })).toBeFocused();
    expect(seen).toEqual([]);
    expect((await detail(page.request)).status).toBe("PAYMENT_REVIEW");
  });

  test("with a note the order goes back to awaiting payment and the note shows in the timeline and to the buyer", async ({ page, request }) => {
    await open(page);
    await actions(page).getByRole("button", { name: "Return to awaiting payment" }).click();
    const form = page.getByRole("form", { name: "Return to awaiting payment" });
    await form.getByLabel("Note").fill("Payment not found in the statement");
    await form.getByRole("button", { name: "Confirm" }).click();
    await expect(badge(page)).toHaveText("Awaiting payment");
    await expect(page.getByRole("status").filter({ hasText: "Order updated" })).toBeVisible();
    await expect(page.getByRole("list", { name: "Timeline" }).getByRole("listitem").last()).toContainText("Payment not found in the statement");
    const d = await detail(request);
    expect(d.status).toBe("AWAITING_PAYMENT");
    expect(d.timeline.at(-1)?.note).toBe("Payment not found in the statement");
    expect((await track(api, O.tracking_token)).status).toBe("AWAITING_PAYMENT");
    expect((await buttons(page)).sort()).toEqual(["Mark as paid"]);
  });
});

test.describe("[PAY-08] approve, process, ship, complete", () => {
  test("approve asks for confirmation, then the order is PAID and the buyer sees it", async ({ page }) => {
    await open(page);
    const seen = writes(page);
    await actions(page).getByRole("button", { name: "Mark as paid" }).click();
    const form = page.getByRole("form", { name: "Mark as paid" });
    await expect(form).toContainText("reserved stock");
    expect(seen).toEqual([]);
    await form.getByLabel("Note (optional)").fill("Checked in BCA statement");
    await form.getByRole("button", { name: "Confirm" }).click();
    await expect(badge(page)).toHaveText("Paid");
    expect(seen).toEqual(["POST approve"]);
    expect((await track(api, O.tracking_token)).status).toBe("PAID");
    expect((await detail(page.request)).timeline.at(-1)?.note).toBe("Checked in BCA statement");
    expect(await buttons(page)).toEqual(["Start processing"]);
  });

  test("[ORD-12] the address text can be changed before shipping: too short is refused, a valid change is saved and audited in the timeline-free order view", async ({ page, request }) => {
    await open(page);
    const seen = writes(page);
    const region = page.getByRole("region", { name: "Delivery address" });
    await region.getByRole("button", { name: "Change address" }).click();
    const form = page.getByRole("form", { name: "Change address" });
    await expect(form.getByLabel("Address")).toHaveValue(BUYER.address);
    await form.getByLabel("Address").fill("Jl. pend");
    await form.getByRole("button", { name: "Save address" }).click();
    await expect(form.getByText(/between 10 and 500/)).toBeVisible();
    await expect(form.getByLabel("Address")).toBeFocused();
    expect(seen).toEqual([]);
    await form.getByLabel("Address").fill("Jl. Tebet Barat Dalam No. 14, RT 4/RW 1, depan warung");
    await form.getByRole("button", { name: "Save address" }).click();
    await expect(region).toContainText("No. 14");
    await expect(form).toHaveCount(0);
    expect(seen).toEqual(["PATCH address"]);
    expect((await detail(request)).address.text).toContain("No. 14");
    await shots(page, "detail-paid");
  });

  test("process runs at once without a confirmation and moves the order to PROCESSING", async ({ page }) => {
    await open(page);
    const seen = writes(page);
    await actions(page).getByRole("button", { name: "Start processing" }).click();
    await expect(badge(page)).toHaveText("Processing");
    expect(seen).toEqual(["POST process"]);
    expect(await buttons(page)).toEqual(expect.arrayContaining(["Enter tracking number"]));
  });

  test("[SHP-08] shipping needs courier, service and tracking number; success shows them and the buyer gets the number", async ({ page, request }) => {
    await open(page);
    const seen = writes(page);
    await actions(page).getByRole("button", { name: "Enter tracking number" }).click();
    const form = page.getByRole("form", { name: "Enter tracking number" });
    await form.getByLabel("Tracking number").fill("");
    await form.getByRole("button", { name: "Save and ship" }).click();
    await expect(form.getByText("This field is required.")).toBeVisible();
    await expect(alert(page).filter({ hasText: "needs attention" })).toBeVisible();
    expect(seen).toEqual([]);
    await form.getByLabel("Courier").fill("JNE");
    await form.getByLabel("Service").fill("REG");
    await form.getByLabel("Tracking number").fill("CGK1234567890");
    await shots(page, "ship-form");
    await form.getByRole("button", { name: "Save and ship" }).click();
    await expect(badge(page)).toHaveText("Shipped");
    expect(seen).toEqual(["PATCH shipment"]);
    const shipping = page.getByRole("region", { name: "Shipping" });
    await expect(shipping).toContainText("CGK1234567890");
    expect((await track(api, O.tracking_token)).shipment?.tracking_number).toBe("CGK1234567890");
    expect((await detail(request)).status).toBe("SHIPPED");
    await expect(page.getByRole("region", { name: "Delivery address" }).getByRole("button", { name: "Change address" })).toHaveCount(0);
  });

  test("[SHP-15] the tracking number can be corrected after shipping without changing the status", async ({ page, request }) => {
    await open(page);
    const shipping = page.getByRole("region", { name: "Shipping" });
    await shipping.getByRole("button", { name: "Edit tracking number" }).click();
    const form = page.getByRole("form", { name: "Edit tracking number" });
    await expect(form.getByLabel("Tracking number")).toHaveValue("CGK1234567890");
    await form.getByLabel("Tracking number").fill("CGK0000000999");
    await form.getByRole("button", { name: "Save tracking number" }).click();
    await expect(shipping).toContainText("CGK0000000999");
    await expect(shipping).not.toContainText("CGK1234567890");
    await expect(badge(page)).toHaveText("Shipped");
    expect((await track(api, O.tracking_token)).shipment?.tracking_number).toBe("CGK0000000999");
    expect((await detail(request)).status).toBe("SHIPPED");
    await shots(page, "detail-shipped");
  });

  test("[ORD-07] complete asks for confirmation; afterwards nothing can be done and the resi can still be edited", async ({ page }) => {
    await open(page);
    const seen = writes(page);
    await actions(page).getByRole("button", { name: "Mark completed" }).click();
    const form = page.getByRole("form", { name: "Mark completed" });
    expect(seen).toEqual([]);
    await form.getByRole("button", { name: "Confirm" }).click();
    await expect(badge(page)).toHaveText("Completed");
    expect(seen).toEqual(["POST complete"]);
    expect(await buttons(page)).toEqual([]);
    await expect(actions(page).getByText("No action is available for this status.")).toBeVisible();
    await expect(page.getByRole("region", { name: "Shipping" }).getByRole("button", { name: "Edit tracking number" })).toBeVisible();
    const tl = page.getByRole("list", { name: "Timeline" }).getByRole("listitem");
    await expect(tl.last()).toContainText("Completed");
    await shots(page, "detail-completed");
  });
});

test.describe("[PAY-10][PAY-11] late payment and refunds (EXPIRED cannot be reached in a run, so the detail is rewritten and the writes are answered by the test)", () => {
  const expired = (o: Detail): Detail => ({ ...o, status: "EXPIRED", paid_at: null, shipment: null, allowed_actions: ["recover", "refund_required"] });

  test("an expired order offers recover and refund-required, nothing else", async ({ page }) => {
    await rewriteDetail(page, expired);
    await page.setViewportSize({ width: 1280, height: 900 });
    await open(page);
    await expect(badge(page)).toHaveText("Expired");
    expect((await buttons(page)).sort()).toEqual(["Mark refund needed", "Recover late payment"]);
    await actions(page).getByRole("button", { name: "Recover late payment" }).click();
    await expect(page.getByRole("form", { name: "Recover late payment" })).toContainText("quota");
    await shots(page, "detail-expired");
  });

  test("refund needed -> refunded: the refunded step needs a note, and the note is sent", async ({ page }) => {
    let state: Detail["status"] = "EXPIRED";
    let sent: unknown = null;
    await page.route(/\/api\/admin\/orders\/[^/?]+$/, async (route) => {
      const res = await route.fetch();
      const o = (await res.json()) as Detail;
      await route.fulfill({ response: res, json: { ...expired(o), status: state, allowed_actions: state === "EXPIRED" ? ["recover", "refund_required"] : state === "REFUND_REQUIRED" ? ["refunded"] : [] } });
    });
    await page.route(/\/api\/admin\/orders\/[^/]+\/(refund-required|refunded)$/, async (route) => {
      const kind = route.request().url().endsWith("refunded") ? "REFUNDED" : "REFUND_REQUIRED";
      sent = route.request().postDataJSON();
      state = kind;
      const o = (await (await route.fetch({ url: `${new URL(route.request().url()).origin}/api/admin/orders/${id}`, method: "GET" })).json()) as Detail;
      await route.fulfill({ json: { ...expired(o), status: kind, allowed_actions: kind === "REFUND_REQUIRED" ? ["refunded"] : [] } });
    });
    await open(page);
    await actions(page).getByRole("button", { name: "Mark refund needed" }).click();
    await page.getByRole("form", { name: "Mark refund needed" }).getByRole("button", { name: "Confirm" }).click();
    await expect(badge(page)).toHaveText("Refund due");
    expect(sent).toEqual({});
    expect(await buttons(page)).toEqual(["Mark refunded"]);

    await actions(page).getByRole("button", { name: "Mark refunded" }).click();
    const form = page.getByRole("form", { name: "Mark refunded" });
    await form.getByRole("button", { name: "Confirm" }).click();
    await expect(form.getByText("This field is required.")).toBeVisible();
    expect(state).toBe("REFUND_REQUIRED");
    await form.getByLabel("Note").fill("Transferred back via BCA on 22 Dec");
    await form.getByRole("button", { name: "Confirm" }).click();
    await expect(badge(page)).toHaveText("Refunded");
    expect(sent).toEqual({ note: "Transferred back via BCA on 22 Dec" });
    expect(await buttons(page)).toEqual([]);
  });
});

test.describe("[ADM-04] errors from the API", () => {
  test("a refused action shows a readable alert, keeps the order unchanged and keeps the form open (stale page: the real API answers 409)", async ({ page, request }) => {
    await rewriteDetail(page, (o) => ({ ...o, allowed_actions: ["approve"] }));
    await open(page);
    await actions(page).getByRole("button", { name: "Mark as paid" }).click();
    const form = page.getByRole("form", { name: "Mark as paid" });
    await form.getByRole("button", { name: "Confirm" }).click();
    await expect(alert(page).filter({ hasText: /not allowed/i })).toBeVisible();
    await expect(form).toBeVisible();
    await expect(badge(page)).toHaveText("Completed");
    expect((await detail(request)).status).toBe("COMPLETED");
  });

  test("a failed load shows an error with a retry, not a blank page", async ({ page }) => {
    await page.route(/\/api\/admin\/orders\?/, (route) => route.fulfill({ status: 500, json: { code: "internal", message: "boom" } }));
    await page.goto("/admin/orders");
    await expect(page.getByRole("alert").filter({ hasText: "Could not load" })).toBeVisible();
  });
});

test.describe("[ADM-02][NFR-05] mobile, touch targets and contrast", () => {
  for (const [w, h] of [[390, 844], [1280, 900]] as const) {
    test(`${w}px: queue and detail have no horizontal scroll, 44px targets and AA contrast`, async ({ page }) => {
      await page.setViewportSize({ width: w, height: h });
      await page.goto("/admin/orders");
      await expect(row(page, O.order_number)).toBeVisible();
      await noOverflow(page, `${w} queue`);
      await touchTargets(page, `${w} queue`);
      await textContrast(page, `${w} queue`);
      await shot(page, `${w}-queue-final`);
      await open(page);
      await noOverflow(page, `${w} detail`);
      await touchTargets(page, `${w} detail`);
      await textContrast(page, `${w} detail`);
      await shot(page, `${w}-detail-final`);
    });
  }

  test("390px: the action panel with its confirmation fits and stays reachable (rewritten to a reviewable order)", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await rewriteDetail(page, (o) => ({ ...o, status: "PAYMENT_REVIEW", allowed_actions: ["approve", "return_to_pending"] }));
    await open(page);
    await actions(page).getByRole("button", { name: "Return to awaiting payment" }).click();
    await expect(page.getByRole("form", { name: "Return to awaiting payment" })).toBeVisible();
    await noOverflow(page, "390 confirm");
    await touchTargets(page, "390 confirm");
    await textContrast(page, "390 confirm");
    await shot(page, "390-confirm-final");
  });
});

test.describe("[I18N-01] Indonesian admin labels", () => {
  test("the courier estimate on an order is in the page language", async ({ page, context }) => {
    await context.addCookies([{ name: "lang", value: "id", url: String(test.info().project.use.baseURL) }]);
    await rewriteDetail(page, (o) => ({ ...o, shipping: { ...o.shipping, etd_text: "2 - 3 days" } }));
    await page.goto(`/admin/orders/${id}`);
    await expect(page.getByText("2 - 3 hari")).toBeVisible();
    await expect(page.getByText("2 - 3 days")).toHaveCount(0);
  });
  test("the queue, tabs, detail and action labels switch to Indonesian from the lang cookie", async ({ page, context }) => {
    await context.addCookies([{ name: "lang", value: "id", url: String(test.info().project.use.baseURL) }]);
    await page.goto("/admin/orders");
    await expect(page.getByRole("heading", { level: 1, name: "Pesanan" })).toBeVisible();
    const tabs = page.getByRole("navigation", { name: "Status pesanan" });
    for (const t of ["Semua", "Perlu dicek", "Belum bayar", "Lunas", "Diproses", "Dikirim", "Selesai", "Kedaluwarsa", "Perlu refund", "Sudah refund"]) {
      await expect(tabs.getByRole("link", { name: t, exact: true })).toBeVisible();
    }
    await rewriteDetail(page, (o) => ({ ...o, status: "PAYMENT_REVIEW", allowed_actions: ["approve", "return_to_pending", "refunded"] }));
    await page.goto(`/admin/orders/${id}`);
    await expect(page.getByRole("region", { name: "Tindakan" })).toBeVisible();
    expect((await page.getByRole("region", { name: "Tindakan" }).getByRole("button").allTextContents()).map((t) => t.trim()).sort()).toEqual(["Kembalikan ke belum bayar", "Tandai lunas", "Tandai sudah refund"].sort());
    await expect(page.getByRole("region", { name: "Pembeli" })).toContainText(BUYER_NOTE);
    await shots(page, "id-detail");
    await context.clearCookies({ name: "lang" });
  });
});
