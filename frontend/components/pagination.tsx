import { ChevronLeft, ChevronRight } from "lucide-react";
import Link from "next/link";
import { fmt } from "@/lib/i18n";
import type { Dict } from "@/lib/i18n/dict";
import { pageWindow } from "@/lib/pagination";

const box = "inline-flex h-11 min-w-11 items-center justify-center gap-1 rounded-lg border px-3 text-sm";
const idle = `${box} border-sand bg-white text-bean hover:border-bean`;

/**
 * Previous/next, a window of page numbers (first, last, and the neighbours of the current page), and a
 * "go to page" box once there are more pages than the window can show, so 1,000 pages stay usable.
 * Works for URL-driven lists on the server and the client; no state of its own.
 */
export function Pagination({
  page,
  last,
  hrefFor,
  t,
  jump,
}: {
  page: number;
  last: number;
  hrefFor: (page: number) => string;
  t: Dict["pagination"];
  /** Where the "go to page" form submits, and the params to keep. */
  jump: { action: string; hidden: Record<string, string> };
}) {
  if (last <= 1) return null;
  return (
    <nav aria-label={t.label} className="mt-10 flex flex-col items-center gap-4">
      <div className="flex flex-wrap items-center justify-center gap-1.5">
        {page > 1 ? (
          <Link href={hrefFor(Math.min(page - 1, last))} rel="prev" aria-label={t.previous} className={idle}>
            <ChevronLeft aria-hidden size={18} />
            <span className="hidden sm:inline">{t.previous}</span>
          </Link>
        ) : null}
        <ul className="hidden items-center gap-1.5 sm:flex">
          {pageWindow(page, last).map((n, i) => (
            <li key={n ?? `gap-${i}`}>
              {n == null ? (
                <span aria-hidden className="px-1 text-muted">…</span>
              ) : n === page ? (
                <span aria-current="page" aria-label={fmt(t.page, { n })} className={`${box} border-bean bg-bean text-cream`}>{n}</span>
              ) : (
                <Link href={hrefFor(n)} aria-label={fmt(t.page, { n })} className={idle}>{n}</Link>
              )}
            </li>
          ))}
        </ul>
        <span className="px-2 text-sm text-muted sm:hidden" aria-current="page">{fmt(t.pageOf, { page, last })}</span>
        {page < last ? (
          <Link href={hrefFor(page + 1)} rel="next" aria-label={t.next} className={idle}>
            <span className="hidden sm:inline">{t.next}</span>
            <ChevronRight aria-hidden size={18} />
          </Link>
        ) : null}
      </div>
      {last > 7 && (
        <form action={jump.action} method="get" className="flex items-center gap-2 text-sm text-muted">
          {Object.entries(jump.hidden).map(([k, v]) => (
            <input key={k} type="hidden" name={k} value={v} />
          ))}
          <label htmlFor="jump-page">{t.goTo}</label>
          <input key={page} id="jump-page" name="page" type="number" inputMode="numeric" min={1} max={last} required defaultValue={page} className="h-11 w-20 rounded-lg border border-sand bg-white px-2 text-center text-bean" />
          <span aria-hidden>/ {last}</span>
          <button type="submit" className="h-11 rounded-lg border border-bean px-4 font-medium text-bean hover:bg-bean hover:text-cream">{t.go}</button>
        </form>
      )}
    </nav>
  );
}
