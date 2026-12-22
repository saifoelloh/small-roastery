"use client";

import { usePathname } from "next/navigation";

/** The checkout page prints the announcement in its own store banner, so the site-wide one steps aside there. */
export function HideOnCheckout({ children }: { children: React.ReactNode }) {
  return usePathname().endsWith("/checkout") ? null : children;
}
