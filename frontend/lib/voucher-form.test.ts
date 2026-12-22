import { describe, expect, it } from "vitest";
import { buildVoucherInput, isoToLocalInput, voucherState, type VoucherErrors } from "./voucher-form";

const base = { code: "KOPI10", type: "PERCENT", percent: "10", max_discount_idr: "25000", min_spend_idr: "100000", is_active: "on" };
const form = (o: Record<string, string>) => Object.entries(o).reduce((f, [k, v]) => (f.set(k, v), f), new FormData());
const errs = (r: ReturnType<typeof buildVoucherInput>): VoucherErrors => ("errors" in r ? r.errors : {});
const input = (r: ReturnType<typeof buildVoucherInput>) => ("input" in r ? r.input : null);

describe("buildVoucherInput: shape per type", () => {
  it("[DSC-01] percent with a cap sends percent and max_discount only", () => {
    expect(input(buildVoucherInput(form(base)))).toEqual({
      code: "KOPI10", type: "PERCENT", percent: 10, amount_idr: null, max_discount_idr: 25000, min_spend_idr: 100000,
      starts_at: null, ends_at: null, max_total_uses: null, max_per_buyer: null, is_active: true,
    });
  });
  it("[DSC-01] percent without a cap leaves max_discount null", () => {
    expect(input(buildVoucherInput(form({ ...base, max_discount_idr: "" })))?.max_discount_idr).toBeNull();
  });
  it("[DSC-01] fixed sends amount and ignores stale percent or cap fields", () => {
    const r = input(buildVoucherInput(form({ ...base, type: "FIXED", amount_idr: "15000" })));
    expect(r).toMatchObject({ type: "FIXED", amount_idr: 15000, percent: null, max_discount_idr: null });
  });
  it("[DSC-01] shipping subsidy takes an optional cap and no percent or amount", () => {
    const r = input(buildVoucherInput(form({ ...base, type: "SHIPPING", amount_idr: "9", percent: "5", max_discount_idr: "" })));
    expect(r).toMatchObject({ type: "SHIPPING", percent: null, amount_idr: null, max_discount_idr: null });
    expect(input(buildVoucherInput(form({ ...base, type: "SHIPPING", max_discount_idr: "20000" })))?.max_discount_idr).toBe(20000);
  });
  it("[DSC-02] unchecked active is false and blank min spend is zero", () => {
    const { is_active: _drop, ...rest } = base;
    const r = input(buildVoucherInput(form({ ...rest, min_spend_idr: "" })));
    expect(r).toMatchObject({ is_active: false, min_spend_idr: 0 });
  });
});

describe("buildVoucherInput: code", () => {
  it("[DSC-02] is trimmed and upper-cased", () => {
    expect(input(buildVoucherInput(form({ ...base, code: "  kopi-10_x " })))?.code).toBe("KOPI-10_X");
  });
  it("[DSC-02] needs 3 to 32 characters of A-Z, 0-9, dash and underscore", () => {
    expect(errs(buildVoucherInput(form({ ...base, code: "" }))).code).toEqual({ code: "required" });
    expect(errs(buildVoucherInput(form({ ...base, code: "AB" }))).code).toEqual({ code: "range", min: 3, max: 32 });
    expect(errs(buildVoucherInput(form({ ...base, code: "A".repeat(33) }))).code).toEqual({ code: "range", min: 3, max: 32 });
    expect(input(buildVoucherInput(form({ ...base, code: "A".repeat(32) })))).not.toBeNull();
    expect(errs(buildVoucherInput(form({ ...base, code: "KOPI 10" }))).code).toEqual({ code: "format" });
    expect(errs(buildVoucherInput(form({ ...base, code: "KOPI%" }))).code).toEqual({ code: "format" });
  });
});

describe("buildVoucherInput: numbers", () => {
  it("[DSC-01] percent is required for PERCENT and within 1 to 100", () => {
    expect(errs(buildVoucherInput(form({ ...base, percent: "" }))).percent).toEqual({ code: "required" });
    expect(errs(buildVoucherInput(form({ ...base, percent: "0" }))).percent).toEqual({ code: "range", min: 1, max: 100 });
    expect(errs(buildVoucherInput(form({ ...base, percent: "101" }))).percent).toEqual({ code: "range", min: 1, max: 100 });
    expect(errs(buildVoucherInput(form({ ...base, percent: "10.5" }))).percent).toEqual({ code: "integer" });
    expect(errs(buildVoucherInput(form({ ...base, percent: "abc" }))).percent).toEqual({ code: "number" });
    expect(input(buildVoucherInput(form({ ...base, percent: "100" })))).not.toBeNull();
  });
  it("[DSC-01] percent is not checked when the type is FIXED", () => {
    expect(errs(buildVoucherInput(form({ ...base, type: "FIXED", amount_idr: "5000", percent: "999" })))).toEqual({});
  });
  it("[DSC-01] fixed amount is required and within 1 to 100,000,000", () => {
    const f = { ...base, type: "FIXED" };
    expect(errs(buildVoucherInput(form(f))).amount_idr).toEqual({ code: "required" });
    expect(errs(buildVoucherInput(form({ ...f, amount_idr: "0" }))).amount_idr).toEqual({ code: "range", min: 1, max: 100_000_000 });
    expect(errs(buildVoucherInput(form({ ...f, amount_idr: "100000001" }))).amount_idr).toEqual({ code: "range", min: 1, max: 100_000_000 });
    expect(input(buildVoucherInput(form({ ...f, amount_idr: "100000000" })))).not.toBeNull();
  });
  it("[DSC-02] cap, min spend, total and per-buyer limits are bounded", () => {
    expect(errs(buildVoucherInput(form({ ...base, max_discount_idr: "0" }))).max_discount_idr).toEqual({ code: "range", min: 1, max: 100_000_000 });
    expect(errs(buildVoucherInput(form({ ...base, min_spend_idr: "-1" }))).min_spend_idr).toEqual({ code: "range", min: 0, max: 1_000_000_000 });
    expect(errs(buildVoucherInput(form({ ...base, max_total_uses: "0" }))).max_total_uses).toEqual({ code: "range", min: 1, max: 1_000_000 });
    expect(errs(buildVoucherInput(form({ ...base, max_per_buyer: "1001" }))).max_per_buyer).toEqual({ code: "range", min: 1, max: 1000 });
    expect(input(buildVoucherInput(form({ ...base, max_total_uses: "50", max_per_buyer: "1" })))).toMatchObject({ max_total_uses: 50, max_per_buyer: 1 });
  });
  it("[DSC-02] a quota cannot go below the times the code was used", () => {
    expect(errs(buildVoucherInput(form({ ...base, max_total_uses: "2" }), { usedCount: 3 })).max_total_uses).toEqual({ code: "belowUsed", min: 3 });
    expect(input(buildVoucherInput(form({ ...base, max_total_uses: "3" }), { usedCount: 3 }))).not.toBeNull();
    expect(input(buildVoucherInput(form({ ...base, max_total_uses: "" }), { usedCount: 3 }))).not.toBeNull();
    expect(input(buildVoucherInput(form({ ...base, max_total_uses: "1" }), { usedCount: 0 }))).not.toBeNull();
  });
});

