import type { Locale } from "./i18n";

type Texts = { announcement: string; announcement_en?: string };

/** The banner text for one language (ADM-05): /en shows announcement_en when it has text, otherwise announcement; /id shows announcement. */
export function announcementFor(store: Texts | null, lang: Locale): string {
  if (!store) return "";
  const en = store.announcement_en ?? "";
  return lang === "en" && en.trim() !== "" ? en : store.announcement;
}
