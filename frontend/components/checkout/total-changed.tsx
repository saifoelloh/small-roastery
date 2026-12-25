"use client";

import type { Ref } from "react";
import { totalChanges, totalOf, type Totals } from "@/lib/checkout";
import { formatRupiah } from "@/lib/format";
import type { Dict } from "@/lib/i18n/dict";
import { fmt, type Locale } from "@/lib/i18n";
import { mono } from "./ui";

/** What the server found different from the amounts the buyer saw, and why the order waits for an explicit OK (CHK-15). */
export function TotalChanged({
  lang,
  t,
  seen,
  fresh,
  voucherCode,
  panelRef,
}: {
  lang: Locale;
  t: Dict["checkout"];
  seen: Totals;
  fresh: Totals;
  voucherCode: string | null;
  panelRef: Ref<HTMLDivElement>;
}) {
  const label = { subtotal_idr: t.subtotal, discount_idr: t.discount, shipping_idr: t.shipping };
  const show = (key: keyof Totals, n: number) => (key !== "discount_idr" ? formatRupiah(n, lang) : n === 0 ? t.noDiscount : `−${formatRupiah(n, lang)}`);
  return (
    <div ref={panelRef} tabIndex={-1} role="alert" aria-labelledby="total-changed-h" className="space-y-3 border-l-4 border-clay bg-white px-4 py-3 text-sm outline-none">
      <p id="total-changed-h" className="font-medium text-bean">{t.orderErrors.total_changed}</p>
      <p className="text-muted">{t.totalChangedLead}</p>
      <dl className="space-y-2">
        {totalChanges(seen, fresh).map((c) => (
          <div key={c.key} className="flex flex-wrap items-baseline justify-between gap-x-3">
            <dt className="text-muted">{label[c.key]}</dt>
            <dd className={`${mono} text-bean`}>
              <span className="sr-only">{fmt(t.changedFromTo, { from: show(c.key, c.from), to: show(c.key, c.to) })}</span>
              <span aria-hidden>{show(c.key, c.from)} → {show(c.key, c.to)}</span>
            </dd>
          </div>
        ))}
        <div className="flex flex-wrap items-baseline justify-between gap-x-3 border-t border-sand pt-2">
          <dt className="font-medium text-bean">{t.newTotal}</dt>
          <dd className={`${mono} text-base font-medium text-bean`}>{formatRupiah(totalOf(fresh), lang)}</dd>
        </div>
      </dl>
      <p className="text-muted">{fmt(t.wasTotal, { amount: formatRupiah(totalOf(seen), lang) })}</p>
      {voucherCode && seen.discount_idr === 0 && fresh.discount_idr > 0 && <p className="text-bean">{fmt(t.voucherNow, { code: voucherCode })}</p>}
    </div>
  );
}
