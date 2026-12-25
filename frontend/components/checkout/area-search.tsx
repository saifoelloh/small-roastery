"use client";

import { useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { ShopError, searchAreas } from "@/lib/api/checkout";
import { AREA_MAX_RESULTS, AREA_MIN_QUERY, type ShippingArea } from "@/lib/checkout";
import type { Dict } from "@/lib/i18n/dict";
import { fmt, plural, type Locale } from "@/lib/i18n";
import { inputCls, labelCls } from "./ui";

// The answer is stamped with the search it belongs to: an answer for an older term or an older try is never shown.
type Answer = { status: "failed" | "limited" | "slow" } | { status: "ok"; items: ShippingArea[] };
type State = ({ term: string; tries: number } & Answer) | null;

export function AreaSearch({ lang, t, area, onPick, error, errorId, whatsapp }: { lang: Locale; t: Dict["checkout"]; area: ShippingArea | null; onPick: (a: ShippingArea | null) => void; error?: string; errorId: string; whatsapp: string | null }) {
  const [q, setQ] = useState("");
  const [tries, setTries] = useState(0);
  const [state, setState] = useState<State>(null);
  const input = useRef<HTMLInputElement>(null);
  const change = useRef<HTMLButtonElement>(null);
  const term = q.trim();
  const long = [...term].length >= AREA_MIN_QUERY;

  useEffect(() => {
    if (!long) return;
    const ac = new AbortController();
    const timer = setTimeout(() => {
      searchAreas(term, ac.signal).then(
        (r) => !ac.signal.aborted && setState({ term, tries, status: "ok", items: r.items.slice(0, AREA_MAX_RESULTS) }),
        (err: unknown) => {
          if (ac.signal.aborted) return;
          const status = err instanceof ShopError ? (err.status === 429 ? "limited" : err.code === "timeout" ? "slow" : "failed") : "failed";
          setState({ term, tries, status });
        },
      );
    }, 300);
    return () => {
      clearTimeout(timer);
      ac.abort();
    };
  }, [term, long, tries]);

  if (area) {
    return (
      <div id="area-q" tabIndex={-1} className="space-y-1 outline-none">
        <p className={labelCls}>{t.areaChosen}</p>
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
          <p id="area-chosen" className="min-w-0 font-medium text-bean">
            {area.name}
            {area.postal_code && !area.name.includes(area.postal_code) && <span className="ml-2 font-mono text-sm font-normal tabular-nums text-muted">{area.postal_code}</span>}
          </p>
          <button
            ref={change}
            aria-describedby="area-chosen"
            type="button"
            onClick={() => {
              onPick(null);
              setState(null);
              requestAnimationFrame(() => input.current?.focus());
            }}
            className="inline-flex min-h-11 items-center rounded-lg px-2 text-sm font-medium text-bean underline hover:text-clay"
          >
            {t.areaChange}
          </button>
        </div>
      </div>
    );
  }

  const current = state?.term === term && state.tries === tries ? state : null;
  const missing = AREA_MIN_QUERY - [...term].length;
  const describedBy = ["area-hint", "area-status", error ? errorId : ""].filter(Boolean).join(" ");
  return (
    <div>
      <label htmlFor="area-q" className={labelCls}>{t.areaLabel}</label>
      <input
        ref={input}
        id="area-q"
        name="area_q"
        type="search"
        autoComplete="off"
        minLength={3}
        maxLength={100}
        enterKeyHint="search"
        spellCheck={false}
        value={q}
        onChange={(e) => setQ(e.target.value)}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className={inputCls}
      />
      <p id="area-hint" className="mt-1 text-xs text-muted">{t.areaHint}</p>
      <div id="area-status" role="status" className="mt-1 text-sm text-muted empty:hidden">
        {term !== "" && !long && plural(lang, t.areaMore, missing)}
        {long && !current && t.areaSearching}
        {current?.status === "failed" && t.areaFailed}
        {current?.status === "slow" && t.areaNoAnswer}
        {current?.status === "limited" && t.areaLimited}
        {current?.status === "ok" && (current.items.length === 0 ? t.areaNone : plural(lang, t.areaCount, current.items.length))}
      </div>
      {(current?.status === "failed" || current?.status === "slow") && (
        <div className="mt-1 flex flex-wrap items-center gap-x-4">
          <button type="button" onClick={() => setTries((n) => n + 1)} className="inline-flex min-h-11 items-center rounded-lg border border-sand bg-white px-4 text-sm font-medium text-bean hover:border-bean">
            {t.areaRetry}
          </button>
          {whatsapp && (
            <a href={whatsapp} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center font-medium text-bean underline hover:text-clay">
              {t.manualButton}
            </a>
          )}
        </div>
      )}
      {error && <p id={errorId} className="mt-1 text-sm text-red-700">{error}</p>}
      {current?.status === "ok" && current.items.length > 0 && (
        <ul className="mt-2 divide-y divide-sand border-y border-sand">
          {current.items.map((a) => (
            <li key={a.id}>
              <button
                type="button"
                aria-label={fmt(t.areaChoose, { name: a.name, city: a.city, province: a.province })}
                onClick={() => {
                  // The list disappears with the clicked button: move focus on at once, not a frame later.
                  flushSync(() => {
                    onPick(a);
                    setQ("");
                  });
                  change.current?.focus();
                }}
                className="flex min-h-11 w-full flex-col items-start justify-center px-1 py-2 text-left hover:bg-white"
              >
                <span className="text-bean">{a.name}</span>
                <span className="text-sm text-muted">
                  {a.city}, {a.province}
                  {a.postal_code && <span className="ml-2 font-mono tabular-nums">{a.postal_code}</span>}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
