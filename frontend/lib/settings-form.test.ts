import { describe, expect, it } from "vitest";
import { MAX_BANKS, type BankRow, addBankRow, buildSettingsUpdate, removeBankRow, toBankRows } from "./settings-form";

const bank = (key: string, over: Partial<BankRow> = {}): BankRow => ({ key, bank: "BCA", account_number: "1234567890", account_name: "Saipul", ...over });

function form(over: Record<string, string | string[] | null> = {}): FormData {
  const base: Record<string, string | string[]> = {
    store_open: "on",
    announcement: "",
    order_prefix: "RST",
    daily_order_cap: "20",
    rest_days: "0",
    completed_after_days: "7",
    shrink_filter: "15",
    shrink_espresso: "15",
    origin_area_id: "FAKE-JKT-CILANDAK",
    origin_address: "Jl. Kopi 1",
    origin_postal_code: "12430",
    packaging_tare_g: "100",
    box_length: "20",
    box_width: "15",
    box_height: "10",
    flat_enabled: "on",
    flat_cost: "25000",
    flat_label: "Flat",
    instant_rounding: "1000",
    rate_cache_ttl_h: "6",
    instant_start: "08:00",
    instant_end: "14:00",
    instant_days: ["1", "2", "3", "4", "5", "6"],
    regular_cutoff: "15:00",
    regular_days: ["1", "2", "3", "4", "5", "6"],
    payment_ttl_hours: "24",
    claim_extension_hours: "6",
    claim_undo_seconds: "180",
    code_min: "101",
    code_max: "999",
    code_ext_min: "1001",
    code_ext_max: "1999",
    whatsapp_number: "081234567890",
    pirt_number: "",
  };
  const fd = new FormData();
  for (const [k, v] of Object.entries({ ...base, ...over })) {
    if (v === null) continue;
    for (const one of Array.isArray(v) ? v : [v]) fd.append(k, one);
  }
  return fd;
}

const ok = (over: Record<string, string | string[] | null> = {}, banks: BankRow[] = [bank("a")]) => buildSettingsUpdate(form(over), banks);
const errorsOf = (over: Record<string, string | string[] | null>, banks?: BankRow[]) => {
  const r = ok(over, banks);
  return "errors" in r ? r.errors : {};
};

