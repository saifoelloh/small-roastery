"use client";

import { ChevronRight, ImageOff, Plus, Search, SearchX } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { Pagination } from "@/components/pagination";
import { type AdminProductPage, adminListProducts } from "@/lib/api/admin";
import { type AdminListParams, type AdminStatus, adminListHref, adminPageSizes, adminSorts, adminStatuses, parseAdminListParams } from "@/lib/admin-list-query";
import { formatGrams, formatRupiah } from "@/lib/format";
import { fmt } from "@/lib/i18n";
import { pageCount, pageRange } from "@/lib/pagination";
import { useT } from "../../i18n";

const badge = "rounded-full bg-sand px-2 py-0.5 text-xs text-bean";
const select = "min-h-11 rounded-lg border border-sand bg-white px-3 text-sm text-bean";

export function ProductList() {
  const { lang, t } = useT();
  const l = t.admin.products;
  const router = useRouter();
  const sp = useSearchParams();
  const params = useMemo(() => parseAdminListParams(sp), [sp]);
  const [res, setRes] = useState<{ key: string; page: AdminProductPage | null; error: boolean } | null>(null);
  const [text, setText] = useState(params.q ?? "");

  // Latest response wins: an older, slower request must not overwrite a newer one. The previous page stays on screen while the next loads.
  const key = adminListHref(params);
  useEffect(() => {
    let current = true;
    adminListProducts(params).then(
      (page) => current && setRes({ key, page, error: false }),
      () => current && setRes((prev) => ({ key, page: prev?.page ?? null, error: true })),
    );
    return () => {
      current = false;
    };
  }, [params, key]);
  const data = res?.page ?? null;
  const loading = res?.key !== key;
  const error = !!res?.error && !loading;

  // Typing searches after a short pause; Enter searches at once. Any change goes back to page 1.
  const go = (patch: Partial<AdminListParams>) => router.replace(adminListHref({ ...params, page: 1, ...patch }), { scroll: false });
  useEffect(() => {
    const trimmed = text.trim();
    if (trimmed === (params.q ?? "")) return;
    const timer = setTimeout(() => go({ q: trimmed || undefined }), 300);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [text]);
  // The URL can change from outside (a "clear" link, back button): follow it.
  const [seenQ, setSeenQ] = useState(params.q);
  if (params.q !== seenQ) {
    setSeenQ(params.q);
    setText(params.q ?? "");
  }

  const sum = data?.summary;
  const counts: Record<AdminStatus, number | undefined> = { all: sum?.all, active: sum?.active, archived: sum?.archived, inactive: sum?.inactive };
  const last = data ? pageCount(data.total, data.page_size) : 1;
  const range = data ? pageRange(data.page, data.page_size, data.total, data.items.length) : { from: 0, to: 0 };
  const { page: _page, ...keep } = params;
  void _page;
  const hidden = Object.fromEntries(new URL("http://x" + adminListHref({ ...keep, page: 1 })).searchParams);

  return (
    <div className="space-y-5">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="font-serif text-2xl font-bold text-bean">{l.title}</h1>
          <p className="text-sm text-muted">{l.subtitle}</p>
        </div>
        <Link href="/admin/products/new" className="inline-flex min-h-11 items-center gap-1.5 rounded-lg bg-bean px-4 text-sm font-medium text-cream hover:bg-bean/90">
          <Plus aria-hidden size={18} />
          {l.add}
        </Link>
      </header>

      <div className="space-y-3">
        <nav aria-label={l.statusLabel} className="flex flex-wrap gap-2">
          {adminStatuses.map((s) => (
            <Link
              key={s}
              href={adminListHref({ ...params, status: s, page: 1 })}
              replace
              scroll={false}
              aria-current={params.status === s ? "page" : undefined}
              className={`inline-flex min-h-11 items-center rounded-full border px-4 text-sm ${params.status === s ? "border-bean bg-bean text-cream" : "border-sand bg-white text-bean hover:border-bean"}`}
            >
              {l.tabs[s]}{counts[s] != null ? ` (${counts[s]})` : ""}
            </Link>
          ))}
        </nav>
        <div className="flex flex-wrap items-center gap-3">
          <form role="search" onSubmit={(e) => { e.preventDefault(); go({ q: text.trim() || undefined }); }} className="relative min-w-0 flex-1 basis-64">
            <Search aria-hidden size={18} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
            <input type="search" name="q" autoComplete="off" enterKeyHint="search" value={text} onChange={(e) => setText(e.target.value)} maxLength={100} placeholder={l.searchPlaceholder} aria-label={l.searchLabel} className="min-h-11 w-full rounded-lg border border-sand bg-white pl-10 pr-3 text-sm" />
          </form>
          <label className="flex items-center gap-2 text-sm text-muted">
            {l.sortLabel}
            <select name="sort" value={params.sort} onChange={(e) => go({ sort: e.target.value as AdminListParams["sort"] })} className={select}>
              {adminSorts.map((s) => (
                <option key={s} value={s}>{l.sorts[s]}</option>
              ))}
            </select>
          </label>
        </div>
      </div>

      {error && <p role="alert" className="text-sm text-red-700">{l.loadError}</p>}
      {!data && !error && <p className="text-muted">{t.admin.loading}</p>}

      {data && (
        <div aria-busy={loading} className={loading ? "opacity-60 transition-opacity" : "transition-opacity"}>
          <p role="status" className="mb-2 text-sm text-muted">{data.total === 0 ? "" : fmt(l.showing, { ...range, total: data.total })}</p>
          {data.items.length === 0 ? (
            <div className="flex flex-col items-center rounded-xl border border-dashed border-sand px-4 py-12 text-center text-muted">
              <SearchX aria-hidden size={28} className="mb-2" />
              <p>{sum?.all === 0 ? l.empty : data.total > 0 ? l.pageEmpty : l.noMatch}</p>
              {data.total > 0 ? (
                <Link href={adminListHref({ ...params, page: last })} className="mt-2 inline-flex min-h-11 items-center text-clay underline">{l.goLast}</Link>
              ) : (
                sum && sum.all > 0 && <Link href="/admin/products" className="mt-2 inline-flex min-h-11 items-center text-clay underline">{l.clear}</Link>
              )}
            </div>
          ) : (
            <ul className="space-y-2">
              {data.items.map((p) => {
                const active = p.variants.filter((v) => v.is_active);
                const photo = p.image_paths?.[0];
                return (
                  <li key={p.id}>
                    <Link href={`/admin/products/${p.id}`} className="flex items-center gap-3 rounded-xl border border-sand bg-white p-3 hover:border-bean">
                      {photo ? (
                        <Image src={photo} alt="" width={56} height={56} unoptimized className="h-14 w-14 shrink-0 rounded-lg object-cover" />
                      ) : (
                        <span className="flex h-14 w-14 shrink-0 flex-col items-center justify-center rounded-lg bg-sand text-[10px] text-muted">
                          <ImageOff aria-hidden size={16} />
                          {l.noPhoto}
                        </span>
                      )}
                      <span className="min-w-0 flex-1">
                        <span className="block truncate font-medium text-bean">{p.name}</span>
                        <span className="block text-xs text-muted">
                          {t.labels.type[p.type]} · {t.labels.series[p.series]}
                          {p.origin ? ` · ${p.origin}` : ""}
                        </span>
                        <span className="mt-0.5 flex flex-wrap gap-x-3 text-xs text-muted">
                          {active.length === 0 ? (
                            <span className="text-red-700">{l.noActiveSize}</span>
                          ) : (
                            active.map((v) => (
                              <span key={v.id} className="whitespace-nowrap">{formatGrams(v.weight_g, lang)} · {formatRupiah(v.price_idr, lang)}</span>
                            ))
                          )}
                        </span>
                      </span>
                      <span className="flex shrink-0 flex-col items-end gap-1">
                        {p.is_active === false && <span className={badge}>{l.inactive}</span>}
                        {p.is_archived && <span className={badge}>{l.archived}</span>}
                      </span>
                      <ChevronRight aria-hidden size={18} className="shrink-0 text-muted" />
                    </Link>
                  </li>
                );
              })}
            </ul>
          )}

          <div className="mt-2 flex flex-wrap items-center justify-between gap-3">
            <label className="flex items-center gap-2 text-sm text-muted">
              {t.pagination.perPage}
              <select name="size" value={params.size} onChange={(e) => go({ size: Number(e.target.value) })} className={select}>
                {adminPageSizes.map((n) => (
                  <option key={n} value={n}>{n}</option>
                ))}
              </select>
            </label>
          </div>
          <Pagination page={data.page} last={last} t={t.pagination} hrefFor={(n) => adminListHref({ ...params, page: n })} jump={{ action: "/admin/products", hidden }} />
        </div>
      )}
    </div>
  );
}
