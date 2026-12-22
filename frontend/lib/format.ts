import type { components } from "./api/schema";
import { getDict } from "./i18n/dict";
import { fmt, intlTag, type Locale } from "./i18n";

type Variant = components["schemas"]["Variant"];

export function formatRupiah(amount: number, lang: Locale = "en"): string {
  return "Rp " + new Intl.NumberFormat(intlTag[lang]).format(amount);
}

export const formatNumber = (n: number, lang: Locale = "en"): string => new Intl.NumberFormat(intlTag[lang]).format(n);

/** Every admin weight: whole grams with the language's thousands separator, 60000 -> "60,000 g". */
export const formatGrams = (g: number, lang: Locale = "en"): string => `${formatNumber(g, lang)} g`;

/** Grams as kilograms, up to 3 decimals: 60000 -> "60 kg". */
export const formatKg = (g: number, lang: Locale = "en"): string => `${formatNumber(g / 1000, lang)} kg`;

/** Lowest price among active variants, or null when none is sellable. */
export function startingPrice(variants: Variant[]): number | null {
  const prices = variants.filter((v) => v.is_active).map((v) => v.price_idr);
  return prices.length ? Math.min(...prices) : null;
}

export function roastedLabel(daysAgo: number | null | undefined, lang: Locale): string | null {
  if (daysAgo == null) return null;
  const t = getDict(lang).labels.roasted;
  if (daysAgo === 0) return t.today;
  if (daysAgo === 1) return t.yesterday;
  return fmt(t.daysAgo, { n: daysAgo });
}

/** Lower-case hyphenated slug matching the API pattern; empty when nothing usable remains. */
export function slugify(name: string): string {
  return name
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
}
