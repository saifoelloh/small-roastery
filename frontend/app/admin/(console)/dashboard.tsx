"use client";

import { Check, CircleDashed, Plus } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import { type AdminProductPage, adminListProducts } from "@/lib/api/admin";
import { fmt } from "@/lib/i18n";
import { useT } from "../i18n";

type Step = { title: string; detail: string; done?: boolean; href?: string; cta?: string };

function Card({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="rounded-2xl border border-sand bg-white p-5">
      <h2 className="mb-3 font-medium text-bean">{title}</h2>
      {children}
    </section>
  );
}

export function Dashboard() {
  const { t } = useT();
  const d = t.admin.dashboard;
  const [data, setData] = useState<AdminProductPage | null>(null);
  const [error, setError] = useState(false);
  useEffect(() => {
    // Only the catalog-wide counts are needed, not the products themselves.
    adminListProducts({ status: "all", sort: "newest", page: 1, size: 10 }).then(setData, () => setError(true));
  }, []);

  const s = data?.summary;
  const steps: Step[] = s
    ? [
        { title: d.addFirst, detail: s.all ? fmt(d.addFirstDetail, { count: s.all }) : d.addFirstNone, done: s.all > 0, href: "/admin/products/new", cta: d.addFirstCta },
        { title: d.photos, detail: s.without_photo ? fmt(d.photosDetail, { count: s.without_photo }) : d.photosDone, done: s.all > 0 && s.without_photo === 0, href: "/admin/products", cta: d.photosCta },
        { title: d.sizes, detail: s.without_active_variant ? fmt(d.sizesDetail, { count: s.without_active_variant }) : d.sizesDone, done: s.all > 0 && s.without_active_variant === 0, href: "/admin/products", cta: d.sizesCta },
        { title: d.green, detail: d.greenDetail },
        { title: d.bank, detail: d.bankDetail },
      ]
    : [];

  return (
    <div className="space-y-6">
      <header>
        <h1 className="font-serif text-2xl font-bold text-bean">{d.title}</h1>
        <p className="text-sm text-muted">{d.subtitle}</p>
      </header>

      <Card title={d.todoTitle}>
        {error && <p role="alert" className="text-sm text-red-600">{d.loadError}</p>}
        {!data && !error && <p className="text-sm text-muted">{t.admin.loading}</p>}
        <ol className="divide-y divide-sand">
          {steps.map((st) => (
            <li key={st.title} className="flex flex-wrap items-center gap-3 py-3">
              <span aria-hidden className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-full ${st.done ? "bg-green-700 text-white" : st.href ? "border-2 border-bean text-bean" : "text-muted"}`}>
                {st.done ? <Check size={16} /> : st.href ? null : <CircleDashed size={20} />}
              </span>
              <div className="min-w-0 flex-1">
                <p className="font-medium text-bean">{st.title}{st.done && <span className="sr-only"> {d.done}</span>}</p>
                <p className="text-sm text-muted">{st.detail}</p>
              </div>
              {st.href && !st.done && (
                <Link href={st.href} className="inline-flex min-h-11 items-center gap-1.5 rounded-lg bg-bean px-4 text-sm font-medium text-cream hover:bg-bean/90">
                  {st.href.endsWith("/new") && <Plus aria-hidden size={16} />}
                  {st.cta}
                </Link>
              )}
              {!st.href && <span className="rounded-full bg-sand px-2.5 py-0.5 text-xs text-bean">{t.admin.sidebar.soon}</span>}
            </li>
          ))}
        </ol>
      </Card>

      <div className="grid gap-6 md:grid-cols-2">
        <Card title={d.catalogTitle}>
          {s ? (
            <>
              <dl className="grid grid-cols-3 gap-3 text-center">
                {[[d.onSale, s.active], [d.archived, s.archived], [d.inactive, s.inactive]].map(([k, v]) => (
                  <div key={k} className="rounded-xl bg-cream p-3">
                    <dd className="font-serif text-2xl text-bean">{v}</dd>
                    <dt className="text-xs text-muted">{k}</dt>
                  </div>
                ))}
              </dl>
              <Link href="/admin/products" className="mt-4 inline-flex min-h-11 items-center text-sm text-clay underline">{d.manage}</Link>
            </>
          ) : (
            <p className="text-sm text-muted">{t.admin.loading}</p>
          )}
        </Card>
        <Card title={d.workflowTitle}>
          <ol className="space-y-2">
            {d.workflow.map((it, i) => (
              <li key={it.title} className="flex gap-3 text-sm">
                <span className="font-serif text-lg leading-5 text-clay" aria-hidden>{i + 1}</span>
                <span><span className="font-medium text-bean">{it.title}.</span> <span className="text-muted">{it.body}</span></span>
              </li>
            ))}
          </ol>
          <p className="mt-3 text-xs text-muted">{d.workflowNote}</p>
        </Card>
      </div>
    </div>
  );
}
