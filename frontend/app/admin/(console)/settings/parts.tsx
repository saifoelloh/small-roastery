"use client";

import { Plus, Search, Trash2 } from "lucide-react";
import { useState } from "react";
import { type ShippingArea, searchShippingAreas } from "@/lib/api/admin";
import { fmt } from "@/lib/i18n";
import { guardInput } from "@/lib/number-input";
import { type BankRow, MAX_BANKS, addBankRow, removeBankRow } from "@/lib/settings-form";
import { useT } from "../../i18n";
import { type Messages, ErrorText, input, label } from "./fields";

let seq = 0;
export const nextRowKey = () => `row${++seq}`;

export function BankAccounts({ rows, onChange, messages }: { rows: BankRow[]; onChange: (rows: BankRow[]) => void; messages: Messages }) {
  const { t } = useT();
  const s = t.admin.settings;
  const edit = (key: string, field: "bank" | "account_number" | "account_name", value: string) => onChange(rows.map((r) => (r.key === key ? { ...r, [field]: value } : r)));
  const field = (r: BankRow, f: "bank" | "account_number" | "account_name", text: string, extra: React.InputHTMLAttributes<HTMLInputElement>, hint?: string) => {
    const name = `bank_${r.key}_${f}`;
    const err = messages[name];
    const describedBy = [hint ? `${name}-hint` : "", err ? `${name}-err` : ""].filter(Boolean).join(" ") || undefined;
    return (
      <div>
        <label htmlFor={name} className={label}>{text}</label>
        <input id={name} name={name} data-field={name} value={r[f]} onChange={(ev) => { if (f === "account_number") guardInput(ev.target, "account"); edit(r.key, f, ev.target.value); }} aria-invalid={err ? true : undefined} aria-describedby={describedBy} className={input} {...extra} />
        {hint && <p id={`${name}-hint`} className="mt-1 text-xs text-muted">{hint}</p>}
        <ErrorText id={`${name}-err`} message={err} />
      </div>
    );
  };
  return (
    <div className="space-y-4">
      {messages.bank_list && <p role="alert" className="text-sm text-red-700">{messages.bank_list}</p>}
      <ul className="space-y-4">
        {rows.map((r, i) => (
          <li key={r.key}>
            <fieldset className="space-y-3 rounded-xl border border-sand p-4">
              <legend className="px-1 text-sm font-medium text-bean">{fmt(s.bankAccount, { n: i + 1 })}</legend>
              <div className="grid gap-3 sm:grid-cols-2">
                {field(r, "bank", s.bankName, { maxLength: 40, autoComplete: "off" })}
                {field(r, "account_name", s.bankHolder, { maxLength: 100, autoComplete: "off" })}
              </div>
              {field(r, "account_number", s.bankNumber, { minLength: 5, maxLength: 30, type: "text", inputMode: "numeric", pattern: "[0-9][0-9 .\\-]*[0-9]", autoComplete: "off", className: `${input} font-mono tabular-nums` }, s.bankNumberHint)}
              <button
                type="button"
                disabled={rows.length <= 1}
                onClick={() => onChange(removeBankRow(rows, r.key))}
                className="inline-flex min-h-11 items-center gap-1.5 rounded-lg px-3 text-sm text-bean underline disabled:cursor-not-allowed disabled:no-underline disabled:opacity-50"
              >
                <Trash2 aria-hidden size={16} /> {fmt(s.bankRemove, { n: i + 1 })}
              </button>
            </fieldset>
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap items-center gap-3">
        <button
          type="button"
          disabled={rows.length >= MAX_BANKS}
          onClick={() => onChange(addBankRow(rows, nextRowKey()))}
          className="inline-flex min-h-11 items-center gap-1.5 rounded-lg border border-bean px-4 text-sm text-bean hover:bg-sand/60 disabled:cursor-not-allowed disabled:opacity-50"
        >
          <Plus aria-hidden size={16} /> {s.bankAdd}
        </button>
        <p className="text-xs text-muted">{fmt(rows.length >= MAX_BANKS ? s.bankMaxReached : s.bankMax, { max: MAX_BANKS })}</p>
      </div>
    </div>
  );
}

/** Origin area: the stored value is an opaque area id, so the owner finds it by searching. */
export function AreaPicker({ areaId, areaName, onPick, error }: { areaId: string; areaName: string | null; onPick: (a: ShippingArea) => void; error?: string }) {
  const { t } = useT();
  const s = t.admin.settings;
  const [q, setQ] = useState("");
  const [results, setResults] = useState<ShippingArea[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);

  async function run() {
    const term = q.trim();
    if ([...term].length < 3) {
      setResults(null);
      return setNote(s.originShort);
    }
    setBusy(true);
    setNote(null);
    try {
      setResults(await searchShippingAreas(term));
    } catch {
      setResults(null);
      setNote(s.originSearchError);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-3">
      <input type="hidden" name="origin_area_id" value={areaId} />
      <p id="origin-chosen" className="text-sm text-bean">
        {areaId ? fmt(s.originChosen, { name: areaName ?? areaId }) : s.originNone}
      </p>
      <div className="flex flex-wrap items-end gap-2">
        <div className="min-w-0 flex-1 basis-56">
          <label htmlFor="origin-search" className={label}>{s.originSearch}</label>
          <input
            id="origin-search"
            data-field="origin_area_id"
            name="origin_q"
            type="search"
            enterKeyHint="search"
            spellCheck={false}
            value={q}
            onChange={(ev) => setQ(ev.target.value)}
            onKeyDown={(ev) => {
              if (ev.key === "Enter") {
                ev.preventDefault();
                void run();
              }
            }}
            aria-invalid={error ? true : undefined}
            aria-describedby={`origin-area-hint origin-chosen${error ? " origin-area-err" : ""}`}
            autoComplete="off"
            minLength={3}
            maxLength={100}
            className={input}
          />
        </div>
        <button type="button" onClick={() => void run()} disabled={busy} className="inline-flex min-h-11 items-center gap-1.5 rounded-lg border border-bean px-4 text-sm text-bean hover:bg-sand/60 disabled:opacity-60">
          <Search aria-hidden size={16} /> {busy ? s.originSearching : s.originSearchButton}
        </button>
      </div>
      <p id="origin-area-hint" className="text-xs text-muted">{s.originAreaHint}</p>
      <ErrorText id="origin-area-err" message={error} />
      <div role="status" aria-live="polite">
        {note && <p className="text-sm text-red-700">{note}</p>}
        {results && results.length === 0 && <p className="text-sm text-muted">{s.originNoResults}</p>}
      </div>
      {results && results.length > 0 && (
        <ul aria-label={s.originResults} className="divide-y divide-sand rounded-xl border border-sand">
          {results.map((a) => (
            <li key={a.id} className="flex flex-wrap items-center justify-between gap-2 px-3 py-1">
              <span className="min-w-0 py-2 text-sm text-bean">{a.name}</span>
              <button
                type="button"
                onClick={() => {
                  onPick(a);
                  setResults(null);
                  setQ("");
                }}
                className="inline-flex min-h-11 items-center rounded-lg px-3 text-sm text-bean underline"
              >
                {s.originPick}<span className="sr-only">: {a.name}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/** One announcement textarea with its character count; the form's key remounts it after a save. */
export function BannerField({ name, text, hint, defaultValue, error, lang }: { name: string; text: string; hint: string; defaultValue: string; error?: string; lang?: string }) {
  const [length, setLength] = useState([...defaultValue].length);
  return (
    <div>
      <label htmlFor={name} className="block text-sm text-bean">{text}</label>
      <textarea
        id={name}
        name={name}
        data-field={name}
        rows={2}
        maxLength={500}
        lang={lang}
        defaultValue={defaultValue}
        onChange={(ev) => setLength([...ev.target.value].length)}
        aria-invalid={error ? true : undefined}
        aria-describedby={`${name}-hint${error ? ` ${name}-err` : ""}`}
        className="mt-1 w-full min-h-11 rounded-lg border border-sand bg-white px-3 py-2 aria-[invalid=true]:border-red-700"
      />
      <p id={`${name}-hint`} className="mt-1 text-xs text-muted">{fmt(hint, { count: length })}</p>
      {error && <p id={`${name}-err`} className="mt-1 text-sm text-red-700">{error}</p>}
    </div>
  );
}
