import { describe, expect, it } from "vitest";
import { adminListHref, parseAdminListParams, parsePage } from "./admin-list-query";

describe("parseAdminListParams", () => {
  it("[ADM-09] defaults: all products, newest, page 1, 20 per page", () => {
    expect(parseAdminListParams(new URLSearchParams())).toEqual({ status: "all", sort: "newest", page: 1, size: 20 });
  });
  it("[ADM-09] reads every known param", () => {
    const sp = new URLSearchParams("q=%20guji%20&status=archived&sort=name&page=4&size=50");
    expect(parseAdminListParams(sp)).toEqual({ q: "guji", status: "archived", sort: "name", page: 4, size: 50 });
  });
  it("[ADM-09] falls back instead of failing on junk", () => {
    const sp = new URLSearchParams("status=deleted&sort=random&page=-2&size=7");
    expect(parseAdminListParams(sp)).toEqual({ status: "all", sort: "newest", page: 1, size: 20 });
    expect(parseAdminListParams(new URLSearchParams("page=abc")).page).toBe(1);
    expect(parseAdminListParams(new URLSearchParams("page=1.5")).page).toBe(1);
    expect(parseAdminListParams(new URLSearchParams("q=" + "x".repeat(300))).q).toHaveLength(100);
    expect(parseAdminListParams(new URLSearchParams("q=%20%20")).q).toBeUndefined();
  });
});

describe("adminListHref", () => {
  it("[ADM-09] is the bare list for defaults and omits default values", () => {
    expect(adminListHref({ status: "all", sort: "newest", page: 1, size: 20 })).toBe("/admin/products");
    expect(adminListHref({ q: "a b", status: "inactive", sort: "name", page: 3, size: 100 })).toBe(
      "/admin/products?q=a+b&status=inactive&sort=name&page=3&size=100",
    );
  });
  it("[ADM-09] round-trips through the parser", () => {
    const p = { q: "kenya", status: "active", sort: "name", page: 7, size: 10 } as const;
    expect(parseAdminListParams(new URL("http://x" + adminListHref(p)).searchParams)).toEqual(p);
  });
});

describe("[ADM-09] parsePage", () => {
  it("accepts whole pages from 1 and falls back to 1 for anything else", () => {
    expect(parsePage("3")).toBe(3);
    for (const v of ["Infinity", "2.7", "0", "-1", "abc", null]) expect(parsePage(v), String(v)).toBe(1);
  });
});
