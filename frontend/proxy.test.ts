import { NextRequest } from "next/server";
import { describe, expect, it } from "vitest";
import { config, proxy } from "./proxy";

const call = (path: string, cookie?: string) =>
  proxy(new NextRequest(`http://localhost:3100${path}`, cookie ? { headers: { cookie } } : undefined));
const location = (res: ReturnType<typeof proxy>) => (res ? new URL(res.headers.get("location") ?? "", "http://x").pathname + new URL(res.headers.get("location") ?? "", "http://x").search : null);

describe("proxy language redirect", () => {
  it("[I18N-02] sends a path without a language to English by default", () => {
    expect(location(call("/"))).toBe("/en");
    expect(location(call("/coffee"))).toBe("/en/coffee");
    expect(location(call("/product/guji"))).toBe("/en/product/guji");
  });
  it("[I18N-02] keeps the query string", () => {
    expect(location(call("/coffee?q=guji&page=2"))).toBe("/en/coffee?q=guji&page=2");
  });
  it("[I18N-02] follows the remembered language cookie, and ignores unknown values", () => {
    expect(location(call("/", "lang=id"))).toBe("/id");
    expect(location(call("/coffee", "lang=id"))).toBe("/id/coffee");
    expect(location(call("/coffee", "lang=fr"))).toBe("/en/coffee");
    expect(location(call("/coffee", "other=1; lang=id"))).toBe("/id/coffee");
  });
  it("[I18N-02] leaves paths that already have a language alone", () => {
    for (const p of ["/en", "/id", "/en/coffee", "/id/product/x", "/id/coffee?q=a"]) expect(call(p, "lang=id")).toBeUndefined();
  });
});

describe("proxy matcher", () => {
  const re = new RegExp(`^${config.matcher[0]}$`);
  it("[I18N-02] covers shop pages", () => {
    for (const p of ["/", "/coffee", "/en/coffee", "/product/x"]) expect(re.test(p), p).toBe(true);
  });
  it("[I18N-02] skips admin, API, uploads, Next internals, and files", () => {
    for (const p of ["/admin", "/admin/login", "/admin/products/1", "/api/products", "/uploads/a.jpg", "/_next/static/a.js", "/robots.txt", "/sitemap.xml", "/llms.txt", "/favicon.ico"]) {
      expect(re.test(p), p).toBe(false);
    }
  });
});
