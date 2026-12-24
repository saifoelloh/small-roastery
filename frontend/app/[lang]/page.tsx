import { ArrowRight, ChevronDown } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { ProductCard } from "@/components/product-card";
import { ProductImage } from "@/components/product-image";
import { searchProducts } from "@/lib/api/public";
import { getDict } from "@/lib/i18n/dict";
import { fmt, hasLocale, type Locale, localePath, plural } from "@/lib/i18n";
import { alternatesFor, jsonLdString, openGraphFor, organizationJsonLd, websiteJsonLd } from "@/lib/seo";
import { site, siteUrl } from "@/lib/site";

export async function generateMetadata({ params }: PageProps<"/[lang]">): Promise<Metadata> {
  const { lang } = await params;
  if (!hasLocale(lang)) return {};
  const t = getDict(lang);
  const title = `${site.name} | ${t.home.title}`;
  return { title: { absolute: title }, description: t.site.description, alternates: alternatesFor("/", lang), openGraph: openGraphFor({ title, description: t.site.description, path: "/", lang }) };
}

const h2 = "font-serif text-3xl font-medium tracking-tight text-bean md:text-4xl";

/** Full-width band with an optional hairline on top; content stays in the shared max-w-5xl column. */
function Band({ id, labelledBy, divider = true, className = "py-14 md:py-20", children }: { id?: string; labelledBy: string; divider?: boolean; className?: string; children: React.ReactNode }) {
  return (
    <section id={id} aria-labelledby={labelledBy} className={`${id ? "scroll-mt-28 sm:scroll-mt-20 " : ""}${divider ? "border-t border-sand" : ""}`}>
      <div className={`mx-auto max-w-5xl px-4 ${className}`}>{children}</div>
    </section>
  );
}

async function Featured({ lang }: { lang: Locale }) {
  const t = getDict(lang);
  // The first product is the hero; show the next four so no photo repeats.
  const res = await searchProducts({ sort: "recommended", page: 1 }, 5);
  const items = res.items.slice(1);
  if (items.length === 0) return <p className="text-muted">{t.home.noMore}</p>;
  return (
    <ul className="grid grid-cols-2 gap-x-4 gap-y-8 lg:grid-cols-4">
      {items.map((p) => (
        <ProductCard key={p.id} product={p} lang={lang} as="h3" />
      ))}
    </ul>
  );
}

async function Hero({ lang }: { lang: Locale }) {
  const t = getDict(lang);
  const res = await searchProducts({ sort: "recommended", page: 1 }, 1);
  const p = res.items[0];
  if (!p) return null;
  return (
    <Link href={localePath(lang, `/product/${p.slug}`)} className="mx-auto block w-full max-w-sm md:max-w-none" aria-label={fmt(t.home.viewProduct, { name: p.name })}>
      <ProductImage src={p.image_paths?.[0]} alt={p.name} fallback={t.common.photoSoon} sizes="(min-width: 768px) 40vw, 80vw" preload fetchPriority="high" />
    </Link>
  );
}

async function BrewCards({ lang }: { lang: Locale }) {
  const t = getDict(lang);
  const [filter, espresso] = await Promise.all([
    searchProducts({ type: "FILTER", sort: "recommended", page: 1 }, 1),
    searchProducts({ type: "ESPRESSO", sort: "recommended", page: 1 }, 1),
  ]);
  const card = "group block rounded-2xl border border-sand bg-white p-6 transition-colors hover:border-bean";
  const items = [
    { type: "FILTER", title: t.labels.type.FILTER, desc: t.home.filterDesc, total: filter.total },
    { type: "ESPRESSO", title: t.labels.type.ESPRESSO, desc: t.home.espressoDesc, total: espresso.total },
  ];
  return (
    <div className="grid gap-4 sm:grid-cols-2">
      {items.map((it) => (
        <Link key={it.type} href={`${localePath(lang, "/coffee")}?type=${it.type}`} className={card}>
          <h3 className="font-serif text-xl text-bean">{it.title}</h3>
          <p className="mt-1 text-sm text-muted">{it.desc}</p>
          <p className="mt-3 inline-flex items-center gap-1 text-sm font-medium text-clay">
            {plural(lang, t.home.coffeeCount, it.total)} <ArrowRight aria-hidden size={16} className="transition-transform group-hover:translate-x-0.5" />
          </p>
        </Link>
      ))}
    </div>
  );
}

