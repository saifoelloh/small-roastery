"use client";

import { useState } from "react";
import { ApiError } from "@/lib/api/admin";
import { localizeApiMessage } from "@/lib/api-error";
import { formatNumber } from "@/lib/format";
import { fmt, type Locale } from "@/lib/i18n";
import type { Dict } from "@/lib/i18n/dict";
import type { InvErrors } from "@/lib/inventory-form";
import { useT } from "../i18n";
import { useAdminSession } from "../session-context";
import { ErrorText, input, label, type Messages } from "./settings/fields";

export type Inv = Dict["admin"]["inventory"];

export const panel = "space-y-4 rounded-2xl border border-sand bg-white p-5";
export const primaryBtn = "inline-flex min-h-11 items-center justify-center rounded-lg bg-bean px-6 font-medium text-cream hover:bg-bean/90 disabled:opacity-60";
export const ghostBtn = "inline-flex min-h-11 items-center justify-center rounded-lg border border-sand bg-white px-4 text-sm text-bean hover:border-bean disabled:opacity-60";
export const tabLink = (on: boolean) => `inline-flex min-h-11 items-center rounded-full border px-4 text-sm ${on ? "border-bean bg-bean text-cream" : "border-sand bg-white text-bean hover:border-bean"}`;
export const dd = "font-mono tabular-nums text-bean";

const TEXT_FIELDS = new Set(["supplier", "profile", "note", "reason", "courier", "service", "tracking_number", "text"]);
const EXCEEDS: Record<string, "planExceeds" | "completeExceeds" | "adjustExceeds"> = { green_g: "planExceeds", roasted_g: "completeExceeds", grams: "adjustExceeds" };

/** Field name -> localized message. */
export function messagesFor(errors: InvErrors, i: Inv, lang: Locale): Messages {
  const m = i.errors;
  return Object.fromEntries(
    Object.entries(errors).map(([name, e]) => {
      const nums = { min: e.min ?? 0, max: formatNumber(e.max ?? 0, lang) };
      const text = e.code === "exceeds" ? fmt(m[EXCEEDS[name] ?? "planExceeds"], nums) : e.code === "range" ? fmt(TEXT_FIELDS.has(name) ? m.rangeText : m.range, nums) : m[e.code];
      return [name, text];
    }),
  );
}

/** Shared submit flow: validate, focus the first bad field, call the API, show the server's message. */
export function useInvForm(i: Inv) {
  const csrf = useAdminSession().csrf_token;
  const { lang, t } = useT();
  const [errors, setErrors] = useState<InvErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  const [done, setDone] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  /** `refuse` words a server refusal in the page's own text; undefined falls back to the API's message. */
  async function run<T>(el: HTMLFormElement, built: { input: T } | { errors: InvErrors }, send: (csrf: string, input: T) => Promise<unknown>, success: string, refuse?: (err: ApiError) => string | undefined): Promise<boolean> {
    setDone(null);
    setServerError(null);
    if ("errors" in built) {
      setErrors(built.errors);
      const first = [...el.querySelectorAll<HTMLElement>("[data-field]")].find((f) => f.dataset.field && built.errors[f.dataset.field]);
      (first ?? el.querySelector<HTMLElement>("[data-summary]"))?.focus();
      return false;
    }
    setErrors({});
    setBusy(true);
    try {
      await send(csrf, built.input);
      setDone(success);
      return true;
    } catch (err) {
      setServerError((err instanceof ApiError && refuse?.(err)) || (err instanceof ApiError && err.status === 401 ? i.errSession : err instanceof ApiError && err.status >= 400 && err.status < 500 && err.message ? localizeApiMessage(err.code, err.message, lang, t.admin.apiErrors) : i.errSave));
      requestAnimationFrame(() => el.querySelector<HTMLElement>("[data-summary]")?.focus());
      return false;
    } finally {
      setBusy(false);
    }
  }

  /** Editing a field drops its own error so a fixed value never sits next to a stale message. */
  const clearField = (name: string) => setErrors((prev) => (name in prev ? Object.fromEntries(Object.entries(prev).filter(([k]) => k !== name)) : prev));
  const onChange = (ev: React.ChangeEvent<HTMLFormElement>) => clearField(ev.target.name);
  const reset = () => {
    setErrors({});
    setServerError(null);
    setDone(null);
  };

  const count = Object.keys(errors).length;
  const summary = serverError ?? (count > 0 ? fmt(count === 1 ? i.errSummary : i.errSummaryMany, { n: count }) : null);
  return { onChange, errors, setErrors, done, setDone, busy, run, reset, summary, count };
}

export function Summary({ text }: { text: string | null }) {
  return <p data-summary tabIndex={-1} role={text ? "alert" : undefined} className="text-sm text-red-700 outline-none">{text}</p>;
}

export function Done({ text }: { text: string | null }) {
  return text ? <p role="status" className="text-sm text-green-800">{text}</p> : null;
}

export function Select({ name, text, messages, children, onChange, hint, disabled, value }: { name: string; text: string; messages: Messages; children: React.ReactNode; onChange?: (v: string) => void; hint?: string; disabled?: boolean; value?: string }) {
  const err = messages[name];
  const describedBy = [hint ? `${name}-hint` : "", err ? `${name}-err` : ""].filter(Boolean).join(" ") || undefined;
  return (
    <div>
      <label htmlFor={name} className={label}>{text}</label>
      <select id={name} name={name} data-field={name} required disabled={disabled} value={value} onChange={(e) => onChange?.(e.target.value)} aria-invalid={err ? true : undefined} aria-describedby={describedBy} className={`${input} text-sm`}>
        {children}
      </select>
      {hint && <p id={`${name}-hint`} className="mt-1 text-xs text-muted" aria-live="polite">{hint}</p>}
      <ErrorText id={`${name}-err`} message={err} />
    </div>
  );
}

export function TextArea({ name, text, hint, messages }: { name: string; text: string; hint?: string; messages: Messages }) {
  const err = messages[name];
  const describedBy = [hint ? `${name}-hint` : "", err ? `${name}-err` : ""].filter(Boolean).join(" ") || undefined;
  return (
    <div>
      <label htmlFor={name} className={label}>{text}</label>
      <textarea id={name} name={name} data-field={name} rows={2} required minLength={3} maxLength={300} aria-invalid={err ? true : undefined} aria-describedby={describedBy} className={input} />
      {hint && <p id={`${name}-hint`} className="mt-1 text-xs text-muted">{hint}</p>}
      <ErrorText id={`${name}-err`} message={err} />
    </div>
  );
}
