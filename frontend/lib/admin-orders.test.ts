import { describe, expect, it } from "vitest";
import {
  actionSpecs,
  buildAddressInput,
  buildNoteInput,
  buildShipmentInput,
  canEditAddress,
  canEditShipment,
  classifySearch,
  displayPhone,
  formatAdminTime,
  statusTone,
  orderListHref,
  orderListQuery,
  orderTabs,
  parseOrderList,
  visibleActions,
} from "./admin-orders";

const sp = (s: string) => new URLSearchParams(s);
const form = (o: Record<string, string>) => Object.entries(o).reduce((f, [k, v]) => (f.set(k, v), f), new FormData());

describe("parseOrderList", () => {
  it("[ADM-09] reads status, q, amount, page and size from the URL", () => {
    expect(parseOrderList(sp("status=PAID&q=ayu&page=3&size=50"))).toEqual({ status: "PAID", q: "ayu", page: 3, size: 50 });
    expect(parseOrderList(sp("amount=85123"))).toEqual({ amount: 85123, page: 1, size: 20 });
  });
  it("[ADM-09] anything invalid falls back to the default instead of failing", () => {
    expect(parseOrderList(sp("status=NOPE&page=0&size=7&amount=-3"))).toEqual({ page: 1, size: 20 });
    expect(parseOrderList(sp("page=2.5&amount=1.5&q=%20%20"))).toEqual({ page: 1, size: 20 });
    expect(parseOrderList(sp("amount=2000000000"))).toEqual({ page: 1, size: 20 });
  });
  it("[ADM-09] q is trimmed and capped at 100 characters", () => {
    expect(parseOrderList(sp(`q=${"a".repeat(150)}`)).q).toHaveLength(100);
  });
});

describe("orderListHref and orderListQuery", () => {
  it("[ADM-09] omits defaults so the URL stays short, and round-trips", () => {
    expect(orderListHref({ page: 1, size: 20 })).toBe("/admin/orders");
    const p = { status: "PAYMENT_REVIEW" as const, q: "a b", page: 2, size: 50 };
    expect(orderListHref(p)).toBe("/admin/orders?status=PAYMENT_REVIEW&q=a+b&page=2&size=50");
    expect(parseOrderList(new URL(orderListHref(p), "http://x").searchParams)).toEqual(p);
  });
  it("[PAY-07] the API query carries the exact amount separately from the text search", () => {
    expect(orderListQuery({ amount: 85123, page: 1, size: 20 })).toBe("page=1&page_size=20&amount=85123");
    expect(orderListQuery({ q: "ayu", status: "PAID", page: 2, size: 10 })).toBe("page=2&page_size=10&status=PAID&q=ayu");
  });
});

describe("classifySearch", () => {
  it("[PAY-07] a plain number of 4 to 10 digits is an exact transfer amount", () => {
    expect(classifySearch("85123")).toEqual({ amount: 85123 });
    expect(classifySearch("Rp 1.085.123")).toEqual({ amount: 1085123 });
    expect(classifySearch(" 1,085,123 ")).toEqual({ amount: 1085123 });
    expect(classifySearch("62500")).toEqual({ amount: 62500 });
  });
  it("[PAY-07] a pasted amount with zero decimals is the same amount, not 100 times it", () => {
    expect(classifySearch("83.176,00")).toEqual({ amount: 83176 });
    expect(classifySearch("82800.00")).toEqual({ amount: 82800 });
    expect(classifySearch("Rp 1,085,123.00")).toEqual({ amount: 1085123 });
    expect(classifySearch("Rp 83.176,-")).toEqual({ amount: 83176 });
    expect(classifySearch("83.176,50")).toEqual({ q: "83.176,50" });
  });
  it("[PAY-07] phone numbers, order numbers and names stay text searches", () => {
    expect(classifySearch("081234567890")).toEqual({ q: "081234567890" });
    expect(classifySearch("6281234567890")).toEqual({ q: "6281234567890" });
    expect(classifySearch("RST-261221-7KQ4")).toEqual({ q: "RST-261221-7KQ4" });
    expect(classifySearch("Ayu")).toEqual({ q: "Ayu" });
  });
  it("[PAY-07] out-of-range numbers are not amounts, and blank is no search", () => {
    expect(classifySearch("123")).toEqual({ q: "123" });
    expect(classifySearch("99999999999")).toEqual({ q: "99999999999" });
    expect(classifySearch("   ")).toEqual({});
  });
});

