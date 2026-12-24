import { expect, test, type APIRequestContext, type Locator, type Page } from "@playwright/test";
import { createLot, postProduct, roastBatch, today } from "./seed";

// Real API in PROVIDER_MODE=fake. Every test records its own lot, so none depends on another test or an earlier run.
const stamp = Date.now();
let seq = 0;
const supplierName = () => `E2E Lot Edit ${stamp}-${++seq}`;

type Lot = { id: string; supplier: string; weight_g: number; price_per_kg_idr: number; note?: string };
const findLot = async (request: APIRequestContext, supplier: string) =>
  ((await (await request.get(`/api/admin/green-lots?q=${encodeURIComponent(supplier)}`)).json()).items as Lot[]).find((l) => l.supplier === supplier);

/** A 10,000 g lot with 4,000 g of green in a roasted batch, so its weight cannot go below 4,000 g and it cannot be deleted. */
async function usedLot(request: APIRequestContext, supplier: string) {
  const slug = "e2e-lot-edit";
  expect([201, 409]).toContain((await postProduct(request, slug, "E2E Lot Edit Product")).status());
  const product = (await (await request.get(`/api/products/${slug}`)).json()) as { id: string };
  await roastBatch(request, await createLot(request, supplier, 10_000), product.id, 4000, 3400);
}

