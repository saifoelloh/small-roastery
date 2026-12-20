export const locales = ["en", "id"] as const;
export type Locale = (typeof locales)[number];
export const defaultLocale: Locale = "en";
/** Remembers the visitor's choice for the proxy (shop) and the admin console. */
export const LANG_COOKIE = "lang";

export const hasLocale = (v: string): v is Locale => (locales as readonly string[]).includes(v);

export const intlTag: Record<Locale, string> = { en: "en-US", id: "id-ID" };
export const ogLocale: Record<Locale, string> = { en: "en_US", id: "id_ID" };

export type Plural = { one: string; other: string };

/** "/coffee" -> "/en/coffee"; the root stays "/en". */
export function localePath(lang: Locale, path: string): string {
  return path === "/" ? `/${lang}` : `/${lang}${path}`;
}

/** Same page in another language: only the first path segment changes. */
export function swapLocale(pathname: string, to: Locale): string {
  const rest = pathname.replace(/^\/[^/]*/, "").replace(/\/+$/, "");
  return `/${to}${rest}`;
}

export function fmt(template: string, vars: Record<string, string | number>): string {
  return template.replace(/\{(\w+)\}/g, (m, k: string) => (k in vars ? String(vars[k]) : m));
}

export function plural(lang: Locale, p: Plural, count: number): string {
  return fmt(lang === "en" && count !== 1 ? p.other : lang === "en" ? p.one : p.other, { count });
}
