import { describe, expect, it } from "vitest";
import {
  TOKEN_RE,
  buildLookupBody,
  claimUi,
  classifyLookup,
  formatCountdown,
  formatMinSec,
  formatWib,
  formatWibTime,
  localInputToIso,
  maskedFallback,
  phaseOf,
  readLookup,
  remainingSeconds,
  serverSkew,
  timelineLabelKey,
  validateLookup,
  type OrderView,
} from "./order";

const claim = (over: Partial<OrderView["claim"]> = {}): OrderView["claim"] => ({ can_claim: true, can_undo: false, undo_deadline: null, claim_count: 0, next_claim_at: null, admin_note: null, extended: false, ...over });
const order = (status: OrderView["status"], c: Partial<OrderView["claim"]> = {}) => ({ status, claim: claim(c) }) as Pick<OrderView, "status" | "claim">;
const NOW = Date.parse("2026-12-22T07:00:00Z");

describe("[PAY-06] countdown is display arithmetic on a server deadline", () => {
  it("counts whole seconds down to the deadline", () => {
    expect(remainingSeconds("2026-12-22T07:00:30Z", NOW)).toBe(30);
    expect(remainingSeconds("2026-12-22T07:00:00.400Z", NOW)).toBe(1);
  });
  it("never goes negative once the deadline has passed", () => {
    expect(remainingSeconds("2026-12-22T06:59:00Z", NOW)).toBe(0);
    expect(remainingSeconds("2026-12-22T07:00:00Z", NOW)).toBe(0);
  });
  it("formats HH:MM:SS with hours beyond 24 and zero padding", () => {
    expect(formatCountdown(0)).toBe("00:00:00");
    expect(formatCountdown(59)).toBe("00:00:59");
    expect(formatCountdown(24 * 3600 + 61)).toBe("24:01:01");
    expect(formatCountdown(-5)).toBe("00:00:00");
  });
  it("[PAY-17] formats the undo window as m:ss", () => {
    expect(formatMinSec(180)).toBe("3:00");
    expect(formatMinSec(61)).toBe("1:01");
    expect(formatMinSec(-1)).toBe("0:00");
  });
  it("derives the clock offset from the response Date header; a missing or broken header means no offset", () => {
    expect(serverSkew("Tue, 22 Dec 2026 07:00:10 GMT", NOW)).toBe(10_000);
    expect(serverSkew(null, NOW)).toBe(0);
    expect(serverSkew("not a date", NOW)).toBe(0);
  });
});

describe("[ORD-11] business time is Asia/Jakarta", () => {
  it("shows the WIB date and time with the zone name, in both languages", () => {
    expect(formatWib("2026-12-22T07:05:00Z", "en")).toBe("Dec 22, 2026, 14:05 WIB");
    expect(formatWib("2026-12-22T07:05:00Z", "id")).toBe("22 Des 2026, 14:05 WIB");
  });
  it("rolls the date over at 17:00 UTC (midnight in Jakarta)", () => {
    expect(formatWib("2026-12-22T17:30:00Z", "en")).toBe("Dec 23, 2026, 00:30 WIB");
  });
  it("[PAY-14] shows the time alone with a colon", () => {
    expect(formatWibTime("2026-12-22T07:05:00Z")).toBe("14:05 WIB");
  });
  it("[PAY-13] reads the transfer time field as Jakarta time, and leaves a blank or broken value out", () => {
    expect(localInputToIso("2026-12-22T14:05")).toBe("2026-12-22T14:05:00+07:00");
    expect(localInputToIso("")).toBeUndefined();
    expect(localInputToIso("yesterday")).toBeUndefined();
  });
});

describe("[PAY-13][PAY-14][PAY-17] what the claim area offers comes from the API's claim state", () => {
  it("offers the claim when the API says so on a pending order", () => {
    expect(claimUi(order("AWAITING_PAYMENT"), NOW)).toEqual({ kind: "claim" });
  });
  it("offers it on an EXPIRED order too (PAY-13: it only alerts the admin)", () => {
    expect(claimUi(order("EXPIRED"), NOW)).toEqual({ kind: "claim" });
  });
  it("[PAY-14] after three claims it explains the limit instead of the button", () => {
    expect(claimUi(order("AWAITING_PAYMENT", { can_claim: false, claim_count: 3 }), NOW)).toEqual({ kind: "limit" });
  });
  it("[PAY-14] inside the 10 minute gap it names the time the next claim opens", () => {
    const next = "2026-12-22T07:09:00Z";
    expect(claimUi(order("AWAITING_PAYMENT", { can_claim: false, claim_count: 1, next_claim_at: next }), NOW)).toEqual({ kind: "wait", until: next });
  });
  it("[PAY-14] a gap that has already passed on this clock does not show a stale wait", () => {
    expect(claimUi(order("AWAITING_PAYMENT", { can_claim: false, claim_count: 1, next_claim_at: "2026-12-22T06:00:00Z" }), NOW)).toEqual({ kind: "none" });
  });
  it("[PAY-13] never offers a claim once the order is in review, paid or later", () => {
    for (const s of ["PAYMENT_REVIEW", "PAID", "PROCESSING", "SHIPPED", "COMPLETED", "REFUND_REQUIRED", "REFUNDED"] as const) {
      expect(claimUi(order(s, { can_claim: true }), NOW), s).toEqual({ kind: "none" });
    }
  });
});

