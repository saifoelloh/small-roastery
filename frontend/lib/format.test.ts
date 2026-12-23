import { describe, expect, it, vi } from "vitest";
import { formatGrams, formatKg, formatNumber, formatRoastDate, formatRupiah, slugify, startingPrice } from "./format";

describe("formatRupiah", () => {
  it("[CAT-02] formats integer rupiah with the separators of the language", () => {
    expect(formatRupiah(65000, "id")).toBe("Rp 65.000");
    expect(formatRupiah(1250000, "id")).toBe("Rp 1.250.000");
    expect(formatRupiah(0, "id")).toBe("Rp 0");
    expect(formatRupiah(65000, "en")).toBe("Rp 65,000");
    expect(formatRupiah(1250000, "en")).toBe("Rp 1,250,000");
  });
  it("[I18N-02] English is the default", () => {
    expect(formatRupiah(65000)).toBe("Rp 65,000");
  });
});

describe("startingPrice", () => {
  const v = (price_idr: number, is_active = true) => ({
    id: "x", sku: "x", weight_g: 100, price_idr, is_active,
  });
  it("[CAT-02] is the lowest active variant price", () => {
    expect(startingPrice([v(120000), v(65000), v(10000, false)])).toBe(65000);
  });
  it("is null when there is no active variant", () => {
    expect(startingPrice([])).toBeNull();
    expect(startingPrice([v(1, false)])).toBeNull();
  });
});

describe("formatRoastDate", () => {
  it("[CAT-04] writes a date-only value as a plain date in the page language", () => {
    expect(formatRoastDate("2026-12-23", "en")).toBe("Dec 23, 2026");
    expect(formatRoastDate("2026-12-23", "id")).toBe("23 Des 2026");
  });
  it("[CAT-04] keeps the day on the edges of a month and a year, whatever the viewer's time zone", () => {
    // West and east of UTC: a formatter that uses the viewer's zone moves the day in one of them.
    for (const zone of ["America/Los_Angeles", "Pacific/Kiritimati"]) {
      vi.stubEnv("TZ", zone);
      expect(formatRoastDate("2026-12-01", "en"), zone).toBe("Dec 1, 2026");
      expect(formatRoastDate("2026-12-31", "en"), zone).toBe("Dec 31, 2026");
      expect(formatRoastDate("2027-01-01", "id"), zone).toBe("1 Jan 2027");
    }
    vi.unstubAllEnvs();
  });
  it("[CAT-04] gives nothing when there is no date or it is not a real date", () => {
    expect(formatRoastDate(null, "en")).toBeNull();
    expect(formatRoastDate(undefined, "id")).toBeNull();
    expect(formatRoastDate("", "en")).toBeNull();
    expect(formatRoastDate("23/12/2026", "en")).toBeNull();
    expect(formatRoastDate("2026-02-30", "en")).toBeNull();
  });
});

describe("slugify", () => {
  it("[CAT-01] makes a lower-case hyphenated slug accepted by the API pattern", () => {
    expect(slugify("Ethiopia Guji — Washed #1")).toBe("ethiopia-guji-washed-1");
    expect(slugify("  Kopi   Susu  ")).toBe("kopi-susu");
    expect(slugify("Café Déjà")).toBe("cafe-deja");
  });
  it("never returns leading, trailing, or doubled hyphens", () => {
    for (const input of ["--a--b--", "!!!", "a & b"]) {
      expect(slugify(input)).toMatch(/^([a-z0-9]+(-[a-z0-9]+)*)?$/);
    }
    expect(slugify("!!!")).toBe("");
  });
});

describe("formatNumber and formatKg", () => {
  it("[INV-01] group digits by language and show kilograms with up to 3 decimals", () => {
    expect(formatNumber(4250, "en")).toBe("4,250");
    expect(formatNumber(4250, "id")).toBe("4.250");
    expect(formatKg(60000, "en")).toBe("60 kg");
    expect(formatKg(12500, "id")).toBe("12,5 kg");
    expect(formatKg(1005, "en")).toBe("1.005 kg");
  });
});

describe("formatGrams", () => {
  it("[INV-01] shows every admin weight in grams with the language's thousands separator", () => {
    expect(formatGrams(60000, "en")).toBe("60,000 g");
    expect(formatGrams(60000, "id")).toBe("60.000 g");
    expect(formatGrams(0, "en")).toBe("0 g");
    expect(formatGrams(250, "en")).toBe("250 g");
  });
});
