import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { CartView } from "@/components/cart-view";
import { getDict } from "@/lib/i18n/dict";
import { hasLocale } from "@/lib/i18n";

export async function generateMetadata({ params }: PageProps<"/[lang]/cart">): Promise<Metadata> {
  const { lang } = await params;
  if (!hasLocale(lang)) return {};
  return { title: getDict(lang).cart.title, robots: { index: false, follow: true } };
}

async function Cart({ params }: { params: PageProps<"/[lang]/cart">["params"] }) {
  const { lang } = await params;
  if (!hasLocale(lang)) notFound();
  const t = getDict(lang);
  return (
    <>
      <h1 className="mb-6 font-serif text-3xl font-bold text-bean">{t.cart.title}</h1>
      <CartView lang={lang} t={t.cart} photoSoon={t.common.photoSoon} />
    </>
  );
}

export default function CartPage({ params }: PageProps<"/[lang]/cart">) {
  return (
    <main className="mx-auto min-h-svh max-w-5xl px-4 py-8">
      <Suspense fallback={<p className="text-muted">…</p>}>
        <Cart params={params} />
      </Suspense>
    </main>
  );
}
