export type StockLevel = "empty" | "low" | "ok";

/** Below this many available grams a product is shown as low. Display only; there is no setting for it in the contract. */
export const LOW_STOCK_G = 500;

export const stockLevel = (availableG: number): StockLevel => (availableG <= 0 ? "empty" : availableG < LOW_STOCK_G ? "low" : "ok");

export function quotaLevel(used: number, cap: number): { level: "open" | "full"; percent: number } {
  if (cap <= 0 || used >= cap) return { level: "full", percent: 100 };
  return { level: "open", percent: Math.floor((used * 100) / cap) };
}
