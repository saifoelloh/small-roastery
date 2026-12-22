import { describe, expect, it } from "vitest";
import type { ShippingArea, Values } from "./checkout";
import { DRAFT_KEY, clearDraft, loadDraft, parseDraft, saveDraft, serializeDraft } from "./checkout-draft";

const values: Values = { name: "Budi", phone: "0812 3456 7890", email: "budi@example.com", address: "Jl. Kopi No. 1, RT 2", postal: "12430", note: "pagar hijau" };
const area: ShippingArea = { id: "AREA-1", name: "Kebayoran Baru, Jakarta Selatan", city: "Jakarta Selatan", province: "DKI Jakarta", postal_code: "12430" };

function memory(initial: Record<string, string> = {}) {
  const data = new Map(Object.entries(initial));
  return {
    data,
    getItem: (k: string) => data.get(k) ?? null,
    setItem: (k: string, v: string) => void data.set(k, v),
    removeItem: (k: string) => void data.delete(k),
  };
}
const broken = {
  getItem: (): string | null => {
    throw new Error("SecurityError");
  },
  setItem: () => {
    throw new Error("QuotaExceededError");
  },
  removeItem: () => {
    throw new Error("SecurityError");
  },
};

describe("[CHK-02] checkout draft survives refresh and cart -> back", () => {
  it("round-trips the typed fields and the chosen area", () => {
    expect(parseDraft(serializeDraft({ values, area }))).toEqual({ values, area });
    expect(parseDraft(serializeDraft({ values, area: null }))).toEqual({ values, area: null });
  });

  it("stores nothing but the contact, address and area fields (no token, key or price)", () => {
    const polluted = { values: { ...values, captcha_token: "dev-ok", idempotency_key: "ck_1" }, area: { ...area, cost_idr: 99000 }, captchaToken: "dev-ok", total: 1 };
    const raw = serializeDraft(polluted as never);
    for (const bad of ["dev-ok", "ck_1", "captcha", "idempotency", "cost_idr", "99000", "total"]) expect(raw).not.toContain(bad);
    expect(parseDraft(raw)).toEqual({ values, area });
  });

  it("returns null for missing, corrupt or foreign data instead of throwing", () => {
    for (const raw of [null, "", "{", "null", "[]", "42", '{"v":2,"values":{}}', '{"v":1}', '{"v":1,"values":"x"}']) expect(parseDraft(raw)).toBeNull();
  });

  it("drops a malformed area but keeps the fields; non-string fields become empty", () => {
    const raw = JSON.stringify({ v: 1, values: { ...values, phone: 812, note: null }, area: { id: "A", name: 7 } });
    expect(parseDraft(raw)).toEqual({ values: { ...values, phone: "", note: "" }, area: null });
  });

  it("accepts an area without a postal code", () => {
    const noPostal = { ...area, postal_code: null };
    expect(parseDraft(serializeDraft({ values, area: noPostal }))?.area).toEqual(noPostal);
  });

  it("saves, loads and clears through the storage", () => {
    const s = memory();
    saveDraft({ values, area }, s);
    expect(s.data.has(DRAFT_KEY)).toBe(true);
    expect(loadDraft(s)).toEqual({ values, area });
    clearDraft(s);
    expect(s.data.has(DRAFT_KEY)).toBe(false);
    expect(loadDraft(s)).toBeNull();
  });

  it("does not keep an empty form: saving it removes the stored draft", () => {
    const s = memory();
    saveDraft({ values, area }, s);
    saveDraft({ values: { name: " ", phone: "", email: "", address: "", postal: "", note: "" }, area: null }, s);
    expect(s.data.has(DRAFT_KEY)).toBe(false);
  });

  it("keeps a draft that only has an area", () => {
    const s = memory();
    saveDraft({ values: { name: "", phone: "", email: "", address: "", postal: "", note: "" }, area }, s);
    expect(loadDraft(s)?.area).toEqual(area);
  });

  it("tolerates unavailable storage and corrupt stored text", () => {
    expect(() => saveDraft({ values, area }, broken)).not.toThrow();
    expect(() => clearDraft(broken)).not.toThrow();
    expect(loadDraft(broken)).toBeNull();
    expect(loadDraft(null)).toBeNull();
    expect(() => saveDraft({ values, area }, null)).not.toThrow();
    expect(loadDraft(memory({ [DRAFT_KEY]: "{not json" }))).toBeNull();
  });
});
