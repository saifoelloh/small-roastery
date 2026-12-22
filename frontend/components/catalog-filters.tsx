import { Check } from "lucide-react";
import Link from "next/link";
import { useId } from "react";
import type { Facets } from "@/lib/api/public";
import { type CatalogParams, catalogHref, withChange } from "@/lib/catalog-query";
import type { Dict } from "@/lib/i18n/dict";
import type { Locale } from "@/lib/i18n";

const roastOrder = ["light", "light-medium", "medium", "medium-dark", "dark"];

/** Roast spectrum first (light to dark, case-insensitive), then anything else alphabetically. */
function byRoast(a: { value: string }, b: { value: string }) {
  const rank = (v: string) => {
    const i = roastOrder.indexOf(v.toLowerCase());
    return i === -1 ? roastOrder.length : i;
  };
  return rank(a.value) - rank(b.value) || a.value.localeCompare(b.value);
}

function Option({ href, selected, label, count }: { href: string; selected: boolean; label: string; count?: number }) {
  return (
    <Link
      href={href}
      rel="nofollow"
      aria-current={selected ? "true" : undefined}
      className={`flex min-h-11 items-center gap-3 rounded-lg px-2 text-sm hover:bg-sand/60 ${selected ? "font-medium text-bean" : "text-bean/80"}`}
    >
      <span aria-hidden className={`flex h-5 w-5 shrink-0 items-center justify-center rounded border ${selected ? "border-bean bg-bean text-cream" : "border-sand bg-white"}`}>
        {selected && <Check size={14} strokeWidth={3} />}
      </span>
      <span className="flex-1">{label}</span>
      {count != null && <span className="font-mono text-xs tabular-nums text-muted">{count}</span>}
    </Link>
  );
}

function Group({ title, children }: { title: string; children: React.ReactNode }) {
  // The panel renders twice (sheet and sidebar), so each group needs its own id.
  const id = useId();
  return (
    <div role="group" aria-labelledby={id} className="border-b border-sand py-3 last:border-0">
      <p id={id} className="mb-1 px-2 text-xs font-semibold uppercase tracking-wide text-muted">{title}</p>
      <div>{children}</div>
    </div>
  );
}

/** Every option is a plain link (toggle), so it works without JavaScript and keeps the URL as the single state. */
export function FilterPanel({ params, facets, lang, t, labels }: { params: CatalogParams; facets: Facets; lang: Locale; t: Dict["catalog"]; labels: Dict["labels"] }) {
  const href = (patch: Partial<CatalogParams>) => catalogHref(withChange(params, patch), lang);
  const facetOptions = (list: { value: string; count: number }[], selected?: string) => {
    const items = list.map((f) => ({ ...f }));
    if (selected && !items.some((i) => i.value.toLowerCase() === selected.toLowerCase())) items.push({ value: selected, count: 0 });
    return items;
  };
  const is = (a?: string, b?: string) => !!a && a.toLowerCase() === b?.toLowerCase();
  return (
    <div>
      <Group title={t.availability}>
        <Option href={href({ available: params.available ? undefined : true })} selected={!!params.available} label={t.inStock} />
      </Group>
      <Group title={t.type}>
        {(["FILTER", "ESPRESSO"] as const).map((v) => (
          <Option key={v} href={href({ type: params.type === v ? undefined : v })} selected={params.type === v} label={labels.type[v]} />
        ))}
      </Group>
      <Group title={t.series}>
        {(["DAILY", "LIMITED"] as const).map((v) => (
          <Option key={v} href={href({ series: params.series === v ? undefined : v })} selected={params.series === v} label={labels.series[v]} />
        ))}
      </Group>
      {facets.process.length > 0 && (
        <Group title={t.process}>
          {facetOptions(facets.process, params.process).map((o) => (
            <Option key={o.value} href={href({ process: is(params.process, o.value) ? undefined : o.value })} selected={is(params.process, o.value)} label={o.value} count={o.count || undefined} />
          ))}
        </Group>
      )}
      {facets.roast_level.length > 0 && (
        <Group title={t.roast}>
          {facetOptions(facets.roast_level, params.roast_level).sort(byRoast).map((o) => (
            <Option key={o.value} href={href({ roast_level: is(params.roast_level, o.value) ? undefined : o.value })} selected={is(params.roast_level, o.value)} label={o.value} count={o.count || undefined} />
          ))}
        </Group>
      )}
    </div>
  );
}
