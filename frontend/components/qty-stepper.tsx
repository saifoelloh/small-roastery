"use client";

import { Minus, Plus } from "lucide-react";
import { MAX_QTY } from "@/lib/cart";

const btn = "inline-flex size-11 items-center justify-center text-bean hover:bg-sand disabled:cursor-not-allowed disabled:text-muted/50 disabled:hover:bg-transparent";

/** Quantity control with 44px buttons; the value is shown, not typed, so it can never be out of range. */
export function QtyStepper({
  value,
  onChange,
  labels,
}: {
  value: number;
  onChange: (n: number) => void;
  labels: { group: string; decrease: string; increase: string };
}) {
  return (
    <div role="group" aria-label={labels.group} className="inline-flex items-center rounded-lg border border-sand bg-white">
      <button type="button" aria-label={labels.decrease} disabled={value <= 1} onClick={() => onChange(value - 1)} className={`${btn} rounded-l-lg`}>
        <Minus aria-hidden size={16} />
      </button>
      <span aria-live="polite" className="min-w-9 text-center font-mono tabular-nums text-bean">{value}</span>
      <button type="button" aria-label={labels.increase} disabled={value >= MAX_QTY} onClick={() => onChange(value + 1)} className={`${btn} rounded-r-lg`}>
        <Plus aria-hidden size={16} />
      </button>
    </div>
  );
}
