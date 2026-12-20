import { Search } from "lucide-react";
import Link from "next/link";
import { Suspense } from "react";
import { getDict } from "@/lib/i18n/dict";
import { type Locale, localePath } from "@/lib/i18n";
import { site } from "@/lib/site";
import { LanguageSwitcher } from "./language-switcher";

const base = "min-h-11 items-center hover:text-bean";
const link = `inline-flex ${base}`;
// "hidden" must not share an element with another display utility, or whichever comes last in the stylesheet wins.
const desktopLink = `hidden sm:inline-flex ${base}`;

export function SiteHeader({ lang }: { lang: Locale }) {
  const t = getDict(lang);
  return (
    <header className="sticky top-0 z-10 border-b border-sand bg-cream/95 backdrop-blur">
      <div className="mx-auto flex max-w-5xl items-center justify-between gap-2 px-4 py-1">
        <Link href={localePath(lang, "/")} className="inline-flex min-h-11 items-center font-serif text-lg font-bold tracking-tight text-bean sm:text-xl">
          {site.name}
        </Link>
        <div className="flex items-center gap-1 sm:gap-4">
          <nav aria-label={t.nav.main} className="flex items-center gap-3 text-sm text-muted sm:gap-5">
            <Link href={localePath(lang, "/coffee")} className={desktopLink}>{t.nav.coffee}</Link>
            <Link href={`${localePath(lang, "/")}#how-to-order`} className={desktopLink}>{t.nav.howToOrder}</Link>
            <Link href={`${localePath(lang, "/")}#faq`} className={desktopLink}>{t.nav.faq}</Link>
          </nav>
          <form action={localePath(lang, "/coffee")} method="get" role="search" className="relative hidden md:block">
            <Search aria-hidden size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
            <input name="q" type="search" aria-label={t.nav.search} placeholder={t.nav.searchPlaceholder} maxLength={100} className="h-11 w-44 rounded-lg border border-sand bg-white pl-9 pr-3 text-sm focus:w-56" />
          </form>
          <Link href={localePath(lang, "/coffee")} aria-label={t.nav.search} className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg text-muted hover:text-bean md:hidden">
            <Search aria-hidden size={20} />
          </Link>
          <Suspense fallback={<span className="inline-flex h-11 w-[5.5rem]" aria-hidden />}>
            <LanguageSwitcher lang={lang} label={t.common.language} />
          </Suspense>
        </div>
      </div>
    </header>
  );
}

export function SiteFooter({ lang }: { lang: Locale }) {
  const t = getDict(lang);
  return (
    <footer className="mt-16 border-t border-sand">
      <div className="mx-auto grid max-w-5xl gap-6 px-4 py-10 text-sm text-muted sm:grid-cols-3">
        <div className="space-y-1">
          <p className="font-serif text-lg text-bean">{site.name}</p>
          <p>{t.site.description}</p>
        </div>
        <nav aria-label={t.footer.explore} className="space-y-1">
          <p className="font-medium text-bean">{t.footer.explore}</p>
          <Link href={localePath(lang, "/coffee")} className={link}>{t.footer.allCoffee}</Link><br />
          <Link href={`${localePath(lang, "/coffee")}?type=FILTER`} className={link}>{t.footer.filterCoffee}</Link><br />
          <Link href={`${localePath(lang, "/coffee")}?type=ESPRESSO`} className={link}>{t.footer.espressoCoffee}</Link>
        </nav>
        <nav aria-label={t.footer.help} className="space-y-1">
          <p className="font-medium text-bean">{t.footer.help}</p>
          <Link href={`${localePath(lang, "/")}#how-to-order`} className={link}>{t.footer.howToOrder}</Link><br />
          <Link href={`${localePath(lang, "/")}#faq`} className={link}>{t.footer.faq}</Link>
        </nav>
      </div>
    </footer>
  );
}