export default async function Home({ params }: PageProps<"/[lang]">) {
  const { lang } = await params;
  if (!hasLocale(lang)) notFound();
  const t = getDict(lang);
  const base = siteUrl();
  const cta = "inline-flex min-h-12 items-center gap-2 rounded-xl px-6 font-medium";
  return (
    <main>
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLdString([organizationJsonLd(base, lang), websiteJsonLd(base, lang)]) }} />

      <section className="mx-auto grid max-w-5xl grid-cols-1 items-center gap-10 px-4 py-12 md:grid-cols-2 md:gap-14 md:py-20">
        <div className="space-y-6">
          <p className="text-xs font-medium uppercase tracking-widest text-clay">{t.site.tagline}</p>
          <h1 className="break-words font-serif text-5xl font-medium leading-[1.05] tracking-tight text-bean md:text-6xl">{t.home.heroTitle}</h1>
          <p className="max-w-prose text-lg text-muted">{t.site.description} {t.home.heroLead}</p>
          <div className="flex flex-wrap gap-3">
            <Link href={localePath(lang, "/coffee")} className={`${cta} bg-bean text-cream hover:bg-bean/90`}>{t.home.shop} <ArrowRight aria-hidden size={18} /></Link>
            <Link href="#how-to-order" className={`${cta} border border-bean text-bean hover:bg-bean hover:text-cream`}>{t.home.howToOrder}</Link>
          </div>
        </div>
        <Suspense fallback={<div className="aspect-square rounded-xl bg-sand" />}>
          <Hero lang={lang} />
        </Suspense>
      </section>

      <Band labelledBy="brew" divider={false} className="py-10 md:py-14">
        <h2 id="brew" className={`${h2} mb-6`}>{t.home.brewTitle}</h2>
        <Suspense fallback={<div className="h-32 rounded-2xl bg-sand" />}>
          <BrewCards lang={lang} />
        </Suspense>
      </Band>

      <Band labelledBy="featured">
        <div className="mb-8 flex items-end justify-between gap-3">
          <h2 id="featured" className={h2}>{t.home.featured}</h2>
          <Link href={localePath(lang, "/coffee")} className="inline-flex min-h-11 items-center gap-1 text-sm text-clay underline">{t.home.viewAll} <ArrowRight aria-hidden size={16} /></Link>
        </div>
        <Suspense fallback={<p className="text-muted">{t.common.loading}</p>}>
          <Featured lang={lang} />
        </Suspense>
      </Band>

      <Band labelledBy="why">
        <h2 id="why" className={`${h2} mb-8 md:mb-12`}>{t.home.whyTitle}</h2>
        <ul className="grid md:grid-cols-3 md:gap-10">
          {t.home.why.map((it) => (
            <li key={it.title} className="border-t border-sand py-5 md:pb-0">
              <h3 className="font-serif text-xl text-bean">{it.title}</h3>
              <p className="mt-2 max-w-prose text-sm leading-relaxed text-muted">{it.body}</p>
            </li>
          ))}
        </ul>
      </Band>

      <Band id="how-to-order" labelledBy="steps">
        <h2 id="steps" className={`${h2} mb-8 md:mb-12`}>{t.home.stepsTitle}</h2>
        <ol className="grid divide-y divide-sand border-y border-sand md:grid-cols-4 md:gap-10 md:divide-y-0 md:border-y-0">
          {t.home.steps.map((it, i) => (
            <li key={it.title} className="flex gap-4 py-5 md:block md:border-t md:border-sand md:pb-0">
              <span aria-hidden className="pt-1 font-mono text-xs tracking-widest text-clay tabular-nums">{String(i + 1).padStart(2, "0")}</span>
              <div className="md:mt-3">
                <h3 className="font-serif text-xl text-bean">{it.title}</h3>
                <p className="mt-2 text-sm leading-relaxed text-muted">{it.body}</p>
              </div>
            </li>
          ))}
        </ol>
      </Band>

      <Band id="faq" labelledBy="faq-title">
        <div className="grid gap-8 md:grid-cols-12 md:gap-10">
          <h2 id="faq-title" className={`${h2} md:col-span-4`}>{t.home.faqTitle}</h2>
          <div className="divide-y divide-sand border-y border-sand md:col-span-8">
            {t.home.faq.map((it) => (
              <details key={it.q} name="faq" className="group">
                <summary className="flex min-h-12 cursor-pointer list-none items-center justify-between gap-3 py-3 font-medium text-bean">
                  {it.q}
                  <ChevronDown aria-hidden size={18} className="shrink-0 text-muted transition-transform group-open:rotate-180" />
                </summary>
                <p className="max-w-prose pb-5 text-sm leading-relaxed text-muted">{it.a}</p>
              </details>
            ))}
          </div>
        </div>
      </Band>

      <Band labelledBy="closing" className="py-16 text-center md:py-24">
        <h2 id="closing" className={h2}>{t.home.closingTitle}</h2>
        <p className="mx-auto mt-3 max-w-prose text-muted">{t.home.closingBody}</p>
        <Link href={localePath(lang, "/coffee")} className={`${cta} mt-6 bg-bean text-cream hover:bg-bean/90`}>{t.home.closingCta} <ArrowRight aria-hidden size={18} /></Link>
      </Band>
    </main>
  );
}
