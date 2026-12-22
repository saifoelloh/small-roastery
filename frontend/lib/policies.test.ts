import { describe, expect, it } from "vitest";
import { policyDraft, policyPages, publishedPolicies } from "./policies";

describe("[FE-41][NFR-06] policy pages", () => {
  it("lists returns, terms, privacy, and contact", () => {
    expect([...policyPages]).toEqual(["returns", "terms", "privacy", "contact"]);
  });
  it("every page starts as a draft, so none is published (indexed, in the sitemap) before the owner fills it in", () => {
    expect(Object.values(policyDraft).every(Boolean)).toBe(true);
    expect(publishedPolicies()).toEqual([]);
  });
  it("a page whose draft flag is off is published, the others are not", () => {
    expect(publishedPolicies({ returns: false, terms: true, privacy: true, contact: false })).toEqual(["returns", "contact"]);
  });
});
