"use client";

import { useSyncExternalStore } from "react";

const noSubscribe = () => () => {};

/** Submits its form as soon as the choice changes; without JavaScript the search button submits it. */
export function SortSelect({ name, value, options, label }: { name: string; value: string; options: { value: string; label: string }[]; label: string }) {
  // False on the server and during hydration, true once the change handler is attached (tests wait for it).
  const hydrated = useSyncExternalStore(noSubscribe, () => true, () => false);
  return (
    <label className="flex flex-wrap items-center justify-end gap-2 text-sm text-muted">
      <span className="whitespace-nowrap">{label}</span>
      <select
        key={value}
        name={name}
        defaultValue={value}
        data-hydrated={hydrated}
        onChange={(e) => e.currentTarget.form?.requestSubmit()}
        className="min-h-11 rounded-lg border border-sand bg-white px-3 text-sm text-bean"
      >
        {options.map((o) => (
          <option key={o.value} value={o.value}>{o.label}</option>
        ))}
      </select>
    </label>
  );
}
