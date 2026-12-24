"use client";

import { SlidersHorizontal, X } from "lucide-react";
import { useEffect, useRef } from "react";

/** Phone-only button that opens the filter panel as a bottom sheet; a link inside it closes the sheet. */
export function MobileFilters({ label, title, closeLabel, showLabel, children }: { label: string; title: string; closeLabel: string; showLabel: string; children: React.ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  // The sheet is hidden from md up; left open there it would keep the page locked.
  useEffect(() => {
    const wide = matchMedia("(min-width: 48rem)");
    const close = () => wide.matches && ref.current?.close();
    wide.addEventListener("change", close);
    return () => wide.removeEventListener("change", close);
  }, []);
  return (
    <>
      <button type="button" onClick={() => ref.current?.showModal()} className="inline-flex min-h-11 items-center gap-2 rounded-lg border border-sand bg-white px-4 text-sm font-medium text-bean md:hidden">
        <SlidersHorizontal aria-hidden size={18} />
        {label}
      </button>
      <dialog
        ref={ref}
        aria-label={title}
        onClick={(e) => {
          if (e.target === ref.current || (e.target as HTMLElement).closest("a")) ref.current?.close();
        }}
        className="fixed inset-x-0 bottom-0 top-auto m-0 max-h-[85dvh] w-full max-w-none overflow-hidden rounded-t-2xl bg-cream p-0 text-bean backdrop:bg-black/40 open:flex open:flex-col md:hidden"
      >
        <div className="flex items-center justify-between border-b border-sand px-4 py-2">
          <p className="font-medium">{title}</p>
          <button type="button" aria-label={closeLabel} onClick={() => ref.current?.close()} className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg hover:bg-sand/60">
            <X aria-hidden size={20} />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto px-4 py-3">{children}</div>
        <div className="border-t border-sand p-3">
          <button type="button" onClick={() => ref.current?.close()} className="min-h-12 w-full rounded-xl bg-bean font-medium text-cream">{showLabel}</button>
        </div>
      </dialog>
    </>
  );
}
