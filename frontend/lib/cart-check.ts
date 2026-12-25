import type { PublicProduct } from "./api/public";
import { overStock, type CartItem } from "./cart";

export type CheckedProduct = Pick<PublicProduct, "name" | "available" | "is_archived" | "available_g"> & {
  variants: Pick<PublicProduct["variants"][number], "id" | "weight_g" | "price_idr" | "is_active" | "in_stock">[];
};

/** variant: size no longer sold; soldout/archived: product state; gone: product no longer public. */
export type CartIssue = "variant" | "soldout" | "archived" | "gone";
export type PriceChange = { variantId: string; name: string; weight_g: number; from: number; to: number };

/**
 * Compares cart lines with fresh public product data. `lookup[slug]`: product, null (404), or undefined (request failed).
 * Unavailable lines are only flagged; the rest adopt the current price and name. Lines past the shared stock are flagged
 * in `excess` (variantId -> units that fit) and left as they are (CHK-14); `stock` is each checked product's available_g.
 */
export function reconcile(items: CartItem[], lookup: Record<string, CheckedProduct | null | undefined>) {
  const issues: Record<string, CartIssue> = {};
  const priceChanges: PriceChange[] = [];
  const stock: Record<string, number> = {};
  const notInStock = new Set<string>();
  let unverified = false;
  const next = items.map((item) => {
    const p = lookup[item.productSlug];
    if (p === undefined) {
      unverified = true;
      return item;
    }
    if (p === null) {
      issues[item.variantId] = "gone";
      return item;
    }
    const v = p.variants.find((x) => x.id === item.variantId);
    if (!v || !v.is_active) {
      issues[item.variantId] = "variant";
      return item;
    }
    if (!p.available) {
      issues[item.variantId] = p.is_archived ? "archived" : "soldout";
      return item;
    }
    stock[item.productSlug] = p.available_g;
    if (!v.in_stock) notInStock.add(item.variantId);
    if (v.price_idr !== item.unit_price_idr) {
      priceChanges.push({ variantId: item.variantId, name: p.name, weight_g: v.weight_g, from: item.unit_price_idr, to: v.price_idr });
    }
    const fresh = { ...item, name: p.name, weight_g: v.weight_g, unit_price_idr: v.price_idr };
    // Keep the same object when nothing changed so callers can tell whether a write is needed.
    return fresh.name === item.name && fresh.weight_g === item.weight_g && fresh.unit_price_idr === item.unit_price_idr ? item : fresh;
  });
  const excess = overStock(next.filter((i) => !issues[i.variantId] && !notInStock.has(i.variantId)), stock);
  for (const id of notInStock) excess[id] = 0;
  return { items: next, issues, priceChanges, excess, stock, unverified };
}
