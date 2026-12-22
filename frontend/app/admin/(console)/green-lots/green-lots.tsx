"use client";

import { SearchX } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Pagination } from "@/components/pagination";
import { parsePage } from "@/lib/admin-list-query";
import { type GreenLot, type Paged, adminCreateGreenLot, adminListGreenLots } from "@/lib/api/admin";
import { formatGrams, formatRupiah } from "@/lib/format";
import { fmt } from "@/lib/i18n";
import { buildGreenLotInput, kgPreview, todayJakarta } from "@/lib/inventory-form";
import { pageCount, pageRange } from "@/lib/pagination";
import { useT } from "../../i18n";
import { Field } from "../settings/fields";
import { Done, Summary, dd, messagesFor, panel, primaryBtn, useInvForm } from "../inventory-ui";

const href = (q: string | undefined, page: number) => {
  const p = new URLSearchParams();
  if (q) p.set("q", q);
  if (page > 1) p.set("page", String(page));
  const s = p.toString();
  return s ? `/admin/green-lots?${s}` : "/admin/green-lots";
};

export function GreenLots() {
  const { lang, t } = useT();
  const i = t.admin.inventory;
  const l = i.greenLots;
  const router = useRouter();
  const sp = useSearchParams();
  const q = sp.get("q")?.trim().slice(0, 100) || undefined;
  const page = parsePage(sp.get("page"));
  const [reload, setReload] = useState(0);
  const [res, setRes] = useState<{ key: string; data: Paged<GreenLot> | null; error: boolean } | null>(null);
  const [text, setText] = useState(q ?? "");
  const [kg, setKg] = useState("");
  const form = useInvForm(i);
  const messages = messagesFor(form.errors, i, lang);

  const key = `${href(q, page)}#${reload}`;
  useEffect(() => {
    let current = true;
    adminListGreenLots(q, page).then(
      (data) => current && setRes({ key, data, error: false }),
      () => current && setRes((prev) => ({ key, data: prev?.data ?? null, error: true })),
    );
    return () => {
      current = false;
    };
  }, [q, page, key]);
  const data = res?.data ?? null;
  const loading = res?.key !== key;

  // Typing searches after a short pause; Enter searches at once. A new search goes back to page 1.
  const go = useCallback((next: string | undefined) => router.replace(href(next, 1), { scroll: false }), [router]);
  useEffect(() => {
    const trimmed = text.trim();
    if (trimmed === (q ?? "")) return;
    const timer = setTimeout(() => go(trimmed || undefined), 300);
    return () => clearTimeout(timer);
  }, [text, q, go]);

  async function onSubmit(ev: React.FormEvent<HTMLFormElement>) {
    ev.preventDefault();
    const el = ev.currentTarget;
    if (await form.run(el, buildGreenLotInput(new FormData(el)), adminCreateGreenLot, l.saved)) {
      el.reset();
      setKg("");
      setReload((n) => n + 1);
    }
  }

  const last = data ? pageCount(data.total, data.page_size) : 1;
  const range = data ? pageRange(data.page, data.page_size, data.total, data.items.length) : { from: 0, to: 0 };

  return (
    <div className="space-y-6">
      <header className="space-y-1">
        <h1 className="font-serif text-2xl font-bold text-bean">{l.title}</h1>
        <p className="text-sm text-muted">{l.intro}</p>
      </header>

      <section aria-labelledby="lot-form" className={panel}>
        <h2 id="lot-form" className="font-medium text-bean">{l.formTitle}</h2>
        <form method="post" onSubmit={onSubmit} onChange={form.onChange} noValidate className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field name="supplier" text={l.supplier} messages={messages} defaultValue="" attrs={{ maxLength: 120, autoComplete: "off", required: true }} />
            <Field name="received_at" text={l.received} messages={messages} type="date" defaultValue={todayJakarta()} attrs={{ required: true }} />
            <Field name="weight_kg" text={l.weight} hint={l.weightHint} messages={messages} kind="kg" defaultValue="" preview={kgPreview(kg, lang)} attrs={{ maxLength: 15, required: true, onChange: (e) => setKg(e.target.value) }} />
            <Field name="price_per_kg_idr" text={l.price} messages={messages} type="number" defaultValue="" attrs={{ min: 1, max: 100000000, step: 1, required: true }} />
          </div>
          <Field name="note" text={l.note} messages={messages} defaultValue="" attrs={{ maxLength: 500, autoComplete: "off" }} />
          <div className="flex flex-wrap items-center gap-3">
            <button type="submit" disabled={form.busy} className={primaryBtn}>{form.busy ? i.saving : l.save}</button>
            <Done text={form.done} />
          </div>
          <Summary text={form.summary} />
        </form>
      </section>

      <section aria-labelledby="lot-list" className="space-y-3">
        <h2 id="lot-list" className="font-medium text-bean">{l.listTitle}</h2>
        <form role="search" onSubmit={(e) => { e.preventDefault(); go(text.trim() || undefined); }}>
          <input type="search" name="q" autoComplete="off" enterKeyHint="search" value={text} onChange={(e) => setText(e.target.value)} maxLength={100} placeholder={l.searchPlaceholder} aria-label={l.searchLabel} className="min-h-11 w-full rounded-lg border border-sand bg-white px-3 text-sm sm:max-w-sm" />
        </form>
        {res?.error && !loading && <p role="alert" className="text-sm text-red-700">{i.loadError}</p>}
        {!data && !res?.error && <p className="text-muted">{t.admin.loading}</p>}
        {data && (
          <div aria-busy={loading} className={loading ? "opacity-60 transition-opacity" : "transition-opacity"}>
            {data.total > 0 && <p role="status" className="mb-1 text-sm text-muted">{fmt(l.showing, { ...range, total: data.total })}</p>}
            {data.items.length === 0 ? (
              <div className="flex flex-col items-center border-y border-sand px-4 py-10 text-center text-muted">
                <SearchX aria-hidden size={28} className="mb-2" />
                <p>{data.total > 0 ? l.pageEmpty : q ? l.noMatch : l.empty}</p>
                {data.total > 0 ? (
                  <Link href={href(q, last)} className="mt-2 inline-flex min-h-11 items-center text-clay underline">{l.goLast}</Link>
                ) : (
                  q && <Link href="/admin/green-lots" className="mt-2 inline-flex min-h-11 items-center text-clay underline">{l.clear}</Link>
                )}
              </div>
            ) : (
              <ul aria-label={l.listTitle} className="divide-y divide-sand border-y border-sand">
                {data.items.map((lot) => (
                  <li key={lot.id} className="space-y-2 py-3">
                    <div className="flex flex-wrap items-baseline justify-between gap-x-4">
                      <p className="font-medium text-bean">{lot.supplier}</p>
                      <p className="text-sm text-muted"><span className="font-mono tabular-nums">{lot.received_at}</span></p>
                    </div>
                    <dl className="grid grid-cols-2 gap-x-4 gap-y-1 text-sm sm:grid-cols-4">
                      {(
                        [
                          [l.weightCol, formatGrams(lot.weight_g, lang)],
                          [l.priceCol, formatRupiah(lot.price_per_kg_idr, lang)],
                          [l.usedCol, formatGrams(lot.committed_g, lang)],
                          [l.leftCol, formatGrams(lot.remaining_g, lang)],
                        ] as const
                      ).map(([k, v]) => (
                        <div key={k}>
                          <dt className="text-xs text-muted">{k}</dt>{" "}
                          <dd className={dd}>{v}</dd>
                        </div>
                      ))}
                    </dl>
                    {lot.note && <p className="text-sm text-muted">{lot.note}</p>}
                  </li>
                ))}
              </ul>
            )}
            <Pagination page={data.page} last={last} t={t.pagination} hrefFor={(n) => href(q, n)} jump={{ action: "/admin/green-lots", hidden: q ? { q } : {} }} />
          </div>
        )}
      </section>
    </div>
  );
}
