import { describe, expect, it } from "vitest";
import { buildGreenLotInput } from "./inventory-form";
import { wholeNumber } from "./number-input";

describe("[INV-01][DSC-01][CAT-13] wholeNumber", () => {
  it("reads both thousands separators", () => {
    expect([wholeNumber("50.000"), wholeNumber("50,000"), wholeNumber("1.500.000"), wholeNumber(" 120000 ")]).toEqual([50000, 50000, 1500000, 120000]);
  });

  it("keeps a decimal from passing as a whole number", () => {
    for (const v of ["12.5", "12,5", "0.500", "075.000", "0100.000", "50.00", "1e3", "0x1F4", "1.000,50", "1.50.000", "", "abc"]) expect(Number.isInteger(wholeNumber(v)) && v !== "", v).toBe(false);
  });

  it("is what the green lot price goes through", () => {
    const form = new FormData();
    for (const [k, v] of Object.entries({ supplier: "s", weight_kg: "10", price_per_kg_idr: "120.000", received_at: "2026-12-22" })) form.set(k, v);
    expect(buildGreenLotInput(form)).toMatchObject({ input: { price_per_kg_idr: 120000 } });
  });
});