describe("[ORD-01] which sections a status gets", () => {
  it("pending and in-review orders get payment instructions", () => {
    expect(phaseOf("AWAITING_PAYMENT")).toBe("pay");
    expect(phaseOf("PAYMENT_REVIEW")).toBe("pay");
  });
  it("EXPIRED has its own phase, with no bank accounts", () => {
    expect(phaseOf("EXPIRED")).toBe("expired");
  });
  it("every status from PAID on is tracking, including the refund states", () => {
    for (const s of ["PAID", "PROCESSING", "SHIPPED", "COMPLETED", "REFUND_REQUIRED", "REFUNDED"] as const) expect(phaseOf(s), s).toBe("track");
  });
});

describe("[ORD-02] timeline wording", () => {
  it("the first log entry reads as the order being placed, not as a status change", () => {
    expect(timelineLabelKey({ from_status: null, to_status: "AWAITING_PAYMENT" })).toBe("created");
  });
  it("a return to AWAITING_PAYMENT later in the log keeps its own wording", () => {
    expect(timelineLabelKey({ from_status: "PAYMENT_REVIEW", to_status: "AWAITING_PAYMENT" })).toBe("AWAITING_PAYMENT");
  });
  it("other entries are named by the status they reached", () => {
    expect(timelineLabelKey({ from_status: "PAID", to_status: "PROCESSING" })).toBe("PROCESSING");
  });
});

describe("[ORD-05] masked buyer fields are shown as the API sent them", () => {
  it("returns the API value untouched", () => {
    expect(maskedFallback("•••• 7890")).toBe("•••• 7890");
  });
  it("shows a dash for an empty value rather than inventing one", () => {
    expect(maskedFallback("")).toBe("—");
  });
});

describe("[ORD-06] tracking token shape", () => {
  it("accepts the 43-character URL-safe form and rejects short or odd tokens", () => {
    expect(TOKEN_RE.test("a".repeat(43))).toBe(true);
    expect(TOKEN_RE.test("A-_9".repeat(11))).toBe(true);
    expect(TOKEN_RE.test("short")).toBe(false);
    expect(TOKEN_RE.test(`${"a".repeat(40)}!!!`)).toBe(false);
    expect(TOKEN_RE.test("a".repeat(129))).toBe(false);
  });
});

const form = (o: Record<string, string>) => {
  const f = new FormData();
  for (const [k, v] of Object.entries(o)) f.set(k, v);
  return f;
};

describe("[ORD-10] lookup form", () => {
  it("reads the number and only the field of the chosen method", () => {
    const v = readLookup(form({ order_number: " rst-261222-abcd ", method: "email", email: " a@b.co ", phone_last4: "1234" }));
    expect(v).toEqual({ orderNumber: "RST-261222-ABCD", method: "email", email: "a@b.co", phoneLast4: "1234" });
    expect(buildLookupBody(v)).toEqual({ order_number: "RST-261222-ABCD", email: "a@b.co" });
  });
  it("sends exactly one of email or phone_last4 (the API refuses both and neither)", () => {
    const v = readLookup(form({ order_number: "RST-261222-ABCD", method: "phone", email: "a@b.co", phone_last4: "7890" }));
    expect(buildLookupBody(v)).toEqual({ order_number: "RST-261222-ABCD", phone_last4: "7890" });
  });
  it("an unknown method falls back to email", () => {
    expect(readLookup(form({ method: "fax" })).method).toBe("email");
  });
  it("accepts well-formed input", () => {
    expect(validateLookup(readLookup(form({ order_number: "RST-261222-ABCD", method: "email", email: "a@b.co" })))).toEqual({});
    expect(validateLookup(readLookup(form({ order_number: "RST-261222-ABCD", method: "phone", phone_last4: "0042" })))).toEqual({});
  });
  it("reports an empty number and a badly shaped one without saying whether any order exists", () => {
    expect(validateLookup(readLookup(form({ order_number: "", method: "email", email: "a@b.co" }))).order).toBe("required");
    expect(validateLookup(readLookup(form({ order_number: "12", method: "email", email: "a@b.co" }))).order).toBe("format");
    expect(validateLookup(readLookup(form({ order_number: "RST-261222-ABCD", method: "email", email: "a@b.co" }))).order).toBeUndefined();
  });
  it("checks only the field of the chosen method", () => {
    expect(validateLookup(readLookup(form({ order_number: "RST-261222-ABCD", method: "email", email: "", phone_last4: "1234" }))).email).toBe("required");
    expect(validateLookup(readLookup(form({ order_number: "RST-261222-ABCD", method: "email", email: "nope" }))).email).toBe("format");
    expect(validateLookup(readLookup(form({ order_number: "RST-261222-ABCD", method: "phone", phone_last4: "12" }))).phone).toBe("format");
    expect(validateLookup(readLookup(form({ order_number: "RST-261222-ABCD", method: "phone", phone_last4: "12a4" }))).phone).toBe("format");
    expect(validateLookup(readLookup(form({ order_number: "RST-261222-ABCD", method: "phone", phone_last4: "" }))).phone).toBe("required");
    expect(validateLookup(readLookup(form({ order_number: "RST-261222-ABCD", method: "phone", phone_last4: "1234", email: "bad" }))).email).toBeUndefined();
  });
  it("[E-11] a wrong number and a wrong email/phone are the same outcome; a rate limit is different", () => {
    expect(classifyLookup(404)).toBe("not_found");
    expect(classifyLookup(400)).toBe("not_found");
    expect(classifyLookup(429)).toBe("rate_limited");
    expect(classifyLookup(500)).toBe("unavailable");
    expect(classifyLookup(200)).toBe("ok");
  });
});
