import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { OrderPage } from "@/components/order/order-page";
import { getDict } from "@/lib/i18n/dict";
import { hasLocale } from "@/lib/i18n";

export async function generateMetadata({ params }: PageProps<"/[lang]/order/[token]">): Promise<Metadata> {
  const { lang } = await params;
  if (!hasLocale(lang)) return {};
  return { title: getDict(lang).order.title, robots: { index: false, follow: false } };
}

async function Order({ params }: { params: PageProps<"/[lang]/order/[token]">["params"] }) {
  const { lang, token } = await params;
  if (!hasLocale(lang)) notFound();
  return <OrderPage lang={lang} token={token} t={getDict(lang).order} />;
}

// The token is read at request time, so the page content streams in behind this boundary. The fallback is the only HTML
// a visitor without JavaScript keeps, and it cannot know the language, so its notice is in both.
export default function OrderRoute({ params }: PageProps<"/[lang]/order/[token]">) {
  return (
    <main className="mx-auto min-h-[32rem] max-w-5xl px-4 py-8">
      <Suspense
        fallback={
          <>
            <div aria-hidden className="h-9 w-48 rounded bg-surface" />
            <noscript>
              <p className="text-bean">{getDict("en").order.noscript} / {getDict("id").order.noscript}</p>
            </noscript>
          </>
        }
      >
        <Order params={params} />
      </Suspense>
    </main>
  );
}
