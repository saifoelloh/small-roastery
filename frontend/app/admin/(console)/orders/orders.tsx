"use client";

import { SearchX, TriangleAlert } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { Pagination } from "@/components/pagination";
import { type OrderPage, adminListOrders } from "@/lib/api/admin";
import { classifySearch, formatAdminTime, orderListHref, orderPageSizes, orderTabs, parseOrderList } from "@/lib/admin-orders";
import { formatRupiah } from "@/lib/format";
import { fmt, plural } from "@/lib/i18n";
import { pageCount, pageRange } from "@/lib/pagination";
import { useT } from "../../i18n";
import { ghostBtn, primaryBtn, tabLink } from "../inventory-ui";
import { StatusBadge, mono } from "./order-ui";

function SearchBox({ initial, label, placeholder, button, onSearch }: { initial: string; label: string; placeholder: string; button: string; onSearch: (text: string) => void }) {
  const [text, setText] = useState(initial);
  return (
    <form role="search" onSubmit={(e) => { e.preventDefault(); onSearch(text); }} className="flex gap-2">
      <input type="search" value={text} onChange={(e) => setText(e.target.value)} maxLength={100} placeholder={placeholder} aria-label={label} className="min-h-11 min-w-0 flex-1 rounded-lg border border-sand bg-white px-3 text-sm sm:max-w-md" />
      <button type="submit" className={`${primaryBtn} px-5`}>{button}</button>
    </form>
  );
}

