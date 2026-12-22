import { describe, expect, it } from "vitest";
import { type BankRow, buildSettingsUpdate } from "./settings-form";

// The shortest form that passes every other rule, so these tests only exercise announcement_en.
function form(over: Record<string, string | string[]> = {}): FormData {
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
    packaging_tare_g: "100",
    box_length: "20",
    box_width: "15",
    box_height: "10",
    flat_label: "Flat",
    flat_cost: "0",
    instant_rounding: "1000",
    rate_cache_ttl_h: "6",
    instant_start: "08:00",
    instant_end: "14:00",
    instant_days: ["1", "2"],
    regular_cutoff: "15:00",
    regular_days: ["1", "2"],
    payment_ttl_hours: "24",
    claim_extension_hours: "6",
    claim_undo_seconds: "180",
    code_min: "101",
    code_max: "999",
    code_ext_min: "1001",
    code_ext_max: "1999",
    whatsapp_number: "",
    pirt_number: "",
  };
  const fd = new FormData();
  for (const [k, v] of Object.entries({ ...base, ...over })) for (const one of Array.isArray(v) ? v : [v]) fd.append(k, one);
  return fd;
}

const banks: BankRow[] = [{ key: "a", bank: "BCA", account_number: "1234567890", account_name: "Saipul" }];
const build = (over: Record<string, string | string[]> = {}) => buildSettingsUpdate(form(over), banks);
const updateOf = (over: Record<string, string | string[]>) => {
  const r = build(over);
  if (!("update" in r)) throw new Error(`form rejected: ${JSON.stringify(r.errors)}`);
  return r.update;
};
const errorsOf = (over: Record<string, string | string[]>) => {
  const r = build(over);
  return "errors" in r ? r.errors : {};
};

describe("announcement_en in the settings form", () => {
  it("[ADM-05] the English text is trimmed and sent next to the Indonesian one", () => {
    const u = updateOf({ announcement: "  Libur  ", announcement_en: "  Closed on the 25th  " });
    expect(u.announcement).toBe("Libur");
    expect(u.announcement_en).toBe("Closed on the 25th");
  });

  it("[ADM-05] an empty English field is sent as an empty string, so saving clears it", () => {
    expect(updateOf({ announcement_en: "" }).announcement_en).toBe("");
  });

  it("[ADM-05] the English text is limited to 500 characters and the error names its own field", () => {
    expect(errorsOf({ announcement_en: "a".repeat(500) }).announcement_en).toBeUndefined();
    const e = errorsOf({ announcement_en: "a".repeat(501) });
    expect(e.announcement_en?.code).toBe("range");
    expect(e.announcement).toBeUndefined();
  });

  it("[ADM-05] characters are counted, not UTF-16 units", () => {
    expect(errorsOf({ announcement_en: "😀".repeat(500) }).announcement_en).toBeUndefined();
    expect(errorsOf({ announcement_en: "😀".repeat(501) }).announcement_en?.code).toBe("range");
  });

  it("[ADM-05] a too-long Indonesian text does not blame the English field", () => {
    const e = errorsOf({ announcement: "a".repeat(501), announcement_en: "ok" });
    expect(e.announcement?.code).toBe("range");
    expect(e.announcement_en).toBeUndefined();
  });
});
