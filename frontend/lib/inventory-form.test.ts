import { describe, expect, it } from "vitest";
import {
  buildAdjustInput,
  buildCompleteInput,
  buildGreenLotInput,
  buildPlanInput,
  committedFloorG,
  gramsToKg,
  kgPreview,
  kgToGrams,
  oldestLotWithGreen,
  shrinkNeedsConfirm,
  shrinkPercent,
  totalsByProduct,
} from "./inventory-form";

const fd = (o: Record<string, string>) => {
  const d = new FormData();
  for (const [k, v] of Object.entries(o)) d.set(k, v);
  return d;
};

describe("kgToGrams", () => {
  it("[INV-01] converts decimal kilograms to whole grams without floating point drift", () => {
    expect(kgToGrams("60")).toBe(60000);
    expect(kgToGrams("12.5")).toBe(12500);
    expect(kgToGrams("0,25")).toBe(250);
    expect(kgToGrams("1.005")).toBe(1005);
    expect(kgToGrams("0.1")).toBe(100);
  });
  it("[INV-01] rejects more than 3 decimals, negatives, text, and empty", () => {
    for (const bad of ["1.0005", "-1", "abc", "", "1e3", "1.2.3"]) expect(kgToGrams(bad), bad).toBeNull();
  });
});

describe("gramsToKg", () => {
  it("[INV-01] fills the kg field from stored grams in the field's own format (comma, no trailing zeros)", () => {
    expect([1005, 60000, 1500, 1, 999, 12345, 10_000_000].map(gramsToKg)).toEqual(["1,005", "60", "1,5", "0,001", "0,999", "12,345", "10000"]);
  });
  it("[INV-01] round-trips every gram weight exactly, so an untouched edit form saves the same weight", () => {
    for (const g of [1, 9, 10, 99, 100, 101, 999, 1000, 1001, 1005, 1050, 1500, 9999, 12_345, 60_000, 9_999_999, 10_000_000]) expect(kgToGrams(gramsToKg(g)), String(g)).toBe(g);
  });
  it("[INV-01] a prefilled value passes the same weight check as a typed one", () => {
    const d = fd({ supplier: "A", weight_kg: gramsToKg(1005), price_per_kg_idr: "1", received_at: "2026-12-01" });
    expect(buildGreenLotInput(d)).toEqual({ input: { supplier: "A", weight_g: 1005, price_per_kg_idr: 1, received_at: "2026-12-01" } });
  });
});

describe("committedFloorG", () => {
  it("[INV-15] reads the committed grams out of the server's refusal of a lot weight, with the prefix the API adds", () => {
    expect(committedFloorG("conflict: weight_g 500 is below the 800 g already committed to batches")).toBe(800);
    expect(committedFloorG("weight_g 500 is below the 800 g already committed to batches")).toBe(800);
  });
  it("[INV-15] ignores any other text, including other conflicts", () => {
    for (const m of ["conflict: the lot has 2 batch(es)", "weight_g is required", "", "weight_g 500 is below the abc g already committed to batches"]) expect(committedFloorG(m), m).toBeNull();
  });
});

describe("buildGreenLotInput", () => {
  const ok = { supplier: " Kebun Jaya ", weight_kg: "60", price_per_kg_idr: "120000", received_at: "2026-12-01", note: "" };
  it("[INV-01] builds the API body: trimmed supplier, grams, integer price, date", () => {
    expect(buildGreenLotInput(fd(ok))).toEqual({ input: { supplier: "Kebun Jaya", weight_g: 60000, price_per_kg_idr: 120000, received_at: "2026-12-01" } });
  });
  it("[INV-01] keeps a note when given", () => {
    const r = buildGreenLotInput(fd({ ...ok, note: " batch A " }));
    expect("input" in r && r.input.note).toBe("batch A");
  });
  it("[INV-01] flags every bad field at once", () => {
    const r = buildGreenLotInput(fd({ supplier: " ", weight_kg: "0", price_per_kg_idr: "12.5", received_at: "2026-02-30", note: "" }));
    expect("errors" in r && r.errors).toEqual({
      supplier: { code: "required" },
      weight_kg: { code: "range", min: 0.001, max: 10000 },
      price_per_kg_idr: { code: "integer" },
      received_at: { code: "date" },
    });
  });
  it("[INV-01] enforces the upper limits of the contract", () => {
    const r = buildGreenLotInput(fd({ ...ok, weight_kg: "10000.001", price_per_kg_idr: "100000001", supplier: "x".repeat(121) }));
    expect("errors" in r && Object.keys(r.errors).sort()).toEqual(["price_per_kg_idr", "supplier", "weight_kg"]);
  });
  it("[INV-01] accepts the exact limits", () => {
    const r = buildGreenLotInput(fd({ ...ok, weight_kg: "10000", price_per_kg_idr: "100000000", supplier: "x".repeat(120) }));
    expect("input" in r).toBe(true);
  });
});

