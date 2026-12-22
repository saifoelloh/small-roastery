"use client";

import { Plus, SearchX } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { flushSync } from "react-dom";
import { Pagination } from "@/components/pagination";
import { ApiError, type Paged, adminDeleteVoucher, adminListVouchers, adminUpdateVoucher } from "@/lib/api/admin";
import { formatAdminTime } from "@/lib/admin-orders";
import { formatRupiah } from "@/lib/format";
import { fmt } from "@/lib/i18n";
import { pageCount, pageRange } from "@/lib/pagination";
import { type Voucher, voucherState } from "@/lib/voucher-form";
import { isActiveFilter, parseVoucherList, voucherListHref, voucherPageSizes, voucherStatuses, voucherToInput } from "@/lib/voucher-list";
import { useT } from "../../i18n";
import { useAdminSession } from "../../session-context";
import { ghostBtn, primaryBtn, tabLink } from "../inventory-ui";
import { StateBadge, offerText } from "./voucher-ui";

const mono = "font-mono tabular-nums";

function SearchBox({ initial, label, placeholder, button, onSearch }: { initial: string; label: string; placeholder: string; button: string; onSearch: (text: string) => void }) {
  const [text, setText] = useState(initial);
  return (
    <form role="search" onSubmit={(e) => { e.preventDefault(); onSearch(text); }} className="flex gap-2">
      <input type="search" name="q" autoComplete="off" enterKeyHint="search" value={text} onChange={(e) => setText(e.target.value)} maxLength={100} placeholder={placeholder} aria-label={label} className="min-h-11 min-w-0 flex-1 rounded-lg border border-sand bg-white px-3 text-sm sm:max-w-md" />
      <button type="submit" className={`${primaryBtn} px-5`}>{button}</button>
    </form>
  );
}

