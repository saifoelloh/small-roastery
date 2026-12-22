import { describe, expect, it } from "vitest";
import { LOW_STOCK_G, formatShipDate, quotaLevel, stockLevel } from "./admin-dashboard";

describe("formatShipDate", () => {
  it("[SHP-12] shows the calendar date as given, whatever the browser time zone", () => {
    expect(formatShipDate("2026-12-31", "en")).toBe("31 Dec 2026");
    expect(formatShipDate("2026-01-01", "id")).toBe("1 Jan 2026");
  });
  it("[SHP-12] a malformed date shows a dash instead of Invalid Date", () => {
    expect(formatShipDate("", "en")).toBe("-");
    expect(formatShipDate("soon", "id")).toBe("-");
  });
});

describe("stockLevel", () => {
  it("[ADM-03] zero available is empty, below the threshold is low, otherwise ok", () => {
    expect(stockLevel(0)).toBe("empty");
    expect(stockLevel(1)).toBe("low");
    expect(stockLevel(LOW_STOCK_G - 1)).toBe("low");
    expect(stockLevel(LOW_STOCK_G)).toBe("ok");
    expect(stockLevel(5000)).toBe("ok");
  });
  it("[ADM-03] a negative value from a bad response is still shown as empty, never ok", () => {
    expect(stockLevel(-5)).toBe("empty");
  });
});

describe("quotaLevel", () => {
  it("[CAP-01] full when used reaches the cap, even past it (recover may exceed)", () => {
    expect(quotaLevel(20, 20)).toEqual({ level: "full", percent: 100 });
    expect(quotaLevel(22, 20)).toEqual({ level: "full", percent: 100 });
  });
  it("[CAP-01] open below the cap, with a rounded-down percent for the bar", () => {
    expect(quotaLevel(0, 20)).toEqual({ level: "open", percent: 0 });
    expect(quotaLevel(19, 20)).toEqual({ level: "open", percent: 95 });
    expect(quotaLevel(1, 3)).toEqual({ level: "open", percent: 33 });
  });
  it("[CAP-01] a cap of zero means no orders are accepted: full, not a divide by zero", () => {
    expect(quotaLevel(0, 0)).toEqual({ level: "full", percent: 100 });
  });
});
