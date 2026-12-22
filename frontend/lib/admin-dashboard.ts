export type StockLevel = "empty" | "low" | "ok";

/** Below this many available grams a product is shown as low. Display only; there is no setting for it in the contract. */
export const LOW_STOCK_G = 500;

export const stockLevel = (availableG: number): StockLevel => (availableG <= 0 ? "empty" : availableG < LOW_STOCK_G ? "low" : "ok");

export function quotaLevel(used: number, cap: number): { level: "open" | "full"; percent: number } {
  if (cap <= 0 || used >= cap) return { level: "full", percent: 100 };
  return { level: "open", percent: Math.floor((used * 100) / cap) };
}

const dateTag = { en: "en-GB", id: "id-ID" } as const;

/** A calendar date from the API (YYYY-MM-DD) as text; read as UTC so the viewer's time zone cannot move the day. */
export function formatShipDate(date: string, lang: keyof typeof dateTag): string {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return "-";
  const d = new Date(`${date}T00:00:00Z`);
  if (Number.isNaN(d.getTime())) return "-";
  return new Intl.DateTimeFormat(dateTag[lang], { timeZone: "UTC", day: "numeric", month: "short", year: "numeric" }).format(d);
}
