import { deflateSync, crc32 } from "node:zlib";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

const stamp = Date.now();

// A valid RGB PNG (width x 1); different widths give different files so each upload gets its own path.
function png(width: number) {
  const chunk = (type: string, data: Buffer) => {
    const body = Buffer.concat([Buffer.from(type), data]);
    const len = Buffer.alloc(4);
    len.writeUInt32BE(data.length);
    const crc = Buffer.alloc(4);
    crc.writeUInt32BE(crc32(body));
    return Buffer.concat([len, body, crc]);
  };
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(1, 4);
  ihdr[8] = 8;
  ihdr[9] = 2;
  const row = Buffer.concat([Buffer.from([0]), Buffer.alloc(width * 3, 200)]);
  return Buffer.concat([Buffer.from("89504e470d0a1a0a", "hex"), chunk("IHDR", ihdr), chunk("IDAT", deflateSync(row)), chunk("IEND", Buffer.alloc(0))]);
}
const field = (page: Page, name: string) => page.locator(`[name="${name}"]:visible`);
const attr = (page: Page, name: string, a: string) => field(page, name).getAttribute(a);
const invalid = (page: Page, name: string) => field(page, name).evaluate((el) => !(el as HTMLInputElement).checkValidity());

async function fillBasics(page: Page, name: string) {
  await page.goto("/admin/products/new");
  await page.getByLabel("Name", { exact: true }).fill(name);
  await page.getByLabel("100 g (Rp)").fill("65000");
}

test.describe.serial("[CAT-13] product form constraints", () => {
  test("every text field carries its length limit and every number its range", async ({ page }) => {
    await page.goto("/admin/products/new");
    for (const [name, max] of [["name", "120"], ["slug", "80"], ["origin", "80"], ["process", "80"], ["tasting_notes", "200"], ["brew_recipe", "1000"]]) {
      expect(await attr(page, name, "maxlength"), `${name} maxlength`).toBe(max);
    }
    expect(await attr(page, "rest_days_hint", "max")).toBe("60");
    expect(await attr(page, "rest_days_hint", "min")).toBe("0");
    for (const name of ["price_100", "price_200"]) {
      expect(await attr(page, name, "min"), `${name} min`).toBe("1");
      expect(await attr(page, name, "max"), `${name} max`).toBe("100000000");
    }
  });

  test("an active product cannot be saved without origin, process, and tasting notes, and has no roast level field", async ({ page }) => {
    await fillBasics(page, `E2E Bare ${stamp}`);
    for (const name of ["origin", "process", "tasting_notes"]) expect(await invalid(page, name), `${name} should be required`).toBe(true);
    await expect(page.getByLabel("Roast level"), "the roast level field is gone").toHaveCount(0);
    await expect(field(page, "roast_level")).toHaveCount(0);
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page).toHaveURL(/\/admin\/products\/new$/);
  });

  test("unticking Active makes those fields optional, so a draft can be saved; ticking it again requires them", async ({ page }) => {
    const name = `E2E Draft ${stamp}`;
    await fillBasics(page, name);
    await field(page, "is_active").uncheck();
    for (const name of ["origin", "process", "tasting_notes"]) expect(await invalid(page, name), `${name} should be optional`).toBe(false);
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page).toHaveURL(/\/admin\/products\/[0-9a-f-]{36}$/);
    await expect(field(page, "is_active")).not.toBeChecked();
    await field(page, "is_active").check();
    expect(await invalid(page, "origin")).toBe(true);
  });

  test("a product needs a price for at least one size, and the message says so", async ({ page }) => {
    await page.goto("/admin/products/new");
    await page.getByLabel("Name", { exact: true }).fill(`E2E NoPrice ${stamp}`);
    await field(page, "is_active").uncheck();
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.locator("p[role=alert]")).toHaveText("Enter a price for at least one size.");
  });

  test("a description over 5,000 characters is refused with a clear message", async ({ page }) => {
    await fillBasics(page, `E2E Long ${stamp}`);
    await field(page, "is_active").uncheck();
    await page.getByRole("textbox", { name: "Description" }).fill("a".repeat(5001));
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.locator("p[role=alert]")).toHaveText("The description is too long (5,000 characters at most).");
    await expect(page).toHaveURL(/\/admin\/products\/new$/);
  });

  test("the photo picker is disabled once a product has 8 photos", async ({ page, request }) => {
    const { csrf_token } = await (await request.get("/api/admin/me")).json();
    const paths: string[] = [];
    for (let i = 0; i < 8; i++) {
      const up = await request.post("/api/admin/uploads", { headers: { "X-CSRF-Token": csrf_token }, multipart: { file: { name: "p.png", mimeType: "image/png", buffer: png(2 + i) } } });
      expect(up.status()).toBe(201);
      paths.push((await up.json()).path);
    }
    expect(new Set(paths).size).toBe(8);
    const res = await request.post("/api/admin/products", {
      headers: { "X-CSRF-Token": csrf_token },
      data: { slug: `e2e-photos-${stamp}`, name: `E2E Photos ${stamp}`, type: "FILTER", series: "DAILY", is_active: false, image_paths: paths, variants: [{ weight_g: 100, price_idr: 50000 }] },
    });
    expect(res.status()).toBe(201);
    await page.goto(`/admin/products/${(await res.json()).id}`);
    await expect(page.locator("input[type=file]")).toBeDisabled();
    await expect(page.getByText("Up to 8 photos.")).toBeVisible();
  });

  test("the API says which field is wrong when the browser checks are bypassed", async ({ request }: { request: APIRequestContext }) => {
    const { csrf_token } = await (await request.get("/api/admin/me")).json();
    const res = await request.post("/api/admin/products", {
      headers: { "X-CSRF-Token": csrf_token },
      data: { slug: `e2e-bare-${stamp}`, name: "Bare", type: "FILTER", series: "DAILY", variants: [{ weight_g: 100, price_idr: 1000 }] },
    });
    expect(res.status()).toBe(400);
    expect((await res.json()).message).toContain("origin");
  });
});
