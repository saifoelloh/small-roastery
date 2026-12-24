import { expect, request as pwRequest, test, type Locator, type Page } from "@playwright/test";
import { putSettings } from "./order-flow";
import { png, seedStocked, type Product } from "./seed";

// [SHP-10] The map pin. Tiles are stubbed (no external network), areas, rates and the order POST are mocked, so no real search or
// order is spent; the one exception is the admin test, which places a single real INSTANT order on the ::1 rate-limit bucket.
test.describe.configure({ mode: "serial" });

let pool: Product[] = [];
const DEFAULT = { lat: -6.248, lng: 106.808 }; // centre of Jakarta Selatan, the area the tests pick
const AREAS = [
  { id: "FAKE-JKT-TEBET", name: "Tebet, Jakarta Selatan, DKI Jakarta. 12810", city: "Jakarta Selatan", province: "DKI Jakarta", postal_code: "12810" },
  { id: "FAKE-BDG-COBLONG", name: "Coblong, Bandung, Jawa Barat. 40132", city: "Bandung", province: "Jawa Barat", postal_code: "40132" },
];
const rate = (courier: string, cls: "REGULAR" | "INSTANT", cost: number) => ({ courier, service: "Svc", class: cls, cost_idr: cost, etd_text: "2 days", est_ship_date: "2031-02-03", is_fallback: false });

type RatesBody = { destination_area_id: string; dest_lat?: number; dest_lng?: number };
type OrderBody = { shipping: { class: string }; address: { dest_lat?: number; dest_lng?: number } };

test.beforeAll(async ({ request }) => {
  pool = await seedStocked(request, "pin-e2e", 1, "Pin E2E");
  expect(pool[0].available).toBe(true);
});

/** Stubs tiles, areas, rates (INSTANT only when a point came with the request) and the order POST (always refused, so nothing is placed). */
async function setup(page: Page) {
  const v = pool[0].variants.find((x) => x.weight_g === 100)!;
  await page.addInitScript((raw) => {
    if (!sessionStorage.getItem("e2e-cart")) {
      localStorage.setItem("roastery.cart", raw);
      sessionStorage.setItem("e2e-cart", "1");
    }
  }, JSON.stringify({ v: 1, items: [{ variantId: v.id, productSlug: pool[0].slug, name: pool[0].name, weight_g: 100, unit_price_idr: v.price_idr, qty: 1 }] }));

  const tiles: string[] = [];
  const external: string[] = [];
  page.on("request", (r) => {
    const u = new URL(r.url());
    if (u.protocol.startsWith("http") && !["127.0.0.1", "localhost", "[::1]"].includes(u.hostname) && u.hostname !== "tile.openstreetmap.org") external.push(r.url());
  });
  await page.route("**/tile.openstreetmap.org/**", (route) => {
    tiles.push(route.request().url());
    return route.fulfill({ contentType: "image/png", body: png("tile") });
  });
  await page.route("**/api/shipping/areas*", (route) => {
    const q = (new URL(route.request().url()).searchParams.get("q") ?? "").toLowerCase();
    return route.fulfill({ json: { items: AREAS.filter((a) => a.name.toLowerCase().includes(q)) } });
  });
  const sent: RatesBody[] = [];
  await page.route("**/api/shipping/rates", (route) => {
    const body = route.request().postDataJSON() as RatesBody;
    sent.push(body);
    const rates = [rate("Reg", "REGULAR", 10000), ...(body.dest_lat !== undefined ? [rate("Bike", "INSTANT", 15000)] : [])];
    return route.fulfill({ json: { total_weight_g: 200, need_manual_confirmation: false, rates } });
  });
  const orders: OrderBody[] = [];
  await page.route("**/api/orders", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    orders.push(route.request().postDataJSON() as OrderBody);
    return route.fulfill({ status: 409, json: { code: "store_closed", message: "stub" } });
  });
  return { tiles, external, sent, orders, last: () => sent.at(-1) };
}

