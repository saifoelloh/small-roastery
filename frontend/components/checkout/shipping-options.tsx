"use client";

import type { Dict } from "@/lib/i18n/dict";
import { formatShipDate, localizeEtd, promiseText, rateKey, whatsappLink, type PublicStore, type ShippingRate } from "@/lib/checkout";
import { formatRupiah } from "@/lib/format";
import { fmt, intlTag, type Locale } from "@/lib/i18n";
import { mono } from "./ui";

export type RatesState = { status: "idle" | "loading" | "failed" | "limited" | "slow" } | { status: "ok"; rates: ShippingRate[]; manual: boolean };

export function ShippingOptions({
  lang,
  t,
  store,
  state,
  selected,
  onSelect,
  onRetry,
  hasArea,
  error,
  errorId,
}: {
  lang: Locale;
  t: Dict["checkout"];
  store: PublicStore | null;
  state: RatesState;
  selected: string | null;
  onSelect: (key: string) => void;
  onRetry: () => void;
  hasArea: boolean;
  error?: string;
  errorId: string;
}) {
  const note = store && store.packaging_tare_g > 0 ? fmt(t.packagingNote, { tare: store.packaging_tare_g }) : t.packagingNoteNone;
  const wa = store ? whatsappLink(store.whatsapp_number, t.manualMessage) : null;
  return (
    <fieldset id="shipping-group" tabIndex={-1} aria-describedby={error ? errorId : undefined} className="min-w-0 space-y-3 outline-none">
      <legend className="mb-1 text-sm text-bean">{t.shippingLegend}</legend>
      <p className="text-sm text-muted">{note}</p>
      <div role="status" className="text-sm text-muted empty:hidden">
        {!hasArea && t.shippingNeedArea}
        {hasArea && state.status === "loading" && t.shippingLoading}
        {hasArea && state.status === "ok" && state.rates.length === 0 && !state.manual && t.shippingEmpty}
      </div>
      {hasArea && (state.status === "failed" || state.status === "limited" || state.status === "slow") && (
        <div className="space-y-2">
          <p role="alert" className="text-sm text-bean">{state.status === "limited" ? t.shippingLimited : state.status === "slow" ? t.shippingNoAnswer : t.shippingFailed}</p>
          <button type="button" onClick={onRetry} className="inline-flex min-h-11 items-center rounded-lg border border-sand bg-white px-4 text-sm font-medium text-bean hover:border-bean">
            {t.shippingRetry}
          </button>
        </div>
      )}
      {hasArea && state.status === "ok" && state.manual && (
        <div className="space-y-2 border-l-2 border-clay py-1 pl-4">
          <p className="font-medium text-bean">{t.manualTitle}</p>
          <p className="text-sm text-muted">{t.manualText}</p>
          {wa && (
            <a href={wa} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center rounded-lg bg-bean px-4 text-sm font-medium text-cream hover:bg-clay-dark">
              {t.manualButton}
            </a>
          )}
        </div>
      )}
      {hasArea && state.status === "ok" && state.rates.length > 0 && (
        <div className="divide-y divide-sand border-y border-sand">
          {state.rates.map((r) => {
            const key = rateKey(r);
            const promise = promiseText(r.class, store, t);
            return (
              <label key={key} className="flex min-h-11 cursor-pointer gap-3 px-1 py-4 has-[:checked]:bg-white">
                <input type="radio" name="shipping" value={key} checked={selected === key} onChange={() => onSelect(key)} className="mt-1 size-5 shrink-0 accent-clay" />
                <span className="min-w-0 flex-1 space-y-1">
                  <span className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                    <span className="font-medium text-bean">
                      {r.courier} {r.service}
                    </span>
                    <span className={`${mono} text-bean`}>{formatRupiah(r.cost_idr, lang)}</span>
                  </span>
                  <span className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-muted">
                    <span className="rounded-full border border-sand px-2 py-0.5 text-xs text-bean">{r.class === "INSTANT" ? t.classInstant : t.classRegular}</span>
                    {r.is_fallback && <span className="rounded-full border border-clay-dark px-2 py-0.5 text-xs text-clay-dark">{t.fallbackTag}</span>}
                    {r.etd_text && <span>{fmt(t.etd, { etd: localizeEtd(r.etd_text, lang) })}</span>}
                    <span>{fmt(t.shipsOn, { date: formatShipDate(r.est_ship_date, intlTag[lang]) })}</span>
                  </span>
                  {promise && <span className="block text-xs text-muted">{promise}</span>}
                </span>
              </label>
            );
          })}
        </div>
      )}
      {error && <p id={errorId} className="text-sm text-red-700">{error}</p>}
    </fieldset>
  );
}
