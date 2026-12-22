// Single place for the brand name; change here when the real brand is decided.
export const site = { name: "Small Roastery" };

/** Public origin used for canonical URLs, sitemap, and structured data. SITE_URL is required in production (set it at build and at run). */
export function siteUrl(): string {
  const raw = process.env.SITE_URL?.trim();
  if (!raw) {
    if (process.env.NODE_ENV === "production") throw new Error("SITE_URL is required in production, e.g. SITE_URL=https://shop.example.com");
    return "http://localhost:3100";
  }
  return raw.replace(/\/+$/, "");
}

/** Staging switch: SITE_NOINDEX=true keeps every page out of search engines (robots.txt, meta tag, header). Read at build time. */
export const indexingAllowed = (): boolean => process.env.SITE_NOINDEX !== "true";
