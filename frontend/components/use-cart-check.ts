"use client";

import { useEffect, useMemo, useState } from "react";
import { cartStore, type CartItem } from "@/lib/cart";
import { reconcile, type CheckedProduct, type PriceChange } from "@/lib/cart-check";

type Lookup = Record<string, CheckedProduct | null | undefined>;
type Fetched = { key: string; lookup: Lookup; priceChanges: PriceChange[]; unverified: boolean };

async function lookupProduct(slug: string, signal: AbortSignal): Promise<CheckedProduct | null | undefined> {
  // Own controller instead of AbortSignal.any, which older phone browsers lack.
  const ac = new AbortController();
  const stop = () => ac.abort();
  const timer = setTimeout(stop, 8000);
  signal.addEventListener("abort", stop, { once: true });
  try {
    const res = await fetch(`/api/products/${encodeURIComponent(slug)}`, { signal: ac.signal, cache: "no-store" });
    if (res.status === 404) return null;
    return res.ok ? ((await res.json()) as CheckedProduct) : undefined;
  } catch {
    return undefined;
  } finally {
    clearTimeout(timer);
    signal.removeEventListener("abort", stop);
  }
}

/**
 * Checks the cart against the public catalog when it is opened (and when its set of products changes): unavailable lines
 * and lines over the shared stock (CHK-14). `adopt` also writes fresh prices and names into the cart; the checkout leaves
 * them alone so a changed price reaches the buyer as the approval step (CHK-15) instead of a silent edit.
 */
export function useCartCheck(items: CartItem[], ready: boolean, adopt: boolean) {
  const [fetched, setFetched] = useState<Fetched | null>(null);
  const [again, setAgain] = useState({ n: 0, adopt: false });
  const slugKey = [...new Set(items.map((i) => i.productSlug))].sort().join("\n");

  useEffect(() => {
    if (!ready || !slugKey) return;
    const ac = new AbortController();
    void (async () => {
      const slugs = slugKey.split("\n");
      const found = await Promise.all(slugs.map((s) => lookupProduct(s, ac.signal)));
      if (ac.signal.aborted) return;
      const lookup = Object.fromEntries(slugs.map((s, i) => [s, found[i]]));
      const before = cartStore.getSnapshot();
      const r = reconcile(before, lookup);
      if ((adopt || again.adopt) && r.items.some((item, i) => item !== before[i])) cartStore.replace(r.items);
      setFetched({ key: slugKey, lookup, priceChanges: r.priceChanges, unverified: r.unverified });
    })();
    return () => ac.abort();
  }, [ready, slugKey, adopt, again]);

  const fresh = fetched?.key === slugKey ? fetched : null;
  // Judged on the lines as they are now, so a stepper or a fix updates the flags at once.
  const live = useMemo(() => (fresh ? reconcile(items, fresh.lookup) : null), [fresh, items]);
  return {
    /** Looks the products up again; the last answer stays on screen meanwhile. */
    recheck: (adoptPrices: boolean) => setAgain((a) => ({ n: a.n + 1, adopt: adoptPrices })),
    checking: items.length > 0 && !fresh,
    unverified: fresh?.unverified ?? false,
    priceChanges: fresh?.priceChanges ?? [],
    issues: live?.issues ?? {},
    excess: live?.excess ?? {},
    stock: live?.stock ?? {},
  };
}
