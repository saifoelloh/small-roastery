import { describe, expect, it } from "vitest";
import type { CartItem } from "./cart";
import {
  FAKE_CAPTCHA_TOKEN,
  areaPostal,
  buildOrderRequest,
  cleanPhone,
  describeDays,
  displayTotal,
  formatShipDate,
  localizeEtd,
  keyHolder,
  newIdempotencyKey,
  parseOrderFailure,
  preselectRate,
  rateKey,
  transferNote,
  validate,
  waitParts,
  whatsappLink,
  type PublicStore,
  type ShippingRate,
  type Values,
} from "./checkout";
import { en } from "./i18n/en";
import { id } from "./i18n/id";

const good: Values = { name: "Budi", phone: "0812 3456 7890", email: "budi@example.com", address: "Jl. Kopi No. 1, RT 2", postal: "12430", note: "" };
const item = (over: Partial<CartItem> = {}): CartItem => ({ variantId: "v-1", productSlug: "x", name: "X", weight_g: 250, unit_price_idr: 190000, qty: 2, ...over });
const rate = { courier: "JNE", service: "REG", class: "REGULAR" as const };

describe("[CHK-02] field validation mirrors the order contract", () => {
  it("accepts a complete form with an area and a chosen rate", () => {
    expect(validate(good, "AREA-1", true)).toEqual({});
  });
  it("[CHK-02] every required field is reported when empty", () => {
    const e = validate({ name: " ", phone: "", email: "", address: "", postal: "", note: "" }, null, false);
    expect(Object.keys(e).sort()).toEqual(["address", "area", "email", "name", "phone"]);
    expect(e.name?.code).toBe("required");
    expect(e.area?.code).toBe("area");
  });
  it("[CHK-13] the postal code is asked for only once an area is chosen (its field is hidden before)", () => {
    const empty = { ...good, postal: "" };
    expect(validate(empty, null, false).postal).toBeUndefined();
    expect(validate(empty, "A", true).postal?.code).toBe("required");
    expect(validate({ ...good, postal: "12a45" }, "A", true).postal?.code).toBe("postal");
    expect(validate(good, "A", true).postal).toBeUndefined();
  });
  it("[CHK-03] phone accepts 08xx, 628xx and +628xx with spaces or dashes; rejects others", () => {
    for (const p of ["081234567890", "6281234567890", "+6281234567890", "0812-3456-7890", "0812.3456.7890"]) {
      expect(validate({ ...good, phone: p }, "A", true).phone, p).toBeUndefined();
    }
    for (const p of ["0712345678", "08123", "abc", "+1 415 555 0100", "08011234567", "0812345678901234567"]) {
      expect(validate({ ...good, phone: p }, "A", true).phone?.code, p).toBe("phone");
    }
  });
  it("[CHK-03] email needs one @ and a dotted domain", () => {
    expect(validate({ ...good, email: "a@b.co" }, "A", true).email).toBeUndefined();
    for (const m of ["a@b", "a b@c.id", "@c.id", "a@@c.id", "plain"]) expect(validate({ ...good, email: m }, "A", true).email?.code, m).toBe("email");
  });
  it("[CHK-02] postal code is exactly five digits", () => {
    for (const p of ["1243", "124301", "1243a", "12 430"]) expect(validate({ ...good, postal: p }, "A", true).postal?.code, p).toBe("postal");
  });
  it("[CHK-02] address length is 10 to 500 characters, counted as characters", () => {
    expect(validate({ ...good, address: "123456789" }, "A", true).address).toEqual({ code: "length", min: 10, max: 500 });
    expect(validate({ ...good, address: "x".repeat(500) }, "A", true).address).toBeUndefined();
    expect(validate({ ...good, address: "x".repeat(501) }, "A", true).address?.code).toBe("length");
    expect(validate({ ...good, address: "😀".repeat(10) }, "A", true).address).toBeUndefined();
  });
  it("[CHK-02] the note is optional and at most 500 characters", () => {
    expect(validate({ ...good, note: "" }, "A", true).note).toBeUndefined();
    expect(validate({ ...good, note: "n".repeat(500) }, "A", true).note).toBeUndefined();
    expect(validate({ ...good, note: "n".repeat(501) }, "A", true).note?.code).toBe("length");
  });
  it("[SHP-06] an area without a chosen rate asks for a shipping option; no area asks for the area first", () => {
    expect(validate(good, "A", false).shipping?.code).toBe("shipping");
    expect(validate(good, null, false).shipping).toBeUndefined();
    expect(validate(good, null, false).area?.code).toBe("area");
  });
  it("cleanPhone only strips formatting characters", () => {
    expect(cleanPhone(" 0812 3456-7890.1 ")).toBe("081234567890" + "1");
    expect(cleanPhone("+62 812")).toBe("+62812");
  });
});

