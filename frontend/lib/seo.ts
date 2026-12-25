import type { PublicProduct } from "./api/public";
import { getDict } from "./i18n/dict";
import { locales, defaultLocale, localePath, ogLocale, type Locale } from "./i18n";
import { site } from "./site";

const abs = (base: string, path: string) => (/^https?:\/\//.test(path) ? path : base + path);

/** Serialises JSON-LD for a <script> tag; "<" is escaped so content can never close the tag. */
export function jsonLdString(data: unknown): string {
  return JSON.stringify(data).replace(/</g, "\\u003c");
}

/** A size the stock cannot fill is not advertised, even when a smaller size of the same coffee is. */
function availability(p: PublicProduct, v: PublicProduct["variants"][number]): string {
  if (p.available && v.in_stock !== false) return "https://schema.org/InStock";
  return p.is_archived ? "https://schema.org/Discontinued" : "https://schema.org/OutOfStock";
}

/** Plain text of the description (CAT-12) for meta, OG, and JSON-LD; with `max` it is cut at a word boundary. Falls back to the facts, then to the site description. */
export function productDescription(p: PublicProduct, lang: Locale, max?: number): string {
  const text = p.description_text?.trim() || [p.origin, p.process, p.tasting_notes].filter(Boolean).join(" · ") || getDict(lang).site.description;
  if (!max || text.length <= max) return text;
  const cut = text.slice(0, max + 1);
  const space = cut.lastIndexOf(" ");
  return `${(space > 0 ? cut.slice(0, space) : text.slice(0, max)).replace(/[\s,.;:–-]+$/, "")}…`;
}

/** Product page markup: one ProductGroup with a priced variant per active size (Google merchant listings). */
export function productJsonLd(p: PublicProduct, base: string, lang: Locale): object {
  const url = `${base}/${lang}/product/${p.slug}`;
  const images = (p.image_paths ?? []).map((i) => abs(base, i));
  const props = [
    ["Origin", p.origin],
    ["Process", p.process],
    ["Tasting notes", p.tasting_notes],
  ]
    .filter(([, v]) => v)
    .map(([name, value]) => ({ "@type": "PropertyValue", name, value }));
  const description = productDescription(p, lang);
  const variants = p.variants
    .filter((v) => v.is_active)
    .map((v) => ({
      "@type": "Product",
      name: `${p.name} ${v.weight_g} g`,
      sku: v.sku,
      ...(images.length ? { image: images } : {}),
      size: `${v.weight_g} g`,
      weight: { "@type": "QuantitativeValue", value: v.weight_g, unitCode: "GRM" },
      offers: {
        "@type": "Offer",
        url,
        price: String(v.price_idr),
        priceCurrency: "IDR",
        availability: availability(p, v),
        itemCondition: "https://schema.org/NewCondition",
      },
    }));
  return {
    "@context": "https://schema.org",
    "@type": "ProductGroup",
    inLanguage: lang,
    name: p.name,
    description,
    url,
    productGroupID: p.slug,
    category: "Coffee",
    brand: { "@type": "Brand", name: site.name },
    ...(images.length ? { image: images } : {}),
    ...(props.length ? { additionalProperty: props } : {}),
    variesBy: "https://schema.org/size",
    hasVariant: variants,
  };
}

export function websiteJsonLd(base: string, lang: Locale): object {
  return {
    "@context": "https://schema.org",
    "@type": "WebSite",
    inLanguage: lang,
    name: site.name,
    url: `${base}/${lang}`,
    potentialAction: {
      "@type": "SearchAction",
      target: { "@type": "EntryPoint", urlTemplate: `${base}/${lang}/coffee?q={search_term_string}` },
      "query-input": "required name=search_term_string",
    },
  };
}

export function organizationJsonLd(base: string, lang: Locale): object {
  return { "@context": "https://schema.org", "@type": "Organization", name: site.name, url: `${base}/${lang}`, description: getDict(lang).site.description };
}

export function breadcrumbJsonLd(base: string, items: { name: string; path: string }[]): object {
  return {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: items.map((it, i) => ({ "@type": "ListItem", position: i + 1, name: it.name, item: base + it.path })),
  };
}

export const OG_SIZE = { width: 1200, height: 630 };

/** Page-level openGraph replaces the layout's whole object, so site name, locale, url, and the fallback image (/{lang}/og) are repeated here. */
export function openGraphFor(o: { title: string; description: string; path: string; lang: Locale; image?: string }) {
  const images = o.image ? [o.image] : [{ url: localePath(o.lang, "/og"), ...OG_SIZE, alt: site.name }];
  return { title: o.title, description: o.description, url: localePath(o.lang, o.path), type: "website" as const, siteName: site.name, locale: ogLocale[o.lang], images };
}

/** Canonical URL for this language plus hreflang links to every translation (English is x-default). */
export function alternatesFor(path: string, lang: Locale) {
  return {
    canonical: localePath(lang, path),
    languages: { ...Object.fromEntries(locales.map((l) => [l, localePath(l, path)])), "x-default": localePath(defaultLocale, path) },
  };
}
