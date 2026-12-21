import { ArrowLeft, ChevronRight, CircleCheck } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { cache, Suspense } from "react";
import { AddToCart } from "@/components/add-to-cart";
import { ProductImage } from "@/components/product-image";
import { fetchProduct } from "@/lib/api/public";
import { formatRupiah, roastedLabel } from "@/lib/format";
import { getDict } from "@/lib/i18n/dict";
import { fmt, hasLocale, localePath, ogLocale } from "@/lib/i18n";
import { alternatesFor, breadcrumbJsonLd, jsonLdString, productJsonLd } from "@/lib/seo";
import { site, siteUrl } from "@/lib/site";

type Params = PageProps<"/[lang]/product/[slug]">["params"];

// One request per render for both the page and its metadata.
const getProduct = cache(fetchProduct);

export async function generateMetadata({ params }: PageProps<"/[lang]/product/[slug]">): Promise<Metadata> {
  const { lang, slug } = await params;
  if (!hasLocale(lang)) return {};
  const product = await getProduct(slug);
  if (!product) return { title: getDict(lang).product.notFound };
  const description = [product.origin, product.process, product.tasting_notes].filter(Boolean).join(" · ");
  const image = product.image_paths?.[0];
  return {
    title: product.name,
    description,
    alternates: alternatesFor(`/product/${product.slug}`, lang),
    // The page-level openGraph replaces the layout's, so the site name and locale are repeated here.
    openGraph: { title: product.name, description, type: "website", siteName: site.name, locale: ogLocale[lang], images: image ? [image] : undefined },
  };
}

async function Product({ params }: { params: Params }) {
  const { lang, slug } = await params;
  if (!hasLocale(lang)) notFound();
  const t = getDict(lang);
  const product = await getProduct(slug);
  if (!product) notFound();
  const roasted = roastedLabel(product.roasted_days_ago, lang);
  const variants = product.variants.filter((v) => v.is_active);
  const blocked = product.is_archived ? "archived" : !product.available ? "soldOut" : variants.length === 0 ? "noSize" : null;
  const details = [
    [t.product.origin, product.origin],
    [t.product.process, product.process],
    [t.product.roast, product.roast_level],
    [t.product.notes, product.tasting_notes],
    [t.product.rest, product.rest_days_hint != null ? fmt(t.product.restValue, { n: product.rest_days_hint }) : ""],
    [t.product.recipe, product.brew_recipe],
  ].filter(([, v]) => v);

  const base = siteUrl();
  const ld = [
    productJsonLd(product, base, lang),
    breadcrumbJsonLd(base, [
      { name: t.common.home, path: localePath(lang, "/") },
      { name: t.nav.coffee, path: localePath(lang, "/coffee") },
      { name: product.name, path: localePath(lang, `/product/${product.slug}`) },
    ]),
  ];
  return (
    <>
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLdString(ld) }} />
      <nav aria-label={t.common.breadcrumb} className="mb-4 flex flex-wrap items-center text-sm text-muted">
        <Link href={localePath(lang, "/")} className="inline-flex min-h-11 items-center hover:text-bean">{t.common.home}</Link>
        <ChevronRight aria-hidden size={14} className="mx-1" />
        <Link href={localePath(lang, "/coffee")} className="inline-flex min-h-11 items-center hover:text-bean">{t.nav.coffee}</Link>
        <ChevronRight aria-hidden size={14} className="mx-1" />
        <span>{product.name}</span>
      </nav>
      <article className="grid gap-8 md:grid-cols-2 md:gap-12">
        <div className={product.available ? "" : "opacity-70"}>
          <ProductImage src={product.image_paths?.[0]} alt={product.name} fallback={t.common.photoSoon} sizes="(min-width: 768px) 50vw, 100vw" priority />
        </div>
        <div className="space-y-5">
          <div className="space-y-1">
            <p className="text-xs uppercase tracking-wide text-muted">
              {t.labels.type[product.type]} · {t.labels.series[product.series]}
            </p>
            <h1 className="font-serif text-3xl font-bold text-bean">{product.name}</h1>
          </div>
          {product.available ? (
            <p className="flex items-center gap-1.5 text-sm font-medium text-green-800">
              <CircleCheck aria-hidden size={16} />
              {t.product.available}{roasted ? ` · ${roasted}` : ""}
            </p>
          ) : (
            <p role="status" className="inline-block rounded-full bg-bean px-3 py-1 text-sm text-cream">
              {product.is_archived ? t.product.archivedNote : t.product.soldOut}
            </p>
          )}
          {product.description_html && <div className="md-body leading-relaxed text-bean/80" dangerouslySetInnerHTML={{ __html: product.description_html }} />}
          <dl className="grid grid-cols-[7.5rem_1fr] gap-x-3 gap-y-2 border-y border-sand py-4 text-sm">
            {details.map(([k, v]) => (
              <div key={k} className="contents">
                <dt className="text-muted">{k}</dt>
                <dd className="text-bean">{v}</dd>
              </div>
            ))}
          </dl>
          {blocked && variants.length > 0 && (
            <ul className="space-y-2" aria-label={t.product.sizes}>
              {variants.map((v) => (
                <li key={v.id} className="flex items-center justify-between rounded-xl border border-sand bg-white px-4 py-3">
                  <span className="font-medium">{v.weight_g} g</span>
                  <span>{formatRupiah(v.price_idr, lang)}</span>
                </li>
              ))}
            </ul>
          )}
          <AddToCart
            lang={lang}
            t={t.cart}
            slug={product.slug}
            name={product.name}
            image={product.image_paths?.[0]}
            variants={variants.map(({ id, weight_g, price_idr }) => ({ id, weight_g, price_idr }))}
            blocked={blocked}
            sizesLabel={t.product.sizes}
          />
          <Link href={localePath(lang, "/coffee")} className="inline-flex min-h-11 items-center gap-1.5 text-sm text-muted underline hover:text-bean">
            <ArrowLeft aria-hidden size={16} /> {t.product.back}
          </Link>
        </div>
      </article>
    </>
  );
}

export default function ProductPage({ params }: PageProps<"/[lang]/product/[slug]">) {
  return (
    <main className="mx-auto max-w-5xl px-4 py-8">
      <Suspense fallback={<p className="text-muted">…</p>}>
        <Product params={params} />
      </Suspense>
    </main>
  );
}
