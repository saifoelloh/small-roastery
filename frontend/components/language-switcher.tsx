"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { LANG_COOKIE, type Locale, locales, swapLocale } from "@/lib/i18n";

const names: Record<Locale, string> = { en: "English", id: "Bahasa Indonesia" };

/** Same page in the other language; remembers the choice for the next visit. */
export function LanguageSwitcher({ lang, label }: { lang: Locale; label: string }) {
  const pathname = usePathname();
  const router = useRouter();
  return (
    <div role="group" aria-label={label} className="flex items-center rounded-full border border-sand bg-white p-0.5 text-sm">
      {locales.map((l) => (
        <Link
          key={l}
          href={swapLocale(pathname, l)}
          hrefLang={l}
          lang={l}
          title={names[l]}
          aria-label={`${l.toUpperCase()}, ${names[l]}`}
          aria-current={l === lang ? "true" : undefined}
          onClick={(e) => {
            document.cookie = `${LANG_COOKIE}=${l}; path=/; max-age=31536000; samesite=lax`;
            if (l === lang) return;
            e.preventDefault();
            router.push(swapLocale(pathname, l) + window.location.search + window.location.hash);
          }}
          className={`inline-flex min-h-11 min-w-11 items-center justify-center rounded-full px-2 font-medium uppercase ${l === lang ? "bg-sand text-bean" : "text-muted hover:text-bean"}`}
        >
          {l}
        </Link>
      ))}
    </div>
  );
}
