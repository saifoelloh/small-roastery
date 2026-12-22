import type { MetadataRoute } from "next";
import { fetchAllProducts } from "@/lib/api/public";
import { defaultLocale, localePath, locales } from "@/lib/i18n";
import { publishedPolicies } from "@/lib/policies";
import { indexingAllowed, siteUrl } from "@/lib/site";

// Every page is listed once per language, each entry linking its translations (hreflang).
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  if (!indexingAllowed()) return [];
  const base = siteUrl();
  const products = await fetchAllProducts();
  const languages = (path: string) => ({
    ...Object.fromEntries(locales.map((l) => [l, base + localePath(l, path)])),
    "x-default": base + localePath(defaultLocale, path),
  });
  const entries = (path: string, changeFrequency: "daily" | "weekly", priority: number) =>
    locales.map((lang) => ({ url: base + localePath(lang, path), changeFrequency, priority, alternates: { languages: languages(path) } }));
  return [...entries("/", "weekly", 1), ...entries("/coffee", "daily", 0.9), ...products.flatMap((p) => entries(`/product/${p.slug}`, "weekly", 0.7)), ...publishedPolicies().flatMap((p) => entries(`/${p}`, "weekly", 0.3))];
}
