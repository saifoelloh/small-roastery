import type { Dict } from "@/lib/i18n/dict";
import { type OrderStatus, type Tone, statusTone } from "@/lib/admin-orders";

export type OrdersText = Dict["admin"]["orders"];

const toneClass: Record<Tone, string> = {
  attention: "bg-bean text-cream",
  good: "bg-green-100 text-green-900",
  bad: "bg-red-100 text-red-900",
  neutral: "bg-sand text-bean",
};

export function StatusBadge({ status, text }: { status: OrderStatus; text: OrdersText }) {
  return (
    <span data-testid="order-status" className={`inline-flex shrink-0 items-center rounded-full px-3 py-1 text-xs font-medium ${toneClass[statusTone(status)]}`}>
      {text.status[status]}
    </span>
  );
}

export const mono = "font-mono tabular-nums";
