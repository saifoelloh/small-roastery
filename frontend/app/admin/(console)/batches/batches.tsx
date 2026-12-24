"use client";

import { SearchX } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { Pagination } from "@/components/pagination";
import { parsePage } from "@/lib/admin-list-query";
import { ApiError, type Batch, type BatchStatus, type GreenLot, type Paged, adminCancelBatch, adminCompleteBatch, adminListBatches, adminListGreenLots, adminListProducts, adminPlanBatch, fetchAll } from "@/lib/api/admin";
import { formatGrams, formatNumber, formatRupiah } from "@/lib/format";
import { formatShipDate } from "@/lib/admin-dashboard";
import { localizeApiMessage } from "@/lib/api-error";
import { fmt } from "@/lib/i18n";
import { buildCompleteInput, buildPlanInput, oldestLotWithGreen, shrinkNeedsConfirm, shrinkPercent, todayJakarta } from "@/lib/inventory-form";
import { pageCount, pageRange } from "@/lib/pagination";
import { useT } from "../../i18n";
import { useAdminSession } from "../../session-context";
import { Field } from "../settings/fields";
import { Done, type Inv, Select, Summary, dd, ghostBtn, messagesFor, panel, primaryBtn, tabLink, useInvForm } from "../inventory-ui";
import { wholeNumber } from "@/lib/number-input";

const STATUSES: BatchStatus[] = ["PLANNED", "ROASTED", "CANCELLED"];
const parseStatus = (v: string | null): BatchStatus | undefined => STATUSES.find((s) => s === v);

const href = (status: BatchStatus | undefined, page: number) => {
  const p = new URLSearchParams();
  if (status) p.set("status", status);
  if (page > 1) p.set("page", String(page));
  const s = p.toString();
  return s ? `/admin/batches?${s}` : "/admin/batches";
};

type Product = { id: string; name: string };