describe("visibleActions", () => {
  it("[ADM-04] shows exactly the actions the API allows, in a stable display order", () => {
    expect(visibleActions(["complete"]).map((a) => a.action)).toEqual(["complete"]);
    expect(visibleActions(["return_to_pending", "approve"]).map((a) => a.action)).toEqual(["approve", "return_to_pending"]);
    expect(visibleActions(["refund_required", "recover"]).map((a) => a.action)).toEqual(["recover", "refund_required"]);
  });
  it("[ADM-04] no allowed action means no buttons, and unknown actions are ignored", () => {
    expect(visibleActions([])).toEqual([]);
    expect(visibleActions(["fly" as never])).toEqual([]);
  });
  it("[PAY-18][PAY-11] return-to-pending and refunded need a note; others do not", () => {
    expect(actionSpecs.return_to_pending.note).toBe("required");
    expect(actionSpecs.refunded.note).toBe("required");
    expect(actionSpecs.approve.note).toBe("optional");
    expect(actionSpecs.process.note).toBe("optional");
  });
  it("[ADM-04] money and stock moving actions ask for confirmation", () => {
    for (const a of ["approve", "recover", "refund_required", "refunded", "complete"] as const) expect(actionSpecs[a].confirm, a).toBe(true);
    expect(actionSpecs.process.confirm).toBe(false);
  });
  it("[SHP-08] ship is a form with its own endpoint, not a plain post", () => {
    expect(actionSpecs.ship.kind).toBe("ship");
    expect(actionSpecs.approve.kind).toBe("post");
  });
});

describe("tabs", () => {
  it("[ADM-09] lists every order status exactly once, after All", () => {
    expect(orderTabs[0]).toBeUndefined();
    expect(new Set(orderTabs.slice(1)).size).toBe(9);
  });
  it("[PAY-13] PAYMENT_REVIEW comes first after All, as the queue does", () => {
    expect(orderTabs[1]).toBe("PAYMENT_REVIEW");
  });
});

describe("buildNoteInput", () => {
  it("[PAY-18] a required note cannot be blank", () => {
    expect(buildNoteInput("   ", true)).toEqual({ errors: { note: { code: "required" } } });
    expect(buildNoteInput("", true)).toEqual({ errors: { note: { code: "required" } } });
  });
  it("[PAY-18] a required note is trimmed and sent", () => {
    expect(buildNoteInput("  not found in the statement ", true)).toEqual({ input: { note: "not found in the statement" } });
  });
  it("[ADM-04] an optional blank note sends nothing", () => {
    expect(buildNoteInput("  ", false)).toEqual({ input: {} });
    expect(buildNoteInput("ok", false)).toEqual({ input: { note: "ok" } });
  });
  it("[ADM-04] 500 characters is the limit, counted in characters not bytes", () => {
    expect(buildNoteInput("é".repeat(500), true)).toEqual({ input: { note: "é".repeat(500) } });
    expect(buildNoteInput("x".repeat(501), true)).toEqual({ errors: { note: { code: "range", min: 1, max: 500 } } });
    expect(buildNoteInput("x".repeat(501), false)).toEqual({ errors: { note: { code: "range", min: 1, max: 500 } } });
  });
});

describe("buildShipmentInput", () => {
  const ok = { courier: " JNE ", service: "REG", tracking_number: " JP123 " };
  it("[SHP-08] trims and builds the body", () => {
    expect(buildShipmentInput(form(ok))).toEqual({ input: { courier: "JNE", service: "REG", tracking_number: "JP123" } });
  });
  it("[SHP-08] each field is required", () => {
    for (const k of Object.keys(ok)) {
      const res = buildShipmentInput(form({ ...ok, [k]: " " }));
      expect(res, k).toEqual({ errors: { [k]: { code: "required" } } });
    }
  });
  it("[SHP-08] length limits are 60, 60 and 100", () => {
    expect(buildShipmentInput(form({ ...ok, courier: "c".repeat(61) }))).toEqual({ errors: { courier: { code: "range", min: 1, max: 60 } } });
    expect(buildShipmentInput(form({ ...ok, tracking_number: "t".repeat(100) }))).toHaveProperty("input");
    expect(buildShipmentInput(form({ ...ok, tracking_number: "t".repeat(101) }))).toEqual({ errors: { tracking_number: { code: "range", min: 1, max: 100 } } });
  });
});