describe("[CHK-04] the order request carries no client-side pricing", () => {
  const base = { items: [item()], values: good, areaId: "AREA-1", rate, coords: { lat: -6.3, lng: 106.8 }, voucher: null, captchaToken: FAKE_CAPTCHA_TOKEN, expected: { subtotal_idr: 380000, discount_idr: 0, shipping_idr: 12000 } };
  it("sends variant ids and quantities only, with trimmed customer data", () => {
    const req = buildOrderRequest({ ...base, values: { ...good, name: "  Budi  ", email: " budi@example.com " } });
    expect(req.items).toEqual([{ variant_id: "v-1", qty: 2 }]);
    expect(req.customer).toEqual({ name: "Budi", phone: "081234567890", email: "budi@example.com" });
    expect(req.captcha_token).toBe("dev-ok");
    // `expected` is what the buyer saw, only compared by the server (CHK-15); nothing else may carry money.
    const { expected, ...rest } = req;
    expect(expected).toEqual({ subtotal_idr: 380000, discount_idr: 0, shipping_idr: 12000 });
    const json = JSON.stringify(rest);
    for (const k of ["price", "cost", "total", "discount", "unit_price"]) expect(json, k).not.toContain(k);
  });
  it("[E-10] cart prices never leave the browser, even when they are large or odd", () => {
    const req = buildOrderRequest({ ...base, items: [item({ unit_price_idr: 1 }), item({ variantId: "v-2", unit_price_idr: 999999999 })] });
    expect(JSON.stringify(req)).not.toMatch(/999999999|unit_price/);
  });
  it("[SHP-10] coordinates go along only for an INSTANT choice", () => {
    expect(buildOrderRequest(base).address).toEqual({ text: good.address, postal_code: "12430", destination_area_id: "AREA-1" });
    const instant = buildOrderRequest({ ...base, rate: { ...rate, class: "INSTANT" } });
    expect(instant.address.dest_lat).toBe(-6.3);
    expect(instant.address.dest_lng).toBe(106.8);
    expect(buildOrderRequest({ ...base, rate: { ...rate, class: "INSTANT" }, coords: null }).address.dest_lat).toBeUndefined();
  });
  it("voucher_code and note appear only when filled", () => {
    const plain = buildOrderRequest(base);
    expect(plain).not.toHaveProperty("voucher_code");
    expect(plain).not.toHaveProperty("note");
    const full = buildOrderRequest({ ...base, voucher: "HELLO10", values: { ...good, note: " leave at gate " } });
    expect(full.voucher_code).toBe("HELLO10");
    expect(full.note).toBe("leave at gate");
  });
  it("the shipping choice is courier, service and class as listed", () => {
    expect(buildOrderRequest(base).shipping).toEqual(rate);
  });
});

describe("[CHK-05] the idempotency key", () => {
  it("matches the contract pattern and is different each time", () => {
    const a = newIdempotencyKey();
    expect(a).toMatch(/^[A-Za-z0-9_-]{16,128}$/);
    expect(newIdempotencyKey()).not.toBe(a);
  });
  it("stays the same across retries until it is renewed", () => {
    const h = keyHolder();
    const first = h.current();
    expect(h.current()).toBe(first);
    expect(h.current()).toBe(first);
    const second = h.renew();
    expect(second).not.toBe(first);
    expect(h.current()).toBe(second);
  });
  it("uses the generator it is given, one call per key", () => {
    let n = 0;
    const h = keyHolder(() => `key-${++n}-padding-padding`);
    h.current();
    h.current();
    expect(n).toBe(1);
    h.renew();
    expect(n).toBe(2);
  });
});

