import type { Locale } from "./i18n";

type Texts = { announcement: string; announcement_en?: string };

/** The banner text for one language (ADM-05): /en shows announcement_en when it has text, otherwise announcement; /id shows announcement. */
export function announcementFor(store: Texts | null, lang: Locale): string {
  if (!store) return "";
  const en = store.announcement_en ?? "";
  return lang === "en" && en.trim() !== "" ? en : store.announcement;
}

/** The lang attribute for the banner text: "id" when an English page falls back to the Indonesian text. */
export function announcementLang(store: Texts | null, lang: Locale): "id" | undefined {
  return lang === "en" && !store?.announcement_en?.trim() ? "id" : undefined;
}