export function Batches() {
  const { lang, t } = useT();
  const i = t.admin.inventory;
  const b = i.batches;
  const sp = useSearchParams();
  const status = parseStatus(sp.get("status"));
  const page = parsePage(sp.get("page"));
  const [reload, setReload] = useState(0);
  const [res, setRes] = useState<{ key: string; data: Paged<Batch> | null; error: boolean } | null>(null);
  const [options, setOptions] = useState<{ lots: GreenLot[]; products: Product[] } | null>(null);
  const [picked, setPicked] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const form = useInvForm(i);
  const messages = messagesFor(form.errors, i, lang);

  const key = `${href(status, page)}#${reload}`;
  useEffect(() => {
    let current = true;
    adminListBatches(status, page).then(
      (data) => current && setRes({ key, data, error: false }),
      () => current && setRes((prev) => ({ key, data: prev?.data ?? null, error: true })),
    );
    return () => {
      current = false;
    };
  }, [status, page, key]);

  useEffect(() => {
    let current = true;
    Promise.all([
      fetchAll((n) => adminListGreenLots(undefined, n, 100)),
      fetchAll((n) => adminListProducts({ status: "active", sort: "name", page: n, size: 100 })),
    ]).then(
      ([lots, products]) => current && setOptions({ lots: lots.filter((l) => l.remaining_g > 0), products: products.map((p) => ({ id: p.id, name: p.name })) }),
      () => current && setOptions({ lots: [], products: [] }),
    );
    return () => {
      current = false;
    };
  }, [reload]);

  // The oldest lot with green left is preselected until the owner picks one (a pick of "none" is kept too).
  const lotId = picked ?? (options ? (oldestLotWithGreen(options.lots)?.id ?? "") : "");
  const lot = options?.lots.find((l) => l.id === lotId);
  const data = res?.data ?? null;
  const loading = res?.key !== key;
  const last = data ? pageCount(data.total, data.page_size) : 1;
  const range = data ? pageRange(data.page, data.page_size, data.total, data.items.length) : { from: 0, to: 0 };

  async function onPlan(ev: React.FormEvent<HTMLFormElement>) {
    ev.preventDefault();
    const el = ev.currentTarget;
    if (await form.run(el, buildPlanInput(new FormData(el), lot?.remaining_g ?? 0), adminPlanBatch, b.planned)) {
      el.reset();
      setPicked(null);
      setReload((n) => n + 1);
    }
  }

  return (
    <div className="space-y-6">
      <header className="space-y-1">
        <h1 className="font-serif text-2xl font-bold text-bean">{b.title}</h1>
        <p className="text-sm text-muted">{b.intro}</p>
      </header>

      <section aria-labelledby="plan-form" className={panel}>
        <h2 id="plan-form" className="font-medium text-bean">{b.planTitle}</h2>
        {options && options.lots.length === 0 && <p className="text-sm text-muted">{b.noLots}</p>}
        <form method="post" onSubmit={onPlan} onChange={form.onChange} noValidate className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Select key={reload} name="green_lot_id" text={b.lot} messages={messages} value={lotId} onChange={setPicked} hint={lot ? fmt(b.lotLeft, { left: formatNumber(lot.remaining_g, lang) }) : undefined}>
              <option value="">{b.lotPlaceholder}</option>
              {options?.lots.map((l) => (
                <option key={l.id} value={l.id}>{fmt(b.lotOption, { supplier: l.supplier, left: formatNumber(l.remaining_g, lang) })}</option>
              ))}
            </Select>
            <Select name="product_id" text={b.product} messages={messages}>
              <option value="">{b.productPlaceholder}</option>
              {options?.products.map((p) => (
                <option key={p.id} value={p.id}>{p.name}</option>
              ))}
            </Select>
            <Field name="green_g" text={b.greenG} messages={messages} type="number" defaultValue="" attrs={{ min: 1, max: 1000000, step: 1, required: true }} />
            <Field name="planned_for" text={b.plannedFor} messages={messages} type="date" defaultValue={todayJakarta()} attrs={{ required: true }} />
          </div>
          <Field name="profile" text={b.profile} messages={messages} defaultValue="" attrs={{ maxLength: 120, autoComplete: "off" }} />
          <div className="flex flex-wrap items-center gap-3">
            <button type="submit" disabled={form.busy} className={primaryBtn}>{form.busy ? i.saving : b.plan}</button>
            <Done text={form.done} />
          </div>
          <Summary text={form.summary} />
        </form>
      </section>

      <section aria-labelledby="batch-list" className="space-y-3">
        <h2 id="batch-list" className="font-medium text-bean">{b.listTitle}</h2>
        <nav aria-label={b.statusLabel} className="flex flex-wrap gap-2">
          {[undefined, ...STATUSES].map((s) => (
            <Link key={s ?? "all"} href={href(s, 1)} replace scroll={false} aria-current={status === s ? "page" : undefined} className={tabLink(status === s)}>
              {b.tabs[s ?? "all"]}
            </Link>
          ))}
        </nav>
        <Done text={notice} />
        {res?.error && !loading && <p role="alert" className="text-sm text-red-700">{i.loadError}</p>}
        {!data && !res?.error && <p className="text-muted">{t.admin.loading}</p>}
        {data && (
          <div aria-busy={loading} className={loading ? "opacity-60 transition-opacity" : "transition-opacity"}>
            {data.total > 0 && <p role="status" className="mb-1 text-sm text-muted">{fmt(b.showing, { ...range, total: data.total })}</p>}
            {data.items.length === 0 ? (
              <div className="flex flex-col items-center border-y border-sand px-4 py-10 text-center text-muted">
                <SearchX aria-hidden size={28} className="mb-2" />
                <p>{data.total > 0 ? b.pageEmpty : status ? b.emptyFilter : b.empty}</p>
                {data.total > 0 && <Link href={href(status, last)} className="mt-2 inline-flex min-h-11 items-center text-clay underline">{b.goLast}</Link>}
              </div>
            ) : (
              <ul aria-label={b.listTitle} className="divide-y divide-sand border-y border-sand">
                {data.items.map((batch) => (
                  <BatchItem key={batch.id} batch={batch} i={i} onChanged={(msg) => { setNotice(msg); setReload((n) => n + 1); }} />
                ))}
              </ul>
            )}
            <Pagination page={data.page} last={last} t={t.pagination} hrefFor={(n) => href(status, n)} jump={{ action: "/admin/batches", hidden: status ? { status } : {} }} />
          </div>
        )}
      </section>
    </div>
  );
}

