"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { flushSync } from "react-dom";
import { ShopError } from "@/lib/api/checkout";
import { claimPayment, fetchOrder, undoClaim, type OrderResult } from "@/lib/api/order";
import type { Dict } from "@/lib/i18n/dict";
import { formatShipDate } from "@/lib/checkout";
import { fmt, intlTag, localePath, type Locale } from "@/lib/i18n";
import { phaseOf, type OrderView } from "@/lib/order";
import { ExpiredColumn, PaymentColumn, useStore, type Actions } from "./payment";
import { OrderAside, StatusBadge } from "./parts";
import { TrackColumn } from "./tracking";

type Load = { s: "loading" } | { s: "ready"; order: OrderView } | { s: "notfound" } | { s: "limited" } | { s: "error" };

const POLL_MS = 30_000;
const POLL_PAST_DEADLINE_MS = 10_000;

const subscribeSecond = (cb: () => void) => {
  const id = setInterval(cb, 1000);
  return () => clearInterval(id);
};
const secondNow = () => Math.floor(Date.now() / 1000) * 1000;

const title = "font-serif text-3xl font-bold text-bean";

export function OrderPage({ lang, token, t }: { lang: Locale; token: string; t: Dict["order"] }) {
  const [load, setLoad] = useState<Load>({ s: "loading" });
  const [skew, setSkew] = useState(0);
  const [acting, setActing] = useState<Actions["acting"]>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const busy = useRef(false);
  const fired = useRef(new Set<string>());
  const clock = useSyncExternalStore(subscribeSecond, secondNow, () => 0);
  const now = clock > 0 ? clock + skew : 0;

  const apply = useCallback((r: OrderResult) => {
    setSkew(r.skew);
    setLoad({ s: "ready", order: r.order });
  }, []);

  const fail = useCallback((err: unknown) => {
    const status = err instanceof ShopError ? err.status : 0;
    setLoad((cur) => (cur.s === "ready" ? cur : status === 404 || status === 400 ? { s: "notfound" } : status === 429 ? { s: "limited" } : { s: "error" }));
  }, []);

  // A refresh that fails never replaces an order already on screen.
  const reload = useCallback(() => fetchOrder(token).then(apply, fail), [token, apply, fail]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const order = load.s === "ready" ? load.order : null;
  const phase = order ? phaseOf(order.status) : null;
  const watching = order !== null && order.status !== "COMPLETED" && order.status !== "REFUNDED";
  const pastDeadline = order !== null && phase === "pay" && now > 0 && Date.parse(order.expires_at) <= now;
  const store = useStore(phase === "expired" || (order !== null && order.bank_accounts.length === 0));

  useEffect(() => {
    if (!watching) return;
    const tick = () => !document.hidden && void reload();
    const id = setInterval(tick, pastDeadline ? POLL_PAST_DEADLINE_MS : POLL_MS);
    document.addEventListener("visibilitychange", tick);
    return () => {
      clearInterval(id);
      document.removeEventListener("visibilitychange", tick);
    };
  }, [watching, pastDeadline, reload]);

  // Each server deadline that passes on screen triggers one refresh, so buttons follow the API's claim state.
  useEffect(() => {
    if (!order || now === 0) return;
    for (const d of [order.claim.undo_deadline, order.claim.next_claim_at]) {
      if (d && Date.parse(d) <= now && !fired.current.has(d)) {
        fired.current.add(d);
        void reload();
      }
    }
  }, [order, now, reload]);

  async function run(kind: "claim" | "undo", call: () => Promise<OrderResult>, focusId: string) {
    if (busy.current) return;
    busy.current = true;
    setActing(kind);
    setActionError(null);
    try {
      const r = await call();
      flushSync(() => apply(r));
      document.getElementById(focusId)?.focus();
    } catch (err) {
      if (err instanceof ShopError) {
        setActionError(err.status === 429 ? "rate_limited" : err.status === 0 ? "network" : err.code);
        if (err.status === 409 || err.status === 404) void reload();
      } else setActionError("unknown");
    } finally {
      busy.current = false;
      setActing(null);
    }
  }

  const actions: Actions = {
    acting,
    error: actionError,
    onClaim: (body) => void run("claim", () => claimPayment(token, body), "review-title"),
    onUndo: () => void run("undo", () => undoClaim(token), "order-status"),
  };

  if (load.s === "notfound") {
    return (
      <div className="min-h-[24rem]">
        <h1 className={title}>{t.notFound.title}</h1>
        <p className="mt-3 max-w-prose text-bean">{t.notFound.body}</p>
        <p className="mt-6 flex flex-wrap gap-x-6">
          <Link href={localePath(lang, "/cek-pesanan")} className="inline-flex min-h-11 items-center font-medium text-clay-dark underline">{t.notFound.check}</Link>
          <Link href={localePath(lang, "/coffee")} className="inline-flex min-h-11 items-center font-medium text-clay-dark underline">{t.notFound.shop}</Link>
        </p>
      </div>
    );
  }

  if (!order) {
    return (
      <div className="min-h-[32rem]">
        <h1 className={title}>{t.title}</h1>
        {load.s === "loading" ? (
          <div aria-busy="true">
            <p role="status" className="mt-3 text-bean">{t.loading}</p>
            <div aria-hidden className="mt-8 grid gap-10 lg:grid-cols-[1fr_20rem]">
              <div className="h-56 rounded-2xl bg-surface motion-safe:animate-pulse" />
              <div className="h-56 rounded-2xl bg-surface motion-safe:animate-pulse" />
            </div>
          </div>
        ) : (
          <div className="mt-3 space-y-4">
            <p role="alert" className="text-bean">{load.s === "limited" ? t.error.limited : t.error.network}</p>
            <button
              type="button"
              onClick={() => {
                setLoad({ s: "loading" });
                void reload();
              }}
              className="inline-flex min-h-12 items-center justify-center rounded-lg bg-bean px-6 font-medium text-cream hover:bg-clay-dark"
            >
              {t.retry}
            </button>
          </div>
        )}
      </div>
    );
  }

  return (
    <div>
      <h1 className={title}>{t.title}</h1>
      <div id="order-status" tabIndex={-1} className="mt-3 scroll-mt-24 space-y-2 outline-none">
        <p className="flex flex-wrap items-center gap-x-3 gap-y-2">
          <StatusBadge status={order.status} t={t} />
          <span className="text-sm text-muted">{t.number}</span>
          <span data-testid="order-number" className="font-mono tabular-nums text-bean">{order.order_number}</span>
        </p>
        <p className="text-bean">{t.hint[order.status]}</p>
        {(order.status === "PAID" || order.status === "PROCESSING") && order.est_ship_date && (
          <p className="font-medium text-bean">{fmt(t.track.estShip, { date: formatShipDate(order.est_ship_date, intlTag[lang]) })}</p>
        )}
        {phase === "pay" && <p className="text-sm text-muted">{t.lead}</p>}
      </div>
      <div className="mt-8 grid gap-10 lg:grid-cols-[1fr_20rem]">
        {phase === "pay" && <PaymentColumn o={order} t={t} lang={lang} now={now} a={actions} store={store} />}
        {phase === "expired" && <ExpiredColumn o={order} t={t} now={now} a={actions} store={store} />}
        {phase === "track" && <TrackColumn o={order} t={t} lang={lang} />}
        <OrderAside o={order} t={t} lang={lang} showPayment={phase === "track"} />
      </div>
    </div>
  );
}
