"use client";

import { ShoppingBag } from "lucide-react";
import Link from "next/link";
import { totalQty } from "@/lib/cart";
import { plural, type Locale, type Plural } from "@/lib/i18n";
import { useCart } from "./use-cart";

/** Header cart icon with the number of items; the count only exists after hydration (localStorage). */
export function CartLink({ href, label, lang }: { href: string; label: Plural; lang: Locale }) {
  const { items } = useCart();
  const n = totalQty(items);
  return (
    <Link href={href} aria-label={plural(lang, label, n)} className="relative inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg text-muted hover:text-bean">
      <ShoppingBag aria-hidden size={20} />
      {n > 0 && (
        <span aria-hidden className="absolute right-0 top-1 min-w-[1.125rem] rounded-full bg-bean px-1 text-center font-mono text-[11px] leading-[1.125rem] tabular-nums text-cream">
          {n > 99 ? "99+" : n}
        </span>
      )}
    </Link>
  );
}
