import { announcementFor, announcementLang } from "@/lib/announcement";
import { getDict } from "@/lib/i18n/dict";
import type { Locale } from "@/lib/i18n";
import { getStore } from "./store-data";
import { HideOnCheckout } from "./hide-on-checkout";

/** The store's announcement (ADM-05) in the page's language, shown above the header on every shop page. */
export async function AnnouncementBanner({ lang }: { lang: Locale }) {
  const store = await getStore();
  const text = announcementFor(store, lang);
  if (!text) return null;
  return (
    <HideOnCheckout>
      <section aria-label={getDict(lang).footer.announcement} className="bg-bean text-cream">
        <p lang={announcementLang(store, lang)} className="mx-auto max-w-5xl whitespace-pre-line px-4 py-2 text-sm">{text}</p>
      </section>
    </HideOnCheckout>
  );
}
