"use client";

import { ArrowLeft, Check as CheckIcon } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { ApiError, adminCreateVoucher, adminGetVoucher, adminUpdateVoucher } from "@/lib/api/admin";
import { formatNumber } from "@/lib/format";
import { localizeApiMessage } from "@/lib/api-error";
import { fmt, plural, type Locale } from "@/lib/i18n";
import { type Voucher, type VoucherErrors, type VoucherType, buildVoucherInput, isoToLocalInput } from "@/lib/voucher-form";
import { useT } from "../../i18n";
import { useAdminSession } from "../../session-context";
import { Done, Summary, ghostBtn, primaryBtn } from "../inventory-ui";
import { ErrorText, Field, type Messages, Section, input, label } from "../settings/fields";
import type { VoucherText } from "./voucher-ui";

type FormText = VoucherText["form"];
const TYPES: VoucherType[] = ["PERCENT", "FIXED", "SHIPPING"];

function messagesFor(errors: VoucherErrors, f: FormText, lang: Locale): Messages {
  const m = f.errors;
  return Object.fromEntries(
    Object.entries(errors).map(([name, e]) => {
      const nums = { min: formatNumber(e.min ?? 0, lang), max: formatNumber(e.max ?? 0, lang) };
      const text =
        e.code === "required" ? (name === "code" ? m.requiredCode : m.required)
        : e.code === "range" ? fmt(name === "code" ? m.rangeCode : m.range, nums)
        : e.code === "belowUsed" ? fmt(m.belowUsed, nums)
        : m[e.code];
      return [name, text];
    }),
  );
}

function VoucherForm({ initial, onSaved }: { initial: Voucher | null; onSaved?: (v: Voucher) => void }) {
  const { lang, t } = useT();
  const f = t.admin.vouchers.form;
  const csrf = useAdminSession().csrf_token;
  const router = useRouter();
  const created = useSearchParams().get("created") === "1";
  const [type, setType] = useState<VoucherType>(initial?.type ?? "FIXED");
  const [errors, setErrors] = useState<VoucherErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  const [done, setDone] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const used = initial?.used_count ?? 0;
  const locked = used > 0;
  const messages = messagesFor(errors, f, lang);
  const count = Object.keys(errors).length;
  const summary = serverError ?? (count > 0 ? fmt(count === 1 ? f.errSummary : f.errSummaryMany, { n: count }) : null);

  async function onSubmit(ev: React.FormEvent<HTMLFormElement>) {
    ev.preventDefault();
    const el = ev.currentTarget;
    setDone(null);
    setServerError(null);
    const built = buildVoucherInput(new FormData(el), { usedCount: used });
    if ("errors" in built) {
      setErrors(built.errors);
      const first = [...el.querySelectorAll<HTMLElement>("[data-field]")].find((x) => x.dataset.field && built.errors[x.dataset.field]);
      (first ?? el.querySelector<HTMLElement>("[data-summary]"))?.focus();
      return;
    }
    setErrors({});
    setBusy(true);
    try {
      if (initial) {
        const saved = await adminUpdateVoucher(csrf, initial.id, built.input);
        onSaved?.(saved);
        setDone(f.saved);
      } else {
        const made = await adminCreateVoucher(csrf, built.input);
        router.push(`/admin/vouchers/${made.id}?created=1`);
      }
    } catch (err) {
      const status = err instanceof ApiError ? err.status : 0;
      setServerError(status === 401 ? f.errSession : status === 409 ? (initial ? f.errConflictEdit : f.errConflictCreate) : status === 400 && err instanceof ApiError && err.message ? localizeApiMessage(err.code, err.message, lang, t.admin.apiErrors) : f.errSave);
      requestAnimationFrame(() => el.querySelector<HTMLElement>("[data-summary]")?.focus());
    } finally {
      setBusy(false);
    }
  }

  const clearField = (ev: React.ChangeEvent<HTMLFormElement>) => {
    const name = ev.target.name;
    setErrors((prev) => (name in prev ? Object.fromEntries(Object.entries(prev).filter(([k]) => k !== name)) : prev));
  };
  const num = (name: string, text: string, value: number | null | undefined, max: number, hint?: string, required?: boolean) => (
    <Field name={name} text={text} hint={hint} messages={messages} type="number" defaultValue={value ?? ""} attrs={{ max, required }} />
  );
  const when = (name: string, text: string, value: string | null | undefined, hint: string) => (
    <Field name={name} text={text} hint={hint} messages={messages} type="datetime-local" defaultValue={isoToLocalInput(value)} />
  );

  return (
    <form noValidate onSubmit={onSubmit} onChange={clearField} className="space-y-6">
      {locked && <p className="text-sm text-bean">{plural(lang, f.locked, used)}</p>}

      <Section id="voucher-offer" title={f.offerTitle} hint={f.offerHint}>
        <Field name="code" text={f.code} hint={f.codeHint} messages={messages} defaultValue={initial?.code ?? ""} attrs={{ readOnly: locked, required: true, minLength: 3, maxLength: 32, pattern: "[A-Za-z0-9_\\-]+", autoCapitalize: "characters", autoComplete: "off", spellCheck: false }} />
        <div>
          <label htmlFor="type" className={label}>{f.type}</label>
          <select id="type" name="type" data-field="type" value={type} disabled={locked} onChange={(e) => setType(e.target.value as VoucherType)} aria-invalid={messages.type ? true : undefined} className={`${input} text-sm`}>
            {TYPES.map((x) => <option key={x} value={x}>{f.types[x]}</option>)}
          </select>
          {locked && <input type="hidden" name="type" value={type} />}
          <ErrorText id="type-err" message={messages.type} />
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          {type === "PERCENT" && num("percent", f.percent, initial?.percent, 100, undefined, true)}
          {type === "FIXED" && num("amount_idr", f.amount, initial?.amount_idr, 100_000_000, undefined, true)}
          {type !== "FIXED" && num("max_discount_idr", f.cap, initial?.max_discount_idr, 100_000_000, f.capHint)}
        </div>
      </Section>

      <Section id="voucher-rules" title={f.rulesTitle} hint={f.rulesHint}>
        <div className="grid gap-4 sm:grid-cols-2">
          {num("min_spend_idr", f.minSpend, initial?.min_spend_idr ?? 0, 1_000_000_000, f.minSpendHint)}
          {num("max_total_uses", f.quota, initial?.max_total_uses, 1_000_000, f.quotaHint)}
          {num("max_per_buyer", f.perBuyer, initial?.max_per_buyer, 1000, f.perBuyerHint)}
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          {when("starts_at", f.starts, initial?.starts_at, f.startsHint)}
          {when("ends_at", f.ends, initial?.ends_at, f.endsHint)}
        </div>
        <label className="relative flex min-h-11 items-center gap-3 text-sm text-bean">
          <input id="is_active" name="is_active" data-field="is_active" type="checkbox" defaultChecked={initial?.is_active ?? true} aria-describedby="is_active-hint" className="peer absolute inset-0 h-full w-full cursor-pointer opacity-0" />
          <span aria-hidden className="flex h-6 w-6 shrink-0 items-center justify-center rounded border-2 border-bean bg-white text-transparent peer-checked:bg-bean peer-checked:text-cream peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-clay">
            <CheckIcon size={16} strokeWidth={3} />
          </span>
          {f.active}
        </label>
        <p id="is_active-hint" className="-mt-2 ml-9 text-xs text-muted">{f.activeHint}</p>
      </Section>

      <div className="space-y-3">
        <Summary text={summary} />
        <Done text={done ?? (created && initial ? f.created : null)} />
        <div className="flex flex-wrap gap-3">
          <button type="submit" disabled={busy} className={primaryBtn}>{busy ? f.saving : initial ? f.save : f.create}</button>
          <Link href="/admin/vouchers" className={ghostBtn}>{f.cancel}</Link>
        </div>
      </div>
    </form>
  );
}

