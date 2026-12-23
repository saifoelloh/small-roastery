import { expect, test } from "@playwright/test";

test("home FAQ: opening one question closes the others", async ({ page }) => {
  await page.goto("/en");
  const items = page.locator("#faq details");
  expect(await items.count()).toBeGreaterThan(2);

  await items.nth(0).locator("summary").click();
  await expect(items.nth(0)).toHaveJSProperty("open", true);

  await items.nth(1).locator("summary").click();
  await expect(items.nth(1)).toHaveJSProperty("open", true);
  await expect(items.nth(0), "the first question should close when the second opens").toHaveJSProperty("open", false);

  // A question can still be closed by hand, leaving none open.
  await items.nth(1).locator("summary").click();
  await expect(items.nth(1)).toHaveJSProperty("open", false);
  expect(await items.evaluateAll((els) => els.filter((e) => (e as HTMLDetailsElement).open).length)).toBe(0);
});
