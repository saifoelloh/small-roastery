"use client";

import { X } from "lucide-react";
import Link from "next/link";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { cartStore, lineMax, stopReason, type AddStatus } from "@/lib/cart";
import { stopText } from "@/lib/cart-text";
import { formatRupiah } from "@/lib/format";
import type { Dict } from "@/lib/i18n/dict";
import { fmt, type Locale, localePath } from "@/lib/i18n";
import { QtyStepper } from "./qty-stepper";

export type AddVariant = { id: string; weight_g: number; price_idr: number; in_stock: boolean };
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
  availableG,
  blocked,
  sizesLabel,
}: {
  lang: Locale;
  t: Dict["cart"];
  slug: string;
  name: string;
  image?: string;
  variants: AddVariant[];
  availableG: number;
  blocked: AddBlock | null;
  sizesLabel: string;
}) {
  const [variantId, setVariantId] = useState((variants.find((v) => v.in_stock) ?? variants[0])?.id ?? "");
  const [picked, setPicked] = useState(1);
  const [done, setDone] = useState<{ status: AddStatus; added: number; asked: number; weight: number; seq: number } | null>(null);
  const [flash, setFlash] = useState(false);
  const live = useRef<HTMLDivElement>(null);
  const addBtn = useRef<HTMLButtonElement>(null);
  const cartHref = localePath(lang, "/cart");

  // The label goes back after 1.5 s and a plain success clears itself after 5 s. Anything the buyer has to read ("only 1 added") stays until closed.
  useEffect(() => {
    if (!done) return;
    const label = setTimeout(() => setFlash(false), 1500);
    const gone = done.status === "ok" ? setTimeout(() => setDone(null), 5000) : undefined;
    return () => {
      clearTimeout(label);
      clearTimeout(gone);
    };
  }, [done]);

  // A message that would sit on the add button pushes the page up instead.
  useLayoutEffect(() => {
    const m = live.current?.firstElementChild?.getBoundingClientRect();
    const b = addBtn.current?.getBoundingClientRect();
    if (m && b && b.bottom > m.top && b.top < m.bottom) window.scrollBy(0, b.bottom - m.top + 8);
  }, [done]);

  if (blocked) {
    const reason = { soldOut: t.reasonSoldOut, archived: t.reasonArchived, noSize: t.reasonNoSize }[blocked];
    return (
      <div className="space-y-2">
        <button type="button" disabled aria-describedby="add-reason" className={primary}>{t.add}</button>
        <p id="add-reason" className="text-sm text-muted">{reason}</p>
      </div>
    );
  }

  const variant = variants.find((v) => v.id === variantId && v.in_stock) ?? variants.find((v) => v.in_stock) ?? variants[0];
  // The stepper is bound by the coffee's stock alone; what the cart already holds is applied when adding, so a second tab cannot slip past it.
  const line = { variantId: variant.id, productSlug: slug, weight_g: variant.weight_g };
  const max = Math.max(1, lineMax([], line, availableG));
  const qty = Math.min(picked, max);
  const stopId = "qty-stop";
  const add = () => {
    const r = cartStore.addFit({ variantId: variant.id, productSlug: slug, name, weight_g: variant.weight_g, unit_price_idr: variant.price_idr, qty, image }, availableG);
    setDone({ status: r.status, added: r.added, asked: qty, weight: variant.weight_g, seq: (done?.seq ?? 0) + 1 });
    setFlash(r.added > 0);
    if (r.added > 0) setPicked(1);
  };

  return (
    <div className="space-y-4">
      <fieldset className="space-y-2">
        <legend className="mb-2 text-sm text-muted">{sizesLabel}</legend>
        <div className="grid gap-2">
          {variants.map((v) => (
            <label
              key={v.id}
              className={`flex min-h-12 items-center justify-between gap-3 rounded-xl border border-sand bg-white px-4 py-2 has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-clay ${v.in_stock ? "cursor-pointer has-[:checked]:border-bean has-[:checked]:bg-surface has-[:checked]:ring-1 has-[:checked]:ring-bean" : "cursor-not-allowed text-muted"}`}
            >
              <input type="radio" name="variant" value={v.id} checked={v.id === variant.id} disabled={!v.in_stock} onChange={() => setVariantId(v.id)} className="sr-only" />
              <span className="font-mono tabular-nums">{v.weight_g} g</span>
              <span className="flex flex-wrap items-center justify-end gap-x-2 gap-y-1">
                {!v.in_stock && <span className="rounded-full bg-bean px-2.5 py-0.5 text-xs font-medium text-cream">{t.soldOutSize}</span>}
                <span className="font-mono tabular-nums">{formatRupiah(v.price_idr, lang)}</span>
              </span>
            </label>
          ))}
        </div>
      </fieldset>
      <div>
        <div className="flex flex-wrap items-center gap-3">
          <span className="text-sm text-muted">{t.qty}</span>
          <QtyStepper value={qty} onChange={setPicked} max={max} describedBy={qty >= max ? stopId : undefined} labels={{ group: t.qty, decrease: t.decrease, increase: t.increase }} />
        </div>
        <p id={stopId} aria-live="polite" className="mt-1 text-sm text-muted empty:sr-only">{qty >= max ? stopText(t, stopReason([], line, availableG), availableG) : null}</p>
      </div>
      <button ref={addBtn} type="button" onClick={add} data-added={flash} className={`${primary} transition-colors data-[added=true]:bg-clay-dark`}>{flash ? t.addedBtn : t.add}</button>
      <div ref={live} role="status" className="pointer-events-none fixed inset-x-3 bottom-[max(0.75rem,env(safe-area-inset-bottom))] z-30 mx-auto max-w-md text-sm">
        {done && (
          // A new node each time: a live region only reads out what changes, and two identical adds do not.
          <div key={done.seq} className="toast-in pointer-events-auto flex items-start justify-between gap-2 rounded-xl border border-bean bg-white py-1 pl-4 pr-1 shadow-lg">
            <div className="min-w-0 space-y-1 py-2">
              {done.status === "full" ? (
                <p className="font-medium text-bean">{t.full}</p>
              ) : (
                <>
                  <p className="font-medium text-bean">{done.added > 0 ? t.addedTitle : t.notAddedTitle}</p>
                  {done.added > 0 && <p className="text-muted">{fmt(t.added, { qty: done.added, weight: done.weight, name })}</p>}
                  {done.status === "capped" && <p className="text-muted">{t.capped}</p>}
                  {done.status === "stock" && <p className="text-muted">{done.added > 0 ? fmt(t.addedFit, { added: done.added, asked: done.asked }) : t.notAddedStock}</p>}
                </>
              )}
              <Link href={cartHref} className="inline-flex min-h-11 items-center font-medium text-bean underline hover:text-clay">{t.view}</Link>
            </div>
            <button type="button" onClick={() => { setDone(null); setFlash(false); addBtn.current?.focus(); }} aria-label={t.dismiss} className="inline-flex size-11 shrink-0 items-center justify-center rounded-lg text-muted hover:text-bean">
              <X aria-hidden size={18} />
            </button>
          </div>
        )}
      </div>
      <noscript>
        <p className="text-sm text-muted">{t.needsJs}</p>
      </noscript>
    </div>
  );
}