describe("order errors are read from codes, not server text", () => {
  const codes = ["validation", "captcha_failed", "store_closed", "daily_cap_full", "out_of_stock", "idempotency_conflict", "voucher_invalid", "shipping_unavailable", "rate_limited", "unique_code_exhausted"];
  it.each(codes)("[CHK-04] %s is recognised and its message text is ignored", (code) => {
    const f = parseOrderFailure(409, { code, message: "SERVER TEXT" });
    expect(f.code).toBe(code);
    expect(JSON.stringify(f)).not.toContain("SERVER TEXT");
  });
  it("an unlisted code or a non-JSON body is unknown", () => {
    expect(parseOrderFailure(500, { code: "boom", message: "x" }).code).toBe("unknown");
    expect(parseOrderFailure(502, null).code).toBe("unknown");
    expect(parseOrderFailure(500, "html").code).toBe("unknown");
  });
  it("[CHK-06] out_of_stock keeps the shortages for the list", () => {
    const sh = [{ product_id: "p", variant_id: "v", product_name: "Kopi", weight_g: 250, requested_qty: 5, available_qty: 2 }];
    expect(parseOrderFailure(409, { code: "out_of_stock", message: "m", shortages: sh }).shortages).toEqual(sh);
    expect(parseOrderFailure(409, { code: "store_closed", message: "m" }).shortages).toEqual([]);
  });
  it("[DSC-03] voucher_invalid keeps only a known reason", () => {
    expect(parseOrderFailure(422, { code: "voucher_invalid", message: "m", voucher_reason: "min_spend" }).voucherReason).toBe("min_spend");
    expect(parseOrderFailure(422, { code: "voucher_invalid", message: "m", voucher_reason: "made_up" }).voucherReason).toBeUndefined();
  });
  it("[CHK-08] rate_limited reads the wait from the body, else from Retry-After", () => {
    expect(parseOrderFailure(429, { code: "rate_limited", message: "m", retry_after_seconds: 42 }, "3600").retryAfter).toBe(42);
    expect(parseOrderFailure(429, { code: "rate_limited", message: "m" }, "3600").retryAfter).toBe(3600);
    expect(parseOrderFailure(429, { code: "rate_limited", message: "m" }, "soon").retryAfter).toBeUndefined();
    expect(parseOrderFailure(429, { code: "rate_limited", message: "m" }).retryAfter).toBeUndefined();
  });
  it("[CHK-08] a bare 429 is rate_limited even without a code", () => {
    expect(parseOrderFailure(429, null).code).toBe("rate_limited");
    expect(parseOrderFailure(500, null).code).toBe("unknown");
  });
});

describe("display helpers", () => {
  it("[DSC-06] total is subtotal minus discount plus shipping and never negative", () => {
    expect(displayTotal(380000, 38000, 15000)).toBe(357000);
    expect(displayTotal(10000, 99999, 5000)).toBe(5000);
    expect(displayTotal(10000, 0, 0)).toBe(10000);
  });
  it("[SHP-06] WhatsApp link normalises 08xx to 62xx and refuses junk", () => {
    expect(whatsappLink("081234567890")).toBe("https://wa.me/6281234567890");
    expect(whatsappLink("+62 812-3456-7890", "hi there")).toBe("https://wa.me/6281234567890?text=hi%20there");
    expect(whatsappLink("")).toBeNull();
    expect(whatsappLink("12")).toBeNull();
  });
  it("[CHK-08] waits show seconds up to two minutes, then rounded-up minutes", () => {
    expect(waitParts(42)).toEqual({ unit: "seconds", n: 42 });
    expect(waitParts(120)).toEqual({ unit: "seconds", n: 120 });
    expect(waitParts(121)).toEqual({ unit: "minutes", n: 3 });
    expect(waitParts(3600)).toEqual({ unit: "minutes", n: 60 });
    expect(waitParts(-5)).toEqual({ unit: "seconds", n: 0 });
  });
  it("[SHP-16] the ship date keeps its calendar day in any time zone", () => {
    expect(formatShipDate("2026-12-23", "en-US")).toBe("Wednesday, Dec 23, 2026");
    expect(formatShipDate("2026-12-23", "id-ID")).toContain("23");
    expect(formatShipDate("2026-12-23", "id-ID")).toMatch(/Rabu/);
    expect(formatShipDate("not a date", "en-US")).toBe("not a date");
  });
  it("[SHP-11] ship days collapse into ranges only from three days up", () => {
    const names = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
    expect(describeDays([1, 2, 3, 4, 5, 6], names, "–")).toBe("Mon–Sat");
    expect(describeDays([1, 2], names, "–")).toBe("Mon, Tue");
    expect(describeDays([1, 3, 5], names, "–")).toBe("Mon, Wed, Fri");
    expect(describeDays([6, 7, 1, 2, 3], names, "–")).toBe("Mon–Wed, Sat, Sun");
    expect(describeDays([2, 2], names, "–")).toBe("Tue");
  });
  it("rateKey tells apart two services of one courier", () => {
    expect(rateKey({ courier: "JNE", service: "REG", class: "REGULAR" })).not.toBe(rateKey({ courier: "JNE", service: "YES", class: "REGULAR" }));
  });
});

