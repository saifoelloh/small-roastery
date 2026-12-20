"use client";

import { createContext, useCallback, useContext, useEffect, useSyncExternalStore } from "react";
import { LANG_COOKIE, type Locale, defaultLocale, hasLocale } from "@/lib/i18n";
import { type Dict, getDict } from "@/lib/i18n/dict";

type Ctx = { lang: Locale; t: Dict; setLang: (l: Locale) => void };
const I18nContext = createContext<Ctx>({ lang: defaultLocale, t: getDict(defaultLocale), setLang: () => {} });

const listeners = new Set<() => void>();
const subscribe = (cb: () => void) => (listeners.add(cb), () => void listeners.delete(cb));
function savedLang(): Locale {
  const m = document.cookie.match(new RegExp(`(?:^|; )${LANG_COOKIE}=([^;]*)`));
  return m && hasLocale(m[1]) ? m[1] : defaultLocale;
}

/** The console is rendered in the browser, so the language is a cookie shared with the shop and switched instantly. */
export function AdminI18nProvider({ children }: { children: React.ReactNode }) {
  // The server (and the first client render) use English; the saved cookie takes over right after hydration.
  const lang = useSyncExternalStore(subscribe, savedLang, () => defaultLocale);
  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);
  const setLang = useCallback((l: Locale) => {
    document.cookie = `${LANG_COOKIE}=${l}; path=/; max-age=31536000; samesite=lax`;
    listeners.forEach((cb) => cb());
  }, []);
  return <I18nContext value={{ lang, t: getDict(lang), setLang }}>{children}</I18nContext>;
}

export const useT = () => useContext(I18nContext);
