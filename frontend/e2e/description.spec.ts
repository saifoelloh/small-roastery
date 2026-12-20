import { expect, test, type APIRequestContext } from "@playwright/test";

const stamp = Date.now();
const slugOf = (name: string) => name.toLowerCase().replace(/[^a-z0-9]+/g, "-");

async function createViaApi(request: APIRequestContext, name: string, description: string) {
  const { csrf_token } = await (await request.get("/api/admin/me")).json();
  return request.post("/api/admin/products", {
    headers: { "X-CSRF-Token": csrf_token },
    data: { slug: slugOf(name), name, type: "FILTER", series: "DAILY", origin: "Guji", process: "Washed", roast_level: "Light", tasting_notes: "Jasmine", description, variants: [{ weight_g: 100, price_idr: 50000 }] },
  });
}

test.describe.serial("[CAT-12] product description is Markdown, written in a WYSIWYG editor", () => {
  const name = `E2E Markdown ${stamp}`;
  const slug = slugOf(name);

  test("the admin formats text in the editor and the storefront shows it rendered", async ({ page }) => {
    await page.goto("/admin/products/new");
    await page.getByLabel("Name", { exact: true }).fill(name);
    await page.getByLabel("100 g (Rp)").fill("65000");
    await page.getByLabel("Origin").fill("Guji");
    await page.getByLabel("Process", { exact: true }).fill("Washed");
    await page.getByLabel("Roast level").fill("Light");
    await page.getByLabel("Tasting notes", { exact: true }).fill("Jasmine");
    const editor = page.getByRole("textbox", { name: "Description" });
    await editor.click();
    await page.keyboard.type("Notes of ");
    await page.getByRole("button", { name: "Bold" }).click();
    await page.keyboard.type("cherry");
    await page.getByRole("button", { name: "Bold" }).click();
    await page.keyboard.type(" and honey.");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page).toHaveURL(/\/admin\/products\/[0-9a-f-]{36}$/);

    await page.goto(`/en/product/${slug}`);
    await expect(page.locator("main strong", { hasText: "cherry" })).toBeVisible();
    await expect(page.locator("main")).not.toContainText("**");
  });

  test("reopening the product shows the formatting again, not Markdown symbols", async ({ page }) => {
    await page.goto("/admin/products?q=" + encodeURIComponent(name));
    await page.getByRole("link", { name }).click();
    const editor = page.getByRole("textbox", { name: "Description" });
    await expect(editor.locator("strong", { hasText: "cherry" })).toBeVisible();
    await expect(editor).not.toContainText("**");
  });

  test("raw HTML is refused by the API", async ({ request }) => {
    const res = await createViaApi(request, `E2E Html ${stamp}`, "<script>alert(1)</script>");
    expect(res.status()).toBe(400);
  });

  test("a description that was never edited is saved byte for byte, even if the editor would reformat it", async ({ page, request }) => {
    const legacy = `E2E Legacy ${stamp}`;
    const legacyText = "Line one\nLine two\n\n* odd bullet";
    const created = await createViaApi(request, legacy, legacyText);
    expect(created.status()).toBe(201);
    const { id } = await created.json();
    await page.goto(`/admin/products/${id}`);
    await expect(page.getByRole("textbox", { name: "Description" })).toBeVisible();
    await page.getByLabel("Origin").fill("Edited origin");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText("Saved")).toBeVisible();
    const after = await (await request.get(`/api/admin/products/${id}`)).json();
    expect(after.description).toBe(legacyText);
    expect(after.origin).toBe("Edited origin");
  });

  test("a javascript: link in a description never becomes a clickable link on the storefront", async ({ page, request }) => {
    const evil = `E2E Evil ${stamp}`;
    expect((await createViaApi(request, evil, "[click me](javascript:alert(1)) and [fine](https://example.com)")).status()).toBe(201);
    await page.goto(`/en/product/${slugOf(evil)}`);
    await expect(page.locator("main a[href^='https://example.com']")).toHaveCount(1);
    await expect(page.locator("main a[href^='javascript' i]")).toHaveCount(0);
  });
});
