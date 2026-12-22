import { expect, type Page } from "@playwright/test";

export async function noOverflow(page: Page, label: string) {
  const over = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(over, `${label} overflows by ${over}px`).toBeLessThanOrEqual(0);
}

/** Every visible control inside main is at least 44px tall (WCAG 2.5.5 target of the project). */
export async function touchTargets(page: Page, label: string) {
  const small = await page.evaluate(() =>
    [...document.querySelectorAll<HTMLElement>("main a, main button, main input:not([type=hidden]), main select, main textarea")]
      .filter((el) => el.getBoundingClientRect().width > 0)
      .map((el) => ({ html: el.outerHTML.slice(0, 90), h: Math.round(el.getBoundingClientRect().height) }))
      .filter((x) => x.h < 44),
  );
  expect(small, `${label} has targets under 44px`).toEqual([]);
}

/** WCAG AA text contrast for every element in main that owns visible text (4.5, or 3 for large text). */
export async function textContrast(page: Page, label: string) {
  const bad = await page.evaluate(() => {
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
    const out: string[] = [];
    for (const el of document.querySelectorAll<HTMLElement>("main *")) {
      const own = [...el.childNodes].some((n) => n.nodeType === 3 && n.textContent!.trim());
      if (!own || el.getBoundingClientRect().width === 0) continue;
      let bg = [250, 246, 239];
      const chain: number[][] = [];
      for (let e: Element | null = el; e; e = e.parentElement) {
        const c = rgb(getComputedStyle(e).backgroundColor);
        if (c[3] > 0) chain.push(c);
        if (c[3] === 1) break;
      }
      for (const c of chain.reverse()) bg = mix(c, bg);
      const cs = getComputedStyle(el);
      const fg = mix(rgb(cs.color), bg);
      const [a, b] = [lum(fg), lum(bg)];
      const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
      const px = parseFloat(cs.fontSize);
      const large = px >= 24 || (px >= 18.66 && Number(cs.fontWeight) >= 700);
      if (ratio < (large ? 3 : 4.5) && !(el as HTMLButtonElement).disabled) out.push(`${el.tagName} "${el.textContent!.trim().slice(0, 40)}" ${ratio.toFixed(2)}`);
    }
    return out;
  });
  expect(bad, `${label} text contrast`).toEqual([]);
}
