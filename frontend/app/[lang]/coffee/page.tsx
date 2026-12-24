import { ChevronRight, Search, SearchX, X } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { FilterPanel } from "@/components/catalog-filters";
import { MobileFilters } from "@/components/mobile-filters";
import { Pagination } from "@/components/pagination";
import { ProductCard } from "@/components/product-card";
import { SortSelect } from "@/components/sort-select";
import { searchProducts } from "@/lib/api/public";
import { type CatalogParams, activeFilters, catalogHref, catalogQuery, parseCatalogParams, sorts, withChange } from "@/lib/catalog-query";
import { getDict } from "@/lib/i18n/dict";
import { fmt, hasLocale, type Locale, localePath } from "@/lib/i18n";
import { pageCount, pageRange } from "@/lib/pagination";
import { alternatesFor, breadcrumbJsonLd, jsonLdString, openGraphFor } from "@/lib/seo";
import { site, siteUrl } from "@/lib/site";

const PAGE_SIZE = 12;
type SearchParams = Promise<{ [key: string]: string | string[] | undefined }>;

export async function generateMetadata({ params, searchParams }: PageProps<"/[lang]/coffee">): Promise<Metadata> {
  const { lang } = await params;
  if (!hasLocale(lang)) return {};
  const p = parseCatalogParams(await searchParams);
  const t = getDict(lang);
  return {
    title: t.catalog.title,
    description: t.catalog.metaDescription,
    // Every filter, search, and page variant points at the clean listing; searches are not indexed.
    alternates: alternatesFor("/coffee", lang),
    openGraph: openGraphFor({ title: `${t.catalog.title} | ${site.name}`, description: t.catalog.metaDescription, path: "/coffee", lang }),
    robots: p.q || p.page > 1 ? { index: false, follow: true } : undefined,
  };
}

function Toolbar({ params, lang, children }: { params: CatalogParams; lang: Locale; children: React.ReactNode }) {
  const t = getDict(lang).catalog;
  const hidden = [...catalogQuery({ ...params, q: undefined, sort: "recommended" }).entries()];
  return (
    <div className="mb-6 space-y-3">
      <form action={localePath(lang, "/coffee")} method="get" role="search" className="flex flex-wrap items-center gap-3">
        {hidden.map(([k, v]) => (
          <input key={k} type="hidden" name={k} value={v} />
        ))}
        <div className="flex min-w-0 flex-1 basis-full gap-2 sm:basis-72">
          <label className="relative min-w-0 flex-1">
            <span className="sr-only">{t.searchLabel}</span>
            <Search aria-hidden size={18} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
            <input name="q" type="search" defaultValue={params.q} maxLength={100} autoComplete="off" enterKeyHint="search" placeholder={t.searchPlaceholder} className="h-11 w-full rounded-lg border border-sand bg-white pl-10 pr-3 text-sm" />
          </label>
          <button type="submit" className="min-h-11 rounded-lg bg-bean px-5 text-sm font-medium text-cream hover:bg-bean/90">{t.searchButton}</button>
        </div>
        {children}
        <div className="ml-auto">
          <SortSelect name="sort" value={params.sort} label={t.sortBy} options={sorts.map((s) => ({ value: s, label: t.sorts[s] }))} />
        </div>
      </form>
    </div>
  );
}

