"use client";

import { useSyncExternalStore } from "react";
import { cartStore } from "@/lib/cart";

const never = () => () => {};

/** Cart lines from localStorage. `ready` is false during SSR and hydration, so callers can avoid flashing an empty cart. */
export function useCart() {
  const items = useSyncExternalStore(cartStore.subscribe, cartStore.getSnapshot, cartStore.getServerSnapshot);
  const ready = useSyncExternalStore(never, () => true, () => false);
  return { items, ready };
}