async function pickArea(page: Page, q = "tebet", choose: RegExp = /^Choose Tebet/) {
  await page.getByLabel("District or postal code").fill(q);
  await page.getByRole("button", { name: choose }).first().click();
  await expect(page.getByRole("radio").first()).toBeVisible();
}

const openMap = async (page: Page) => {
  await page.getByRole("button", { name: "Pick on map" }).click();
  const map = page.locator(".pin-map");
  await expect(map).toBeVisible();
  return map;
};

/** Clicks the map `dx` px right of its centre and `dy` px below it. */
async function clickMap(map: Locator, dx: number, dy = 0) {
  const b = (await map.boundingBox())!;
  await map.click({ position: { x: b.width / 2 + dx, y: b.height / 2 + dy } });
}

const marker = (map: Locator) => map.locator(".leaflet-marker-icon");

test.describe("[SHP-10] map pin in checkout", () => {
  test("[SHP-10] Leaflet loads only when the map is opened, and the default view is not a pin: nothing is sent until the buyer chooses a point", async ({ page }) => {
    const s = await setup(page);
    const scriptsMention = (needle: string) =>
      page.evaluate(async (n) => {
        const urls = performance.getEntriesByType("resource").map((e) => e.name).filter((u) => /\.js(\?|$)/.test(u));
        for (const u of urls) if ((await (await fetch(u)).text()).includes(n)) return true;
        return false;
      }, needle);

    await page.goto("/en/checkout");
    await pickArea(page);
    await expect(page.locator(".leaflet-container")).toHaveCount(0);
    expect(s.tiles, "no tile is fetched before the map is opened").toEqual([]);
    expect(await scriptsMention("leaflet-control-attribution"), "Leaflet is not in the scripts loaded so far").toBe(false);

    const toggle = page.locator('button[aria-controls="pin-map"]');
    await expect(toggle).toHaveText("Pick on map");
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    const map = await openMap(page);
    await expect(toggle).toHaveText("Hide map");
    await expect(toggle).toHaveAttribute("aria-expanded", "true");
    expect(await scriptsMention("leaflet-control-attribution")).toBe(true);
    await expect.poll(() => s.tiles.length).toBeGreaterThan(0);

    await expect(map.getByRole("link", { name: "OpenStreetMap" }), "[SHP-10] the OSM attribution is shown").toHaveAttribute("href", "https://www.openstreetmap.org/copyright");
    await expect(map).toHaveAttribute("aria-label", "Map for placing your pin");
    await expect(page.locator("#pin-hint"), "[NFR-04] the buyer is told the point leaves the browser before an instant courier is chosen").toContainText("courier partner to price delivery");
    await expect(page.locator("#pin-map-help")).toContainText("OpenStreetMap, which sees your IP address");
    const zoom = (await map.locator(".leaflet-control-zoom-in").boundingBox())!;
    expect(Math.min(zoom.width, zoom.height), "zoom buttons are 44px targets").toBeGreaterThanOrEqual(44);
    for (const name of ["Use my location", "Hide map", "Pin the map centre"]) {
      expect((await page.getByRole("button", { name }).boundingBox())!.height, name).toBeGreaterThanOrEqual(44);
    }

    await expect(marker(map)).toHaveCount(0);
    await expect(page.getByText("Location pinned")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Remove pin" })).toHaveCount(0);
    await expect(page.locator("label", { hasText: "Instant" })).toHaveCount(0);
    expect(s.sent.length).toBeGreaterThan(0);
    expect(s.sent.every((b) => b.dest_lat === undefined && b.dest_lng === undefined), "no coordinate was sent for the opening view").toBe(true);
    expect(s.external, "nothing but the stubbed tile host leaves the machine").toEqual([]);

    await toggle.click();
    await expect(page.locator(".leaflet-container")).toHaveCount(0);
  });

  test("[SHP-10] a click places the pin, dragging it moves it, and the order carries the final point", async ({ page }) => {
    const s = await setup(page);
    await page.goto("/en/checkout");
    await page.getByLabel("Name", { exact: true }).fill("Budi Santoso");
    await page.getByLabel("WhatsApp number").fill("0812 3456 7890");
    await page.getByLabel("Email").fill("budi@example.com");
    await page.getByLabel("Full address").fill("Jl. Tebet Raya No. 5, RT 3/RW 2");
    await pickArea(page);
    const map = await openMap(page);

    await clickMap(map, 100);
    await expect.poll(() => s.last()?.dest_lat).toBeDefined();
    const placed = { lat: s.last()!.dest_lat!, lng: s.last()!.dest_lng! };
    expect(placed.lat).toBeCloseTo(DEFAULT.lat, 1);
    expect(placed.lng).toBeGreaterThan(DEFAULT.lng + 0.04);
    expect(placed.lng).toBeLessThan(DEFAULT.lng + 0.1);
    expect(String(placed.lat).split(".")[1]?.length ?? 0, "about 1 m precision").toBeLessThanOrEqual(5);
    await expect(marker(map)).toHaveCount(1);
    await expect(page.getByText("Location pinned")).toBeVisible();
    await expect(page.locator("label", { hasText: "Instant" })).toBeVisible();
    await expect(page.locator("body")).not.toContainText(String(placed.lng));

    await marker(map).scrollIntoViewIfNeeded(); // page.mouse works in viewport coordinates
    const m = (await marker(map).boundingBox())!;
    const [cx, cy] = [m.x + m.width / 2, m.y + m.height / 2];
    await page.mouse.move(cx, cy);
    await page.mouse.down();
    await page.mouse.move(cx + 60, cy + 40, { steps: 8 });
    await page.mouse.up();
    await expect.poll(() => s.last()!.dest_lng!).toBeGreaterThan(placed.lng + 0.02);
    expect(s.last()!.dest_lat!, "dragging down moves south").toBeLessThan(placed.lat - 0.015);
    await expect(marker(map)).toHaveCount(1);

    await page.locator("label", { hasText: "Instant" }).locator("input").check();
    await page.getByRole("checkbox", { name: "I'm not a robot" }).check();
    await page.getByRole("button", { name: "Place order" }).click();
    await expect.poll(() => s.orders.length).toBe(1);
    expect(s.orders[0].shipping.class).toBe("INSTANT");
    expect(s.orders[0].address).toMatchObject({ dest_lat: s.last()!.dest_lat, dest_lng: s.last()!.dest_lng });
    expect(s.orders[0].address.dest_lng).not.toBe(placed.lng);
  });

  test("[SHP-10] the pin can be placed and moved with the keyboard alone", async ({ page }) => {
    const s = await setup(page);
    await page.goto("/en/checkout");
    await pickArea(page);
    await page.getByRole("button", { name: "Pick on map" }).focus();
    await page.keyboard.press("Enter");
    const map = page.locator(".pin-map");
    await expect(map).toBeVisible();

    await map.focus();
    for (let i = 0; i < 2; i++) {
      await page.keyboard.press("ArrowRight");
      await page.waitForTimeout(600); // Leaflet ignores an arrow while its 250 ms pan is still running
    }
    const place = page.getByRole("button", { name: "Pin the map centre" });
    await place.focus();
    await page.keyboard.press("Enter");
    await expect.poll(() => s.last()?.dest_lng).toBeGreaterThan(DEFAULT.lng + 0.08);
    const first = { lat: s.last()!.dest_lat!, lng: s.last()!.dest_lng! };
    expect(first.lat).toBeCloseTo(DEFAULT.lat, 1);
    await expect(marker(map)).toHaveCount(1);

    await map.focus();
    for (let i = 0; i < 2; i++) {
      await page.keyboard.press("ArrowDown");
      await page.waitForTimeout(600);
    }
    const move = page.getByRole("button", { name: "Move pin to the map centre" });
    await move.focus();
    await page.keyboard.press("Enter");
    await expect.poll(() => s.last()!.dest_lat!).toBeLessThan(first.lat - 0.05);
    expect(Math.abs(s.last()!.dest_lng! - first.lng)).toBeLessThan(0.01);
    await expect(marker(map)).toHaveCount(1);
  });

  test("[SHP-10] the location button moves an existing pin and keeps the buyer's instant choice", async ({ page, context }) => {
    await context.grantPermissions(["geolocation"]);
    await context.setGeolocation({ latitude: -6.3, longitude: 106.81 });
    const s = await setup(page);
    await page.goto("/en/checkout");
    await pickArea(page);
    const map = await openMap(page);
    await clickMap(map, 100);
    await expect.poll(() => s.last()?.dest_lat).toBeDefined();
    await page.locator("label", { hasText: "Instant" }).locator("input").check();

    await page.getByRole("button", { name: "Use my location" }).click();
    await expect.poll(() => s.last()?.dest_lat).toBe(-6.3);
    expect(s.last()!.dest_lng).toBe(106.81);
    await expect(marker(map)).toHaveCount(1);
    const [mb, b] = [(await marker(map).boundingBox())!, (await map.boundingBox())!];
    expect(mb.x, "the map follows the pin").toBeGreaterThan(b.x);
    expect(mb.x + mb.width).toBeLessThan(b.x + b.width);
    await expect(page.locator("label", { has: page.locator("input[type=radio]:checked") })).toContainText("Instant");
    const firstPinned = s.sent.findIndex((x) => x.dest_lat !== undefined);
    expect(s.sent.slice(firstPinned).every((x) => x.dest_lat !== undefined), "the old pin was never dropped while locating").toBe(true);
  });

  test("[SHP-10] changing the area removes the pin: it is not kept, shown or sent; a new one can be placed", async ({ page }) => {
    const s = await setup(page);
    await page.goto("/en/checkout");
    await pickArea(page);
    const map = await openMap(page);
    await clickMap(map, -80, 30);
    await expect.poll(() => s.last()?.dest_lat).toBeDefined();
    const firstArea = s.last()!.destination_area_id;

    await page.getByRole("button", { name: "Change area" }).click();
    await pickArea(page, "coblong", /^Choose Coblong/);
    await expect.poll(() => s.last()!.destination_area_id).not.toBe(firstArea);
    expect(s.last()).not.toHaveProperty("dest_lat");
    expect(s.last()).not.toHaveProperty("dest_lng");
    await expect(page.locator(".pin-map")).toBeVisible();
    await expect(marker(page.locator(".pin-map"))).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Remove pin" })).toHaveCount(0);
    await expect(page.getByText("Location pinned")).toHaveCount(0);
    await expect(page.locator("label", { hasText: "Instant" })).toHaveCount(0);

    await clickMap(page.locator(".pin-map"), 0, 0);
    await expect.poll(() => s.last()?.dest_lat).toBeDefined();
    expect(s.last()!.destination_area_id).not.toBe(firstArea);
    await expect(marker(page.locator(".pin-map"))).toHaveCount(1);

    await page.getByRole("button", { name: "Remove pin" }).click();
    await expect(marker(page.locator(".pin-map"))).toHaveCount(0);
    await expect.poll(() => s.last()).not.toHaveProperty("dest_lat");
  });

  test("[SHP-10] a location answer that arrives late does not override what the buyer did since", async ({ page }) => {
    await page.addInitScript(() => {
      const w = window as unknown as { answers: PositionCallback[] };
      w.answers = [];
      navigator.geolocation.getCurrentPosition = (ok) => void w.answers.push(ok);
    });
    const s = await setup(page);
    await page.goto("/en/checkout");
    await pickArea(page);
    const map = await openMap(page);
    const locate = page.getByRole("button", { name: "Use my location" });
    const answerLate = async () => {
      await page.evaluate(() => (window as unknown as { answers: PositionCallback[] }).answers.shift()!({ coords: { latitude: -6.3, longitude: 106.81 } } as GeolocationPosition));
      await page.waitForTimeout(500);
    };

    await locate.click();
    await clickMap(map, 100);
    await expect.poll(() => s.last()?.dest_lng).toBeGreaterThan(DEFAULT.lng + 0.04);
    await answerLate();
    expect(s.last()!.dest_lat, "the point picked on the map stays").not.toBe(-6.3);

    await locate.click();
    await page.getByRole("button", { name: "Remove pin" }).click();
    await answerLate();
    await expect(marker(map)).toHaveCount(0);
    expect(s.last(), "a removed pin stays removed").not.toHaveProperty("dest_lat");

    await locate.click();
    await page.getByRole("button", { name: "Change area" }).click();
    await pickArea(page, "coblong", /^Choose Coblong/);
    await answerLate();
    await expect(page.getByRole("button", { name: "Remove pin" })).toHaveCount(0);
    expect(s.last(), "nothing is pinned for the new area").not.toHaveProperty("dest_lat");
  });

  test("[SHP-10] the map opens on the chosen area, and a point far from it is not used", async ({ page, context }) => {
    await context.grantPermissions(["geolocation"]);
    await context.setGeolocation({ latitude: -6.3, longitude: 106.81 }); // Jakarta, far from the Bandung area below
    const s = await setup(page);
    await page.goto("/en/checkout");
    await pickArea(page, "coblong", /^Choose Coblong/);
    await openMap(page);

    await page.getByRole("button", { name: "Pin the map centre" }).click();
    await expect.poll(() => s.last()?.dest_lat).toBeCloseTo(-6.911, 2);
    expect(s.last()!.dest_lng).toBeCloseTo(107.61, 2);
    await page.locator("label", { hasText: "Instant" }).locator("input").check();

    await page.getByRole("button", { name: "Use my location" }).click();
    await expect(page.getByRole("alert").filter({ hasText: "This pin is outside Bandung" })).toBeVisible();
    await expect.poll(() => s.last()).not.toHaveProperty("dest_lat");
    await expect(page.getByText("Location pinned")).toHaveCount(0);
    await expect(page.locator("label", { hasText: "Instant" })).toHaveCount(0);
    const picked = page.locator("label", { has: page.locator("input[type=radio]:checked") });
    await expect(picked, "a regular courier takes over the dropped instant choice").toHaveCount(1);
    await expect(page.getByRole("button", { name: "Remove pin" })).toBeVisible();

    // The map goes back to the area's city, so the next point can be chosen there (w5 #29).
    await page.getByRole("button", { name: "Move pin to the map centre" }).click();
    await expect.poll(() => s.last()?.dest_lat).toBeCloseTo(-6.911, 2);
    await expect(page.getByRole("alert").filter({ hasText: "This pin is outside" })).toHaveCount(0);
  });

  test("[SHP-10] the map and its controls are in Indonesian", async ({ page }) => {
    await setup(page);
    await page.goto("/id/checkout");
    await page.getByLabel("Kecamatan atau kode pos").fill("tebet");
    await page.getByRole("button", { name: /^Pilih Tebet/ }).first().click();
    await page.getByRole("button", { name: "Pilih di peta" }).click();
    await expect(page.getByRole("group", { name: "Peta untuk menandai lokasi Anda" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Tandai titik tengah peta" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Sembunyikan peta" })).toBeVisible();
  });
});

test.describe("[SHP-10] the stored point in the admin order", () => {
  const PIN = { lat: -6.3, lng: 106.81 };

  // One real INSTANT order straight on the API over IPv6 loopback, like admin-orders.spec (own rate-limit bucket).
  test("[SHP-10] shows the buyer's point with a link to open it, and nothing when the order has no pin", async ({ page, request }, info) => {
    await putSettings(request, { origin: { area_id: "FAKE-JKT-CILANDAK", address: "Jl. Kopi 1" }, daily_order_cap: 50, store_open: true, flat_rate_fallback: { enabled: false, cost_idr: 0, label: "Tarif flat" } });
    const origin = new URL(process.env.API_ORIGIN ?? String(info.project.use.baseURL));
    if (process.env.API_ORIGIN) origin.hostname = "[::1]";
    const api = await pwRequest.newContext({ baseURL: origin.origin });
    try {
      const items = [{ variant_id: pool[0].variants.find((x) => x.weight_g === 100)!.id, qty: 1 }];
      const areas = await api.get("/api/shipping/areas?q=tebet");
      expect(areas.status()).toBe(200);
      const area = (await areas.json()).items[0] as { id: string; postal_code: string };
      const quote = await api.post("/api/shipping/rates", { data: { destination_area_id: area.id, items, dest_lat: PIN.lat, dest_lng: PIN.lng } });
      expect(quote.status()).toBe(200);
      const instant = ((await quote.json()).rates as { courier: string; service: string; class: string }[]).find((r) => r.class === "INSTANT");
      expect(instant, "the fake provider offers INSTANT for a pinned point").toBeDefined();
      const placed = await api.post("/api/orders", {
        headers: { "Idempotency-Key": `e2e_${crypto.randomUUID().replaceAll("-", "")}` },
        data: {
          items,
          customer: { name: "Rani Pin", phone: "081298765433", email: "rani.pin@example.com" },
          address: { text: "Jl. Tebet Barat Dalam No. 12, RT 4/RW 1", postal_code: area.postal_code, destination_area_id: area.id, dest_lat: PIN.lat, dest_lng: PIN.lng },
          shipping: { courier: instant!.courier, service: instant!.service, class: "INSTANT" },
          captcha_token: "dev-ok",
        },
      });
      expect(placed.status(), await placed.text()).toBe(201);
      const { order_number: number } = (await placed.json()) as { order_number: string };
      const found = await request.get(`/api/admin/orders?q=${encodeURIComponent(number)}`);
      const id = ((await found.json()).items as { id: string; order_number: string }[]).find((o) => o.order_number === number)!.id;
      const stored = (await (await request.get(`/api/admin/orders/${id}`)).json()) as { address: { dest_lat: number; dest_lng: number } };
      expect(stored.address).toMatchObject({ dest_lat: PIN.lat, dest_lng: PIN.lng });

      await page.goto(`/admin/orders/${id}`);
      await expect(page.getByRole("heading", { level: 1, name: number })).toBeVisible();
      await expect(page.getByTestId("order-pin")).toHaveText("-6.30000, 106.81000");
      const link = page.getByRole("link", { name: "Open in map" });
      await expect(link).toHaveAttribute("href", /^https:\/\/www\.openstreetmap\.org\/\?mlat=-6\.3&mlon=106\.81#map=17\/-6\.3\/106\.81$/);
      await expect(link).toHaveAttribute("target", "_blank");
      await expect(link).toHaveAttribute("rel", /noopener/);
      expect((await link.boundingBox())!.height).toBeGreaterThanOrEqual(44);

      await page.route(new RegExp(`/api/admin/orders/${id}$`), async (route) => {
        if (route.request().method() !== "GET") return route.fallback();
        const res = await route.fetch();
        const body = (await res.json()) as { address: Record<string, unknown> };
        return route.fulfill({ response: res, json: { ...body, address: { ...body.address, dest_lat: null, dest_lng: null } } });
      });
      await page.reload();
      await expect(page.getByRole("heading", { level: 1, name: number })).toBeVisible();
      await expect(page.getByTestId("order-pin")).toHaveCount(0);
      await expect(page.getByRole("link", { name: "Open in map" })).toHaveCount(0);
    } finally {
      await api.dispose();
    }
  });
});
