import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { CheckoutView } from "@/components/checkout/checkout-view";
import { getDict } from "@/lib/i18n/dict";
import { hasLocale } from "@/lib/i18n";

export async function generateMetadata({ params }: PageProps<"/[lang]/checkout">): Promise<Metadata> {
  const { lang } = await params;
  if (!hasLocale(lang)) return {};
  return { title: getDict(lang).checkout.title, robots: { index: false, follow: false } };
}

// No Suspense around params: the language is known at build time, and the no-JavaScript notice must be in the first HTML.
export default async function CheckoutPage({ params }: PageProps<"/[lang]/checkout">) {
  const { lang } = await params;
  if (!hasLocale(lang)) notFound();
  const t = getDict(lang).checkout;
  return (
    // Full screen height from the start, so the footer does not move when the cart is read from the browser.
    <main className="mx-auto min-h-svh max-w-5xl px-4 py-8">
      <h1 className="mb-6 font-serif text-3xl font-bold text-bean">{t.title}</h1>
      <CheckoutView lang={lang} t={t} />
    </main>
  );
}