describe("[SHP-16] delivery estimate words follow the page language", () => {
  it("[SHP-16] Indonesian pages show hari/jam/menit for the courier's English units", () => {
    expect(localizeEtd("2 - 3 days", "id")).toBe("2 - 3 hari");
    expect(localizeEtd("1 day", "id")).toBe("1 hari");
    expect(localizeEtd("1 - 3 Hours", "id")).toBe("1 - 3 jam");
    expect(localizeEtd("45 minutes", "id")).toBe("45 menit");
  });
  it("[SHP-16] English pages and already localised or empty text stay as the courier sent them", () => {
    expect(localizeEtd("2 - 3 days", "en")).toBe("2 - 3 days");
    expect(localizeEtd("2-3 hari", "id")).toBe("2-3 hari");
    expect(localizeEtd("", "id")).toBe("");
    expect(localizeEtd("Same day", "id")).toBe("Same day");
  });
  it("[SHP-16] only whole unit words are replaced", () => {
    expect(localizeEtd("3 weekdays", "id")).toBe("3 weekdays");
    expect(localizeEtd("Holidays 2 days", "id")).toBe("Holidays 2 hari");
  });
});

describe("[CHK-03] cleanPhone", () => {
  it("drops the parentheses the field lets through, as the server does", () => {
    expect(cleanPhone("(0812) 3456-7890")).toBe("081234567890");
  });
});

describe("[CHK-13] the postal code an area supplies", () => {
  it("is the area's code when it is exactly five digits, else null", () => {
    expect(areaPostal({ postal_code: "12810" })).toBe("12810");
    for (const p of [null, "", "1281", "128100", "1281a", "12 810"]) expect(areaPostal({ postal_code: p }), String(p)).toBeNull();
    expect(areaPostal(null)).toBeNull();
  });
});

describe("[CHK-12] the shipping option chosen when rates load", () => {
  const rate = (courier: string, cls: ShippingRate["class"], cost: number): ShippingRate => ({ courier, service: "S", class: cls, cost_idr: cost, etd_text: "", est_ship_date: "2026-12-24", is_fallback: false });
  const key = (courier: string, cls: ShippingRate["class"] = "REGULAR") => rateKey({ courier, service: "S", class: cls });

  it("is the cheapest regular courier, even when an instant one is cheaper and the list is unsorted", () => {
    const rates = [rate("Pricey", "REGULAR", 30000), rate("Bike", "INSTANT", 9000), rate("Cheap", "REGULAR", 12000), rate("Mid", "REGULAR", 20000)];
    expect(preselectRate(rates, null)).toBe(key("Cheap"));
  });
  it("is the cheapest overall when there is no regular courier", () => {
    const rates = [rate("Car", "INSTANT", 40000), rate("Bike", "INSTANT", 25000)];
    expect(preselectRate(rates, null)).toBe(key("Bike", "INSTANT"));
  });
  it("is the first listed when two regular couriers cost the same", () => {
    expect(preselectRate([rate("A", "REGULAR", 10000), rate("B", "REGULAR", 10000)], null)).toBe(key("A"));
  });
  it("is nothing when no rate is offered", () => {
    expect(preselectRate([], null)).toBeNull();
    expect(preselectRate([], key("Gone"))).toBeNull();
  });
  it("keeps the buyer's own choice while it is still offered, even if it is not the cheapest", () => {
    const rates = [rate("Cheap", "REGULAR", 12000), rate("Bike", "INSTANT", 25000)];
    expect(preselectRate(rates, key("Bike", "INSTANT"))).toBe(key("Bike", "INSTANT"));
  });
  it("goes back to the cheapest regular courier once the buyer's choice is no longer offered", () => {
    const rates = [rate("Cheap", "REGULAR", 12000), rate("Mid", "REGULAR", 20000)];
    expect(preselectRate(rates, key("Bike", "INSTANT"))).toBe(key("Cheap"));
  });
});

describe("[CHK-10] the payment note before ordering", () => {
  const store = { unique_code_range: { min: 101, max: 999 } } as PublicStore;
  it("says it is a manual bank transfer with a unique code (usually Rp 101-999)", () => {
    const text = transferNote(store, en.checkout, "en");
    expect(text).toContain("manual bank transfer");
    expect(text).toContain("a unique code (usually Rp 101-999) is added to the total");
    expect(text).toContain("When you place the order");
  });
  it("is Indonesian on /id", () => {
    const text = transferNote(store, id.checkout, "id");
    expect(text).toContain("transfer bank manual");
    expect(text).toContain("kode unik (biasanya Rp 101-999)");
  });
  it("shows the range with the language's thousands separator", () => {
    const wide = { unique_code_range: { min: 1001, max: 1999 } } as PublicStore;
    expect(transferNote(wide, en.checkout, "en")).toContain("Rp 1,001-1,999");
    expect(transferNote(wide, id.checkout, "id")).toContain("Rp 1.001-1.999");
  });
  it("keeps the sentence but drops the numbers when there is no store data", () => {
    for (const [t, lang, word] of [[en.checkout, "en", "unique code"], [id.checkout, "id", "kode unik"]] as const) {
      const text = transferNote(null, t, lang);
      expect(text, lang).toContain(word);
      expect(text, lang).not.toMatch(/\d|Rp|\(/);
    }
  });
});
