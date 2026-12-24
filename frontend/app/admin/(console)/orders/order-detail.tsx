"use client";

import { ArrowLeft, TriangleAlert } from "lucide-react";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { ApiError, adminGetOrder } from "@/lib/api/admin";
import { type AdminOrder, displayPhone, formatAdminTime } from "@/lib/admin-orders";
import { formatShipDate } from "@/lib/admin-dashboard";
import { localizeEtd, whatsappLink } from "@/lib/checkout";
import { formatGrams, formatRupiah } from "@/lib/format";
import { formatPoint, mapLink } from "@/lib/map-pin";
import { fmt } from "@/lib/i18n";
import { useT } from "../../i18n";
import { ghostBtn } from "../inventory-ui";
import { ActionPanel, AddressForm, ShipForm } from "./order-actions";
import { StatusBadge, mono } from "./order-ui";

const section = "space-y-2 border-t border-sand pt-4";
const h2 = "font-medium text-bean";

function Row({ k, children, strong }: { k: string; children: React.ReactNode; strong?: boolean }) {
  return (
    <div className="flex items-baseline justify-between gap-4 py-0.5 text-sm">
      <dt className="shrink-0 text-muted">{k}</dt>
      <dd className={`min-w-0 break-words text-right ${strong ? "font-medium" : ""} text-bean`}>{children}</dd>
    </div>
  );
}

/** The buyer's number with a +, opening a WhatsApp chat when it looks like a real number. */
function Phone({ raw, label }: { raw: string; label: string }) {
  const href = whatsappLink(raw);
  const text = displayPhone(raw);
  if (!href) return <span className={mono}>{text}</span>;
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" className={`${mono} inline-flex min-h-11 items-center text-clay underline`}>
      {text}
      <span className="sr-only">, {label}</span>
    </a>
  );
}

