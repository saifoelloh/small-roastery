import { expect, test } from "@playwright/test";

test("[CAT-06] the landing hero shows a featured product at a real size on desktop and mobile", async ({ page, request }) => {
  // Needs at least one public product; create one if the shop is empty.
  const existing = (await (await request.get("/api/products?page_size=1")).json()).items;
  if (existing.length === 0) {
    const { csrf_token } = await (await request.get("/api/admin/me")).json();
    const res = await request.post("/api/admin/products", {
      headers: { "X-CSRF-Token": csrf_token },
      data: { slug: "landing-hero-check", name: "Landing Hero Check", type: "FILTER", series: "DAILY", origin: "Guji", process: "Washed", roast_level: "Light", tasting_notes: "Jasmine", variants: [{ weight_g: 100, price_idr: 1000 }] },
    });
    expect([201, 409]).toContain(res.status());
  }
  for (const viewport of [{ width: 1280, height: 800 }, { width: 390, height: 844 }]) {
    await page.setViewportSize(viewport);
    await page.goto("/en");
    const hero = page.getByRole("link", { name: /^View (?!all)/ }).first();
    await expect(hero).toBeVisible();
    const box = (await hero.boundingBox())!;
    expect(box.width, `hero is only ${box.width}px wide at ${viewport.width}px`).toBeGreaterThan(200);
    expect(Math.abs(box.height - box.width), "hero image should be square").toBeLessThan(4);
  }
});
