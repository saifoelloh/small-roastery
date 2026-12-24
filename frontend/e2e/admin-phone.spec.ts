import { expect, test } from "@playwright/test";

test.use({ viewport: { width: 390, height: 640 } });

test.describe("[ADM-02] admin on a phone", () => {
  // The sticky save bar must not sit on the field being filled in (UX A5, WCAG 2.4.11).
  for (const path of ["/admin/settings", "/admin/products/new"]) {
    test(`${path}: tabbing through the form never leaves the focused field under the save bar`, async ({ page }) => {
      await page.goto(path);
      const save = page.locator("main form button[type=submit]").last();
      await expect(save).toBeVisible();
      await page.locator("main form :is(input, select, textarea)").first().focus();
      let checked = 0;
      for (let i = 0; i < 60; i++) {
        await page.keyboard.press("Tab");
        const hidden = await page.evaluate(() => {
          const el = document.activeElement as HTMLElement | null;
          const bar = [...document.querySelectorAll("main form button[type=submit]")].at(-1)?.closest(".sticky");
          if (!el?.matches("main form :is(input, select, textarea)") || !bar || bar.contains(el)) return null;
          const covered = Math.round(el.getBoundingClientRect().bottom - bar.getBoundingClientRect().top);
          return { name: (el as HTMLInputElement).name, covered };
        });
        if (!hidden) continue;
        checked++;
        expect(hidden.covered, `${hidden.name} is under the save bar`).toBeLessThanOrEqual(0);
      }
      expect(checked, "fields reached by Tab").toBeGreaterThan(5);
    });
  }
});