describe("buildVoucherInput: period", () => {
  it("[DSC-02] reads Jakarta time and sends it with the +07:00 offset", () => {
    const r = input(buildVoucherInput(form({ ...base, starts_at: "2026-12-25T08:00", ends_at: "2026-12-31T23:59" })));
    expect(r).toMatchObject({ starts_at: "2026-12-25T08:00:00+07:00", ends_at: "2026-12-31T23:59:00+07:00" });
  });
  it("[DSC-02] either end may be open", () => {
    expect(input(buildVoucherInput(form({ ...base, ends_at: "2026-12-31T23:59" })))).toMatchObject({ starts_at: null, ends_at: "2026-12-31T23:59:00+07:00" });
  });
  it("[DSC-02] the end must be after the start, and malformed dates are rejected", () => {
    expect(errs(buildVoucherInput(form({ ...base, starts_at: "2026-12-25T08:00", ends_at: "2026-12-25T08:00" }))).ends_at).toEqual({ code: "order" });
    expect(errs(buildVoucherInput(form({ ...base, starts_at: "2026-12-25T08:00", ends_at: "2026-12-24T08:00" }))).ends_at).toEqual({ code: "order" });
    expect(errs(buildVoucherInput(form({ ...base, starts_at: "tomorrow" }))).starts_at).toEqual({ code: "date" });
    expect(errs(buildVoucherInput(form({ ...base, ends_at: "2026-13-40T99:99" }))).ends_at).toEqual({ code: "date" });
  });
  it("[DSC-02] an impossible calendar date is rejected, not rolled over", () => {
    expect(errs(buildVoucherInput(form({ ...base, starts_at: "2026-02-30T10:00" }))).starts_at).toEqual({ code: "date" });
  });
});

describe("isoToLocalInput", () => {
  it("[DSC-02] shows an API instant as Jakarta wall time for the datetime-local field", () => {
    expect(isoToLocalInput("2026-12-25T01:00:00Z")).toBe("2026-12-25T08:00");
    expect(isoToLocalInput("2026-12-31T17:30:00Z")).toBe("2027-01-01T00:30");
    expect(isoToLocalInput(null)).toBe("");
  });
  it("[DSC-02] round-trips with the submit format", () => {
    const iso = "2026-12-25T08:00:00+07:00";
    const r = input(buildVoucherInput(form({ ...base, starts_at: isoToLocalInput(iso) })));
    expect(Date.parse(r!.starts_at!)).toBe(Date.parse(iso));
  });
});

describe("voucherState", () => {
  const v = { is_active: true, starts_at: null, ends_at: null, max_total_uses: null, used_count: 0 };
  const now = Date.parse("2026-12-22T00:00:00Z");
  it("[DSC-03] follows the same reasons the buyer sees, from the stored fields", () => {
    expect(voucherState(v, now)).toBe("active");
    expect(voucherState({ ...v, is_active: false }, now)).toBe("inactive");
    expect(voucherState({ ...v, starts_at: "2026-12-23T00:00:00Z" }, now)).toBe("not_started");
    expect(voucherState({ ...v, ends_at: "2026-12-21T00:00:00Z" }, now)).toBe("expired");
    expect(voucherState({ ...v, max_total_uses: 5, used_count: 5 }, now)).toBe("quota_exhausted");
  });
  it("[DSC-03] boundaries: still active until the end, and with quota left", () => {
    expect(voucherState({ ...v, ends_at: "2026-12-22T00:00:01Z" }, now)).toBe("active");
    expect(voucherState({ ...v, starts_at: "2026-12-22T00:00:00Z" }, now)).toBe("active");
    expect(voucherState({ ...v, max_total_uses: 5, used_count: 4 }, now)).toBe("active");
  });
  it("[DSC-03] inactive wins over every other reason", () => {
    expect(voucherState({ ...v, is_active: false, ends_at: "2026-12-21T00:00:00Z" }, now)).toBe("inactive");
  });
});
