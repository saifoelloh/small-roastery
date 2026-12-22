import { Banknote, ClipboardList, Flame, LayoutDashboard, type LucideIcon, Package, Settings, Sprout, Tag, Truck, Warehouse } from "lucide-react";

export type NavKey = "overview" | "products" | "greenLots" | "roastBatches" | "roastedStock" | "orders" | "payments" | "shipping" | "discounts" | "settings";
export type NavGroupKey = "root" | "catalog" | "stock" | "sales" | "store";
export type NavItem = { key: NavKey; icon: LucideIcon; href?: string };
export type NavGroup = { key: NavGroupKey; items: NavItem[] };

// Task-based navigation. Items without href are planned modules: visible so the whole workflow is clear,
// but not clickable until built. Labels and hints live in the dictionaries under admin.nav.
export const navGroups: NavGroup[] = [
  { key: "root", items: [{ key: "overview", icon: LayoutDashboard, href: "/admin" }] },
  { key: "catalog", items: [{ key: "products", icon: Package, href: "/admin/products" }] },
  {
    key: "stock",
    items: [
      { key: "greenLots", icon: Sprout, href: "/admin/green-lots" },
      { key: "roastBatches", icon: Flame, href: "/admin/batches" },
      { key: "roastedStock", icon: Warehouse, href: "/admin/stock" },
    ],
  },
  {
    key: "sales",
    items: [
      { key: "orders", icon: ClipboardList, href: "/admin/orders" },
      { key: "payments", icon: Banknote },
      { key: "shipping", icon: Truck },
      { key: "discounts", icon: Tag, href: "/admin/vouchers" },
    ],
  },
  { key: "store", items: [{ key: "settings", icon: Settings, href: "/admin/settings" }] },
];

/** The item that matches the path best; "/admin" only matches exactly so it is not always active. */
export function activeHref(pathname: string): string | undefined {
  const hrefs = navGroups.flatMap((g) => g.items.map((i) => i.href)).filter((h): h is string => !!h);
  return hrefs
    .filter((h) => (h === "/admin" ? pathname === h : pathname === h || pathname.startsWith(h + "/")))
    .sort((a, b) => b.length - a.length)[0];
}
