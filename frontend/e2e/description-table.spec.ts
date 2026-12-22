import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

const stamp = Date.now();
const slugOf = (name: string) => name.toLowerCase().replace(/[^a-z0-9]+/g, "-");
const TABLE = "| Size | Water |\n| --- | --- |\n| 100 g | 1.6 L |";

async function createViaApi(request: APIRequestContext, name: string, description: string) {
  const { csrf_token } = await (await request.get("/api/admin/me")).json();
  return request.post("/api/admin/products", {
    headers: { "X-CSRF-Token": csrf_token },
    data: { slug: slugOf(name), name, type: "FILTER", series: "DAILY", origin: "Guji", process: "Washed", roast_level: "Light", tasting_notes: "Jasmine", description, variants: [{ weight_g: 100, price_idr: 50000 }] },
  });
}

const rowsOf = async (page: Page, scope: string) => {
  await expect(page.locator(`${scope} table`)).toBeVisible();
  return page.locator(`${scope} table tr`).evaluateAll((trs) => trs.map((tr) => [...tr.querySelectorAll("th,td")].map((c) => c.textContent?.trim() ?? "")));
};

test.describe("[CAT-12] GFM tables in a description survive the WYSIWYG editor", () => {
  test("a table that exists in the stored description is still there after the admin edits other text and saves", async ({ page, request }) => {
    const name = `E2E Table Keep ${stamp}`;
    const created = await createViaApi(request, name, `Intro\n\n${TABLE}`);
    expect(created.status()).toBe(201);
    const { id } = await created.json();

    await page.goto(`/admin/products/${id}`);
    const editor = page.getByRole("textbox", { name: "Description" });
    await expect(editor.locator("table")).toBeVisible();
    await editor.locator("p").first().click();
    await page.keyboard.press("End");
    await page.keyboard.type(" more");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText("Saved")).toBeVisible();

    const after = await (await request.get(`/api/admin/products/${id}`)).json();
    expect(after.description).toContain("| Size");
    expect(after.description).toContain("1.6 L");
    await page.goto(`/en/product/${slugOf(name)}`);
    expect(await rowsOf(page, "main .md-body")).toEqual([["Size", "Water"], ["100 g", "1.6 L"]]);
  });

  test("create a table with the toolbar, save, reopen, add a row, save again: the storefront shows the same table", async ({ page, request }) => {
    const name = `E2E Table Roundtrip ${stamp}`;
    const slug = slugOf(name);
    await page.goto("/admin/products/new");
    await page.getByLabel("Name", { exact: true }).fill(name);
    await page.getByLabel("100 g (Rp)").fill("65000");
    await page.getByLabel("Origin").fill("Guji");
    await page.getByLabel("Process", { exact: true }).fill("Washed");
    await page.getByLabel("Roast level").fill("Light");
    await page.getByLabel("Tasting notes", { exact: true }).fill("Jasmine");
    const editor = page.getByRole("textbox", { name: "Description" });
    await editor.click();
    await page.keyboard.type("Brew guide");
    await page.keyboard.press("Enter");
    await page.getByRole("button", { name: "Insert table" }).click();
    for (const cell of ["Size", "Water", "Time", "100 g", "1.6 L", "3:00", "250 g", "4 L", "3:30"]) {
      await page.keyboard.type(cell);
      if (cell !== "3:30") await page.keyboard.press("Tab");
    }
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page).toHaveURL(/\/admin\/products\/[0-9a-f-]{36}$/);
    const id = page.url().split("/").pop()!;
    const first = [["Size", "Water", "Time"], ["100 g", "1.6 L", "3:00"], ["250 g", "4 L", "3:30"]];

    await page.goto(`/en/product/${slug}`);
    expect(await rowsOf(page, "main .md-body")).toEqual(first);

    await page.goto(`/admin/products/${id}`);
    await expect(editor.locator("table")).toBeVisible();
    expect(await rowsOf(page, '[role="textbox"]')).toEqual(first);
    await editor.locator("td", { hasText: "3:30" }).click();
    await page.getByRole("button", { name: "Add row" }).click();
    await page.keyboard.press("Tab");
    await page.keyboard.type("500 g");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page.getByText("Saved")).toBeVisible();

    const saved = await (await request.get(`/api/admin/products/${id}`)).json();
    expect(saved.description).toContain("Brew guide");
    await page.goto(`/en/product/${slug}`);
    expect(await rowsOf(page, "main .md-body")).toEqual([...first, ["500 g", "", ""]]);
  });

  test("a line break inside a cell is refused by the editor, so the saved Markdown never has raw HTML for the API to reject", async ({ page, request }) => {
    const name = `E2E Table Break ${stamp}`;
    await page.goto("/admin/products/new");
    await page.getByLabel("Name", { exact: true }).fill(name);
    await page.getByLabel("100 g (Rp)").fill("65000");
    await page.getByLabel("Origin").fill("Guji");
    await page.getByLabel("Process", { exact: true }).fill("Washed");
    await page.getByLabel("Roast level").fill("Light");
    await page.getByLabel("Tasting notes", { exact: true }).fill("Jasmine");
    const editor = page.getByRole("textbox", { name: "Description" });
    await editor.click();
    await page.getByRole("button", { name: "Insert table" }).click();
    await page.keyboard.type("A");
    await page.keyboard.press("Shift+Enter");
    await page.keyboard.type("B");
    await page.keyboard.press("Enter");
    await page.keyboard.type("C");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(page).toHaveURL(/\/admin\/products\/[0-9a-f-]{36}$/);
    const id = page.url().split("/").pop()!;
    const saved = await (await request.get(`/api/admin/products/${id}`)).json();
    expect(saved.description).not.toMatch(/<br/i);
    expect(saved.description).toContain("| A");
  });

  test("table controls: the row and column buttons only show inside a table, the header row cannot be deleted, delete table removes it", async ({ page }) => {
    await page.goto("/admin/products/new");
    const editor = page.getByRole("textbox", { name: "Description" });
    await editor.click();
    const toolbar = page.getByRole("toolbar", { name: "Formatting" });
    for (const n of ["Add row", "Add column", "Delete row", "Delete column", "Delete table"]) await expect(toolbar.getByRole("button", { name: n })).toHaveCount(0);

    await toolbar.getByRole("button", { name: "Insert table" }).click();
    await expect(editor.locator("table")).toBeVisible();
    for (const n of ["Insert table", "Add row", "Add column", "Delete row", "Delete column", "Delete table"]) {
      const box = await toolbar.getByRole("button", { name: n }).boundingBox();
      expect(box, n).not.toBeNull();
      expect(box!.height, n).toBeGreaterThanOrEqual(44);
      expect(box!.width, n).toBeGreaterThanOrEqual(44);
    }
    await expect(toolbar.getByRole("button", { name: "Delete row" })).toBeDisabled();
    await editor.locator("tr").nth(1).locator("td").first().click();
    await expect(toolbar.getByRole("button", { name: "Delete row" })).toBeEnabled();
    await toolbar.getByRole("button", { name: "Delete row" }).click();
    await expect(editor.locator("tr")).toHaveCount(2);
    await toolbar.getByRole("button", { name: "Delete column" }).click();
    await expect(editor.locator("tr").first().locator("th")).toHaveCount(2);
    await toolbar.getByRole("button", { name: "Add column" }).click();
    await expect(editor.locator("tr").first().locator("th")).toHaveCount(3);
    await toolbar.getByRole("button", { name: "Delete table" }).click();
    await expect(editor.locator("table")).toHaveCount(0);
    await expect(toolbar.getByRole("button", { name: "Add row" })).toHaveCount(0);
  });

  test("the table controls are named in Indonesian when the admin language is id", async ({ page, context }) => {
    await context.addCookies([{ name: "lang", value: "id", url: "http://127.0.0.1:3100" }]);
    await page.goto("/admin/products/new");
    const editor = page.getByRole("textbox", { name: "Deskripsi" });
    await editor.click();
    const toolbar = page.getByRole("toolbar", { name: "Format teks" });
    await toolbar.getByRole("button", { name: "Sisipkan tabel" }).click();
    for (const n of ["Tambah baris", "Tambah kolom", "Hapus baris", "Hapus kolom", "Hapus tabel"]) await expect(toolbar.getByRole("button", { name: n })).toBeVisible();
  });
});