export function OrderDetail({ id }: { id: string }) {
  const { lang, t } = useT();
  const o = t.admin.orders;
  const d = o.detail;
  const [state, setState] = useState<{ order: AdminOrder | null; error: "notFound" | "load" | null; loading: boolean }>({ order: null, error: null, loading: true });
  const [reload, setReload] = useState(0);
  const [editing, setEditing] = useState<"address" | "tracking" | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const noticeRef = useRef<HTMLParagraphElement>(null);

  useEffect(() => {
    let current = true;
    adminGetOrder(id).then(
      (order) => current && setState({ order, error: null, loading: false }),
      (e) => current && setState({ order: null, error: e instanceof ApiError && e.status === 404 ? "notFound" : "load", loading: false }),
    );
    return () => {
      current = false;
    };
  }, [id, reload]);

  const back = (
    <Link href="/admin/orders" className="inline-flex min-h-11 items-center gap-1.5 text-sm text-clay underline">
      <ArrowLeft aria-hidden size={16} />
      {d.back}
    </Link>
  );
  const order = state.order;
  if (!order) {
    return (
      <div className="space-y-4">
        {back}
        {!state.loading && <h1 className="font-serif text-2xl font-bold text-bean">{d.title}</h1>}
        {state.loading && <p className="text-muted">{t.admin.loading}</p>}
        {state.error === "notFound" && <p role="alert" className="text-bean">{d.notFound}</p>}
        {state.error === "load" && (
          <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-red-700">
            <p>{d.loadError}</p>
            <button type="button" onClick={() => { setState({ order: null, error: null, loading: true }); setReload((n) => n + 1); }} className={ghostBtn}>{o.retry}</button>
          </div>
        )}
      </div>
    );
  }

  const rp = (n: number) => formatRupiah(n, lang);
  const { dest_lat: lat, dest_lng: lng } = order.address;
  const pin = typeof lat === "number" && typeof lng === "number" ? { lat, lng } : null;
  const time = (iso: string | null | undefined) => formatAdminTime(iso, lang);
  const updated = (next: AdminOrder, message: string) => {
    flushSync(() => {
      setState({ order: next, error: null, loading: false });
      setEditing(null);
      setNotice(message === o.act.addressDone ? message : null);
    });
    if (message === o.act.addressDone) noticeRef.current?.focus();
  };

  return (
    <div className="space-y-6">
      {back}
      <header className="space-y-1">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <h1 className={`${mono} text-2xl font-bold text-bean`}>{order.order_number}</h1>
          <StatusBadge status={order.status} text={o} />
        </div>
        <p className="text-sm text-muted">{fmt(d.placed, { time: time(order.created_at) })}</p>
      </header>

      {order.amount_duplicates.length > 0 && (
        <section aria-labelledby="dup" className="space-y-2 border-l-4 border-amber-700 bg-amber-50 p-4 text-amber-950">
          <h2 id="dup" className="flex items-center gap-2 font-medium">
            <TriangleAlert aria-hidden size={18} className="shrink-0" />
            {d.duplicate}
          </h2>
          <p className="text-sm">{d.duplicateText}</p>
          <ul className="text-sm">
            {order.amount_duplicates.map((x) => (
              <li key={x.id}>
                <Link href={`/admin/orders/${x.id}`} className="inline-flex min-h-11 items-center underline">
                  <span className={mono}>{x.order_number}</span>&nbsp;({o.status[x.status]}, {time(x.created_at)})
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}

      <div className="grid gap-6 lg:grid-cols-[1fr_20rem]">
        <div className="min-w-0 space-y-6">
          <ActionPanel order={order} onUpdated={updated} />

          <section aria-labelledby="pay" className={section}>
            <h2 id="pay" className={h2}>{d.payment}</h2>
            <p className="text-sm text-muted">{d.transfer}</p>
            <p data-testid="transfer-amount" className={`${mono} text-2xl font-bold text-bean`}>{rp(order.transfer_amount_idr)}</p>
            <dl className="max-w-md">
              <Row k={d.subtotal}><span className={mono}>{rp(order.subtotal_idr)}</span></Row>
              {order.discount_idr > 0 && <Row k={d.discount}><span className={mono}>- {rp(order.discount_idr)}</span></Row>}
              <Row k={d.shippingCost}><span className={mono}>{rp(order.shipping_cost_idr)}</span></Row>
              <Row k={d.uniqueCode}><span className={mono}>{order.unique_code}</span></Row>
              {order.voucher_code && <Row k={d.voucher}><span className={mono}>{order.voucher_code}</span></Row>}
              <Row k={d.expiresAt}>{time(order.expires_at)}</Row>
              {order.paid_at && <Row k={d.paidAt}>{time(order.paid_at)}</Row>}
              {order.claim_count > 0 && (
                <>
                  <Row k={d.claimed}>{time(order.payment_claimed_at)}</Row>
                  <Row k={d.claimCount}><span className={mono}>{order.claim_count}</span></Row>
                  {order.claim_sender_name && <Row k={d.sender}>{order.claim_sender_name}</Row>}
                  {order.claimed_transfer_at && <Row k={d.transferTime}>{time(order.claimed_transfer_at)}</Row>}
                </>
              )}
            </dl>
          </section>

          <section aria-labelledby="items" className={section}>
            <h2 id="items" className={h2}>{d.items}</h2>
            <ul className="divide-y divide-sand text-sm">
              {order.items.map((it, i) => (
                <li key={i} className="flex items-baseline justify-between gap-4 py-2">
                  <p className="min-w-0 break-words text-bean">
                    {it.name} <span className={`${mono} text-muted`}>{formatGrams(it.weight_g, lang)}</span>
                    <span className="block text-muted">{d.qty} <span className={mono}>{it.quantity}</span> × <span className={mono}>{rp(it.unit_price_idr)}</span></span>
                    {it.roast_dates.length > 0 && <span className="block text-muted">{fmt(d.roastDates, { dates: it.roast_dates.map((x) => formatShipDate(x, lang)).join(", ") })}</span>}
                  </p>
                  <p className={`${mono} shrink-0 text-bean`}>{rp(it.line_total_idr)}</p>
                </li>
              ))}
            </ul>
            <p className="text-sm text-muted">{d.weight}: <span className={mono}>{formatGrams(order.total_weight_g, lang)}</span></p>
          </section>

          <section aria-labelledby="buyer" className={section}>
            <h2 id="buyer" className={h2}>{d.buyer}</h2>
            <dl className="max-w-md">
              <Row k={d.name}>{order.customer.name}</Row>
              <Row k={d.phone}><Phone raw={order.customer.phone} label={d.whatsapp} /></Row>
              <Row k={d.email}><span className="break-all">{order.customer.email}</span></Row>
            </dl>
            <div className="pt-1">
              <h3 className="text-sm text-muted">{d.buyerNote}</h3>
              {order.note ? <p className="mt-1 whitespace-pre-wrap break-words border-l-4 border-clay pl-3 text-bean">{order.note}</p> : <p className="text-sm text-muted">{d.noNote}</p>}
            </div>
          </section>

          <section aria-labelledby="addr" className={section}>
            <h2 id="addr" className={h2}>{d.address}</h2>
            <p className="whitespace-pre-wrap break-words text-bean">{order.address.text}</p>
            <p className="text-sm text-muted">{d.postal} <span className={mono}>{order.address.postal_code}</span></p>
            {pin && (
              <p className="text-sm text-muted">
                {d.pin} <span data-testid="order-pin" className={mono}>{formatPoint(pin)}</span>{" "}
                <a href={mapLink(pin)} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center text-clay underline">{d.openMap}</a>
              </p>
            )}
            <p ref={noticeRef} tabIndex={-1} role="status" className={`text-sm text-green-800 outline-none ${notice ? "" : "hidden"}`}>{notice}</p>
            {editing === "address" ? (
              <AddressForm order={order} onSaved={updated} onCancel={() => flushSync(() => setEditing(null))} />
            ) : (
              order.allowed_actions.includes("edit_address") && <button type="button" onClick={() => { setNotice(null); setEditing("address"); }} className={ghostBtn}>{o.act.changeAddress}</button>
            )}
          </section>

          <section aria-labelledby="ship" className={section}>
            <h2 id="ship" className={h2}>{d.shipping}</h2>
            <dl className="max-w-md">
              <Row k={d.chosen}>{order.shipping.courier} {order.shipping.service} ({order.shipping.class})</Row>
              <Row k={d.shippingCost}><span className={mono}>{rp(order.shipping.cost_idr)}</span></Row>
              <Row k={d.etd}>{localizeEtd(order.shipping.etd_text, lang)}</Row>
              {order.est_ship_date && <Row k={d.estShip}><span className={mono}>{formatShipDate(order.est_ship_date, lang)}</span></Row>}
            </dl>
            {order.shipment ? (
              <dl className="max-w-md border-t border-sand pt-2">
                <Row k={d.courier}>{order.shipment.courier}</Row>
                <Row k={d.service}>{order.shipment.service}</Row>
                <Row k={d.tracking} strong><span className={`${mono} break-all`}>{order.shipment.tracking_number}</span></Row>
                <Row k={d.shippedAt}>{time(order.shipment.shipped_at)}</Row>
              </dl>
            ) : (
              <p className="text-sm text-muted">{d.notShipped}</p>
            )}
            {editing === "tracking" ? (
              <ShipForm order={order} mode="edit" onSaved={updated} onCancel={() => flushSync(() => setEditing(null))} />
            ) : (
              order.allowed_actions.includes("edit_shipment") && <button type="button" onClick={() => setEditing("tracking")} className={ghostBtn}>{o.act.editTracking}</button>
            )}
          </section>
        </div>

        <section aria-labelledby="timeline" className={`${section} lg:border-t-0 lg:pt-0`}>
          <h2 id="timeline" className={h2}>{d.timeline}</h2>
          <ol role="list" aria-label={d.timeline} className="space-y-3 border-l border-sand pl-4">
            {order.timeline.map((e, i) => (
              <li key={i} className="space-y-0.5 text-sm">
                <p className="font-medium text-bean">{o.status[e.to_status]}{!e.from_status && <span className="font-normal text-muted"> · {d.created}</span>}</p>
                <p className="text-muted">{d.actor[e.actor]} · {time(e.created_at)}</p>
                {e.note && <p className="whitespace-pre-wrap break-words text-bean">{e.note}</p>}
              </li>
            ))}
          </ol>
        </section>
      </div>
    </div>
  );
}