describe("buildSettingsUpdate", () => {
  it("[ADM-05] a valid form becomes a complete typed update", () => {
    const r = ok();
    expect("update" in r).toBe(true);
    if (!("update" in r)) return;
    const u = r.update;
    expect(u.store_open).toBe(true);
    expect(u.daily_order_cap).toBe(20);
    expect(u.order_prefix).toBe("RST");
    expect(u.origin).toEqual({ area_id: "FAKE-JKT-CILANDAK", address: "Jl. Kopi 1", postal_code: "12430" });
    expect(u.box_dims).toEqual({ length_cm: 20, width_cm: 15, height_cm: 10 });
    expect(u.shrink_default_pct).toEqual({ filter: 15, espresso: 15 });
    expect(u.flat_rate_fallback).toEqual({ enabled: true, cost_idr: 25000, label: "Flat" });
    expect(u.shipping_promise).toEqual({
      instant: { window_start: "08:00", window_end: "14:00", ship_days: [1, 2, 3, 4, 5, 6] },
      regular: { cutoff: "15:00", ship_days: [1, 2, 3, 4, 5, 6] },
    });
    expect(u.unique_code_range).toEqual({ min: 101, max: 999, extended_min: 1001, extended_max: 1999 });
    expect(u.bank_accounts).toEqual([{ bank: "BCA", account_number: "1234567890", account_name: "Saipul" }]);
    expect(u.whatsapp_number).toBe("081234567890");
  });

  it("[ADM-05] an unticked checkbox means false, not missing", () => {
    const r = ok({ store_open: null, flat_enabled: null });
    expect("update" in r && r.update.store_open === false && r.update.flat_rate_fallback?.enabled === false).toBe(true);
  });

  it("[ADM-05] text is trimmed and the order prefix is upper-cased", () => {
    const r = ok({ order_prefix: " kopi ", announcement: "  Libur  ", origin_address: "  Jl. A  " });
    expect("update" in r && r.update.order_prefix === "KOPI" && r.update.announcement === "Libur" && r.update.origin?.address === "Jl. A").toBe(true);
  });

  it("[ADM-05] an empty postal code is left out, not sent as an empty string", () => {
    const r = ok({ origin_postal_code: "" });
    expect("update" in r && r.update.origin && !("postal_code" in r.update.origin)).toBe(true);
  });

  const bounds: [string, number, number][] = [
    ["packaging_tare_g", 0, 5000], // SHP-03
    ["daily_order_cap", 1, 1000], // CAP-01
    ["payment_ttl_hours", 1, 168],
    ["rest_days", 0, 30], // INV-12
    ["instant_rounding", 1, 100000], // SHP-14
    ["claim_extension_hours", 0, 48],
    ["claim_undo_seconds", 0, 3600],
    ["completed_after_days", 1, 60],
    ["rate_cache_ttl_h", 1, 168],
    ["box_length", 1, 200],
    ["box_width", 1, 200],
    ["box_height", 1, 200],
    ["shrink_filter", 0, 50],
    ["shrink_espresso", 0, 50],
  ];
  for (const [name, lo, hi] of bounds) {
    it(`[ADM-05] ${name} accepts ${lo} and ${hi}, rejects ${lo - 1} and ${hi + 1}`, () => {
      expect(errorsOf({ [name]: String(lo) })[name]).toBeUndefined();
      expect(errorsOf({ [name]: String(hi) })[name]).toBeUndefined();
      expect(errorsOf({ [name]: String(lo - 1) })[name]).toMatchObject({ code: "range", min: lo, max: hi });
      expect(errorsOf({ [name]: String(hi + 1) })[name]).toMatchObject({ code: "range", min: lo, max: hi });
    });
  }

  it("[ADM-05] numbers must be numbers; integer fields must be whole", () => {
    expect(errorsOf({ daily_order_cap: "" }).daily_order_cap?.code).toBe("required");
    expect(errorsOf({ daily_order_cap: "abc" }).daily_order_cap?.code).toBe("number");
    expect(errorsOf({ daily_order_cap: "2.5" }).daily_order_cap?.code).toBe("integer");
    expect(errorsOf({ shrink_filter: "12.5" }).shrink_filter).toBeUndefined();
  });

  it("[ADM-05] order prefix needs 2 to 6 letters", () => {
    expect(errorsOf({ order_prefix: "AB" }).order_prefix).toBeUndefined();
    expect(errorsOf({ order_prefix: "ABCDEF" }).order_prefix).toBeUndefined();
    expect(errorsOf({ order_prefix: "A" }).order_prefix?.code).toBe("format");
    expect(errorsOf({ order_prefix: "ABCDEFG" }).order_prefix?.code).toBe("format");
    expect(errorsOf({ order_prefix: "A1" }).order_prefix?.code).toBe("format");
  });

  it("[ADM-05] announcement is limited to 500 characters", () => {
    expect(errorsOf({ announcement: "a".repeat(500) }).announcement).toBeUndefined();
    expect(errorsOf({ announcement: "a".repeat(501) }).announcement?.code).toBe("range");
  });

  it("[NFR-07] whatsapp accepts local and international forms with separators, or empty", () => {
    for (const v of ["081234567890", "+6281234567890", "6281234567890", "0812-3456 7890", "0812.3456.7890", "(0812) 3456 7890", ""]) expect(errorsOf({ whatsapp_number: v }).whatsapp_number, v).toBeUndefined();
    for (const v of ["071234567890", "08123", "0812abc4567", "08023456789"]) expect(errorsOf({ whatsapp_number: v }).whatsapp_number?.code, v).toBe("whatsapp");
  });

  it("[ADM-05] PIRT is limited to 60 characters", () => {
    expect(errorsOf({ pirt_number: "1".repeat(60) }).pirt_number).toBeUndefined();
    expect(errorsOf({ pirt_number: "1".repeat(61) }).pirt_number?.code).toBe("range");
  });

  it("[SHP-04] origin area and address are required, postal code is 5 digits when given", () => {
    expect(errorsOf({ origin_area_id: "" }).origin_area_id?.code).toBe("required");
    expect(errorsOf({ origin_address: "  " }).origin_address?.code).toBe("required");
    expect(errorsOf({ origin_address: "a".repeat(300) }).origin_address).toBeUndefined();
    expect(errorsOf({ origin_address: "a".repeat(301) }).origin_address?.code).toBe("range");
    expect(errorsOf({ origin_postal_code: "1234" }).origin_postal_code?.code).toBe("format");
    expect(errorsOf({ origin_postal_code: "123456" }).origin_postal_code?.code).toBe("format");
  });

  it("[SHP-06] an enabled flat rate needs a cost above 0 and a label", () => {
    expect(errorsOf({ flat_cost: "0" }).flat_cost?.code).toBe("flatCost");
    expect(errorsOf({ flat_cost: "1" }).flat_cost).toBeUndefined();
    expect(errorsOf({ flat_cost: "1000000" }).flat_cost).toBeUndefined();
    expect(errorsOf({ flat_cost: "1000001" }).flat_cost?.code).toBe("range");
    expect(errorsOf({ flat_label: "" }).flat_label?.code).toBe("required");
    expect(errorsOf({ flat_label: "l".repeat(61) }).flat_label?.code).toBe("range");
    expect(errorsOf({ flat_enabled: null, flat_cost: "0" }).flat_cost).toBeUndefined();
  });

  it("[SHP-11] the instant window must end after it starts and every class needs a ship day", () => {
    expect(errorsOf({ instant_start: "14:00", instant_end: "08:00" }).instant_end?.code).toBe("window");
    expect(errorsOf({ instant_start: "08:00", instant_end: "08:00" }).instant_end?.code).toBe("window");
    expect(errorsOf({ instant_start: "08:00", instant_end: "08:01" }).instant_end).toBeUndefined();
    expect(errorsOf({ instant_start: "", instant_end: "14:00" }).instant_start?.code).toBe("required");
    expect(errorsOf({ regular_cutoff: "" }).regular_cutoff?.code).toBe("required");
    expect(errorsOf({ regular_cutoff: "25:00" }).regular_cutoff?.code).toBe("time");
    expect(errorsOf({ instant_days: null }).instant_days?.code).toBe("days");
    expect(errorsOf({ regular_days: null }).regular_days?.code).toBe("days");
    expect(errorsOf({ regular_days: ["7"] }).regular_days).toBeUndefined();
  });

  it("[SHP-11] ship days are sent as sorted unique numbers", () => {
    const r = ok({ regular_days: ["3", "1", "3", "7"] });
    expect("update" in r && r.update.shipping_promise?.regular.ship_days).toEqual([1, 3, 7]);
  });

  it("[PAY-04] unique code ranges must be ordered and the extension must start above the primary range", () => {
    expect(errorsOf({ code_min: "500", code_max: "500", code_ext_min: "501", code_ext_max: "600" }).code_max).toBeUndefined();
    expect(errorsOf({ code_min: "501", code_max: "500" }).code_max?.code).toBe("codesOrder");
    expect(errorsOf({ code_ext_min: "999" }).code_ext_min?.code).toBe("extOrder");
    expect(errorsOf({ code_ext_min: "1000" }).code_ext_min).toBeUndefined();
    expect(errorsOf({ code_ext_min: "2000" }).code_ext_max?.code).toBe("extOrder");
    expect(errorsOf({ code_min: "0" }).code_min?.code).toBe("range");
    expect(errorsOf({ code_max: "10000" }).code_max?.code).toBe("range");
    expect(errorsOf({ code_ext_max: "100000" }).code_ext_max?.code).toBe("range");
  });

  it("[PAY-01] bank accounts: at least one complete row, number format, lengths", () => {
    const e = (row: Partial<BankRow>) => errorsOf({}, [bank("a", row)]);
    expect(e({}).bank_a_account_number).toBeUndefined();
    expect(e({ account_number: "12345" }).bank_a_account_number).toBeUndefined();
    expect(e({ account_number: "1234" }).bank_a_account_number?.code).toBe("accountNumber");
    expect(e({ account_number: "1".repeat(30) }).bank_a_account_number).toBeUndefined();
    expect(e({ account_number: "1".repeat(31) }).bank_a_account_number?.code).toBe("accountNumber");
    expect(e({ account_number: "12a4567" }).bank_a_account_number?.code).toBe("accountNumber");
    expect(e({ account_number: "123 456-789" }).bank_a_account_number).toBeUndefined();
    expect(e({ bank: "b".repeat(40) }).bank_a_bank).toBeUndefined();
    expect(e({ bank: "b".repeat(41) }).bank_a_bank?.code).toBe("range");
    expect(e({ bank: " " }).bank_a_bank?.code).toBe("required");
    expect(e({ account_name: "n".repeat(100) }).bank_a_account_name).toBeUndefined();
    expect(e({ account_name: "n".repeat(101) }).bank_a_account_name?.code).toBe("range");
    expect(e({ account_name: "" }).bank_a_account_name?.code).toBe("required");
  });

  it("[PAY-01] a completely empty bank row is ignored, but all-empty is an error on the first row", () => {
    const r = ok({}, [bank("a"), bank("b", { bank: "", account_number: "", account_name: "" })]);
    expect("update" in r && r.update.bank_accounts?.length).toBe(1);
    const none = errorsOf({}, [bank("a", { bank: "", account_number: "", account_name: "" })]);
    expect(none.bank_a_bank?.code).toBe("required");
  });

  it("[PAY-01] at most five bank accounts", () => {
    const five = ["a", "b", "c", "d", "e"].map((k) => bank(k));
    expect("update" in ok({}, five)).toBe(true);
    const six = [...five, bank("f")];
    expect(errorsOf({}, six).bank_list?.code).toBe("tooMany");
  });
});

