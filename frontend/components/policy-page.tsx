import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { whatsappLink } from "@/lib/checkout";
import { getDict } from "@/lib/i18n/dict";
import { hasLocale, type Locale, localePath } from "@/lib/i18n";
import { type PolicyPage, policyDraft } from "@/lib/policies";
import { alternatesFor, openGraphFor } from "@/lib/seo";
import { site } from "@/lib/site";
import { getStore } from "./store-data";

export async function policyMetadata(params: Promise<{ lang: string }>, page: PolicyPage): Promise<Metadata> {
  const { lang } = await params;
  if (!hasLocale(lang)) return {};
  const title = getDict(lang).policy.pages[page].title;
  return {
    title,
    alternates: alternatesFor(`/${page}`, lang),
    openGraph: openGraphFor({ title: `${title} | ${site.name}`, description: getDict(lang).site.description, path: `/${page}`, lang }),
    robots: policyDraft[page] ? { index: false, follow: true } : undefined,
  };
}

async function WhatsApp({ lang }: { lang: Locale }) {
  const t = getDict(lang).policy;
  const store = await getStore();
  const href = store ? whatsappLink(store.whatsapp_number) : null;
  return (
    <section aria-labelledby="wa" className="mt-10 border-t border-sand pt-6">
      <h2 id="wa" className="text-xs font-medium uppercase tracking-widest text-bean">{t.whatsapp}</h2>
      {href && store ? (
        <>
          <p className="mt-2 text-muted">{t.whatsappHint}</p>
          <a href={href} className="mt-1 inline-flex min-h-11 items-center font-mono tabular-nums text-clay-dark underline underline-offset-2">{store.whatsapp_number}</a>
        </>
      ) : (
        <p className="mt-2 text-muted">{t.noNumber}</p>
      )}
    </section>
  );
}

export async function PolicyPageView({ params, page }: { params: Promise<{ lang: string }>; page: PolicyPage }) {
  const { lang } = await params;
  if (!hasLocale(lang)) notFound();
  const t = getDict(lang).policy;
  const text = t.pages[page];
  const draft = policyDraft[page];
  return (
    <main className="mx-auto max-w-5xl px-4 py-10">
      <div className="max-w-prose">
        {draft && <p className="mb-3 inline-block border border-clay-dark px-2 py-0.5 text-xs font-medium uppercase tracking-widest text-clay-dark">{t.draft}</p>}
        <h1 className="font-serif text-3xl font-bold text-bean">{text.title}</h1>
        {draft ? (
          <>
            <p role="note" className="mt-4 text-bean">{t.draftNotice}</p>
            <p className="mt-6 text-muted">{t.coversLead}</p>
            <ul className="mt-2 list-disc space-y-1 pl-5 text-bean">
              {text.topics.map((topic) => (
                <li key={topic}>{topic}</li>
              ))}
            </ul>
          </>
        ) : (
          text.sections.map((s) => (
            <section key={s.heading} className="mt-8 border-t border-sand pt-6">
              <h2 className="font-serif text-xl text-bean">{s.heading}</h2>
              {s.paragraphs.map((p) => (
                <p key={p} className="mt-3 text-bean/80">{p}</p>
              ))}
            </section>
          ))
        )}
        {page === "contact" ? (
          <Suspense fallback={null}>
            <WhatsApp lang={lang} />
          </Suspense>
        ) : (
          <p className="mt-10 border-t border-sand pt-6 text-muted">
            {t.needHelp}{" "}
            <Link href={localePath(lang, "/contact")} className="inline-flex min-h-11 items-center text-clay-dark underline underline-offset-2">{t.pages.contact.title}</Link>
          </p>
        )}
      </div>
    </main>
  );
}
