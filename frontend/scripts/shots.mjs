// Takes desktop and mobile screenshots of the main pages. Usage: node shots.mjs <outDir>
import { chromium } from "@playwright/test";
import fs from "node:fs";

const out = process.argv[2];
fs.mkdirSync(out, { recursive: true });
const base = "http://127.0.0.1:3100";
const email = process.env.DEMO_ADMIN_EMAIL;
const password = process.env.DEMO_ADMIN_PASSWORD;
const extra = (process.env.SHOT_EXTRA ?? "").split(",").filter(Boolean);

const viewports = { desktop: { width: 1280, height: 800 }, mobile: { width: 390, height: 844 } };
const pages = [
  ["home", "/en"],
  ["catalog", "/en/coffee"],
  ["catalog-page2", "/en/coffee?page=2"],
  ["catalog-search", "/en/coffee?q=natural&sort=price_asc"],
  ["catalog-page6", "/en/coffee?page=6"],
  ["catalog-filtered", "/en/coffee?type=ESPRESSO&process=Natural&available=true"],
  ["home-id", "/id"],
  ["catalog-id", "/id/coffee"],
  ["catalog-empty", "/en/coffee?q=zzzz"],
  ["product", "/en/product/ethiopia-guji-natural"],
  ["product-archived", "/en/product/papua-wamena-reserve"],
  ...extra.map((p) => [p.replace(/[^a-z0-9]+/gi, "-").replace(/^-|-$/g, ""), p]),
];
const adminPages = [
  ["admin-login", "/admin/login", false],
  ["admin-dashboard", "/admin", true],
  ["admin-products", "/admin/products", true],
  ["admin-products-page5", "/admin/products?size=10&page=5", true],
  ["admin-products-search", "/admin/products?q=sample&status=active&sort=name", true],
  ["admin-product-edit", "/admin/products/__ID__", true],
  ["admin-product-new", "/admin/products/new", true],
];

const browser = await chromium.launch();
for (const [vname, viewport] of Object.entries(viewports)) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 1 });
  const page = await ctx.newPage();
  for (const [name, path] of pages) {
    await page.goto(base + path, { waitUntil: "networkidle" });
    await page.screenshot({ path: `${out}/${name}-${vname}.png`, fullPage: true });
  }
  await page.goto(base + adminPages[0][1], { waitUntil: "networkidle" });
  await page.screenshot({ path: `${out}/${adminPages[0][0]}-${vname}.png`, fullPage: true });
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForURL(/\/admin$/);
  const list = await (await page.request.get(base + "/api/admin/products?q=ethiopia-guji-natural")).json();
  const id = list.items.find((p) => p.slug === "ethiopia-guji-natural").id;
  for (const [name, rawPath] of adminPages.slice(1)) {
    const path = rawPath.replace("__ID__", id);
    await page.goto(base + path, { waitUntil: "networkidle" });
    await page.waitForTimeout(400);
    await page.screenshot({ path: `${out}/${name}-${vname}.png`, fullPage: true });
  }
  if (vname === "desktop") {
    await page.goto(base + "/admin/products?size=10&page=3", { waitUntil: "networkidle" });
    await page.getByRole("button", { name: "Collapse sidebar" }).click();
    await page.waitForTimeout(500);
    await page.screenshot({ path: `${out}/admin-sidebar-collapsed-desktop.png`, fullPage: false });
    await page.getByRole("button", { name: "Expand sidebar" }).click();
  }
  if (vname === "mobile") {
    await page.goto(base + "/en/coffee", { waitUntil: "networkidle" });
    await page.getByRole("button", { name: /^Filters/ }).click();
    await page.waitForTimeout(300);
    await page.screenshot({ path: `${out}/catalog-filter-sheet-mobile.png`, fullPage: false });
    await page.keyboard.press("Escape");
    await page.goto(base + "/admin", { waitUntil: "networkidle" });
    await page.getByRole("button", { name: "Menu" }).click();
    await page.screenshot({ path: `${out}/admin-menu-open-mobile.png`, fullPage: true });
  }
  await ctx.close();
}
await browser.close();
console.log("done");
