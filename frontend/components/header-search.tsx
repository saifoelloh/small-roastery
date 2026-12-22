"use client";

import { Search } from "lucide-react";
import { usePathname } from "next/navigation";

/** Header search box (desktop). Hidden on the catalog itself, which has its own search form. */
export function HeaderSearch({ action, label, placeholder }: { action: string; label: string; placeholder: string }) {
  if (usePathname() === action) return null;
  return (
    <form action={action} method="get" role="search" className="relative hidden md:block">
      <Search aria-hidden size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
      <input name="q" type="search" aria-label={label} placeholder={placeholder} maxLength={100} autoComplete="off" enterKeyHint="search" className="h-11 w-44 rounded-lg border border-sand bg-white pl-9 pr-3 text-sm focus:w-56" />
    </form>
  );
}
