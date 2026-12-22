import { afterEach, describe, expect, it, vi } from "vitest";
import { indexingAllowed, siteUrl } from "./site";

afterEach(() => vi.unstubAllEnvs());

describe("[CAT-11] siteUrl", () => {
  it("uses SITE_URL without a trailing slash", () => {
    vi.stubEnv("SITE_URL", "https://kopi.example///");
    expect(siteUrl()).toBe("https://kopi.example");
  });
  it("falls back to localhost outside production", () => {
    vi.stubEnv("NODE_ENV", "development");
    vi.stubEnv("SITE_URL", "");
    expect(siteUrl()).toBe("http://localhost:3100");
  });
  it("refuses to run in production without SITE_URL, blank or missing", () => {
    vi.stubEnv("NODE_ENV", "production");
    vi.stubEnv("SITE_URL", "");
    expect(() => siteUrl()).toThrow(/SITE_URL/);
    vi.stubEnv("SITE_URL", "   ");
    expect(() => siteUrl()).toThrow(/SITE_URL/);
  });
  it("accepts SITE_URL in production", () => {
    vi.stubEnv("NODE_ENV", "production");
    vi.stubEnv("SITE_URL", "https://kopi.example");
    expect(siteUrl()).toBe("https://kopi.example");
  });
});

describe("[CAT-11] indexingAllowed (staging switch)", () => {
  it("is on unless SITE_NOINDEX is exactly \"true\"", () => {
    vi.stubEnv("SITE_NOINDEX", "");
    expect(indexingAllowed()).toBe(true);
    vi.stubEnv("SITE_NOINDEX", "false");
    expect(indexingAllowed()).toBe(true);
    vi.stubEnv("SITE_NOINDEX", "true");
    expect(indexingAllowed()).toBe(false);
  });
});