describe("buildPlanInput", () => {
  const ok = { green_lot_id: "lot-1", product_id: "p-1", green_g: "5000", profile: "", planned_for: "2026-12-24" };
  it("[INV-02] builds the plan body and omits an empty profile", () => {
    expect(buildPlanInput(fd(ok), 10000)).toEqual({ input: { green_lot_id: "lot-1", product_id: "p-1", green_g: 5000, planned_for: "2026-12-24" } });
  });
  it("[INV-06] refuses green above what the lot has left, and accepts exactly what is left", () => {
    const over = buildPlanInput(fd({ ...ok, green_g: "10001" }), 10000);
    expect("errors" in over && over.errors.green_g).toEqual({ code: "exceeds", max: 10000 });
    expect("input" in buildPlanInput(fd({ ...ok, green_g: "10000" }), 10000)).toBe(true);
  });
  it("[INV-02] requires lot, product, whole positive grams and a date", () => {
    const r = buildPlanInput(fd({ green_lot_id: "", product_id: "", green_g: "0", profile: "", planned_for: "" }), 10000);
    expect("errors" in r && Object.keys(r.errors).sort()).toEqual(["green_g", "green_lot_id", "planned_for", "product_id"]);
    const frac = buildPlanInput(fd({ ...ok, green_g: "1.5" }), 10000);
    expect("errors" in frac && frac.errors.green_g).toEqual({ code: "integer" });
  });
});

describe("buildCompleteInput", () => {
  it("[INV-04] builds the body", () => {
    expect(buildCompleteInput(fd({ roasted_g: "4250", roast_date: "2026-12-24" }), 5000)).toEqual({ input: { roasted_g: 4250, roast_date: "2026-12-24" } });
  });
  it("[INV-04] roasted weight above the green weight is refused, equal is fine", () => {
    const over = buildCompleteInput(fd({ roasted_g: "5001", roast_date: "2026-12-24" }), 5000);
    expect("errors" in over && over.errors.roasted_g).toEqual({ code: "exceeds", max: 5000 });
    expect("input" in buildCompleteInput(fd({ roasted_g: "5000", roast_date: "2026-12-24" }), 5000)).toBe(true);
  });
  it("[INV-04] needs a weight and a date", () => {
    const r = buildCompleteInput(fd({ roasted_g: "", roast_date: "nope" }), 5000);
    expect("errors" in r && Object.keys(r.errors).sort()).toEqual(["roast_date", "roasted_g"]);
  });
});

describe("buildAdjustInput", () => {
  const ok = { batch_id: "b-1", direction: "remove", grams: "300", reason: "Damaged bag, moisture" };
  it("[INV-08] removing sends negative grams with the trimmed reason", () => {
    expect(buildAdjustInput(fd({ ...ok, reason: "  Damaged bag  " }), 1000)).toEqual({ input: { batch_id: "b-1", grams: -300, reason: "Damaged bag" } });
  });
  it("[INV-08] adding sends positive grams and is not limited by on-hand", () => {
    expect(buildAdjustInput(fd({ ...ok, direction: "add", grams: "5000" }), 1000)).toEqual({ input: { batch_id: "b-1", grams: 5000, reason: "Damaged bag, moisture" } });
  });
  it("[INV-08] the reason is mandatory: empty, blank and under 3 characters are refused", () => {
    for (const reason of ["", "   ", "ab"]) {
      const r = buildAdjustInput(fd({ ...ok, reason }), 1000);
      expect("errors" in r && r.errors.reason, JSON.stringify(reason)).toEqual(reason.trim() === "" ? { code: "required" } : { code: "range", min: 3, max: 300 });
    }
    expect("input" in buildAdjustInput(fd({ ...ok, reason: "abc" }), 1000)).toBe(true);
    const long = buildAdjustInput(fd({ ...ok, reason: "x".repeat(301) }), 1000);
    expect("errors" in long && long.errors.reason).toEqual({ code: "range", min: 3, max: 300 });
  });
  it("[INV-09] removing more than is on hand is refused, exactly on hand is fine", () => {
    const over = buildAdjustInput(fd({ ...ok, grams: "1001" }), 1000);
    expect("errors" in over && over.errors.grams).toEqual({ code: "exceeds", max: 1000 });
    expect("input" in buildAdjustInput(fd({ ...ok, grams: "1000" }), 1000)).toBe(true);
  });
  it("[INV-08] zero, negative, fractional and missing batch are refused", () => {
    for (const grams of ["0", "-5", "1.5", ""]) {
      const r = buildAdjustInput(fd({ ...ok, grams }), 1000);
      expect("errors" in r && r.errors.grams, grams).toBeTruthy();
    }
    const nb = buildAdjustInput(fd({ ...ok, batch_id: "" }), 1000);
    expect("errors" in nb && nb.errors.batch_id).toEqual({ code: "required" });
  });
});

