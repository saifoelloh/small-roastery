"use client";

import { fmt, type Locale } from "@/lib/i18n";
import { formatWib, timelineLabelKey, type OrderView } from "@/lib/order";
import { CopyButton, h2, type T } from "./parts";

/** PAID to COMPLETED and the refund states: the log as a timeline, oldest first, and the shipment. */
export function TrackColumn({ o, t, lang }: { o: OrderView; t: T; lang: Locale }) {
  const k = t.track;
  const showShipment = o.status === "PAID" || o.status === "PROCESSING" || o.status === "SHIPPED" || o.status === "COMPLETED";
  const last = o.timeline.length - 1;
  return (
    <div data-testid="track-column" className="space-y-8">
      {showShipment && (
        <section data-testid="shipment" aria-labelledby="resi-h" className="border-t border-sand pt-6">
          <h2 id="resi-h" className={h2}>{k.resiTitle}</h2>
          {o.shipment ? (
            <div className="mt-3 space-y-1">
              <div className="flex items-center justify-between gap-3">
                <p data-testid="tracking-number" className="min-w-0 flex-1 select-all break-all font-mono text-lg tabular-nums text-bean">{o.shipment.tracking_number}</p>
                <CopyButton text={o.shipment.tracking_number} label={t.pay.copyNumber} doneLabel={t.pay.copied} ariaLabel={k.copyResi} />
              </div>
              <p className="text-bean">{o.shipment.courier} {o.shipment.service}</p>
              <p className="text-sm text-muted">{fmt(k.shippedAt, { when: formatWib(o.shipment.shipped_at, lang) })}</p>
            </div>
          ) : (
            <p className="mt-3 text-bean">{k.resiNone}</p>
          )}
        </section>
      )}
      <section aria-labelledby="timeline-h" className="border-t border-sand pt-6">
        <h2 id="timeline-h" className={h2}>{k.timelineTitle}</h2>
        <ol aria-labelledby="timeline-h" className="mt-4 ml-1 space-y-5 border-l border-sand">
          {o.timeline.map((e, i) => (
            <li key={`${e.created_at}-${i}`} className="relative pl-6">
              <span aria-hidden className={`absolute top-1.5 -left-[5px] size-2.5 rounded-full ${i === last ? "bg-clay" : "bg-sand"}`} />
              <p className={`text-bean ${i === last ? "font-medium" : ""}`}>{t.events[timelineLabelKey(e)]}</p>
              <time dateTime={e.created_at} className="font-mono text-sm tabular-nums text-muted">{formatWib(e.created_at, lang)}</time>
            </li>
          ))}
        </ol>
      </section>
    </div>
  );
}
