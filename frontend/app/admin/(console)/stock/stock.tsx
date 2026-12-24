"use client";

import { useEffect, useMemo, useState } from "react";
import { type InventoryReport, adminAdjustStock, adminInventoryReport } from "@/lib/api/admin";
import { formatGrams, formatNumber } from "@/lib/format";
import { formatShipDate } from "@/lib/admin-dashboard";
import { fmt } from "@/lib/i18n";
import { buildAdjustInput, totalsByProduct } from "@/lib/inventory-form";
import { useT } from "../../i18n";
import { Field } from "../settings/fields";
import { Done, Select, Summary, TextArea, messagesFor, panel, primaryBtn, useInvForm } from "../inventory-ui";

const th = "px-2 py-2 text-left text-xs font-normal text-muted";
const td = "px-2 py-2 align-top";
const mono = "font-mono tabular-nums text-bean";
// Below md a row becomes a two-column block whose cells carry their column name (data-label).
const stacked = "max-md:flex max-md:flex-col max-md:px-0 max-md:py-0 max-md:text-left max-md:before:font-sans max-md:before:text-xs max-md:before:font-normal max-md:before:text-muted max-md:before:content-[attr(data-label)]";

type Col<R> = { label: string; num?: boolean; mono?: boolean; head?: boolean; cell: (r: R) => React.ReactNode };