describe("display math", () => {
  it("[INV-04] shrink is 1 - roasted/green, one decimal", () => {
    expect(shrinkPercent(5000, 4250)).toBe(15);
    expect(shrinkPercent(3000, 2531)).toBe(15.6);
    expect(shrinkPercent(5000, 5000)).toBe(0);
  });
  it("[INV-04] shrink is null when it cannot be computed", () => {
    expect(shrinkPercent(0, 10)).toBeNull();
    expect(shrinkPercent(5000, Number.NaN)).toBeNull();
    expect(shrinkPercent(5000, 5001)).toBeNull();
  });
  it("[INV-13] totals per product add batches of the same product only", () => {
    const rows = [
      { product_id: "a", product_name: "A", green_g: 1000, roasted_g: 850, on_hand_g: 500, reserved_g: 100, available_g: 400 },
      { product_id: "b", product_name: "B", green_g: 2000, roasted_g: 1700, on_hand_g: 0, reserved_g: 0, available_g: 0 },
      { product_id: "a", product_name: "A", green_g: 1000, roasted_g: 840, on_hand_g: 300, reserved_g: 0, available_g: 300 },
    ];
    expect(totalsByProduct(rows)).toEqual([
      { product_id: "a", product_name: "A", batches: 2, green_g: 2000, roasted_g: 1690, on_hand_g: 800, reserved_g: 100, available_g: 700 },
      { product_id: "b", product_name: "B", batches: 1, green_g: 2000, roasted_g: 1700, on_hand_g: 0, reserved_g: 0, available_g: 0 },
    ]);
  });
});

describe("shrinkNeedsConfirm", () => {
  // 3000 g green, 15% expected shrink -> 2550 g expected out.
  const ask = (roasted: number) => shrinkNeedsConfirm(3000, roasted, 2550);
  it("[INV-04] a typo that is far from the expected yield needs a second confirmation (255 for 2550)", () => {
    expect(ask(255)).toBe(true);
    expect(ask(3000)).toBe(true);
  });
  it("[INV-04] the usual spread saves in one click, on both sides of the expected yield", () => {
    expect(ask(2550)).toBe(false);
    expect(ask(2400)).toBe(false);
    expect(ask(2700)).toBe(false);
  });
  it("[INV-04] exactly 10 percentage points off is fine, one gram more is not", () => {
    expect(ask(2550 - 300)).toBe(false);
    expect(ask(2550 - 301)).toBe(true);
    expect(ask(2550 + 300)).toBe(false);
    expect(ask(2550 + 301)).toBe(true);
  });
  it("[INV-04] input that cannot be judged is left to validation, never a confirmation", () => {
    expect(shrinkNeedsConfirm(0, 100, 85)).toBe(false);
    expect(shrinkNeedsConfirm(3000, Number.NaN, 2550)).toBe(false);
    expect(shrinkNeedsConfirm(3000, 3001, 2550)).toBe(false);
  });
});

describe("oldestLotWithGreen", () => {
  const lot = (id: string, received_at: string, remaining_g: number, created_at = `${received_at}T01:00:00Z`) => ({ id, received_at, remaining_g, created_at });
  it("[INV-02] picks the earliest received date among lots that still have green", () => {
    expect(oldestLotWithGreen([lot("new", "2026-12-10", 500), lot("old", "2026-11-01", 100), lot("mid", "2026-12-01", 900)])?.id).toBe("old");
  });
  it("[INV-02] skips a lot with nothing left, however old", () => {
    expect(oldestLotWithGreen([lot("empty", "2026-01-01", 0), lot("next", "2026-02-01", 1)])?.id).toBe("next");
    expect(oldestLotWithGreen([lot("empty", "2026-01-01", 0), lot("short", "2026-02-01", -5)])).toBeUndefined();
  });
  it("[INV-02] the same received date goes to the lot recorded first, whatever the list order", () => {
    expect(oldestLotWithGreen([lot("b", "2026-03-01", 10, "2026-03-01T09:00:00Z"), lot("a", "2026-03-01", 10, "2026-03-01T08:00:00Z")])?.id).toBe("a");
  });
  it("[INV-02] no lots, no default; the input is not reordered", () => {
    expect(oldestLotWithGreen([])).toBeUndefined();
    const input = [lot("new", "2026-12-10", 5), lot("old", "2026-11-01", 5)];
    oldestLotWithGreen(input);
    expect(input.map((l) => l.id)).toEqual(["new", "old"]);
  });
});

describe("kgPreview", () => {
  it("[INV-01] shows the typed weight as the app will read it, in the language's format", () => {
    expect([kgPreview("1500", "id"), kgPreview("1500", "en"), kgPreview("1,5", "id"), kgPreview("1,5", "en"), kgPreview("0,125", "id")]).toEqual(["1.500 kg", "1,500 kg", "1,5 kg", "1.5 kg", "0,125 kg"]);
  });
  it("[INV-01] shows nothing for an empty or unreadable weight", () => {
    for (const v of ["", ",5", "abc", "1,2345"]) expect(kgPreview(v, "id"), v).toBeNull();
  });
  it("[INV-01] a trailing comma does not hide the weight typed so far", () => {
    expect(kgPreview("12,", "id")).toBe("12 kg");
  });
});