describe("buildAddressInput", () => {
  it("[ORD-12] the text needs 10 to 500 characters", () => {
    expect(buildAddressInput(form({ text: "Jl. Kopi No. 1" }))).toEqual({ input: { text: "Jl. Kopi No. 1" } });
    expect(buildAddressInput(form({ text: "Jl. Kopi 1" }))).toHaveProperty("input");
    expect(buildAddressInput(form({ text: "Jl. Kopi 9" + " " }))).toHaveProperty("input");
    expect(buildAddressInput(form({ text: "Jl. Kopi" }))).toEqual({ errors: { text: { code: "range", min: 10, max: 500 } } });
    expect(buildAddressInput(form({ text: "x".repeat(501) }))).toEqual({ errors: { text: { code: "range", min: 10, max: 500 } } });
    expect(buildAddressInput(form({ text: "   " }))).toEqual({ errors: { text: { code: "required" } } });
  });
});

describe("canEditAddress", () => {
  it("[ORD-12] mirrors the API: open until the order ships", () => {
    for (const s of ["AWAITING_PAYMENT", "PAYMENT_REVIEW", "PAID", "PROCESSING"] as const) expect(canEditAddress(s), s).toBe(true);
    for (const s of ["SHIPPED", "COMPLETED", "EXPIRED", "REFUND_REQUIRED", "REFUNDED"] as const) expect(canEditAddress(s), s).toBe(false);
  });
});

describe("canEditShipment", () => {
  it("[SHP-08] the tracking number is editable once shipped, while the shipment exists", () => {
    expect(canEditShipment("SHIPPED", true)).toBe(true);
    expect(canEditShipment("COMPLETED", true)).toBe(true);
  });
  it("[SHP-08] not before shipping (that is the ship action) and not without a shipment", () => {
    for (const s of ["AWAITING_PAYMENT", "PAYMENT_REVIEW", "PAID", "PROCESSING", "EXPIRED", "REFUND_REQUIRED", "REFUNDED"] as const) expect(canEditShipment(s, true), s).toBe(false);
    expect(canEditShipment("SHIPPED", false)).toBe(false);
  });
});

describe("formatAdminTime", () => {
  it("[ORD-02] shows Jakarta time, not the runner's zone", () => {
    expect(formatAdminTime("2026-12-21T17:30:00Z", "en")).toBe("22 Dec 2026, 00:30");
  });
  it("[ORD-02] is localized and tolerates a missing value", () => {
    expect(formatAdminTime("2026-12-21T17:30:00Z", "id")).toContain("Des");
    expect(formatAdminTime(null, "en")).toBe("-");
    expect(formatAdminTime("not a date", "en")).toBe("-");
  });
});

describe("displayPhone", () => {
  it("[ADM-02] the stored 62... number is shown as an international +62 number", () => {
    expect(displayPhone("6281298765432")).toBe("+6281298765432");
  });
  it("[ADM-02] a number that already has a + or does not start with 62 is left as it is", () => {
    expect(displayPhone("+6281298765432")).toBe("+6281298765432");
    expect(displayPhone("081298765432")).toBe("081298765432");
    expect(displayPhone("")).toBe("");
  });
});

describe("statusTone", () => {
  it("[PAY-13] the review state stands out; every status has a tone", () => {
    expect(statusTone("PAYMENT_REVIEW")).toBe("attention");
    for (const s of orderTabs) if (s) expect(statusTone(s), s).toMatch(/^(attention|good|bad|neutral)$/);
  });
  it("[ORD-01] refund and expiry read as problems, paid and completed as good", () => {
    expect(statusTone("REFUND_REQUIRED")).toBe("bad");
    expect(statusTone("EXPIRED")).toBe("bad");
    expect(statusTone("PAID")).toBe("good");
    expect(statusTone("COMPLETED")).toBe("good");
    expect(statusTone("AWAITING_PAYMENT")).toBe("neutral");
  });
});
