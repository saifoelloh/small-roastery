import { Search } from "lucide-react";
import Link from "next/link";
import { Suspense } from "react";
import { policyPages } from "@/lib/policies";
import { promiseText } from "@/lib/checkout";
import { CartLink } from "./cart-link";
import { getDict } from "@/lib/i18n/dict";
import { fmt, type Locale, localePath } from "@/lib/i18n";
import { site } from "@/lib/site";
import { HeaderSearch } from "./header-search";
import { getStore } from "./store-data";
import { LanguageSwitcher } from "./language-switcher";
import { NavLink } from "./nav-link";

const link = "inline-flex min-h-11 items-center hover:text-bean";
const navLink = `${link} min-w-11 justify-center`;

export function SiteHeader({ lang }: { lang: Locale }) {
  const t = getDict(lang);
  return (
    <header className="sticky top-0 z-10 border-b border-sand bg-cream/95 backdrop-blur">
      <div className="mx-auto flex max-w-5xl flex-wrap items-center gap-x-2 px-4 py-1">
        <Link href={localePath(lang, "/")} className="inline-flex min-h-11 items-center font-serif text-lg font-semibold tracking-tight text-bean sm:text-2xl">
          {site.name}
        </Link>
        <nav aria-label={t.nav.main} className="order-last flex w-full flex-wrap items-center gap-x-6 border-t border-sand text-sm text-muted sm:order-none sm:ml-8 sm:w-auto sm:border-0">
          <Suspense fallback={<Link href={localePath(lang, "/coffee")} className={navLink}>{t.nav.coffee}</Link>}>
            <NavLink href={localePath(lang, "/coffee")} className={navLink}>{t.nav.coffee}</NavLink>
          </Suspense>
          <Link href={`${localePath(lang, "/")}#how-to-order`} className={navLink}>{t.nav.howToOrder}</Link>
          <Link href={`${localePath(lang, "/")}#faq`} className={navLink}>{t.nav.faq}</Link>
        </nav>
        <div className="ml-auto flex flex-wrap items-center justify-end gap-2 sm:gap-4">
          <Suspense fallback={<span className="hidden h-11 w-44 md:block" aria-hidden />}>
            <HeaderSearch action={localePath(lang, "/coffee")} label={t.nav.search} placeholder={t.nav.searchPlaceholder} />
          </Suspense>
          <Link href={localePath(lang, "/coffee")} aria-label={t.nav.search} className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg text-muted hover:text-bean max-[359px]:hidden md:hidden">
            <Search aria-hidden size={20} />
          </Link>
          <Suspense fallback={<span className="inline-flex h-12 w-[6.25rem]" aria-hidden />}>
            <LanguageSwitcher lang={lang} label={t.common.language} />
          </Suspense>
          <CartLink href={localePath(lang, "/cart")} label={t.cart.linkLabel} lang={lang} />
        </div>
      </div>
    </header>
  );
}

export function SiteFooter({ lang }: { lang: Locale }) {
  const t = getDict(lang);
  const heading = "mb-1 text-xs font-medium uppercase tracking-widest text-bean";
  return (
    <footer className="mt-16 border-t border-sand">
      <div className="mx-auto grid max-w-5xl grid-cols-2 gap-x-6 gap-y-8 px-4 pb-8 pt-10 text-sm text-muted sm:grid-cols-4">
        <div className="col-span-2 space-y-1 sm:col-span-1">
          <p className="font-serif text-xl font-semibold text-bean">{site.name}</p>
          <p className="max-w-prose">{t.site.description}</p>
        </div>
        <nav aria-label={t.footer.explore}>
          <p className={heading}>{t.footer.explore}</p>
          <ul>
            <li><Link href={localePath(lang, "/coffee")} className={link}>{t.footer.allCoffee}</Link></li>
            <li><Link href={`${localePath(lang, "/coffee")}?type=FILTER`} className={link}>{t.footer.filterCoffee}</Link></li>
            <li><Link href={`${localePath(lang, "/coffee")}?type=ESPRESSO`} className={link}>{t.footer.espressoCoffee}</Link></li>
          </ul>
        </nav>
        <nav aria-label={t.footer.help}>
          <p className={heading}>{t.footer.help}</p>
          <ul>
            <li><Link href={`${localePath(lang, "/")}#how-to-order`} className={link}>{t.footer.howToOrder}</Link></li>
            <li><Link href={`${localePath(lang, "/")}#faq`} className={link}>{t.footer.faq}</Link></li>
            <li><Link href={localePath(lang, "/cek-pesanan")} className={link}>{t.footer.checkOrder}</Link></li>
          </ul>
        </nav>
        <nav aria-label={t.footer.policies}>
          <p className={heading}>{t.footer.policies}</p>
          <ul>
            {policyPages.map((p) => (
              <li key={p}><Link href={localePath(lang, `/${p}`)} className={link}>{t.policy.pages[p].title}</Link></li>
            ))}
          </ul>
        </nav>
      </div>
      <Suspense fallback={null}>
        <FooterShipping lang={lang} />
      </Suspense>
      <div className="mx-auto max-w-5xl border-t border-sand px-4 py-5 text-xs text-muted">
        <p>&copy; {site.name}</p>
      </div>
    </footer>
  );
}

/** Delivery promise (SHP-11) and permit number (NFR-08) from the public store settings; nothing is shown when the API is down. */
async function FooterShipping({ lang }: { lang: Locale }) {
  const store = await getStore();
  if (!store) return null;
  const t = getDict(lang);
  return (
    <div className="mx-auto max-w-5xl space-y-1 border-t border-sand px-4 py-5 text-sm text-muted">
      <p className="mb-1 text-xs font-medium uppercase tracking-widest text-bean">{t.footer.shipping}</p>
      <p className="max-w-prose">{promiseText("INSTANT", store, t.checkout)}</p>
      <p className="max-w-prose">{promiseText("REGULAR", store, t.checkout)}</p>
      {store.pirt_number && <p className="pt-2 font-mono text-xs">{fmt(t.footer.pirt, { number: store.pirt_number })}</p>}
    </div>
  );
}
