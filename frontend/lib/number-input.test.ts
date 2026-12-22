import { describe, expect, it } from "vitest";
import { buildGreenLotInput } from "./inventory-form";
import { acceptInput, groupedLength, numericProps, wholeNumber } from "./number-input";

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

describe("[INV-01][DSC-01][CAT-13] acceptInput whole numbers", () => {
  it("keeps digits and reads a properly grouped paste as digits", () => {
    expect([acceptInput("whole", "", "5"), acceptInput("whole", "5", "50"), acceptInput("whole", "", "50.000"), acceptInput("whole", "", "1.500.000"), acceptInput("whole", "", "1,500")]).toEqual(["5", "50", "50000", "1500000", "1500"]);
  });

  it("reads an amount copied with Rp or a trailing space", () => {
    expect([acceptInput("whole", "", "Rp 120.000"), acceptInput("whole", "", "50.000\u00a0")]).toEqual(["120000", "50000"]);
  });

  it("refuses everything else and leaves the previous value", () => {
    for (const bad of ["60 kg", "12,5", "12.5", "abc", "1e3", "075.000", "50.00", "50.", "1.50.000", "-5", "5 0", "0x1F"]) expect(acceptInput("whole", "40", bad), bad).toBe("40");
  });

  it("typing '50.000' key by key ends at 50000 because the dot is refused", () => {
    let v = "";
    for (const ch of "50.000") v = acceptInput("whole", v, v + ch);
    expect(v).toBe("50000");
  });

  it("allows one leading minus only when the field is signed", () => {
    expect([acceptInput("signed", "", "-"), acceptInput("signed", "", "-120"), acceptInput("signed", "", "-1.500")]).toEqual(["-", "-120", "-1500"]);
    for (const bad of ["--1", "1-", "-1-"]) expect(acceptInput("signed", "7", bad), bad).toBe("7");
    expect(acceptInput("whole", "7", "-1")).toBe("7");
  });
});

describe("[INV-01] acceptInput kg weight", () => {
  it("takes digits, one decimal comma and at most 3 decimals", () => {
    expect([acceptInput("kg", "", "60"), acceptInput("kg", "1", "1,"), acceptInput("kg", "1,", "1,5"), acceptInput("kg", "", "0,125"), acceptInput("kg", "", "12,5")]).toEqual(["60", "1,", "1,5", "0,125", "12,5"]);
  });

  it("refuses the dot, a second comma, a fourth decimal, a leading comma and letters", () => {
    for (const bad of ["1.2.3", "1.000,5", "1,5,2", "1,2345", ",5", "abc", "1e3", "-1"]) expect(acceptInput("kg", "9", bad), bad).toBe("9");
  });

  it("reads a typed dot as the decimal comma, so 12.5 never becomes 125", () => {
    for (const [typed, shown] of [["12.5", "12,5"], ["0.5", "0,5"], ["2.25", "2,25"], ["1.500", "1,500"]]) {
      let v = "";
      for (const ch of typed) v = acceptInput("kg", v, v + ch);
      expect(v, typed).toBe(shown);
    }
  });
});

describe("[CHK-03] acceptInput phone, digit and account fields", () => {
  it("phone keeps digits, +, space, parentheses, dot and dash", () => {
    expect(acceptInput("phone", "", "+62 (812) 3456-7890.")).toBe("+62 (812) 3456-7890.");
    expect(acceptInput("phone", "", "08x12abc,34#")).toBe("081234");
  });

  it("digits keeps digits only", () => {
    expect([acceptInput("digits", "", "12a4"), acceptInput("digits", "", "1 2.3-4"), acceptInput("digits", "12", "12-")]).toEqual(["124", "1234", "12"]);
  });

  it("account numbers keep digits, space, dot and dash", () => {
    expect(acceptInput("account", "", "123-456 78.9x")).toBe("123-456 78.9");
  });
});

describe("[CAT-13] numericProps and groupedLength", () => {
  it("picks the input attributes per kind", () => {
    expect(numericProps("whole")).toMatchObject({ type: "text", inputMode: "numeric", autoComplete: "off" });
    expect(numericProps("kg")).toMatchObject({ type: "text", inputMode: "decimal", autoComplete: "off" });
    expect(numericProps("phone")).toMatchObject({ type: "tel", inputMode: "tel", autoComplete: "tel" });
    expect(numericProps("digits")).toMatchObject({ type: "text", inputMode: "numeric", pattern: "[0-9]*" });
  });

  it("never cuts an over-range paste down to a number that would pass the range check", () => {
    for (const [max, pasted] of [[100, "100.000"], [1000, "1.000.000"]] as const) expect(groupedLength(max)).toBeGreaterThanOrEqual(pasted.length);
  });
});