export function VoucherEditor({ id }: { id?: string }) {
  const { t } = useT();
  const f = t.admin.vouchers.form;
  const [state, setState] = useState<{ voucher: Voucher | null; error: "notFound" | "load" | null; loading: boolean }>({ voucher: null, error: null, loading: !!id });

  useEffect(() => {
    if (!id) return;
    let current = true;
    adminGetVoucher(id).then(
      (voucher) => current && setState({ voucher, error: null, loading: false }),
      (e) => current && setState({ voucher: null, error: e instanceof ApiError && (e.status === 404 || e.status === 400) ? "notFound" : "load", loading: false }),
    );
    return () => {
      current = false;
    };
  }, [id]);

  return (
    <div className="space-y-6">
      <Link href="/admin/vouchers" className="inline-flex min-h-11 items-center gap-1.5 text-sm text-clay underline">
        <ArrowLeft aria-hidden size={16} />
        {f.back}
      </Link>
      {(!id || state.voucher || state.error) && <h1 className="font-serif text-2xl font-bold text-bean">{id ? f.titleEdit : f.titleNew}</h1>}
      {state.loading && <p className="text-muted">{t.admin.loading}</p>}
      {state.error && <p role="alert" className="text-sm text-red-700">{state.error === "notFound" ? f.notFound : f.loadError}</p>}
      {!id && <VoucherForm initial={null} />}
      {state.voucher && <VoucherForm key={state.voucher.id} initial={state.voucher} onSaved={(v) => setState((s) => ({ ...s, voucher: s.voucher && { ...s.voucher, ...v } }))} />}
    </div>
  );
}
