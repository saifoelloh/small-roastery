import { CalendarDays, Coffee, Banknote, Flame, PackageCheck, ShoppingBag, ArrowRight, Truck, ChevronDown } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { ProductCard } from "@/components/product-card";
import { ProductImage } from "@/components/product-image";
import { searchProducts } from "@/lib/api/public";
import { getDict } from "@/lib/i18n/dict";
import { fmt, hasLocale, type Locale, localePath, plural } from "@/lib/i18n";
import { alternatesFor, jsonLdString, organizationJsonLd, websiteJsonLd } from "@/lib/seo";
import { site, siteUrl } from "@/lib/site";

export async function generateMetadata({ params }: PageProps<"/[lang]">): Promise<Metadata> {
  const { lang } = await params;
  if (!hasLocale(lang)) return {};
  const t = getDict(lang);
  return { title: { absolute: `${site.name} | ${t.home.title}` }, description: t.site.description, alternates: alternatesFor("/", lang) };
}

const whyIcons = [CalendarDays, Flame, ShoppingBag];
const stepIcons = [Coffee, ShoppingBag, Banknote, Truck];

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
      <ProductImage src={p.image_paths?.[0]} alt={p.name} fallback={t.common.photoSoon} sizes="(min-width: 768px) 40vw, 80vw" priority />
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

      <section className="mx-auto grid max-w-5xl items-center gap-8 px-4 py-10 md:grid-cols-2 md:py-16">
        <div className="space-y-5">
          <p className="text-sm uppercase tracking-widest text-clay">{t.site.tagline}</p>
          <h1 className="font-serif text-4xl font-bold leading-tight text-bean sm:text-5xl">{t.home.heroTitle}</h1>
          <p className="max-w-md text-lg text-muted">{t.site.description} {t.home.heroLead}</p>
          <div className="flex flex-wrap gap-3">
            <Link href={localePath(lang, "/coffee")} className={`${cta} bg-bean text-cream hover:bg-bean/90`}>{t.home.shop} <ArrowRight aria-hidden size={18} /></Link>
            <Link href="#how-to-order" className={`${cta} border border-bean text-bean hover:bg-bean hover:text-cream`}>{t.home.howToOrder}</Link>
          </div>
        </div>
        <Suspense fallback={<div className="aspect-square rounded-xl bg-sand" />}>
          <Hero lang={lang} />
        </Suspense>
      </section>

      <section className="mx-auto max-w-5xl px-4 py-10" aria-labelledby="brew">
        <h2 id="brew" className="mb-4 font-serif text-2xl font-bold text-bean">{t.home.brewTitle}</h2>
        <Suspense fallback={<div className="h-32 rounded-2xl bg-sand" />}>
          <BrewCards lang={lang} />
        </Suspense>
      </section>

      <section className="mx-auto max-w-5xl px-4 py-10" aria-labelledby="featured">
        <div className="mb-4 flex items-end justify-between gap-3">
          <h2 id="featured" className="font-serif text-2xl font-bold text-bean">{t.home.featured}</h2>
          <Link href={localePath(lang, "/coffee")} className="inline-flex min-h-11 items-center gap-1 text-sm text-clay underline">{t.home.viewAll} <ArrowRight aria-hidden size={16} /></Link>
        </div>
        <Suspense fallback={<p className="text-muted">{t.common.loading}</p>}>
          <Featured lang={lang} />
        </Suspense>
      </section>

      <section className="mx-auto max-w-5xl px-4 py-10" aria-labelledby="why">
        <h2 id="why" className="mb-4 font-serif text-2xl font-bold text-bean">{t.home.whyTitle}</h2>
        <ul className="grid gap-4 sm:grid-cols-3">
          {t.home.why.map((it, i) => {
            const Icon = whyIcons[i];
            return (
              <li key={it.title} className="rounded-2xl bg-white p-5">
                <Icon aria-hidden size={22} className="mb-2 text-clay" />
                <h3 className="font-medium text-bean">{it.title}</h3>
                <p className="mt-1 text-sm text-muted">{it.body}</p>
              </li>
            );
          })}
        </ul>
      </section>

      <section id="how-to-order" className="mx-auto max-w-5xl scroll-mt-20 px-4 py-10" aria-labelledby="steps">
        <h2 id="steps" className="mb-4 font-serif text-2xl font-bold text-bean">{t.home.stepsTitle}</h2>
        <ol className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {t.home.steps.map((it, i) => {
            const Icon = stepIcons[i];
            return (
              <li key={it.title} className="rounded-2xl border border-sand p-5">
                <div className="flex items-center gap-2 text-clay">
                  <span className="font-serif text-3xl" aria-hidden>{i + 1}</span>
                  <Icon aria-hidden size={20} />
                </div>
                <h3 className="mt-1 font-medium text-bean">{it.title}</h3>
                <p className="mt-1 text-sm text-muted">{it.body}</p>
              </li>
            );
          })}
        </ol>
      </section>

      <section id="faq" className="mx-auto max-w-3xl scroll-mt-20 px-4 py-10" aria-labelledby="faq-title">
        <h2 id="faq-title" className="mb-4 font-serif text-2xl font-bold text-bean">{t.home.faqTitle}</h2>
        <div className="divide-y divide-sand rounded-2xl border border-sand bg-white">
          {t.home.faq.map((it) => (
            <details key={it.q} className="group px-5">
              <summary className="flex min-h-12 cursor-pointer list-none items-center justify-between gap-3 py-3 font-medium text-bean">
                {it.q}
                <ChevronDown aria-hidden size={18} className="shrink-0 text-muted transition-transform group-open:rotate-180" />
              </summary>
              <p className="pb-4 text-sm text-muted">{it.a}</p>
            </details>
          ))}
        </div>
      </section>

      <section className="mx-auto max-w-5xl px-4 py-12 text-center" aria-labelledby="closing">
        <h2 id="closing" className="font-serif text-2xl font-bold text-bean">{t.home.closingTitle}</h2>
        <p className="mx-auto mt-2 max-w-md text-muted">{t.home.closingBody}</p>
        <Link href={localePath(lang, "/coffee")} className={`${cta} mt-5 bg-bean text-cream hover:bg-bean/90`}>{t.home.closingCta} <PackageCheck aria-hidden size={18} /></Link>
      </section>
    </main>
  );
}
