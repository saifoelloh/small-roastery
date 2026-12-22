"use client";

import { fmt } from "@/lib/i18n";
import type { Dict } from "@/lib/i18n/dict";
import { type InputKind, groupedLength, numericProps } from "@/lib/number-input";
import type { FieldError, FieldErrors } from "@/lib/settings-form";

export const input = "mt-1 w-full min-h-11 rounded-lg border border-sand bg-white px-3 py-2 aria-[invalid=true]:border-red-700 read-only:bg-sand/30 disabled:bg-sand/30";
export const label = "block text-sm text-bean";

/** Field name -> localized message. */
export type Messages = Record<string, string | undefined>;

type S = Dict["admin"]["settings"];

function one(name: string, e: FieldError, s: S): string {
  const m = s.errors;
  switch (e.code) {
    case "required":
      return name === "origin_area_id" ? m.area : m.required;
    case "range":
      return e.min === 0 ? fmt(m.rangeLen, { max: e.max ?? 0 }) : fmt(m.range, { min: e.min ?? 0, max: e.max ?? 0 });
    case "format":
      return name === "order_prefix" ? m.prefix : name === "origin_postal_code" ? m.postal : m.format;
    case "tooMany":
      return fmt(m.tooMany, { max: e.max ?? 0 });
    default:
      return m[e.code];
  }
}

export function messagesFor(errors: FieldErrors, s: S): Messages {
  return Object.fromEntries(Object.entries(errors).map(([name, e]) => [name, one(name, e, s)]));
}

export function ErrorText({ id, message }: { id: string; message?: string }) {
  return message ? <p id={id} className="mt-1 text-sm text-red-700">{message}</p> : null;
}

type FieldProps = {
  name: string;
  text: string;
  hint?: string;
  messages: Messages;
  defaultValue: string | number | undefined;
  type?: "text" | "number" | "time" | "tel" | "date" | "datetime-local";
  attrs?: React.InputHTMLAttributes<HTMLInputElement>;
  className?: string;
  /** Refuses bad characters as they are typed; defaults from type (number -> whole or decimal1 by step, tel -> phone). */
  kind?: InputKind;
  /** The value as understood, shown under the field. */
  preview?: string | null;
};

/** A labelled input wired to its hint and error so screen readers read them with the field. */
export function Field({ name, text, hint, messages, defaultValue, type = "text", attrs, className, kind: kindProp, preview }: FieldProps) {
  const err = messages[name];
  const describedBy = [hint ? `${name}-hint` : "", preview ? `${name}-preview` : "", err ? `${name}-err` : ""].filter(Boolean).join(" ") || undefined;
  const kind = kindProp ?? (type === "number" ? ((attrs?.step ?? 1) === 1 ? "whole" : "decimal1") : type === "tel" ? "phone" : undefined);
  // type="number" reads "50.000" as 50 and drops "1.500.000", so whole numbers are typed as text and refuse bad characters as typed.
  const guard = kind ? numericProps(kind) : undefined;
  const { onChange, onFocus, onKeyDown, min, max, step, ...rest } = attrs ?? {};
  const native = (rest.type ?? guard?.type ?? type) === "number";
  const mono = guard && kind !== "phone";
  return (
    <div className={className}>
      <label htmlFor={name} className={label}>{text}</label>
      <input
        id={name}
        name={name}
        data-field={name}
        type={guard?.type ?? type}
        defaultValue={defaultValue}
        aria-invalid={err ? true : undefined}
        aria-describedby={describedBy}
        inputMode={guard?.inputMode}
        pattern={guard?.pattern}
        autoComplete={guard?.autoComplete}
        maxLength={kind === "whole" && typeof max === "number" && !native ? groupedLength(max) : undefined}
        className={`${input} ${mono || type === "time" || type === "date" || type === "datetime-local" ? "font-mono tabular-nums" : ""}`}
        onFocus={(e) => { guard?.onFocus(e); onFocus?.(e); }}
        onChange={(e) => { guard?.onChange(e); onChange?.(e); }}
        onKeyDown={(e) => { guard?.onKeyDown(e); onKeyDown?.(e); }}
        onPaste={guard?.onPaste}
        onDrop={guard?.onDrop}
        {...(native ? { min, max, step } : {})}
        {...rest}
      />
      {hint && <p id={`${name}-hint`} className="mt-1 text-xs text-muted">{hint}</p>}
      {preview && <p id={`${name}-preview`} aria-live="polite" className="mt-1 font-mono text-xs tabular-nums text-bean">= {preview}</p>}
      <ErrorText id={`${name}-err`} message={err} />
    </div>
  );
}

export function Section({ id, title, hint, children }: { id: string; title: string; hint: string; children: React.ReactNode }) {
  return (
    <section aria-labelledby={id} className="space-y-4 rounded-2xl border border-sand bg-white p-5">
      <div className="space-y-1">
        <h2 id={id} className="font-medium text-bean">{title}</h2>
        <p className="text-sm text-muted">{hint}</p>
      </div>
      {children}
    </section>
  );
}

export function Check({ name, text, hint, defaultChecked }: { name: string; text: string; hint?: string; defaultChecked: boolean }) {
  return (
    <div>
      <label className="flex min-h-11 items-center gap-3 text-sm text-bean">
        <input id={name} name={name} data-field={name} type="checkbox" defaultChecked={defaultChecked} aria-describedby={hint ? `${name}-hint` : undefined} className="h-6 w-6 shrink-0 accent-bean" />
        {text}
      </label>
      {hint && <p id={`${name}-hint`} className="ml-9 text-xs text-muted">{hint}</p>}
    </div>
  );
}

/** Weekday toggles; the group error attaches to the first box so focus lands inside the group. */
export function Days({ name, legend, names, selected, message }: { name: string; legend: string; names: string[]; selected: number[]; message?: string }) {
  return (
    <fieldset aria-describedby={message ? `${name}-err` : undefined}>
      <legend className={label}>{legend}</legend>
      <div className="mt-1 flex flex-wrap gap-2">
        {names.map((d, i) => (
          <label
            key={d}
            className="inline-flex min-h-11 min-w-11 cursor-pointer items-center justify-center rounded-lg border border-sand px-3 text-sm text-bean has-[:checked]:border-bean has-[:checked]:bg-bean has-[:checked]:text-cream has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-clay"
          >
            <input type="checkbox" name={name} value={i + 1} defaultChecked={selected.includes(i + 1)} data-field={i === 0 ? name : undefined} aria-invalid={message ? true : undefined} className="sr-only" />
            {d}
          </label>
        ))}
      </div>
      <ErrorText id={`${name}-err`} message={message} />
    </fieldset>
  );
}
