import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { getDict } from "@/lib/i18n/dict";
import { hasLocale } from "@/lib/i18n";

export async function generateMetadata({ params }: PageProps<"/[lang]/order/[token]">): Promise<Metadata> {
  const { lang } = await params;
  if (!hasLocale(lang)) return {};
  return { title: getDict(lang).orderPlaceholder.title, robots: { index: false, follow: false } };
}

// Placeholder until the payment and tracking page is built; it only has to exist so checkout can redirect here.
async function Order({ params }: { params: PageProps<"/[lang]/order/[token]">["params"] }) {
  const { lang } = await params;
  if (!hasLocale(lang)) notFound();
  const t = getDict(lang).orderPlaceholder;
  return (
    <>
      <h1 className="mb-4 font-serif text-3xl font-bold text-bean">{t.title}</h1>
      <p className="text-muted">{t.body}</p>
    </>
  );
}

export default function OrderPage({ params }: PageProps<"/[lang]/order/[token]">) {
  return (
    <main className="mx-auto max-w-5xl px-4 py-8">
      <Suspense fallback={<p className="text-muted">…</p>}>
        <Order params={params} />
      </Suspense>
    </main>
  );
}
