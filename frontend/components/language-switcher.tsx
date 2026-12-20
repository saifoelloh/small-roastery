"use client";

import { Globe } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { LANG_COOKIE, type Locale, locales, swapLocale } from "@/lib/i18n";

const names: Record<Locale, string> = { en: "English", id: "Bahasa Indonesia" };

/** Same page in the other language; remembers the choice for the next visit. */
export function LanguageSwitcher({ lang, label }: { lang: Locale; label: string }) {
  const pathname = usePathname();
  const router = useRouter();
  return (
    <div role="group" aria-label={label} className="flex items-center gap-1 text-sm">
      <Globe aria-hidden size={16} className="hidden text-muted sm:block" />
      {locales.map((l) => (
        <Link
          key={l}
          href={swapLocale(pathname, l)}
          hrefLang={l}
          lang={l}
          title={names[l]}
          aria-label={names[l]}
          aria-current={l === lang ? "true" : undefined}
          onClick={(e) => {
            document.cookie = `${LANG_COOKIE}=${l}; path=/; max-age=31536000; samesite=lax`;
            if (l === lang) return;
            e.preventDefault();
            router.push(swapLocale(pathname, l) + window.location.search + window.location.hash);
          }}
          className={`inline-flex min-h-11 min-w-10 items-center justify-center rounded-lg px-1 font-medium uppercase ${l === lang ? "bg-bean text-cream" : "text-muted hover:text-bean"}`}
        >
          {l}
        </Link>
      ))}
    </div>
  );
}