export function Orders() {
  const { lang, t } = useT();
  const o = t.admin.orders;
  const router = useRouter();
  const sp = useSearchParams();
  const params = parseOrderList(new URLSearchParams(sp.toString()));
  const key = orderListHref(params);
  const [reload, setReload] = useState(0);
  const [res, setRes] = useState<{ key: string; data: OrderPage | null; error: boolean } | null>(null);

  const fetchKey = `${key}#${reload}`;
  useEffect(() => {
    let current = true;
    adminListOrders(parseOrderList(new URLSearchParams(key.split("?")[1] ?? ""))).then(
      (data) => current && setRes({ key: fetchKey, data, error: false }),
      () => current && setRes((prev) => ({ key: fetchKey, data: prev?.data ?? null, error: true })),
    );
    return () => {
      current = false;
    };
  }, [key, fetchKey]);
  const data = res?.data ?? null;
  const loading = res?.key !== fetchKey;

  const search = (text: string) => router.push(orderListHref({ status: params.status, ...classifySearch(text), page: 1, size: params.size }));
  const searchValue = params.amount ? String(params.amount) : (params.q ?? "");
  const searching = !!(params.q || params.amount);
  const last = data ? pageCount(data.total, data.page_size) : 1;
  const range = data ? pageRange(data.page, data.page_size, data.total, data.items.length) : { from: 0, to: 0 };
  const hidden: Record<string, string> = {};
  if (params.status) hidden.status = params.status;
  if (params.q) hidden.q = params.q;
  if (params.amount) hidden.amount = String(params.amount);
  if (params.size !== 20) hidden.size = String(params.size);

  return (
    <div className="space-y-6">
      <header className="space-y-1">
        <h1 className="font-serif text-2xl font-bold text-bean">{o.title}</h1>
        <p className="text-sm text-muted">{o.intro}</p>
      </header>

      <SearchBox key={searchValue} initial={searchValue} label={o.searchLabel} placeholder={o.searchPlaceholder} button={o.search} onSearch={search} />

      <nav aria-label={o.statusNav} className="-mx-4 overflow-x-auto px-4 pb-1 sm:mx-0 sm:px-0">
        <ul className="flex w-max gap-2 sm:w-auto sm:flex-wrap">
          {orderTabs.map((s) => (
            <li key={s ?? "all"}>
              <Link href={orderListHref({ status: s, q: params.q, amount: params.amount, page: 1, size: params.size })} aria-current={s === params.status ? "page" : undefined} className={`${tabLink(s === params.status)} whitespace-nowrap`}>
                {s ? o.status[s] : o.tabAll}
              </Link>
            </li>
          ))}
        </ul>
      </nav>

      {res?.error && !loading && (
        <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-red-700">
          <p>{o.loadError}</p>
          <button type="button" onClick={() => setReload((n) => n + 1)} className={ghostBtn}>{o.retry}</button>
        </div>
      )}
      {!data && !res?.error && <p className="text-muted">{t.admin.loading}</p>}
      {data && (
        <div aria-busy={loading} className={loading ? "opacity-60 transition-opacity" : "transition-opacity"}>
          <div className="mb-1 flex flex-wrap items-center justify-between gap-2">
            {data.total > 0 ? <p role="status" className="text-sm text-muted">{fmt(o.showing, { ...range, total: data.total })}</p> : <span />}
            <label className="flex items-center gap-2 text-sm text-muted">
              {t.pagination.perPage}
              <select value={params.size} onChange={(e) => router.push(orderListHref({ ...params, size: Number(e.target.value), page: 1 }))} className="min-h-11 rounded-lg border border-sand bg-white px-2 text-bean">
                {orderPageSizes.map((n) => <option key={n} value={n}>{n}</option>)}
              </select>
            </label>
          </div>
          {data.items.length === 0 ? (
            <div className="flex flex-col items-center border-y border-sand px-4 py-10 text-center text-muted">
              <SearchX aria-hidden size={28} className="mb-2" />
              <p>{data.total > 0 ? o.pageEmpty : searching ? o.noMatch : params.status ? o.emptyStatus : o.empty}</p>
              {data.total > 0 ? (
                <Link href={orderListHref({ ...params, page: last })} className="mt-2 inline-flex min-h-11 items-center text-clay underline">{o.goLast}</Link>
              ) : (
                searching && <Link href={orderListHref({ status: params.status, page: 1, size: params.size })} className="mt-2 inline-flex min-h-11 items-center text-clay underline">{o.clear}</Link>
              )}
            </div>
          ) : (
            <ul aria-label={o.listLabel} className="divide-y divide-sand border-y border-sand">
              {data.items.map((order) => (
                <li key={order.id} className="relative space-y-1 py-2">
                  <div className="flex items-center justify-between gap-3">
                    <Link href={`/admin/orders/${order.id}`} className={`${mono} inline-flex min-h-11 items-center font-medium text-bean after:absolute after:inset-0 hover:underline`}>{order.order_number}</Link>
                    <StatusBadge status={order.status} text={o} />
                  </div>
                  <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 text-sm">
                    <p className="min-w-0 break-words text-bean">{order.customer_name}</p>
                    <p className={`${mono} font-medium text-bean`}>{formatRupiah(order.transfer_amount_idr, lang)}</p>
                  </div>
                  <p className="text-xs text-muted">
                    {plural(lang, o.itemCount, order.item_count)} · {formatAdminTime(order.created_at, lang)}
                    {order.status === "PAYMENT_REVIEW" && order.payment_claimed_at ? ` · ${fmt(o.claimedAt, { time: formatAdminTime(order.payment_claimed_at, lang) })}` : ""}
                    {order.status === "AWAITING_PAYMENT" ? ` · ${fmt(o.payBefore, { time: formatAdminTime(order.expires_at, lang) })}` : ""}
                  </p>
                  {order.amount_duplicates.length > 0 && (
                    <p className="flex items-center gap-1.5 text-sm font-medium text-amber-900">
                      <TriangleAlert aria-hidden size={16} className="shrink-0" />
                      {plural(lang, o.sameAmount, order.amount_duplicates.length)}
                    </p>
                  )}
                </li>
              ))}
            </ul>
          )}
          <Pagination page={data.page} last={last} t={t.pagination} hrefFor={(n) => orderListHref({ ...params, page: n })} jump={{ action: "/admin/orders", hidden }} />
        </div>
      )}
    </div>
  );
}
