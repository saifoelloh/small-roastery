"use client";

import { ChevronRight, TriangleAlert } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import { type Dashboard as DashboardData, adminDashboard, adminListOrders } from "@/lib/api/admin";
import { formatShipDate, quotaLevel, stockLevel } from "@/lib/admin-dashboard";
import { formatAdminTime } from "@/lib/admin-orders";
import { formatNumber } from "@/lib/format";
import { fmt } from "@/lib/i18n";
import { useT } from "../i18n";
import { ghostBtn } from "./inventory-ui";

const section = "space-y-3 border-t border-sand pt-5";
const h2 = "font-medium text-bean";
const mono = "font-mono tabular-nums";
const row = "inline-flex min-h-11 items-center gap-3 rounded-lg border border-sand bg-white px-4 text-bean hover:border-bean";

export function Dashboard() {
  const { lang, t } = useT();
  const d = t.admin.dashboard;
  const [reload, setReload] = useState(0);
  const [res, setRes] = useState<{ reload: number; data: DashboardData | null; toShip: number | null; error: boolean } | null>(null);

  useEffect(() => {
    let current = true;
    // The overview has no count for PROCESSING orders, so the total comes from the orders list; a failure there only blanks that count.
    Promise.all([adminDashboard(), adminListOrders({ status: "PROCESSING", page: 1, size: 1 }).then((p) => p.total, () => null)]).then(
      ([data, toShip]) => current && setRes({ reload, data, toShip, error: false }),
      () => current && setRes((prev) => ({ reload, data: prev?.data ?? null, toShip: prev?.toShip ?? null, error: true })),
    );
    return () => {
      current = false;
    };
  }, [reload]);

  const data = res?.data ?? null;
  const toShip = res?.toShip ?? null;
  const error = !!res?.error && res.reload === reload;
  const g = (n: number) => formatNumber(n, lang);
  const quota = data ? quotaLevel(data.today_quota.used, data.today_quota.cap) : null;

  return (
    <div className="space-y-6">
      <header>
        <h1 className="font-serif text-2xl font-bold text-bean">{d.title}</h1>
        <p className="text-sm text-muted">{d.subtitle}</p>
      </header>

      {error && (
        <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-red-700">
          <p>{d.loadError}</p>
          <button type="button" onClick={() => setReload((n) => n + 1)} className={ghostBtn}>{d.retry}</button>
        </div>
      )}
      {!data && !error && <p className="text-muted">{t.admin.loading}</p>}

      {data && quota && (
        <>
          <section aria-labelledby="dash-action" className={section}>
            <h2 id="dash-action" className={h2}>{d.actionTitle}</h2>
            <ul className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
              {([
                [d.review, data.payment_review_count, "PAYMENT_REVIEW"],
                [d.awaiting, data.awaiting_payment_count, "AWAITING_PAYMENT"],
                [d.toProcess, data.to_process_count, "PAID"],
                [d.toShip, toShip, "PROCESSING"],
              ] as const).map(([label, count, status]) => (
                <li key={status}>
                  <Link href={`/admin/orders?status=${status}`} className={`${row} w-full`}>
                    <span className={`${mono} font-serif text-2xl ${count ? "font-bold" : "text-muted"}`}>{count ?? (
                      <>
                        <span aria-hidden>–</span>
                        <span className="sr-only">{d.countUnavailable}</span>
                      </>
                    )}</span>
                    <span className="min-w-0 flex-1 text-sm">{label}</span>
                    <ChevronRight aria-hidden size={18} className="shrink-0 text-muted" />
                  </Link>
                </li>
              ))}
            </ul>
            {data.products_without_photo > 0 && (
              <p className="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg bg-amber-100 px-4 py-2 text-sm text-amber-900">
                <TriangleAlert aria-hidden size={18} className="shrink-0" />
                <span>{fmt(data.products_without_photo === 1 ? d.noPhotoOne : d.noPhoto, { n: g(data.products_without_photo) })}</span>
                <Link href="/admin/products" className="inline-flex min-h-11 items-center font-medium underline">{d.addPhotos}</Link>
              </p>
            )}
          </section>

          <section aria-labelledby="dash-late" className={section}>
            <h2 id="dash-late" className={h2}>{d.lateTitle}</h2>
            {data.late_shipping.length === 0 ? (
              <p className="text-sm text-muted">{d.lateNone}</p>
            ) : (
              <>
                {data.late_shipping_count > data.late_shipping.length && (
                  <p className="text-sm text-muted">{fmt(d.lateCut, { shown: data.late_shipping.length, total: data.late_shipping_count })}</p>
                )}
                <ul className="divide-y divide-sand border-y border-sand">
                  {data.late_shipping.map((o) => (
                    <li key={o.id}>
                      <Link href={`/admin/orders/${o.id}`} className="flex min-h-11 flex-wrap items-center justify-between gap-x-4 gap-y-0.5 py-2 text-bean hover:underline">
                        <span className={`${mono} font-medium`}>{o.order_number}</span>
                        <span className="text-sm text-muted">
                          {fmt(d.promised, { date: formatShipDate(o.promised_ship_date, lang) })}
                          {o.paid_at ? ` · ${fmt(d.paidAt, { time: formatAdminTime(o.paid_at, lang) })}` : ""}
                        </span>
                      </Link>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </section>

          <section aria-labelledby="dash-quota" className={section}>
            <h2 id="dash-quota" className={h2}>{d.quotaTitle}</h2>
            <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
              <p className={`${mono} text-bean`}>{fmt(d.quotaUsed, { used: g(data.today_quota.used), cap: g(data.today_quota.cap) })}</p>
              {quota.level === "full" ? (
                <span className="inline-flex rounded-full bg-red-100 px-3 py-1 text-xs font-medium text-red-900">{d.quotaFull}</span>
              ) : (
                <p className="text-sm text-muted">{fmt(d.quotaLeft, { left: g(data.today_quota.cap - data.today_quota.used) })}</p>
              )}
            </div>
            <div
              role="progressbar"
              aria-label={d.quotaLabel}
              aria-valuemin={0}
              aria-valuemax={data.today_quota.cap}
              aria-valuenow={Math.min(data.today_quota.used, data.today_quota.cap)}
              className="h-2 overflow-hidden rounded-full bg-sand"
            >
              <div className={`h-full ${quota.level === "full" ? "bg-red-800" : "bg-bean"}`} style={{ width: `${quota.percent}%` }} />
            </div>
            {quota.level === "full" && <p className="text-sm text-muted">{d.quotaFullNote}</p>}
            <Link href="/admin/settings" className="inline-flex min-h-11 items-center text-sm text-clay underline">{d.quotaChange}</Link>
          </section>

          <section aria-labelledby="dash-stock" className={section}>
            <h2 id="dash-stock" className={h2}>{d.stockTitle}</h2>
            {data.roasted_stock.length === 0 ? (
              <p className="text-sm text-muted">{d.stockNone}</p>
            ) : (
              <ul className="divide-y divide-sand border-y border-sand">
                {data.roasted_stock.map((s) => {
                  const level = stockLevel(s.available_g);
                  return (
                    <li key={s.product_id} className="space-y-0.5 py-2">
                      <div className="flex items-center justify-between gap-3">
                        <p className="min-w-0 break-words font-medium text-bean">{s.product_name}</p>
                        {level !== "ok" && (
                          <span className={`inline-flex shrink-0 rounded-full px-3 py-1 text-xs font-medium ${level === "empty" ? "bg-red-100 text-red-900" : "bg-amber-100 text-amber-900"}`}>
                            {level === "empty" ? d.empty : d.low}
                          </span>
                        )}
                      </div>
                      <p className={`${mono} text-sm text-bean`}>{fmt(d.available, { g: g(s.available_g) })}</p>
                      <p className="text-xs text-muted">
                        {fmt(d.onHand, { g: g(s.on_hand_g) })} · {fmt(d.reserved, { g: g(s.reserved_g) })}
                      </p>
                    </li>
                  );
                })}
              </ul>
            )}
            <Link href="/admin/stock" className="inline-flex min-h-11 items-center text-sm text-clay underline">{d.manageStock}</Link>
          </section>
        </>
      )}
    </div>
  );
}