function BatchItem({ batch, i, onChanged }: { batch: Batch; i: Inv; onChanged: (message: string) => void }) {
  const { lang, t } = useT();
  const b = i.batches;
  const csrf = useAdminSession().csrf_token;
  const [mode, setMode] = useState<"idle" | "complete" | "cancel">("idle");
  const [roasted, setRoasted] = useState("");
  const [asking, setAsking] = useState(false);
  const [cancelError, setCancelError] = useState<string | null>(null);
  const [cancelling, setCancelling] = useState(false);
  const titleRef = useRef<HTMLParagraphElement>(null);
  const form = useInvForm(i);
  const messages = messagesFor(form.errors, i, lang);
  const n = (v: number) => formatNumber(v, lang);
  const live = shrinkPercent(batch.green_g, roasted.trim() === "" ? Number.NaN : wholeNumber(roasted));

  async function onComplete(ev: React.FormEvent<HTMLFormElement>) {
    ev.preventDefault();
    const el = ev.currentTarget;
    const built = buildCompleteInput(new FormData(el), batch.green_g);
    // Completing cannot be undone: a result far from the expected shrink needs a second click.
    if ("input" in built && !asking && shrinkNeedsConfirm(batch.green_g, built.input.roasted_g, batch.expected_roasted_g)) {
      form.setErrors({});
      setAsking(true);
      return;
    }
    if (await form.run(el, built, (c, input) => adminCompleteBatch(c, batch.id, input), b.completed)) {
      setMode("idle");
      setAsking(false);
      onChanged(b.completed);
      titleRef.current?.focus();
    }
  }

  async function onCancel() {
    setCancelling(true);
    setCancelError(null);
    try {
      await adminCancelBatch(csrf, batch.id);
      setMode("idle");
      onChanged(b.cancelled);
      titleRef.current?.focus();
    } catch (err) {
      setCancelError(err instanceof ApiError && err.status === 401 ? i.errSession : err instanceof ApiError && err.message ? localizeApiMessage(err.code, err.message, lang, t.admin.apiErrors) : i.errSave);
    } finally {
      setCancelling(false);
    }
  }

  const facts: [string, string][] = [[b.greenIn, formatGrams(batch.green_g, lang)]];
  if (batch.status === "ROASTED") {
    facts.push([b.roastedOut, formatGrams(batch.roasted_g ?? 0, lang)], [b.shrink, `${n(batch.shrink_pct_actual ?? 0)}%`], [b.roastDate, batch.roast_date ? formatShipDate(batch.roast_date, lang) : "–"]);
  } else {
    facts.push([b.expected, formatGrams(batch.expected_roasted_g, lang)]);
  }
  facts.push([b.greenCost, formatRupiah(batch.cost_idr, lang)], [b.costPerKg, batch.cost_per_kg_roasted_idr === null ? "–" : formatRupiah(batch.cost_per_kg_roasted_idr, lang)]);
  facts.push([b.planDate, formatShipDate(batch.planned_for, lang)]);

  return (
    <li className="space-y-2 py-3">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <div>
          <p ref={titleRef} tabIndex={-1} className="font-medium text-bean outline-none">{batch.product_name}</p>
          {batch.profile && <p className="text-sm text-muted">{batch.profile}</p>}
        </div>
        <span className="rounded-full bg-sand px-2.5 py-0.5 text-xs text-bean">{i.status[batch.status]}</span>
      </div>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-1 text-sm sm:grid-cols-5">
        {facts.map(([k, v]) => (
          <div key={k}>
            <dt className="text-xs text-muted">{k}</dt>{" "}
            <dd className={dd}>{v}</dd>
          </div>
        ))}
      </dl>

      {batch.status === "PLANNED" && mode === "idle" && (
        <div className="flex flex-wrap gap-2">
          <button type="button" aria-label={fmt(b.completeFor, { name: batch.product_name })} onClick={() => setMode("complete")} className={ghostBtn}>{b.complete}</button>
          <button type="button" aria-label={fmt(b.cancelFor, { name: batch.product_name })} onClick={() => setMode("cancel")} className={ghostBtn}>{b.cancel}</button>
        </div>
      )}

      {mode === "cancel" && (
        <div className="space-y-2 rounded-xl border border-sand p-3">
          <p className="text-sm text-bean">{b.cancelAsk}</p>
          <div className="flex flex-wrap gap-2">
            <button type="button" disabled={cancelling} onClick={onCancel} className={primaryBtn}>{b.cancelYes}</button>
            <button type="button" onClick={() => { setMode("idle"); setCancelError(null); }} className={ghostBtn}>{b.cancelKeep}</button>
          </div>
          {cancelError && <p role="alert" className="text-sm text-red-700">{cancelError}</p>}
        </div>
      )}

      {mode === "complete" && (
        <form method="post" onSubmit={onComplete} onChange={form.onChange} noValidate aria-label={fmt(b.completeFor, { name: batch.product_name })} className="space-y-3 rounded-xl border border-sand p-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <Field name="roasted_g" text={b.roastedG} hint={fmt(b.roastedHint, { g: n(batch.expected_roasted_g) })} messages={messages} type="number" defaultValue="" attrs={{ min: 1, max: 1000000, step: 1, required: true, onChange: (e) => { setRoasted(e.target.value); setAsking(false); } }} />
            <Field name="roast_date" text={b.roastDate} messages={messages} type="date" defaultValue={todayJakarta()} attrs={{ required: true }} />
          </div>
          {live !== null && <p role="status" className="font-mono text-sm tabular-nums text-bean">{fmt(b.shrinkLive, { pct: n(live) })}</p>}
          {asking && live !== null && <p role="alert" className="rounded-lg bg-amber-100 px-3 py-2 text-sm text-amber-900">{fmt(b.shrinkAsk, { pct: n(live), expected: n(shrinkPercent(batch.green_g, batch.expected_roasted_g) ?? 0), g: n(wholeNumber(roasted)) })}</p>}
          <div className="flex flex-wrap items-center gap-2">
            <button type="submit" disabled={form.busy} className={primaryBtn}>{form.busy ? i.saving : asking ? b.saveAnyway : b.saveResult}</button>
            <button type="button" onClick={() => { setMode("idle"); setAsking(false); form.setErrors({}); }} className={ghostBtn}>{b.closeForm}</button>
          </div>
          <Summary text={form.summary} />
        </form>
      )}
    </li>
  );
}
