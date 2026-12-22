"use client";

import { Globe } from "lucide-react";
import { type Locale, locales } from "@/lib/i18n";
import { useT } from "./i18n";

const names: Record<Locale, string> = { en: "English", id: "Bahasa Indonesia" };

/** EN | ID switch, or a single button cycling the language when the sidebar is collapsed. */
export function LangToggle({ compact = false }: { compact?: boolean }) {
  const { lang, t, setLang } = useT();
  if (compact) {
    const next = locales[(locales.indexOf(lang) + 1) % locales.length];
    return (
      <button type="button" onClick={() => setLang(next)} title={`${t.admin.sidebar.language}: ${names[lang]}`} aria-label={`${lang.toUpperCase()}, ${t.admin.sidebar.language}: ${names[lang]}. ${names[next]}`} className="flex min-h-11 w-full flex-col items-center justify-center rounded-lg text-xs font-medium uppercase text-bean hover:bg-sand/60">
        <Globe aria-hidden size={18} />
        {lang}
      </button>
    );
  }
  return (
    <div role="group" aria-label={t.admin.sidebar.language} className="flex items-center gap-1 px-3 text-sm">
      <Globe aria-hidden size={16} className="mr-1 text-muted" />
      {locales.map((l) => (
        <button key={l} type="button" lang={l} title={names[l]} aria-label={`${l.toUpperCase()}: ${names[l]}`} aria-pressed={l === lang} onClick={() => setLang(l)} className={`min-h-11 min-w-10 rounded-lg px-2 font-medium uppercase ${l === lang ? "bg-bean text-cream" : "text-muted hover:text-bean"}`}>
          {l}
        </button>
      ))}
    </div>
  );
}
