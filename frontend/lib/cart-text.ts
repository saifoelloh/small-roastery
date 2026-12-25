import { fmt } from "./i18n";
import type { Dict } from "./i18n/dict";
import { showGrams } from "./cart";

/** Why a stepper stopped. The grams are named only below 1,000 g; from there on the text says "maximum reached" (CAT-14). */
export function stopText(t: Dict["cart"], reason: "stock" | "size", availableG: number): string {
  if (reason === "size") return t.stopSize;
  const grams = showGrams(availableG);
  return grams === null ? t.stopStockMax : fmt(t.stopStockGrams, { grams });
}
