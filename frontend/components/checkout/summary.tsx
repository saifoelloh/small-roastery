"use client";

import type { CartItem } from "@/lib/cart";
import { displayTotal, transferNote, type PublicStore, type VoucherReason } from "@/lib/checkout";
import { formatRupiah } from "@/lib/format";
import type { Dict } from "@/lib/i18n/dict";
import { fmt, type Locale } from "@/lib/i18n";
import { ProductImage } from "../product-image";
import { inputCls, labelCls, mono } from "./ui";

export type VoucherState = { code: string; status: "checking" | "valid" | "invalid" | "unavailable" | "slow"; discount: number; reason?: VoucherReason };

export function OrderSummary({
  lang,
  t,
  items,
  store,
  subtotal,
  shipping,
  voucher,
  notes,
  voucherInput,
  onVoucherInput,
  onApply,
  onRemove,
}: {
  lang: Locale;
  t: Dict["checkout"];
  items: CartItem[];
  store: PublicStore | null;
  subtotal: number;
  shipping: number | null;
  voucher: VoucherState | null;
  /** A note under a line, by variant id (stock problems, CHK-14). */
  notes: Record<string, string>;
  voucherInput: string;
  onVoucherInput: (v: string) => void;
  onApply: () => void;
  onRemove: () => void;
}) {
  const money = (n: number) => formatRupiah(n, lang);
  const discount = voucher?.status === "valid" ? voucher.discount : 0;
  const applying = voucher?.status === "checking";
  return (
    <aside aria-labelledby="summary-h" className="space-y-5 self-start rounded-2xl border border-sand bg-white p-5 lg:sticky lg:top-24">
      <h2 id="summary-h" className="font-serif text-xl font-semibold text-bean">{t.summaryTitle}</h2>
      <ul className="divide-y divide-sand border-y border-sand">
        {items.map((i) => (
          <li key={i.variantId} className="flex items-center justify-between gap-3 py-2 text-sm">
            <div className="w-14 shrink-0">
              <ProductImage src={i.image} alt="" sizes="56px" fallback="" />
            </div>
            <span className="min-w-0 flex-1 text-bean">
              {fmt(t.summaryItem, { name: i.name, weight: i.weight_g, qty: i.qty })}
              {notes[i.variantId] && <span className="mt-0.5 block font-medium text-red-700">{notes[i.variantId]}</span>}
            </span>
            <span className={`${mono} shrink-0 text-bean`}>{money(i.qty * i.unit_price_idr)}</span>
          </li>
        ))}
      </ul>

      <div className="space-y-2">
        <label htmlFor="voucher" className={labelCls}>{t.voucherLabel}</label>
        <div className="flex gap-2">
          <input
            id="voucher"
            name="voucher_code"
            type="text"
            enterKeyHint="done"
            value={voucherInput}
            maxLength={32}
            autoComplete="off"
            autoCapitalize="characters"
            spellCheck={false}
            onChange={(e) => onVoucherInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                if (!applying) onApply();
              }
            }}
            aria-describedby="voucher-status"
            aria-invalid={voucher?.status === "invalid" ? true : undefined}
            className={`${inputCls} mt-0 min-w-0 flex-1 font-mono uppercase`}
          />
          <button
            type="button"
            onClick={onApply}
            disabled={applying || voucherInput.trim() === ""}
            className="inline-flex min-h-11 shrink-0 items-center justify-center rounded-lg border border-bean px-4 text-sm font-medium text-bean hover:bg-sand disabled:cursor-not-allowed disabled:border-sand disabled:text-bean disabled:hover:bg-transparent"
          >
            {applying ? t.voucherChecking : t.voucherApply}
          </button>
        </div>
        <div id="voucher-status" role="status" className="space-y-1 text-sm empty:hidden">
          {voucher?.status === "valid" && (
            <p className="flex flex-wrap items-center justify-between gap-x-3 text-bean">
              <span>{fmt(t.voucherOk, { code: voucher.code })}</span>
              <button type="button" onClick={onRemove} className="inline-flex min-h-11 items-center px-1 font-medium underline hover:text-clay">
                {t.voucherRemove}
              </button>
            </p>
          )}
          {voucher?.status === "invalid" && <p className="text-red-700">{voucher.reason ? t.voucherReasons[voucher.reason] : t.voucherUnavailable}</p>}
          {voucher?.status === "unavailable" && <p className="text-muted">{t.voucherUnavailable}</p>}
          {voucher?.status === "slow" && <p className="text-muted">{t.voucherNoAnswer}</p>}
        </div>
      </div>

      <dl className="space-y-2 border-t border-sand pt-4 text-sm">
        <div className="flex items-baseline justify-between gap-3">
          <dt className="text-muted">{t.subtotal}</dt>
          <dd className={`${mono} text-bean`}>{money(subtotal)}</dd>
        </div>
        {discount > 0 && (
          <div className="flex items-baseline justify-between gap-3">
            <dt className="text-muted">{t.discount}</dt>
            <dd className={`${mono} text-bean`}>−{money(discount)}</dd>
          </div>
        )}
        <div className="flex items-baseline justify-between gap-3">
          <dt className="text-muted">{t.shipping}</dt>
          <dd className={shipping === null ? "text-muted" : `${mono} text-bean`}>{shipping === null ? t.shippingPending : money(shipping)}</dd>
        </div>
        <div className="flex items-baseline justify-between gap-3 border-t border-sand pt-3">
          <dt className="font-medium text-bean">{t.total}</dt>
          <dd className={`${mono} text-lg font-medium text-bean`}>{money(displayTotal(subtotal, discount, shipping ?? 0))}</dd>
        </div>
      </dl>
      <p className="text-sm text-bean">{transferNote(store, t, lang)}</p>
    </aside>
  );
}
