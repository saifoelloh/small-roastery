"use client";

import Link from "next/link";
import { useState } from "react";
import { cartStore, type AddStatus } from "@/lib/cart";
import { formatRupiah } from "@/lib/format";
import type { Dict } from "@/lib/i18n/dict";
import { fmt, type Locale, localePath } from "@/lib/i18n";
import { QtyStepper } from "./qty-stepper";

export type AddVariant = { id: string; weight_g: number; price_idr: number };
export type AddBlock = "soldOut" | "archived" | "noSize";

const primary = "inline-flex min-h-12 w-full items-center justify-center rounded-lg bg-bean px-6 font-medium text-cream hover:bg-clay-dark disabled:cursor-not-allowed disabled:bg-sand disabled:text-bean disabled:hover:bg-sand";

/**
 * Size picker, quantity and the add button. The button needs JavaScript (the cart lives in localStorage),
 * which keeps the cart server-free; without JS the page says so and the header still links to /cart.
 */
export function AddToCart({
  lang,
  t,
  slug,
  name,
  image,
  variants,
  blocked,
  sizesLabel,
}: {
  lang: Locale;
  t: Dict["cart"];
  slug: string;
  name: string;
  image?: string;
  variants: AddVariant[];
  blocked: AddBlock | null;
  sizesLabel: string;
}) {
  const [variantId, setVariantId] = useState(variants[0]?.id ?? "");
  const [qty, setQty] = useState(1);
  const [done, setDone] = useState<{ status: AddStatus; qty: number; weight: number; seq: number } | null>(null);
  const cartHref = localePath(lang, "/cart");

  if (blocked) {
    const reason = { soldOut: t.reasonSoldOut, archived: t.reasonArchived, noSize: t.reasonNoSize }[blocked];
    return (
      <div className="space-y-2">
        <button type="button" disabled aria-describedby="add-reason" className={primary}>{t.add}</button>
        <p id="add-reason" className="text-sm text-muted">{reason}</p>
      </div>
    );
  }

  const variant = variants.find((v) => v.id === variantId) ?? variants[0];
  const add = () => {
    const status = cartStore.add({ variantId: variant.id, productSlug: slug, name, weight_g: variant.weight_g, unit_price_idr: variant.price_idr, qty, image });
    setDone({ status, qty, weight: variant.weight_g, seq: (done?.seq ?? 0) + 1 });
    if (status === "ok" || status === "capped") setQty(1);
  };

  return (
    <div className="space-y-4">
      <fieldset className="space-y-2">
        <legend className="mb-2 text-sm text-muted">{sizesLabel}</legend>
        <div className="grid gap-2">
          {variants.map((v) => (
            <label
              key={v.id}
              className="flex min-h-12 cursor-pointer items-center justify-between rounded-xl border border-sand bg-white px-4 py-2 has-[:checked]:border-bean has-[:checked]:bg-surface has-[:checked]:ring-1 has-[:checked]:ring-bean has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-clay"
            >
              <input type="radio" name="variant" value={v.id} checked={v.id === variant.id} onChange={() => setVariantId(v.id)} className="sr-only" />
              <span className="font-mono tabular-nums">{v.weight_g} g</span>
              <span className="font-mono tabular-nums">{formatRupiah(v.price_idr, lang)}</span>
            </label>
          ))}
        </div>
      </fieldset>
      <div className="flex flex-wrap items-center gap-3">
        <span className="text-sm text-muted">{t.qty}</span>
        <QtyStepper value={qty} onChange={setQty} labels={{ group: t.qty, decrease: t.decrease, increase: t.increase }} />
      </div>
      <button type="button" onClick={add} className={primary}>{t.add}</button>
      <div role="status" className="text-sm">
        {done && (
          // A new node each time: a live region only reads out what changes, and two identical adds do not.
          <div key={done.seq} className="space-y-1 border-t border-sand pt-3">
            {done.status === "full" ? (
              <p className="font-medium text-bean">{t.full}</p>
            ) : (
              <>
                <p className="font-medium text-bean">{t.addedTitle}</p>
                <p className="text-muted">{fmt(t.added, { qty: done.qty, weight: done.weight, name })}</p>
                {done.status === "capped" && <p className="text-muted">{t.capped}</p>}
              </>
            )}
            <Link href={cartHref} className="inline-flex min-h-11 items-center font-medium text-bean underline hover:text-clay">{t.view}</Link>
          </div>
        )}
      </div>
      <noscript>
        <p className="text-sm text-muted">{t.needsJs}</p>
      </noscript>
    </div>
  );
}