export function Vouchers() {
  const { lang, t } = useT();
  const v = t.admin.vouchers;
  const csrf = useAdminSession().csrf_token;
  const router = useRouter();
  const sp = useSearchParams();
  const params = parseVoucherList(new URLSearchParams(sp.toString()));
  const key = voucherListHref(params);
  const [reload, setReload] = useState(0);
  const [res, setRes] = useState<{ key: string; data: Paged<Voucher> | null; error: boolean; now: number } | null>(null);
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);

  const fetchKey = `${key}#${reload}`;
  useEffect(() => {
    let current = true;
    const p = parseVoucherList(new URLSearchParams(key.split("?")[1] ?? ""));
    adminListVouchers(p.q, isActiveFilter(p.status), p.page, p.size).then(
      (data) => current && setRes({ key: fetchKey, data, error: false, now: Date.now() }),
      () => current && setRes((prev) => ({ key: fetchKey, data: prev?.data ?? null, error: true, now: prev?.now ?? Date.now() })),
    );
    return () => {
      current = false;
    };
  }, [key, fetchKey]);
  const data = res?.data ?? null;
  const loading = res?.key !== fetchKey;
  const last = data ? pageCount(data.total, data.page_size) : 1;
  const range = data ? pageRange(data.page, data.page_size, data.total, data.items.length) : { from: 0, to: 0 };
  const searching = !!params.q;
  const hidden: Record<string, string> = {};
  if (params.status !== "all") hidden.status = params.status;
  if (params.q) hidden.q = params.q;
  if (params.size !== 20) hidden.size = String(params.size);

  async function act(run: () => Promise<unknown>, done: string, failed: (e: ApiError | null) => string) {
    setBusy(true);
    setNotice(null);
    try {
      await run();
      setNotice({ ok: true, text: done });
    } catch (e) {
      setNotice({ ok: false, text: failed(e instanceof ApiError ? e : null) });
    } finally {
      setConfirmId(null);
      setBusy(false);
      setReload((n) => n + 1);
    }
  }
  const generic = (e: ApiError | null) => (e?.status === 401 ? v.errSession : v.errAction);
  const toggle = (x: Voucher) =>
    act(() => adminUpdateVoucher(csrf, x.id, voucherToInput(x, { is_active: !x.is_active })), fmt(x.is_active ? v.deactivated : v.activated, { code: x.code }), generic);
  const remove = (x: Voucher) =>
    act(() => adminDeleteVoucher(csrf, x.id), fmt(v.deleted, { code: x.code }), (e) => (e?.status === 409 ? fmt(v.errUsedDelete, { code: x.code }) : generic(e)));
  const ask = (id: string) => {
    setConfirmId(id);
    requestAnimationFrame(() => document.querySelector<HTMLElement>(`[data-cancel="${id}"]`)?.focus());
  };
  const cancel = (id: string) => {
    flushSync(() => setConfirmId(null));
    document.querySelector<HTMLElement>(`[data-delete="${id}"]`)?.focus();
  };

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h1 className="font-serif text-2xl font-bold text-bean">{v.title}</h1>
          <p className="max-w-prose text-sm text-muted">{v.intro}</p>
        </div>
        <Link href="/admin/vouchers/new" className={`${primaryBtn} gap-1.5 px-5`}>
          <Plus aria-hidden size={18} />
          {v.add}
        </Link>
      </header>

      <SearchBox key={params.q ?? ""} initial={params.q ?? ""} label={v.searchLabel} placeholder={v.searchPlaceholder} button={v.search} onSearch={(q) => router.push(voucherListHref({ ...params, q: q.trim() || undefined, page: 1 }))} />

      <nav aria-label={v.statusNav}>
        <ul className="flex flex-wrap gap-2">
          {voucherStatuses.map((s) => (
            <li key={s}>
              <Link href={voucherListHref({ ...params, status: s, page: 1 })} aria-current={s === params.status ? "page" : undefined} className={tabLink(s === params.status)}>
                {v.tabs[s]}
              </Link>
            </li>
          ))}
        </ul>
      </nav>

      {notice && (
        <p role={notice.ok ? "status" : "alert"} className={`text-sm ${notice.ok ? "text-green-800" : "text-red-700"}`}>{notice.text}</p>
      )}
      {res?.error && !loading && (
        <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-red-700">
          <p>{v.loadError}</p>
          <button type="button" onClick={() => setReload((n) => n + 1)} className={ghostBtn}>{v.retry}</button>
        </div>
      )}
      {!data && !res?.error && <p className="text-muted">{t.admin.loading}</p>}
      {data && (
        <div aria-busy={loading} className={loading ? "opacity-60 transition-opacity" : "transition-opacity"}>
          <div className="mb-1 flex flex-wrap items-center justify-between gap-2">
            {data.total > 0 ? <p role="status" className="text-sm text-muted">{fmt(v.showing, { ...range, total: data.total })}</p> : <span />}
            <label className="flex items-center gap-2 text-sm text-muted">
              {t.pagination.perPage}
              <select name="size" value={params.size} onChange={(e) => router.push(voucherListHref({ ...params, size: Number(e.target.value), page: 1 }))} className="min-h-11 rounded-lg border border-sand bg-white px-2 text-bean">
                {voucherPageSizes.map((n) => <option key={n} value={n}>{n}</option>)}
              </select>
            </label>
          </div>
          {data.items.length === 0 ? (
            <div className="flex flex-col items-center border-y border-sand px-4 py-10 text-center text-muted">
              <SearchX aria-hidden size={28} className="mb-2" />
              <p>{data.total > 0 ? v.pageEmpty : searching || params.status !== "all" ? v.noMatch : v.empty}</p>
              {data.total > 0 ? (
                <Link href={voucherListHref({ ...params, page: last })} className="mt-2 inline-flex min-h-11 items-center text-clay underline">{v.goLast}</Link>
              ) : searching || params.status !== "all" ? (
                <Link href={voucherListHref({ status: "all", page: 1, size: params.size })} className="mt-2 inline-flex min-h-11 items-center text-clay underline">{v.clear}</Link>
              ) : (
                <Link href="/admin/vouchers/new" className="mt-2 inline-flex min-h-11 items-center text-clay underline">{v.add}</Link>
              )}
            </div>
          ) : (
            <ul aria-label={v.listLabel} className="divide-y divide-sand border-y border-sand">
              {data.items.map((x) => {
                const used = x.used_count > 0;
                const start = x.starts_at ? formatAdminTime(x.starts_at, lang) : "";
                const end = x.ends_at ? formatAdminTime(x.ends_at, lang) : "";
                const when = start && end ? fmt(v.between, { start, end }) : start ? fmt(v.from, { start }) : end ? fmt(v.until, { end }) : v.noLimit;
                return (
                  <li key={x.id} className="space-y-1 py-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <Link href={`/admin/vouchers/${x.id}`} className={`${mono} inline-flex min-h-11 items-center break-all font-medium text-bean hover:underline`}>{x.code}</Link>
                      <StateBadge state={voucherState(x, res?.now ?? 0)} text={v.state} />
                    </div>
                    <p className="text-bean">
                      {offerText(x, v, lang)} · {x.min_spend_idr > 0 ? fmt(v.minSpend, { amount: formatRupiah(x.min_spend_idr, lang) }) : v.noMin}
                    </p>
                    <p className="text-sm text-muted">
                      {when} · {x.max_total_uses != null ? fmt(v.used, { n: x.used_count, max: x.max_total_uses }) : fmt(v.usedOpen, { n: x.used_count })}
                      {x.max_per_buyer != null ? ` · ${fmt(v.perBuyer, { n: x.max_per_buyer })}` : ""}
                    </p>
                    {confirmId === x.id ? (
                      <div className="flex flex-wrap items-center gap-2 pt-1">
                        <p className="text-sm font-medium text-red-800">{fmt(v.confirmDelete, { code: x.code })}</p>
                        <button type="button" disabled={busy} onClick={() => remove(x)} className="inline-flex min-h-11 items-center rounded-lg bg-red-800 px-4 text-sm font-medium text-white hover:bg-red-900 disabled:opacity-60">{v.confirmYes}</button>
                        <button type="button" data-cancel={x.id} disabled={busy} onClick={() => cancel(x.id)} className={ghostBtn}>{v.cancel}</button>
                      </div>
                    ) : (
                      <div className="flex flex-wrap items-center gap-2 pt-1">
                        <Link href={`/admin/vouchers/${x.id}`} aria-label={fmt(v.editFor, { code: x.code })} className={ghostBtn}>{v.edit}</Link>
                        <button type="button" disabled={busy} aria-label={fmt(x.is_active ? v.deactivateFor : v.activateFor, { code: x.code })} onClick={() => toggle(x)} className={ghostBtn}>
                          {x.is_active ? v.deactivate : v.activate}
                        </button>
                        {used ? (
                          <p className="text-sm text-muted">{v.usedNoDelete}</p>
                        ) : (
                          <button type="button" data-delete={x.id} disabled={busy} aria-label={fmt(v.removeFor, { code: x.code })} onClick={() => ask(x.id)} className={`${ghostBtn} text-red-800`}>{v.remove}</button>
                        )}
                      </div>
                    )}
                  </li>
                );
              })}
            </ul>
          )}
          <Pagination page={data.page} last={last} t={t.pagination} hrefFor={(n) => voucherListHref({ ...params, page: n })} jump={{ action: "/admin/vouchers", hidden }} />
        </div>
      )}
    </div>
  );
}
