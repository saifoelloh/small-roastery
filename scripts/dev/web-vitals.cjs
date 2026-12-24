// Review evidence against a running demo stack: web vitals on a throttled phone, headers, layout checks.
// usage: node scripts/dev/web-vitals.cjs <outDir>   (needs INFO_FILE from the demo seed)
const path = require("path");
const fs = require("fs");
const { chromium } = require(path.resolve(__dirname, "../../frontend/node_modules/@playwright/test"));

const BASE = process.env.BASE_URL ?? "http://127.0.0.1:3100";
const info = require(process.env.INFO_FILE ?? `${process.env.HOME}/.hermes/cache/scratch/demo/info.json`);
const out = process.argv[2];

(async () => {
  fs.mkdirSync(out, { recursive: true });
  const browser = await chromium.launch();
  const phone = { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 };

  const probe = await browser.newPage();
  const products = await (await probe.request.get(`${BASE}/api/products`)).json();
  const slug = products.items.find((p) => p.available).slug;
  await probe.close();

  const pages = {
    home: "/id", catalog: "/id/coffee", product: `/id/product/${slug}`, cart: "/id/cart", checkout: "/id/checkout",
    lookup: "/id/cek-pesanan", order: info.orders.AWAITING_PAYMENT[0].url, adminLogin: "/admin/login",
  };
  const report = {};
  for (const [name, url] of Object.entries(pages)) {
    const ctx = await browser.newContext(phone);
    const page = await ctx.newPage();
    const errors = [];
    if (name === "cart" || name === "checkout") {
      await page.goto(BASE + pages.product, { waitUntil: "networkidle" });
      await page.getByRole("button", { name: /keranjang/i }).first().click();
    }
    page.on("console", (m) => m.type() === "error" && errors.push(m.text().slice(0, 200)));
    const cdp = await ctx.newCDPSession(page);
    await cdp.send("Network.enable");
    await cdp.send("Network.setCacheDisabled", { cacheDisabled: true });
    await cdp.send("Network.emulateNetworkConditions", { offline: false, latency: 150, downloadThroughput: 200000, uploadThroughput: 93750 });
    await cdp.send("Emulation.setCPUThrottlingRate", { rate: 4 });
    await page.addInitScript(() => {
      window.__v = { lcpMs: 0, cls: 0, blockedMs: 0 };
      new PerformanceObserver((l) => l.getEntries().forEach((e) => Object.assign(window.__v, { lcpMs: Math.round(e.startTime), lcpEl: `${e.element?.tagName} ${(e.element?.textContent || e.url || "").slice(0, 40)}` }))).observe({ type: "largest-contentful-paint", buffered: true });
      new PerformanceObserver((l) => l.getEntries().forEach((e) => e.hadRecentInput || (window.__v.cls += e.value))).observe({ type: "layout-shift", buffered: true });
      new PerformanceObserver((l) => l.getEntries().forEach((e) => (window.__v.blockedMs += Math.max(0, e.duration - 50)))).observe({ type: "longtask", buffered: true });
    });
    const res = await page.goto(BASE + url, { waitUntil: "load", timeout: 90000 });
    await page.waitForTimeout(3000);
    const dom = await page.evaluate(() => ({
      ...window.__v,
      smallInputs: [...document.querySelectorAll("input:not([type=hidden],[type=radio],[type=checkbox]),select,textarea")]
        .filter((e) => e.checkVisibility() && parseFloat(getComputedStyle(e).fontSize) < 16)
        .map((e) => e.name || e.getAttribute("aria-label")),
    }));
    await page.screenshot({ path: `${out}/${name}-390.png`, fullPage: true });
    await page.setViewportSize({ width: 320, height: 700 });
    const overflow320 = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.screenshot({ path: `${out}/${name}-1280.png`, fullPage: true });
    const h = res.headers();
    const missing = ["content-security-policy", "x-content-type-options", "referrer-policy", "permissions-policy"].filter((k) => !h[k]);
    report[name] = { ...dom, cls: +dom.cls.toFixed(3), overflow320, missingHeaders: missing, errors };
    console.log(name, JSON.stringify(report[name]));
    await ctx.close();
  }
  fs.writeFileSync(`${out}/vitals.json`, JSON.stringify(report, null, 1));
  await browser.close();
})();
