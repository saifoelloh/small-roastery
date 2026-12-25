import { describe, expect, it } from "vitest";
import { en } from "./en";
import { id } from "./id";
import { plural } from "./index";

// "No answer" is not "failed": the outcome is unknown, so the words must not claim a failure.
const FAIL = { en: /fail|wasn't placed|went wrong|couldn't (?:load|reach)/i, id: /gagal|tidak berhasil|\bsalah\b/i };
const NO_ANSWER = { en: /no answer/i, id: /belum ada jawaban/i };

const noAnswerTexts = (d: typeof en | typeof id) => ({
  "checkout.errorsNoAnswerTitle": d.checkout.errorsNoAnswerTitle,
  "checkout.orderErrors.unknown": d.checkout.orderErrors.unknown,
  "checkout.areaNoAnswer": d.checkout.areaNoAnswer,
  "checkout.shippingNoAnswer": d.checkout.shippingNoAnswer,
  "order.error.noAnswer": d.order.error.noAnswer,
  "order.claim.errors.timeout": d.order.claim.errors.timeout,
  "lookup.errors.no_answer": d.lookup.errors.no_answer,
});

describe("[NFR-10] a missing answer is worded as 'no answer yet', never as a failure", () => {
  for (const [lang, d] of [["en", en], ["id", id]] as const) {
    for (const [key, text] of Object.entries(noAnswerTexts(d))) {
      it(`${lang} ${key}`, () => {
        expect(text, "text exists").toBeTruthy();
        expect(text).toMatch(NO_ANSWER[lang]);
        expect(text).not.toMatch(FAIL[lang]);
      });
    }
  }

  it("the order text still says the order may exist and that retrying is safe", () => {
    expect(en.checkout.orderErrors.unknown).toContain("can't tell if the order was placed");
    expect(en.checkout.orderErrors.unknown).toContain("won't create a second order");
    expect(id.checkout.orderErrors.unknown).toContain("tidak bisa memastikan pesanan sudah dibuat");
  });

  it("a real refusal is still worded as one (negative control)", () => {
    expect(en.checkout.errorsOrderTitle).toMatch(FAIL.en);
    expect(en.checkout.orderErrors.store_closed).not.toMatch(NO_ANSWER.en);
  });
});

describe("[SHP-17] area search wording", () => {
  it("says how many more letters are needed, in both languages", () => {
    expect(plural("en", en.checkout.areaMore, 2)).toBe("Type 2 more letters or digits.");
    expect(plural("en", en.checkout.areaMore, 1)).toBe("Type 1 more letter or digit.");
    expect(plural("id", id.checkout.areaMore, 2)).toMatch(/2/);
    expect(plural("id", id.checkout.areaMore, 1)).toMatch(/1/);
  });

  it("an empty result suggests the district or the postal code", () => {
    expect(en.checkout.areaNone).toMatch(/district/i);
    expect(en.checkout.areaNone).toMatch(/postal code/i);
    expect(id.checkout.areaNone).toMatch(/kecamatan/i);
    expect(id.checkout.areaNone).toMatch(/kode pos/i);
  });

  it("a failed search offers a retry", () => {
    expect(en.checkout.areaRetry).toBeTruthy();
    expect(id.checkout.areaRetry).toBeTruthy();
  });
});

describe("[CHK-05] a key conflict means the first try already is an order", () => {
  it("says so and never just invites another click", () => {
    expect(en.checkout.orderErrors.idempotency_conflict).toMatch(/already became an order.*second order/i);
    expect(id.checkout.orderErrors.idempotency_conflict).toMatch(/sudah menjadi pesanan.*pesanan kedua/i);
  });
});

describe("[NFR-09] add to cart labels", () => {
  it("the button label and the close button exist in both languages", () => {
    expect(en.cart.addedBtn).toBeTruthy();
    expect(id.cart.addedBtn).toBe("Masuk keranjang");
    expect(en.cart.dismiss).toBeTruthy();
    expect(id.cart.dismiss).toBeTruthy();
    expect(en.cart.addedBtn).not.toBe(en.cart.add);
  });
});
