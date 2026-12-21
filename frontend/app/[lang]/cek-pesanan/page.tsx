import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getDict } from "@/lib/i18n/dict";
import { hasLocale } from "@/lib/i18n";
import { LookupForm } from "./lookup-form";

export async function generateMetadata({ params }: PageProps<"/[lang]/cek-pesanan">): Promise<Metadata> {
  const { lang } = await params;
  if (!hasLocale(lang)) return {};
  return { title: getDict(lang).lookup.title, robots: { index: false, follow: false } };
}

export default async function LookupPage({ params }: PageProps<"/[lang]/cek-pesanan">) {
  const { lang } = await params;
  if (!hasLocale(lang)) notFound();
  const t = getDict(lang).lookup;
  return (
    <main className="mx-auto max-w-5xl px-4 py-8">
      <h1 className="font-serif text-3xl font-bold text-bean">{t.title}</h1>
      <p className="mt-3 max-w-prose text-muted">{t.lead}</p>
      <LookupForm lang={lang} t={t} />
    </main>
  );
}