describe("bank rows", () => {
  it("[PAY-01] an empty list still shows one blank row to fill in", () => {
    const rows = toBankRows([], () => "k1");
    expect(rows).toEqual([{ key: "k1", bank: "", account_number: "", account_name: "" }]);
  });

  it("[PAY-01] rows keep the stored values and get distinct keys", () => {
    let n = 0;
    const rows = toBankRows([{ bank: "BCA", account_number: "123456", account_name: "A" }, { bank: "BNI", account_number: "654321", account_name: "B" }], () => `k${++n}`);
    expect(rows.map((r) => [r.key, r.bank])).toEqual([["k1", "BCA"], ["k2", "BNI"]]);
  });

  it("[PAY-01] add stops at the maximum and never mutates its input", () => {
    let rows: BankRow[] = [bank("a")];
    const original = rows;
    for (let i = 0; i < 10; i++) rows = addBankRow(rows, `n${i}`);
    expect(rows).toHaveLength(MAX_BANKS);
    expect(original).toHaveLength(1);
    expect(addBankRow(rows, "x")).toBe(rows);
  });

  it("[PAY-01] remove drops the named row but keeps at least one", () => {
    const rows = [bank("a"), bank("b")];
    expect(removeBankRow(rows, "a").map((r) => r.key)).toEqual(["b"]);
    expect(removeBankRow(rows, "zzz")).toHaveLength(2);
    const one = [bank("a")];
    expect(removeBankRow(one, "a")).toBe(one);
  });
});
