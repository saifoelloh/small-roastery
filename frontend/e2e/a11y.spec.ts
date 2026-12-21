import { expect, test, type Page } from "@playwright/test";
import { seedStocked } from "./seed";

// Findings of the design audit (taste-skill + ui-ux-pro-max checklist), pinned as tests.

async function contrast(page: Page, selector: string, nth = 0) {
  return page.locator(selector).nth(nth).evaluate((el) => {
    const rgb = (c: string) => {
      const o = document.createElement("canvas").getContext("2d")!;
      o.fillStyle = c;
      o.fillRect(0, 0, 1, 1);
      const d = o.getImageData(0, 0, 1, 1).data;
      return [d[0], d[1], d[2], d[3] / 255];
    };
    const lum = ([r, g, b]: number[]) => {
      const f = (v: number) => ((v /= 255) <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
      return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
    };
    const mix = (t: number[], b: number[]) => [0, 1, 2].map((i) => t[i] * t[3] + b[i] * (1 - t[3]));
    let bg = [255, 255, 255];
    const chain: number[][] = [];
    for (let e: Element | null = el; e; e = e.parentElement) {
      const c = rgb(getComputedStyle(e).backgroundColor);
      if (c[3] > 0) chain.push(c);
      if (c[3] === 1) break;
    }
    for (const c of chain.reverse()) bg = mix(c, bg);
    const fg = mix(rgb(getComputedStyle(el).color), bg);
    const [a, b] = [lum(fg), lum(bg)];
    return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
  });
}

test.describe("[NFR-05] keyboard and focus", () => {
  test("shop: the first Tab stop is a skip link that moves focus past the header", async ({ page }) => {
    await page.goto("/en/coffee");
    await page.keyboard.press("Tab");
    const skip = page.getByRole("link", { name: "Skip to content" });
    await expect(skip).toBeFocused();
    await expect(skip).toBeVisible();
    await page.keyboard.press("Enter");
    await expect(page.locator("#konten")).toBeFocused();
  });

  test("admin: the skip link is there too", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/admin");
    await expect(page.getByRole("navigation", { name: "Admin" })).toBeVisible(); // session loaded
    await page.keyboard.press("Tab");
    const skip = page.getByRole("link", { name: "Skip to content" });
    await expect(skip).toBeFocused();
    await expect(skip).toBeVisible();
  });

  test("buttons show the pointer cursor", async ({ page }) => {
    await page.goto("/en/coffee");
    await expect(page.getByRole("button", { name: "Search", exact: true })).toHaveCSS("cursor", "pointer");
    await page.goto("/admin");
    await expect(page.getByRole("button", { name: "Sign out" })).toHaveCSS("cursor", "pointer");
  });
});

test.describe("[NFR-05] readable and touchable", () => {
  test("planned admin modules and their badge keep 4.5:1 contrast", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/admin");
    expect(await contrast(page, "[aria-disabled=true]")).toBeGreaterThanOrEqual(4.5);
    expect(await contrast(page, "[aria-disabled=true] span")).toBeGreaterThanOrEqual(4.5);
  });

  test("the dashboard's 'Soon' badges keep 4.5:1 contrast", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/admin");
    const badges = page.locator("main span", { hasText: /^Soon$/ });
    await expect(badges.first()).toBeVisible();
    for (let i = 0; i < (await badges.count()); i++) {
      expect(await contrast(page, "main span:text-is('Soon')", i)).toBeGreaterThanOrEqual(4.5);
    }
  });

  test("login fields and the sidebar brand are at least 44px tall", async ({ page, browser }) => {
    const fresh = await browser.newContext();
    const p = await fresh.newPage();
    await p.goto("/admin/login");
    for (const loc of [p.getByLabel("Email"), p.getByLabel("Password"), p.getByRole("button", { name: "Sign in" })]) {
      expect((await loc.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    }
    await fresh.close();
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/admin");
    expect((await page.getByRole("link", { name: "Admin", exact: true }).first().boundingBox())!.height).toBeGreaterThanOrEqual(44);
  });

  test("numeric admin inputs open the numeric keyboard on phones", async ({ page }) => {
    await page.goto("/admin/products/new");
    const inputs = page.locator("input[type=number]");
    await expect(inputs.first()).toBeVisible(); // the form renders after the session loads
    expect(await inputs.count()).toBeGreaterThan(0);
    for (let i = 0; i < (await inputs.count()); i++) await expect(inputs.nth(i)).toHaveAttribute("inputmode", "numeric");
  });
});

test.describe("[CAT-06] landing structure", () => {
  // The featured section only renders when coffee exists; seed it here instead of relying on another spec having run first.
  test.beforeAll(async ({ request }) => {
    await seedStocked(request, "a11y-e2e", 2, "A11y E2E");
  });

  test("a product photo is not shown twice, and card titles sit one level under their section", async ({ page }) => {
    await page.goto("/en");
    await expect(page.locator("section[aria-labelledby=featured] li h3").first()).toBeVisible(); // streamed in after the shell
    const srcs = await page.locator("main img").evaluateAll((imgs) => imgs.map((i) => new URL((i as HTMLImageElement).currentSrc || (i as HTMLImageElement).src).searchParams.get("url") ?? (i as HTMLImageElement).src));
    expect(new Set(srcs).size, `repeated photo in ${srcs.join(" , ")}`).toBe(srcs.length);
    expect(await page.locator("section[aria-labelledby=featured] li h3").count()).toBeGreaterThan(0);
    expect(await page.locator("section[aria-labelledby=featured] li h2").count()).toBe(0);
  });

  test("the page ends with a clear next step", async ({ page }) => {
    await page.goto("/en");
    const closing = page.locator("main > section").last();
    await expect(closing.getByRole("link", { name: /view all coffee/i })).toHaveAttribute("href", "/en/coffee");
  });
});