async function Results({ lang, searchParams }: { lang: Locale; searchParams: SearchParams }) {
  const dict = getDict(lang);
  const t = dict.catalog;
  const params = parseCatalogParams(await searchParams);
  const res = await searchProducts(params, PAGE_SIZE);
  const chips = activeFilters(params, lang);
  const { from, to } = pageRange(res.page, res.page_size, res.total, res.items.length);
  const last = pageCount(res.total, res.page_size);
  const chipLabel = (c: (typeof chips)[number]) =>
    c.kind === "q" ? `“${c.value}”` : c.kind === "type" ? dict.labels.type[c.value as "FILTER"] : c.kind === "series" ? dict.labels.series[c.value as "DAILY"] : c.kind === "available" ? t.inStock : c.value;
  const filterCount = chips.filter((c) => c.kind !== "q").length;
  const panel = <FilterPanel params={params} facets={res.facets} lang={lang} t={t} labels={dict.labels} />;
  return (
    <>
      <Toolbar params={params} lang={lang}>
        <MobileFilters label={filterCount ? fmt(t.filtersCount, { count: filterCount }) : t.filters} title={t.filters} closeLabel={dict.common.close} showLabel={t.showResults}>
          {panel}
        </MobileFilters>
      </Toolbar>
      <div className="grid gap-8 md:grid-cols-[14rem_1fr]">
        <aside aria-label={t.filters} className="hidden md:block">
          <div className="sticky top-20 max-h-[calc(100dvh-6rem)] overflow-y-auto rounded-xl border border-sand bg-white p-3">
            <div className="flex items-center justify-between px-2 pb-1">
              <p className="font-medium text-bean">{t.filters}</p>
              {filterCount > 0 && (
                <Link href={localePath(lang, "/coffee")} className="inline-flex min-h-11 items-center text-xs text-clay underline">
                  {t.clearAll}
                </Link>
              )}
            </div>
            {panel}
          </div>
        </aside>
        <div>
          {chips.length > 0 && (
            <ul className="mb-4 flex flex-wrap items-center gap-2" aria-label={t.activeFilters}>
              {chips.map((c) => (
                <li key={c.kind}>
                  <Link href={c.removeHref} aria-label={fmt(t.removeFilter, { label: chipLabel(c) })} className="inline-flex min-h-11 items-center gap-1.5 rounded-full border border-sand bg-white px-3 text-sm hover:border-bean">
                    {chipLabel(c)} <X aria-hidden size={14} className="text-muted" />
                  </Link>
                </li>
              ))}
              <li>
                <Link href={localePath(lang, "/coffee")} className="inline-flex min-h-11 items-center px-2 text-sm text-clay underline">{t.clearAll}</Link>
              </li>
            </ul>
          )}
          <p className="mb-4 text-sm text-muted" role="status">
            {res.total === 0 ? t.none : fmt(t.showing, { from, to, total: res.total })}
          </p>
          {res.items.length === 0 ? (
            <div className="flex flex-col items-center rounded-xl border border-dashed border-sand px-4 py-16 text-center">
              <SearchX aria-hidden size={32} className="mb-3 text-muted" />
              <p className="text-bean">{res.total === 0 ? t.none : t.pageEmpty}</p>
              <p className="mt-1 text-sm text-muted">{res.total === 0 ? t.tryOther : ""}</p>
              <Link href={res.total === 0 ? localePath(lang, "/coffee") : catalogHref(withChange(params, { page: last }), lang)} className="mt-3 inline-flex min-h-11 items-center text-clay underline">
                {res.total === 0 ? t.seeAll : t.goLast}
              </Link>
            </div>
          ) : (
            <ul className="grid grid-cols-2 gap-x-4 gap-y-8 lg:grid-cols-3">
              {res.items.map((p, i) => (
                <ProductCard key={p.id} product={p} lang={lang} position={i} />
              ))}
            </ul>
          )}
          <Pagination
            page={res.page}
            last={last}
            t={dict.pagination}
            hrefFor={(n) => catalogHref(withChange(params, { page: n }), lang)}
            jump={{ action: localePath(lang, "/coffee"), hidden: Object.fromEntries(catalogQuery(params)) }}
          />
        </div>
      </div>
    </>
  );
}

export default async function CatalogPage({ params, searchParams }: PageProps<"/[lang]/coffee">) {
  const { lang } = await params;
  if (!hasLocale(lang)) notFound();
  const t = getDict(lang);
  const base = siteUrl();
  const crumbs = breadcrumbJsonLd(base, [{ name: t.common.home, path: localePath(lang, "/") }, { name: t.nav.coffee, path: localePath(lang, "/coffee") }]);
  return (
    <main className="mx-auto max-w-5xl px-4 py-8">
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLdString(crumbs) }} />
      <nav aria-label={t.common.breadcrumb} className="mb-3 flex items-center text-sm text-muted">
        <Link href={localePath(lang, "/")} className="inline-flex min-h-11 items-center hover:text-bean">{t.common.home}</Link>
        <ChevronRight aria-hidden size={14} className="mx-1" />
        <span>{t.nav.coffee}</span>
      </nav>
      <h1 className="mb-6 font-serif text-3xl font-bold text-bean">{t.catalog.title}</h1>
      <Suspense fallback={<p className="text-muted">{t.catalog.loading}</p>}>
        <Results lang={lang} searchParams={searchParams} />
      </Suspense>
    </main>
  );
}
