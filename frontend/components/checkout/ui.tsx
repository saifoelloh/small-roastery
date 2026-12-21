import type { ReactNode } from "react";

export const inputCls = "mt-1 w-full min-h-11 rounded-lg border border-sand bg-white px-3 py-2 text-bean aria-[invalid=true]:border-red-700";
export const labelCls = "block text-sm text-bean";
export const mono = "font-mono tabular-nums";

/** A numbered section separated by a hairline, no box (docs/ux.md visual rules). */
export function Section({ n, id, title, children }: { n: string; id: string; title: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className="space-y-4 border-t border-sand pt-6">
      <h2 id={id} className="flex items-baseline gap-3 font-serif text-xl font-semibold text-bean">
        <span className="font-mono text-sm font-normal tabular-nums text-muted">{n}</span>
        {title}
      </h2>
      {children}
    </section>
  );
}

/** Label, input, hint and error wired together for screen readers. */
export function TextField({
  id,
  label,
  hint,
  error,
  children,
}: {
  id: string;
  label: string;
  hint?: string;
  error?: string;
  children: (a: { id: string; "aria-invalid"?: true; "aria-describedby"?: string; className: string }) => ReactNode;
}) {
  const describedBy = [hint ? `${id}-hint` : "", error ? `${id}-err` : ""].filter(Boolean).join(" ") || undefined;
  return (
    <div>
      <label htmlFor={id} className={labelCls}>{label}</label>
      {children({ id, "aria-invalid": error ? true : undefined, "aria-describedby": describedBy, className: inputCls })}
      {hint && <p id={`${id}-hint`} className="mt-1 text-xs text-muted">{hint}</p>}
      {error && <p id={`${id}-err`} className="mt-1 text-sm text-red-700">{error}</p>}
    </div>
  );
}
