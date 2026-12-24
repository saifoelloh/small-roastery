"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect } from "react";
import { defaultLocale, hasLocale, localePath, type Locale } from "@/lib/i18n";
import type { Dict } from "@/lib/i18n/dict";
import { site } from "@/lib/site";

const link = "inline-flex min-h-11 items-center font-medium text-clay-dark underline";

/** not-found.tsx gets no props, so the language comes from the URL; the server file passes both texts. */
export function NotFoundView({ text }: { text: Record<Locale, Dict["notFound"]> }) {
  const { lang } = useParams<{ lang: string }>();
  const l = hasLocale(lang) ? lang : defaultLocale;
  const t = text[l];
  // The static metadata cannot know the language; set the tab title once the URL is known.
  useEffect(() => {
    document.title = `${t.title} | ${site.name}`;
  }, [t.title]);
  return (
    <main className="mx-auto min-h-[24rem] max-w-5xl px-4 py-16">
      <h1 className="font-serif text-3xl font-bold text-bean">{t.title}</h1>
      <p className="mt-3 max-w-prose text-bean">{t.body}</p>
      <p className="mt-6 flex flex-wrap gap-x-6">
        <Link href={localePath(l, "/")} className={link}>{t.home}</Link>
        <Link href={localePath(l, "/coffee")} className={link}>{t.shop}</Link>
      </p>
    </main>
  );
}
