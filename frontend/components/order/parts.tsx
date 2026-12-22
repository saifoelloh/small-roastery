"use client";

import { useState, useSyncExternalStore, type ReactNode } from "react";
import { localizeEtd } from "@/lib/checkout";
import { formatRupiah } from "@/lib/format";
import type { Dict } from "@/lib/i18n/dict";
import type { Locale } from "@/lib/i18n";
import { maskedFallback, type OrderStatus, type OrderView } from "@/lib/order";
import { mono } from "@/components/checkout/ui";

export type T = Dict["order"];

const BADGE: Record<OrderStatus, string> = {
  AWAITING_PAYMENT: "bg-sand text-bean",
  PAYMENT_REVIEW: "bg-clay-dark text-cream",
  PAID: "bg-bean text-cream",
  PROCESSING: "bg-bean text-cream",
  SHIPPED: "bg-bean text-cream",
  COMPLETED: "bg-bean text-cream",
  EXPIRED: "border border-red-700 bg-white text-red-700",
  REFUND_REQUIRED: "bg-clay-dark text-cream",
  REFUNDED: "bg-sand text-bean",
};

export function StatusBadge({ status, t }: { status: OrderStatus; t: T }) {
  return (
    <span data-testid="status" className={`inline-flex min-h-8 items-center rounded-full px-3 text-sm font-medium ${BADGE[status]}`}>
      {t.status[status]}
    </span>
  );
}

const noSubscribe = () => () => {};
const canCopyNow = () => typeof navigator !== "undefined" && typeof navigator.clipboard?.writeText === "function";

/** Copy needs the clipboard API and JavaScript; without either the button is simply not rendered and the text stays selectable. */
export function CopyButton({ text, label, doneLabel, ariaLabel }: { text: string; label: string; doneLabel: string; ariaLabel?: string }) {
  const can = useSyncExternalStore(noSubscribe, canCopyNow, () => false);
  const [done, setDone] = useState(false);
  if (!can) return null;
  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      setDone(true);
      setTimeout(() => setDone(false), 2000);
    } catch {
      setDone(false);
    }
  }
  return (
    <>
      <button type="button" onClick={copy} aria-label={done ? undefined : ariaLabel} className="inline-flex min-h-11 items-center justify-center rounded-lg border border-sand bg-white px-4 text-sm font-medium text-bean hover:border-clay">
        {done ? doneLabel : label}
      </button>
      <span role="status" className="sr-only">{done ? doneLabel : ""}</span>
    </>
  );
}

export function Row({ label, children, strong }: { label: string; children: ReactNode; strong?: boolean }) {
  return (
    <div className={`flex items-baseline justify-between gap-4 ${strong ? "border-t border-sand pt-2 font-semibold" : ""}`}>
      <dt>{label}</dt>
      <dd className={`text-right ${mono}`}>{children}</dd>
    </div>
  );
}

/** Subtotal, discount, shipping, unique code and the total, all as the API sent them. */
export function Breakdown({ o, t, lang, totalLabel, note }: { o: OrderView; t: T; lang: Locale; totalLabel: string; note?: boolean }) {
  return (
    <div data-testid="breakdown">
      <dl className="space-y-2 text-sm text-bean">
        <Row label={t.pay.subtotal}>{formatRupiah(o.subtotal_idr, lang)}</Row>
        {o.discount_idr > 0 && <Row label={t.pay.discount}>−{formatRupiah(o.discount_idr, lang)}</Row>}
        <Row label={t.pay.shipping}>{formatRupiah(o.shipping_cost_idr, lang)}</Row>
        <Row label={t.pay.uniqueCode}>{formatRupiah(o.unique_code, lang)}</Row>
        <Row label={totalLabel} strong>{formatRupiah(o.transfer_amount_idr, lang)}</Row>
      </dl>
      {note && <p className="mt-2 text-xs text-muted">{t.pay.uniqueHint}</p>}
    </div>
  );
}

export const h2 = "font-serif text-xl font-semibold text-bean";

/** Items and delivery: the right-hand column on desktop, below the main flow on mobile. Buyer data is shown exactly as masked by the API. */
export function OrderAside({ o, t, lang, showPayment }: { o: OrderView; t: T; lang: Locale; showPayment: boolean }) {
  const k = t.track;
  const masked: [string, string][] = [
    [k.name, o.customer_name],
    [k.phone, maskedFallback(o.phone_masked)],
    [k.email, maskedFallback(o.email_masked)],
    [k.address, maskedFallback(o.address_masked)],
  ];
  return (
    <aside data-testid="order-aside" className="space-y-8 lg:sticky lg:top-6 lg:self-start">
      <section aria-labelledby="items-h" className="border-t border-sand pt-6">
        <h2 id="items-h" className={h2}>{k.itemsTitle}</h2>
        <ul className="mt-3 divide-y divide-sand">
          {o.items.map((it, i) => (
            <li key={i} className="flex items-baseline justify-between gap-4 py-3">
              <div className="min-w-0">
                <p className="font-serif text-lg leading-snug text-bean">{it.name}</p>
                <p className={`text-sm text-muted ${mono}`}>{it.weight_g} g × {it.quantity}</p>
              </div>
              <p className={`shrink-0 text-bean ${mono}`}>{formatRupiah(it.line_total_idr, lang)}</p>
            </li>
          ))}
        </ul>
      </section>
      {showPayment && (
        <section aria-labelledby="paid-h" className="border-t border-sand pt-6">
          <h2 id="paid-h" className={`${h2} mb-3`}>{k.paymentTitle}</h2>
          <Breakdown o={o} t={t} lang={lang} totalLabel={k.paidTotal} note />
        </section>
      )}
      <section data-testid="delivery" aria-labelledby="delivery-h" className="border-t border-sand pt-6">
        <h2 id="delivery-h" className={h2}>{k.deliveryTitle}</h2>
        <dl className="mt-3 space-y-3 text-sm text-bean">
          <div>
            <dt className="text-muted">{k.courier}</dt>
            <dd>
              {o.shipping.courier} {o.shipping.service} · {k.class[o.shipping.class]}
            </dd>
          </div>
          <div>
            <dt className="text-muted">{k.etd}</dt>
            <dd>{localizeEtd(o.shipping.etd_text, lang)}</dd>
          </div>
          {masked.map(([label, value]) => (
            <div key={label}>
              <dt className="text-muted">{label}</dt>
              <dd className="break-words">{value}</dd>
            </div>
          ))}
        </dl>
        <p className="mt-4 text-xs text-muted">{k.masked}</p>
      </section>
    </aside>
  );
}
