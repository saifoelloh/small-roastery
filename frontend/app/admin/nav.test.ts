import { describe, expect, it } from "vitest";
import { en } from "../../lib/i18n/en";
import { id } from "../../lib/i18n/id";
import { activeHref, navGroups } from "./nav";

describe("activeHref", () => {
  it("[ADM-02] marks the matching section, including nested pages", () => {
    expect(activeHref("/admin")).toBe("/admin");
    expect(activeHref("/admin/products")).toBe("/admin/products");
    expect(activeHref("/admin/products/new")).toBe("/admin/products");
    expect(activeHref("/admin/products/abc-123")).toBe("/admin/products");
  });
  it("[ADM-02] never marks Ringkasan for other sections, and ignores lookalike prefixes", () => {
    expect(activeHref("/admin/products")).not.toBe("/admin");
    expect(activeHref("/admin/productsxyz")).toBeUndefined();
    expect(activeHref("/elsewhere")).toBeUndefined();
  });
  it("[ADM-02] planned modules are not links", () => {
    const planned = navGroups.flatMap((g) => g.items).filter((i) => !i.href);
    expect(planned.length).toBeGreaterThan(0);
  });
  it("[ADM-04] the stock items link to the inventory pages", () => {
    const hrefs = Object.fromEntries(navGroups.flatMap((g) => g.items).map((i) => [i.key, i.href]));
    expect(hrefs.greenLots).toBe("/admin/green-lots");
    expect(hrefs.roastBatches).toBe("/admin/batches");
    expect(hrefs.roastedStock).toBe("/admin/stock");
    expect(activeHref("/admin/batches")).toBe("/admin/batches");
  });
  it("[ADM-04] Orders links to the queue and stays active on an order's page", () => {
    const hrefs = Object.fromEntries(navGroups.flatMap((g) => g.items).map((i) => [i.key, i.href]));
    expect(hrefs.orders).toBe("/admin/orders");
    expect(activeHref("/admin/orders/abc-123")).toBe("/admin/orders");
    expect(hrefs.payments).toBeUndefined();
  });
  it("[ADM-04][DSC-01] Discounts links to the voucher list and stays active on its pages", () => {
    const hrefs = Object.fromEntries(navGroups.flatMap((g) => g.items).map((i) => [i.key, i.href]));
    expect(hrefs.discounts).toBe("/admin/vouchers");
    expect(activeHref("/admin/vouchers/new")).toBe("/admin/vouchers");
    expect(activeHref("/admin/vouchers/abc-123")).toBe("/admin/vouchers");
  });
  it("[ADM-02][I18N-01] every item has an icon, and a label and hint in both languages", () => {
    for (const item of navGroups.flatMap((g) => g.items)) {
      expect(item.icon, item.key).toBeTruthy();
      for (const d of [en, id]) {
        expect(d.admin.nav[item.key].label.length, item.key).toBeGreaterThan(0);
        expect(d.admin.nav[item.key].hint.length, item.key).toBeGreaterThan(0);
      }
    }
    for (const g of navGroups.filter((g) => g.key !== "root")) expect(en.admin.nav.groups[g.key as "catalog"]).toBeTruthy();
  });
});