const row = (page: Page, supplier: string) => page.getByRole("list", { name: "Recorded lots" }).getByRole("listitem").filter({ hasText: supplier });
const main = (page: Page) => page.getByRole("main");
const tall = async (el: Locator) => expect((await el.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);

async function open(page: Page, supplier: string) {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(`/admin/green-lots?q=${encodeURIComponent(supplier)}`);
  return row(page, supplier);
}

/** Opens the edit form and waits for its focus move to the supplier field, which would otherwise steal the next keystrokes. */
async function openEdit(page: Page, r: Locator, supplier: string) {
  await r.getByRole("button", { name: `Edit lot ${supplier}` }).click();
  await expect(page.getByLabel("Supplier", { exact: true })).toBeFocused();
}

test.describe("[INV-01] edit a green lot", () => {
  test("the form opens filled from the lot (1005 g is 1,005 kg), an untouched save keeps the weight, a changed one is stored and announced beside the form", async ({ page, request }) => {
    const supplier = supplierName();
    await createLot(request, supplier, 1005);
    const r = await open(page, supplier);
    const edit = r.getByRole("button", { name: `Edit lot ${supplier}` });
    await tall(edit);
    await tall(r.getByRole("button", { name: `Delete lot ${supplier}` }));
    await edit.click();

    await expect(page.getByRole("heading", { name: `Edit lot: ${supplier}` })).toBeVisible();
    await expect(page.getByLabel("Supplier", { exact: true })).toBeFocused();
    await expect(page.getByLabel("Supplier", { exact: true })).toHaveValue(supplier);
    await expect(page.getByLabel("Date received")).toHaveValue(today());
    await expect(page.getByLabel("Price per kg (Rp)")).toHaveValue("150000");
    const kg = page.getByLabel("Weight (kg)");
    await expect(kg).toHaveValue("1,005");
    await expect(page.getByText("= 1.005 kg", { exact: true })).toBeVisible();
    // The edit field refuses non-numeric input like the create field does.
    await kg.fill("1,005x");
    await expect(kg).toHaveValue("1,005");
    await tall(page.getByRole("button", { name: "Save changes" }));
    await tall(page.getByRole("button", { name: "Cancel" }));

    await page.getByRole("button", { name: "Save changes" }).click();
    const updated = main(page).getByRole("status").filter({ hasText: "Lot updated." });
    await expect(updated).toBeVisible();
    await expect(updated).toBeInViewport();
    expect((await findLot(request, supplier))?.weight_g).toBe(1005);
    await expect(page.getByRole("heading", { name: "Record a lot" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Save lot" })).toBeVisible();
    await expect(kg).toHaveValue("");

    await openEdit(page, r, supplier);
    await kg.fill("2,5");
    await page.getByLabel("Price per kg (Rp)").fill("160000");
    await page.getByLabel("Note (optional)").fill("restocked");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(updated).toBeVisible();
    await expect(r).toContainText("2,500 g");
    await expect(r).toContainText("Rp 160,000");
    await expect(r).toContainText("restocked");
    const stored = await findLot(request, supplier);
    expect([stored?.weight_g, stored?.price_per_kg_idr, stored?.note]).toEqual([2500, 160000, "restocked"]);
  });

  test("bad values are refused before anything is sent, and cancel leaves the lot as it was", async ({ page, request }) => {
    const supplier = supplierName();
    await createLot(request, supplier, 5000);
    const r = await open(page, supplier);
    const writes: string[] = [];
    page.on("request", (q) => q.method() === "PUT" && writes.push(q.url()));
    await openEdit(page, r, supplier);
    await page.getByLabel("Weight (kg)").fill("0");
    await page.getByLabel("Supplier", { exact: true }).fill("   ");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(page.getByRole("alert").filter({ hasText: "2 fields need attention" })).toBeVisible();
    await expect(page.getByLabel("Supplier", { exact: true })).toBeFocused();
    await expect(page.getByLabel("Weight (kg)")).toHaveAttribute("aria-invalid", "true");
    expect(writes).toEqual([]);

    await page.getByRole("button", { name: "Cancel" }).click();
    await expect(r.getByRole("button", { name: `Edit lot ${supplier}` })).toBeFocused();
    await expect(page.getByRole("heading", { name: "Record a lot" })).toBeVisible();
    await expect(page.getByLabel("Supplier", { exact: true })).toHaveValue("");
    await expect(main(page).getByRole("alert")).toHaveCount(0);
    expect((await findLot(request, supplier))?.weight_g).toBe(5000);
  });

  test("[INV-15] a weight below what batches already hold is refused in plain words and nothing changes; exactly that weight is accepted", async ({ page, request }) => {
    const supplier = supplierName();
    await usedLot(request, supplier);
    const r = await open(page, supplier);
    await openEdit(page, r, supplier);
    await page.getByLabel("Weight (kg)").fill("3,5");
    await page.getByRole("button", { name: "Save changes" }).click();

    const refused = main(page).getByRole("alert").filter({ hasText: "The weight cannot be below 4 kg, which is already in batches." });
    await expect(refused).toBeVisible();
    await expect(refused).toBeFocused();
    await expect(refused).not.toContainText("weight_g");
    await expect(refused).not.toContainText("conflict");
    await expect(page.getByRole("heading", { name: `Edit lot: ${supplier}` })).toBeVisible();
    await expect(page.getByLabel("Weight (kg)")).toHaveValue("3,5");
    expect((await findLot(request, supplier))?.weight_g).toBe(10_000);

    await page.getByLabel("Weight (kg)").fill("4");
    await page.getByRole("button", { name: "Save changes" }).click();
    await expect(main(page).getByRole("status").filter({ hasText: "Lot updated." })).toBeVisible();
    await expect(refused).toHaveCount(0);
    expect((await findLot(request, supplier))?.weight_g).toBe(4000);
  });
});

test.describe("[INV-01] delete a green lot", () => {
  test("an unused lot is deleted only after a confirmation that can be cancelled, and the result is shown where the user is", async ({ page, request }) => {
    const supplier = supplierName();
    await createLot(request, supplier, 3000);
    const r = await open(page, supplier);
    const deletes: string[] = [];
    page.on("request", (q) => q.method() === "DELETE" && deletes.push(q.url()));

    await r.getByRole("button", { name: `Delete lot ${supplier}` }).click();
    await expect(r).toContainText(`Delete lot ${supplier}? This cannot be undone.`);
    await expect(r.getByRole("button", { name: "Cancel" })).toBeFocused();
    await tall(r.getByRole("button", { name: "Yes, delete" }));
    await tall(r.getByRole("button", { name: "Cancel" }));
    await r.getByRole("button", { name: "Cancel" }).click();
    await expect(r.getByRole("button", { name: `Delete lot ${supplier}` })).toBeFocused();
    expect(deletes).toEqual([]);
    expect(await findLot(request, supplier)).toBeTruthy();

    await r.getByRole("button", { name: `Delete lot ${supplier}` }).click();
    await r.getByRole("button", { name: "Yes, delete" }).click();
    const said = main(page).getByRole("status").filter({ hasText: `Lot ${supplier} deleted.` });
    await expect(said).toBeVisible();
    await expect(said).toBeInViewport();
    await expect(r).toHaveCount(0);
    expect(deletes).toHaveLength(1);
    expect(await findLot(request, supplier)).toBeUndefined();
  });

  test("[INV-15] a lot with batches cannot be deleted: the server's refusal is explained and the lot stays", async ({ page, request }) => {
    const supplier = supplierName();
    await usedLot(request, supplier);
    const r = await open(page, supplier);
    await r.getByRole("button", { name: `Delete lot ${supplier}` }).click();
    await r.getByRole("button", { name: "Yes, delete" }).click();

    const refused = main(page).getByRole("alert").filter({ hasText: `Lot ${supplier} has roast batches, so it cannot be deleted.` });
    await expect(refused).toBeVisible();
    await expect(refused).toBeInViewport();
    await expect(refused).not.toContainText("conflict");
    await expect(r).toHaveCount(1);
    await expect(r.getByRole("button", { name: `Delete lot ${supplier}` })).toBeVisible();
    await expect(r).not.toContainText("This cannot be undone");
    expect(await findLot(request, supplier)).toBeTruthy();
  });
});

test("[INV-01] a delete question does not come back after the list has changed", async ({ page, request }) => {
  const supplier = supplierName();
  await createLot(request, supplier, 3000);
  const r = await open(page, supplier);
  await r.getByRole("button", { name: `Delete lot ${supplier}` }).click();
  const search = main(page).getByRole("searchbox");
  await search.fill("no such lot");
  await expect(r).toHaveCount(0);
  await search.fill(supplier);
  await expect(r).toContainText("3,000 g");
  await expect(r).not.toContainText("This cannot be undone");
});

test("[INV-01] while a save is on its way, no lot can be opened or deleted", async ({ page, request }) => {
  const supplier = supplierName();
  await createLot(request, supplier, 3000);
  const r = await open(page, supplier);
  let release!: () => void;
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/admin/green-lots/*", async (route) => {
    await held;
    await route.continue();
  });
  await openEdit(page, r, supplier);
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(r.getByRole("button", { name: `Edit lot ${supplier}` })).toBeDisabled();
  await expect(r.getByRole("button", { name: `Delete lot ${supplier}` })).toBeDisabled();
  release();
  await expect(main(page).getByRole("status").filter({ hasText: "Lot updated." })).toBeVisible();
  await expect(r.getByRole("button", { name: `Edit lot ${supplier}` })).toBeEnabled();
});

test("[INV-15][I18N-02] in Indonesian the refusals are Indonesian, not the API's English", async ({ page, request }) => {
  const supplier = supplierName();
  await usedLot(request, supplier);
  await page.goto("/admin");
  await page.evaluate(() => {
    document.cookie = "lang=id; path=/";
  });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(`/admin/green-lots?q=${encodeURIComponent(supplier)}`);
  const r = page.getByRole("listitem").filter({ hasText: supplier }); // the list's own name is translated too

  await r.getByRole("button", { name: `Ubah lot ${supplier}` }).click();
  await page.getByLabel("Berat (kg)").fill("3");
  await page.getByRole("button", { name: "Simpan perubahan" }).click();
  await expect(main(page).getByRole("alert").filter({ hasText: "Berat tidak boleh di bawah 4 kg, yang sudah masuk batch." })).toBeVisible();
  await page.getByRole("button", { name: "Batal" }).click();

  await r.getByRole("button", { name: `Hapus lot ${supplier}` }).click();
  await expect(r).toContainText(`Hapus lot ${supplier}? Tidak bisa dibatalkan.`);
  await r.getByRole("button", { name: "Ya, hapus" }).click();
  await expect(main(page).getByRole("alert").filter({ hasText: `Lot ${supplier} sudah punya batch roasting, jadi tidak bisa dihapus.` })).toBeVisible();
  expect((await findLot(request, supplier))?.weight_g).toBe(10_000);
});
