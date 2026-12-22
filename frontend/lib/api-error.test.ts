import { describe, expect, it } from "vitest";
import { localizeApiMessage } from "./api-error";
import { en } from "./i18n/en";
import { id } from "./i18n/id";

// Sample messages are copied from the Go sources (inventory, settings, discount); they are the API's English text for code "validation" or "conflict".
const SAMPLES: { code: string; message: string; id: RegExp }[] = [
  { code: "validation", message: "daily_order_cap must be between 1 and 1000", id: /daily_order_cap harus antara 1 dan 1000/ },
  { code: "validation", message: "supplier is required", id: /supplier wajib diisi/ },
  { code: "validation", message: "note must be at most 500 characters", id: /note maksimal 500 karakter/ },
  { code: "validation", message: "received_at is out of range", id: /received_at di luar rentang/ },
  { code: "validation", message: "supplier and note must not contain control characters", id: /tidak boleh berisi karakter kontrol/ },
  { code: "validation", message: "roasted_g 1001 is above the batch green_g 1000", id: /roasted_g 1001 melebihi green_g batch 1000/ },
  { code: "validation", message: "grams must be non-zero and within +-100000", id: /bukan nol/ },
  { code: "conflict", message: "batch is ROASTED, only PLANNED batches can be cancelled", id: /hanya batch PLANNED yang bisa dibatalkan/ },
  { code: "conflict", message: "batch is no longer PLANNED", id: /tidak lagi PLANNED/ },
  { code: "conflict", message: "adjustment -300 g would make stock negative (on hand 200 g, available 150 g)", id: /stok menjadi negatif/ },
  { code: "lot_exceeded", message: "conflict: batches exceed the green lot weight: 900 g committed + 200 g > lot weight 1000 g", id: /900 g sudah dialokasikan \+ 200 g melebihi berat lot 1000 g/ },
  { code: "not_found", message: "not found", id: /tidak ditemukan/i },
];

describe("[CR-13] localizeApiMessage", () => {
  for (const s of SAMPLES) {
    it(`id: "${s.message}"`, () => {
      expect(localizeApiMessage(s.code, s.message, "id", id.admin.apiErrors)).toMatch(s.id);
    });
    it(`en keeps the server's own English text: "${s.message}"`, () => {
      expect(localizeApiMessage(s.code, s.message, "en", en.admin.apiErrors)).toBe(s.message);
    });
  }
  it("an unknown message is shown as it is, never swallowed", () => {
    const m = "something the dictionary has no pattern for";
    expect(localizeApiMessage("validation", m, "id", id.admin.apiErrors)).toBe(m);
  });
  it("the invalid-input prefix of the API is dropped before matching", () => {
    expect(localizeApiMessage("validation", "invalid input: supplier is required", "id", id.admin.apiErrors)).toMatch(/supplier wajib diisi/);
  });
  it("a text that is already Indonesian passes through unchanged", () => {
    const m = "Isian ini wajib diisi.";
    expect(localizeApiMessage("validation", m, "id", id.admin.apiErrors)).toBe(m);
  });
  it("every Indonesian template keeps the placeholders of its English twin", () => {
    for (const k of Object.keys(en.admin.apiErrors) as (keyof typeof en.admin.apiErrors)[]) {
      const ph = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort().join();
      expect(ph(id.admin.apiErrors[k]), k).toBe(ph(en.admin.apiErrors[k]));
    }
  });
});
