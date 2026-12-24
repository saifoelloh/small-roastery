"use client";

import { Trash2 } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import { cartStore, subtotal, totalQty } from "@/lib/cart";
import { reconcile, type CartIssue, type CheckedProduct, type PriceChange } from "@/lib/cart-check";
import { formatRupiah } from "@/lib/format";
import type { Dict } from "@/lib/i18n/dict";
import { fmt, type Locale, localePath, plural } from "@/lib/i18n";
import { ProductImage } from "./product-image";
import { QtyStepper } from "./qty-stepper";
import { useCart } from "./use-cart";

type Check = { key: string; issues: Record<string, CartIssue>; priceChanges: PriceChange[]; unverified: boolean };

async function lookupProduct(slug: string, signal: AbortSignal): Promise<CheckedProduct | null | undefined> {
  try {
    const res = await fetch(`/api/products/${encodeURIComponent(slug)}`, { signal, cache: "no-store" });
    if (res.status === 404) return null;
    return res.ok ? ((await res.json()) as CheckedProduct) : undefined;
  } catch {
    return undefined;
  }
}

export function CartView({ lang, t, photoSoon }: { lang: Locale; t: Dict["cart"]; photoSoon: string }) {
  const { items, ready } = useCart();
  const [check, setCheck] = useState<Check | null>(null);
  const slugKey = [...new Set(items.map((i) => i.productSlug))].sort().join("\n");

  // Re-check the cart against the public catalog when it is opened (and when its set of products changes).
  useEffect(() => {
    if (!ready || !slugKey) return;
    const ac = new AbortController();
    void (async () => {
      const slugs = slugKey.split("\n");
      const found = await Promise.all(slugs.map((s) => lookupProduct(s, ac.signal)));
      if (ac.signal.aborted) return;
      const before = cartStore.getSnapshot();
      const r = reconcile(before, Object.fromEntries(slugs.map((s, i) => [s, found[i]])));
      if (r.items.some((item, i) => item !== before[i])) cartStore.replace(r.items);
      setCheck({ key: slugKey, issues: r.issues, priceChanges: r.priceChanges, unverified: r.unverified });
    })();
    return () => ac.abort();
  }, [ready, slugKey]);

  if (!ready) {
    return (
      <p className="min-h-40 text-muted">
        {t.loading}
        <noscript> {t.needsJs}</noscript>
      </p>
    );
  }

  const fresh = check?.key === slugKey ? check : null;
  const checking = items.length > 0 && !fresh;
  const issues = fresh?.issues ?? {};
  const unavailable = new Set(items.filter((i) => issues[i.variantId]).map((i) => i.variantId));
  const blockedReason = checking ? t.blockedChecking : unavailable.size > 0 ? t.blockedUnavailable : null;
  const canCheckout = items.length > 0 && !blockedReason;
  const count = totalQty(items) - items.filter((i) => unavailable.has(i.variantId)).reduce((n, i) => n + i.qty, 0);
  const money = (n: number) => formatRupiah(n, lang);

  return (
    <div className={`grid gap-10 ${items.length > 0 ? "lg:grid-cols-[1fr_20rem]" : ""}`}>
      <div>
        <div role="status" className="space-y-1 text-sm text-muted empty:hidden">
          {checking && <p>{t.checking}</p>}
          {fresh?.unverified && <p>{t.unverified}</p>}
          {fresh?.priceChanges.map((c) => (
            <p key={c.variantId} className="font-medium text-bean">
              {fmt(t.priceChanged, { name: c.name, weight: c.weight_g, from: money(c.from), to: money(c.to) })}
            </p>
          ))}
          {unavailable.size > 0 && <p>{t.excluded}</p>}
        </div>
        {items.length === 0 ? (
          <div className="space-y-3 border-t border-sand py-10">
            <h2 className="font-serif text-xl font-semibold text-bean">{t.empty}</h2>
            <p className="text-muted">{t.emptyHint}</p>
            <Link href={localePath(lang, "/coffee")} className="inline-flex min-h-11 items-center font-medium text-bean underline hover:text-clay">
              {t.browse}
            </Link>
          </div>
        ) : (
          <ul className="mt-2 divide-y divide-sand border-y border-sand">
            {items.map((item) => {
              const issue = issues[item.variantId];
              return (
                <li key={item.variantId} className="grid grid-cols-[5rem_1fr] gap-x-4 gap-y-3 py-5 sm:grid-cols-[6rem_1fr_auto]">
                  <div className={issue ? "opacity-60" : ""}>
                    <ProductImage src={item.image} alt={item.name} fallback={photoSoon} sizes="96px" />
                  </div>
                  <div className="min-w-0 space-y-1">
                    <Link href={localePath(lang, `/product/${item.productSlug}`)} className="inline-flex min-h-11 items-center font-serif text-lg leading-snug text-bean hover:text-clay">
                      {item.name}
                    </Link>
                    <p className="font-mono text-sm tabular-nums text-muted">
                      {item.weight_g} g · {fmt(t.unitPrice, { price: money(item.unit_price_idr) })}
                    </p>
                    {issue && (
                      <p className="text-sm text-bean">
                        <span className="mr-2 inline-block rounded-full bg-bean px-2.5 py-0.5 text-xs font-medium text-cream">{t.unavailable}</span>
                        {t.issues[issue]}
                      </p>
                    )}
                  </div>
                  <div className="col-span-2 flex flex-wrap items-center justify-between gap-x-4 gap-y-1 sm:col-span-1 sm:flex-col sm:items-end">
                    {!issue && (
                      <>
                        <QtyStepper value={item.qty} onChange={(n) => cartStore.setQty(item.variantId, n)} labels={{ group: `${t.qty}: ${item.name} ${item.weight_g} g`, decrease: t.decrease, increase: t.increase }} />
                        <p className="font-mono tabular-nums text-bean" aria-label={t.lineTotal}>{money(item.qty * item.unit_price_idr)}</p>
                      </>
                    )}
                    <button
                      type="button"
                      onClick={() => cartStore.remove(item.variantId)}
                      aria-label={fmt(t.removeLabel, { name: item.name, weight: item.weight_g })}
                      className="inline-flex min-h-11 items-center gap-1.5 rounded-lg px-2 text-sm text-muted hover:text-bean"
                    >
                      <Trash2 aria-hidden size={16} />
                      {t.remove}
                    </button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
        {unavailable.size > 0 && (
          <button
            type="button"
            onClick={() => items.filter((i) => unavailable.has(i.variantId)).forEach((i) => cartStore.remove(i.variantId))}
            className="mt-3 inline-flex min-h-11 items-center rounded-lg border border-sand bg-white px-4 text-sm font-medium text-bean hover:bg-sand"
          >
            {t.removeUnavailable}
          </button>
        )}
      </div>

      {items.length > 0 && (
      <aside className="space-y-4 self-start rounded-2xl border border-sand bg-white p-5 lg:sticky lg:top-24">
        <div className="flex items-baseline justify-between gap-3">
          <p className="text-sm text-muted">
            {t.subtotal} · {plural(lang, t.itemCount, count)}
          </p>
          <p className="font-mono text-lg font-medium tabular-nums text-bean">{money(subtotal(items, unavailable))}</p>
        </div>
        <p className="text-sm text-muted">{t.priceNote}</p>
        {canCheckout ? (
          <Link href={localePath(lang, "/checkout")} prefetch={false} className="inline-flex min-h-12 w-full items-center justify-center rounded-lg bg-bean px-6 font-medium text-cream hover:bg-clay-dark">
            {t.checkout}
          </Link>
        ) : (
          <>
            <button type="button" disabled aria-describedby={blockedReason ? "checkout-blocked" : undefined} className="inline-flex min-h-12 w-full cursor-not-allowed items-center justify-center rounded-lg bg-sand px-6 font-medium text-bean">
              {t.checkout}
            </button>
            {blockedReason && <p id="checkout-blocked" className="text-sm text-muted">{blockedReason}</p>}
          </>
        )}
      </aside>
      )}
    </div>
  );
}
