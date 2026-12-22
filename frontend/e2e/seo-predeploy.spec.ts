import { expect, test, type APIRequestContext } from "@playwright/test";
import { seedStocked } from "./seed";

const stamp = Date.now();
const slugOf = (name: string) => name.toLowerCase().replace(/[^a-z0-9]+/g, "-");

async function createViaApi(request: APIRequestContext, name: string, description?: string) {
  const { csrf_token } = await (await request.get("/api/admin/me")).json();
  const res = await request.post("/api/admin/products", {
    headers: { "X-CSRF-Token": csrf_token },
    data: { slug: slugOf(name), name, type: "FILTER", series: "DAILY", origin: "Guji", process: "Washed", roast_level: "Light", tasting_notes: "Jasmine", description, variants: [{ weight_g: 100, price_idr: 50000 }] },
  });
  expect(res.status()).toBe(201);
  return slugOf(name);
}

const meta = (page: import("@playwright/test").Page, sel: string) => page.locator(`meta[${sel}]`);

test.describe("[CAT-06][CAT-12] product meta description is the plain text of the description", () => {
  test("a Markdown description gives the same plain text in meta, og:description, and JSON-LD", async ({ page, request }) => {
    const slug = await createViaApi(request, `E2E Meta ${stamp}`, "**Cherry** and honey.\n\n| A | B |\n| --- | --- |\n| 1 | 2 |");
    const plain = (await (await request.get(`/api/products/${slug}`)).json()).description_text as string;
    expect(plain).toContain("Cherry and honey.");
    await page.goto(`/en/product/${slug}`);
    await expect(meta(page, 'name="description"')).toHaveAttribute("content", plain);
    await expect(meta(page, 'property="og:description"')).toHaveAttribute("content", plain);
    const ld = (await page.locator('script[type="application/ld+json"]').allTextContents()).flatMap((b) => JSON.parse(b));
    expect(ld.find((d) => d["@type"] === "ProductGroup").description).toBe(plain);
    expect(plain).not.toContain("**");
  });

  test("a long description is cut at a word boundary with an ellipsis for meta, and kept whole in JSON-LD", async ({ page, request }) => {
    const long = Array.from({ length: 60 }, (_, i) => `word${i}`).join(" ");
    const slug = await createViaApi(request, `E2E Meta Long ${stamp}`, long);
    await page.goto(`/en/product/${slug}`);
    const content = (await meta(page, 'name="description"').getAttribute("content"))!;
    expect(content.length).toBeLessThanOrEqual(160);
    expect(content.endsWith("…")).toBe(true);
    expect(long.startsWith(content.slice(0, -1))).toBe(true);
    expect(content.slice(0, -1)).toMatch(/word\d+$/);
    const ld = (await page.locator('script[type="application/ld+json"]').allTextContents()).flatMap((b) => JSON.parse(b));
    expect(ld.find((d) => d["@type"] === "ProductGroup").description).toBe(long);
  });

  test("a product without a description keeps origin, process, and notes as the meta description", async ({ page, request }) => {
    const slug = await createViaApi(request, `E2E Meta None ${stamp}`);
    await page.goto(`/en/product/${slug}`);
    await expect(meta(page, 'name="description"')).toHaveAttribute("content", "Guji · Washed · Jasmine");
  });
});

test.describe("[CAT-06] Open Graph", () => {
  for (const path of ["/en", "/id", "/en/coffee", "/id/coffee"]) {
    test(`${path} has og:title, og:description, og:url, a reachable og:image, and a large twitter card`, async ({ page, request }) => {
      await page.goto(path);
      await expect(meta(page, 'property="og:title"')).toHaveAttribute("content", /\S/);
      await expect(meta(page, 'property="og:description"')).toHaveAttribute("content", /\S/);
      await expect(meta(page, 'property="og:url"')).toHaveAttribute("content", new RegExp(`${path}$`));
      await expect(meta(page, 'name="twitter:card"')).toHaveAttribute("content", "summary_large_image");
      const image = await meta(page, 'property="og:image"').first().getAttribute("content");
      expect(image).toBeTruthy();
      const res = await request.get(new URL(image!).pathname + new URL(image!).search);
      expect(res.status()).toBe(200);
      expect(res.headers()["content-type"]).toContain("image/png");
    });
  }

  test("a product without a photo still has an og:image, and one with a photo uses its own", async ({ page, request }) => {
    const bare = await createViaApi(request, `E2E Og Bare ${stamp}`, "Plain");
    await page.goto(`/en/product/${bare}`);
    await expect(meta(page, 'property="og:image"').first()).toHaveAttribute("content", /\/en\/og$/);

    const [withPhoto] = await seedStocked(request, "seo-og", 1, "Seo Og");
    const photo = (await (await request.get(`/api/products/${withPhoto.slug}`)).json()).image_paths[0] as string;
    await page.goto(`/en/product/${withPhoto.slug}`);
    await expect(meta(page, 'property="og:image"').first()).toHaveAttribute("content", new RegExp(`${photo}$`));
    await expect(meta(page, 'property="og:image"')).toHaveCount(1);
  });
});

test.describe("[NFR-05] product images are resized and recompressed", () => {
  test("catalog images ask the optimizer for several widths and it answers with WebP", async ({ page, request }) => {
    const [p] = await seedStocked(request, "seo-img", 1, "Seo Img");
    await page.goto(`/en/coffee?q=${encodeURIComponent(p.name)}`);
    const img = page.locator("main img").first();
    await expect(img).toBeVisible();
    const srcset = (await img.getAttribute("srcset"))!;
    expect(srcset.split(",").length).toBeGreaterThan(1);
    expect(srcset).toContain("/_next/image?url=%2Fuploads%2F");
    const res = await request.get((await img.getAttribute("src"))!, { headers: { accept: "image/webp,*/*" } });
    expect(res.status()).toBe(200);
    expect(res.headers()["content-type"]).toBe("image/webp");
  });

  test("the optimizer only serves /uploads, nothing else on the site", async ({ request }) => {
    const res = await request.get("/_next/image?url=%2Fllms.txt&w=640&q=75", { headers: { accept: "image/webp,*/*" } });
    expect(res.status()).toBe(400);
  });
});

test.describe("[CAT-11] indexing is on by default", () => {
  test("shop pages carry no noindex and robots.txt does not disallow the whole site", async ({ page, request }) => {
    await page.goto("/en");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.locator('head meta[name="robots"]')).toHaveCount(0);
    const robots = await (await request.get("/robots.txt")).text();
    expect(robots).not.toMatch(/Disallow: \/\s*$/m);
    expect(robots).toMatch(/Allow: \//);
  });
});