function DataTable<R>({ id, title, hint, cols, rows, rowKey, minW }: { id: string; title: string; hint?: string; cols: Col<R>[]; rows: R[]; rowKey: (r: R) => string; minW: string }) {
  return (
    <section className="space-y-2">
      <h2 id={id} className="scroll-mt-16 font-medium text-bean">{title}</h2>
      {hint && <p className="text-sm text-muted">{hint}</p>}
      <div role="region" aria-labelledby={id} tabIndex={0} className="overflow-x-auto border-y border-sand">
        <table role="table" aria-labelledby={id} className={`w-full text-sm max-md:block ${minW}`}>
          <thead role="rowgroup" className="max-md:sr-only">
            <tr role="row">
              {cols.map((c) => (
                <th key={c.label} role="columnheader" scope="col" className={`${th} ${c.num ? "text-right" : ""}`}>{c.label}</th>
              ))}
            </tr>
          </thead>
          <tbody role="rowgroup" className="max-md:block">
            {rows.map((r) => (
              <tr key={rowKey(r)} role="row" className="border-t border-sand max-md:grid max-md:grid-cols-2 max-md:gap-x-4 max-md:gap-y-1 max-md:py-3">
                {cols.map((c) =>
                  c.head ? (
                    <th key={c.label} role="rowheader" scope="row" className={`${td} text-left font-medium text-bean max-md:col-span-2 max-md:p-0`}>{c.cell(r)}</th>
                  ) : (
                    <td key={c.label} role="cell" data-label={c.label} className={`${td} ${c.num ? "text-right" : ""} ${c.num || c.mono ? mono : ""} ${stacked}`}>{c.cell(r)}</td>
                  ),
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

export function Stock() {
  const { lang, t } = useT();
  const i = t.admin.inventory;
  const s = i.stock;
  const [includeEmpty, setIncludeEmpty] = useState(false);
  const [reload, setReload] = useState(0);
  const [data, setData] = useState<{ report: InventoryReport } | null>(null);
  const [failed, setFailed] = useState(false);
  const [batchId, setBatchId] = useState("");
  const form = useInvForm(i);
  const messages = messagesFor(form.errors, i, lang);

  useEffect(() => {
    let current = true;
    adminInventoryReport(includeEmpty).then(
      (report) => {
        if (!current) return;
        setFailed(false);
        setData({ report });
      },
      () => current && setFailed(true),
    );
    return () => {
      current = false;
    };
  }, [includeEmpty, reload]);

  const view = useMemo(() => {
    if (!data) return null;
    const batches = [...data.report.batches].sort((a, b) => a.roast_date.localeCompare(b.roast_date));
    return { rows: batches.map((b) => ({ b })), products: totalsByProduct(batches) };
  }, [data]);

  const n = (v: number) => formatNumber(v, lang);
  const none = "–";
  const selected = view?.rows.find((r) => r.b.batch_id === batchId)?.b;

  async function onAdjust(ev: React.FormEvent<HTMLFormElement>) {
    ev.preventDefault();
    const el = ev.currentTarget;
    let after = "";
    const ok = await form.run(
      el,
      buildAdjustInput(new FormData(el), selected ? selected.on_hand_g : Number.POSITIVE_INFINITY),
      async (csrf, input) => {
        const st = await adminAdjustStock(csrf, input);
        after = fmt(s.recorded, { onHand: n(st.on_hand_g), available: n(st.available_g) });
      },
      "",
    );
    if (ok) {
      form.setDone(after);
      el.reset();
      setBatchId("");
      setReload((x) => x + 1);
    }
  }

  return (
    <div className="space-y-6">
      <header className="space-y-1">
        <h1 className="font-serif text-2xl font-bold text-bean">{s.title}</h1>
        <p className="text-sm text-muted">{s.intro}</p>
      </header>

      {failed && <p role="alert" className="text-sm text-red-700">{i.loadError}</p>}
      {!view && !failed && <p className="text-muted">{t.admin.loading}</p>}

      {view && data && (
        <>
          <nav aria-label={s.jumpLabel} className="flex flex-wrap gap-x-5 text-sm">
            {[...(view.products.length > 0 ? ([["stock-products", s.jumpProducts], ["stock-batches", s.jumpBatches]] as const) : []), ["adjust-form", s.jumpAdjust], ["stock-lots", s.jumpLots]].map(([target, text]) => (
              <a key={target} href={`#${target}`} className="inline-flex min-h-11 items-center text-bean underline hover:text-clay">{text}</a>
            ))}
          </nav>

          <label className="flex min-h-11 items-center gap-3 text-sm text-bean">
            <input type="checkbox" name="include_empty" checked={includeEmpty} onChange={(e) => setIncludeEmpty(e.target.checked)} className="h-6 w-6 shrink-0 accent-bean" />
            {s.showEmpty}
          </label>

          {view.products.length === 0 ? (
            <p className="border-y border-sand py-8 text-center text-muted">{s.noBatches}</p>
          ) : (
            <>
              <DataTable
                id="stock-products"
                title={s.perProduct}
                minW="md:min-w-[34rem]"
                rows={view.products}
                rowKey={(p) => p.product_id}
                cols={[
                  { label: s.productCol, head: true, cell: (p) => p.product_name },
                  { label: s.batchesCol, num: true, cell: (p) => n(p.batches) },
                  { label: s.greenCol, num: true, cell: (p) => formatGrams(p.green_g, lang) },
                  { label: s.roastedCol, num: true, cell: (p) => formatGrams(p.roasted_g, lang) },
                  { label: s.onHand, num: true, cell: (p) => formatGrams(p.on_hand_g, lang) },
                  { label: s.reserved, num: true, cell: (p) => formatGrams(p.reserved_g, lang) },
                  { label: s.available, num: true, cell: (p) => formatGrams(p.available_g, lang) },
                ]}
              />
              <DataTable
                id="stock-batches"
                title={s.batchesTitle}
                hint={s.batchesHint}
                minW="md:min-w-[64rem]"
                rows={view.rows}
                rowKey={(r) => r.b.batch_id}
                cols={[
                  { label: s.productCol, head: true, cell: (r) => r.b.product_name },
                  { label: s.roastDate, mono: true, cell: (r) => formatShipDate(r.b.roast_date, lang) },
                  { label: s.greenIn, num: true, cell: (r) => formatGrams(r.b.green_g, lang) },
                  { label: s.roastedOut, num: true, cell: (r) => formatGrams(r.b.roasted_g, lang) },
                  { label: s.shrink, num: true, cell: (r) => (r.b.shrink_pct_actual === null ? none : `${n(r.b.shrink_pct_actual)}%`) },
                  { label: s.greenCost, num: true, cell: (r) => n(r.b.cost_idr) },
                  { label: s.costPerKg, num: true, cell: (r) => n(r.b.cost_per_kg_roasted_idr) },
                  { label: s.onHand, num: true, cell: (r) => formatGrams(r.b.on_hand_g, lang) },
                  { label: s.reserved, num: true, cell: (r) => formatGrams(r.b.reserved_g, lang) },
                  { label: s.available, num: true, cell: (r) => formatGrams(r.b.available_g, lang) },
                ]}
              />
            </>
          )}

          <section aria-labelledby="adjust-form" className={panel}>
            <div className="space-y-1">
              <h2 id="adjust-form" className="scroll-mt-16 font-medium text-bean">{s.adjustTitle}</h2>
              <p className="text-sm text-muted">{s.adjustHint}</p>
            </div>
            <form method="post" onSubmit={onAdjust} onChange={form.onChange} noValidate className="space-y-4">
              <Select name="batch_id" text={s.batch} messages={messages} onChange={setBatchId}>
                <option value="">{s.batchPlaceholder}</option>
                {view.rows.map(({ b }) => (
                  <option key={b.batch_id} value={b.batch_id}>{fmt(s.batchOption, { product: b.product_name, date: formatShipDate(b.roast_date, lang), onHand: n(b.on_hand_g) })}</option>
                ))}
              </Select>
              <fieldset className="grid gap-x-6 sm:grid-cols-2">
                <legend className="text-sm text-bean">{s.action}</legend>
                {(
                  [
                    ["remove", s.remove, s.removeHint],
                    ["add", s.add, s.addHint],
                  ] as const
                ).map(([value, text, hint]) => (
                  <label key={value} className="flex min-h-11 items-center gap-3 text-sm text-bean">
                    <input type="radio" name="direction" value={value} defaultChecked={value === "remove"} className="h-6 w-6 shrink-0 accent-bean" />
                    <span>{text} <span className="text-muted">({hint})</span></span>
                  </label>
                ))}
              </fieldset>
              <Field name="grams" text={s.amount} messages={messages} type="number" defaultValue="" className="sm:max-w-xs" attrs={{ min: 1, max: 1000000, step: 1, required: true }} />
              <TextArea name="reason" text={s.reason} hint={s.reasonHint} messages={messages} />
              <div className="flex flex-wrap items-center gap-3">
                <button type="submit" disabled={form.busy} className={primaryBtn}>{form.busy ? i.saving : s.record}</button>
                <Done text={form.done} />
              </div>
              <Summary text={form.summary} />
            </form>
          </section>

          {data.report.lots.length === 0 ? (
            <section aria-labelledby="stock-lots" className="space-y-2">
              <h2 id="stock-lots" className="scroll-mt-16 font-medium text-bean">{s.lotsTitle}</h2>
              <p className="border-y border-sand py-6 text-center text-muted">{s.noLots}</p>
            </section>
          ) : (
            <DataTable
              id="stock-lots"
              title={s.lotsTitle}
              minW="md:min-w-[34rem]"
              rows={data.report.lots}
              rowKey={(l) => l.lot_id}
              cols={[
                { label: s.supplier, head: true, cell: (l) => l.supplier },
                { label: s.received, mono: true, cell: (l) => formatShipDate(l.received_at, lang) },
                { label: s.weight, num: true, cell: (l) => formatGrams(l.weight_g, lang) },
                { label: s.used, num: true, cell: (l) => formatGrams(l.committed_g, lang) },
                { label: s.left, num: true, cell: (l) => formatGrams(l.remaining_g, lang) },
              ]}
            />
          )}
        </>
      )}
    </div>
  );
}
