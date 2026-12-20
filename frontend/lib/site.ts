// Single place for the brand name; change here when the real brand is decided.
export const site = { name: "Small Roastery" };

/** Public origin used for canonical URLs, sitemap, and structured data. Set SITE_URL in production. */
export function siteUrl(): string {
  return (process.env.SITE_URL ?? "http://localhost:3100").replace(/\/+$/, "");
}
