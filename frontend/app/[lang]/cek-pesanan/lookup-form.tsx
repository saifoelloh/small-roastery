"use client";

import { useActionState, useEffect, useRef } from "react";
import { TextField } from "@/components/checkout/ui";
import { numericProps } from "@/lib/number-input";
import type { Dict } from "@/lib/i18n/dict";
import type { LookupState } from "@/lib/order";
import { lookupAction } from "./actions";

const radio = "inline-flex min-h-11 cursor-pointer items-center gap-2 rounded-lg border border-sand bg-white px-4 text-bean has-[:checked]:border-clay has-[:checked]:bg-surface";

export function LookupForm({ lang, t }: { lang: string; t: Dict["lookup"] }) {
  const [state, action, pending] = useActionState<LookupState, FormData>(lookupAction, {});
  const form = useRef<HTMLFormElement>(null);
  const alertRef = useRef<HTMLParagraphElement>(null);

  // Move focus to what needs attention after a failed attempt.
  useEffect(() => {
    if (state.error) alertRef.current?.focus();
    else if (state.fields) form.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [state]);

  const f = state.fields ?? {};
  const v = state.values;
  return (
    <form ref={form} action={action} noValidate className="lookup-form mt-8 max-w-md space-y-6">
      <input type="hidden" name="lang" value={lang} />
      <TextField id="order-number" label={t.numberLabel} error={f.order ? t.fields[f.order === "required" ? "orderRequired" : "orderFormat"] : undefined}>
        {(p) => <input {...p} name="order_number" type="text" required minLength={5} maxLength={40} enterKeyHint="next" defaultValue={v?.orderNumber ?? ""} placeholder={t.numberPlaceholder} autoComplete="off" autoCapitalize="characters" spellCheck={false} className={`${p.className} font-mono placeholder:text-muted`} />}
      </TextField>

      <fieldset className="space-y-3">
        <legend className="mb-2 text-sm text-bean">{t.verifyLegend}</legend>
        <div className="flex flex-wrap gap-3">
          <label className={radio}>
            <input type="radio" name="method" value="email" defaultChecked={v?.method !== "phone"} className="size-4 accent-clay" />
            {t.byEmail}
          </label>
          <label className={radio}>
            <input type="radio" name="method" value="phone" defaultChecked={v?.method === "phone"} className="size-4 accent-clay" />
            {t.byPhone}
          </label>
        </div>
      </fieldset>

      <div className="lookup-email">
        <TextField id="email" label={t.emailLabel} error={f.email ? t.fields[f.email === "required" ? "emailRequired" : "emailFormat"] : undefined}>
          {(p) => <input {...p} name="email" type="email" maxLength={254} autoCapitalize="none" spellCheck={false} enterKeyHint="go" defaultValue={v?.email ?? ""} autoComplete="email" />}
        </TextField>
      </div>
      <div className="lookup-phone">
        <TextField id="phone" label={t.phoneLabel} hint={t.phoneHint} error={f.phone ? t.fields[f.phone === "required" ? "phoneRequired" : "phoneFormat"] : undefined}>
          {(p) => <input {...p} {...numericProps("digits")} name="phone_last4" pattern="[0-9]{4}" minLength={4} maxLength={4} enterKeyHint="go" defaultValue={v?.phoneLast4 ?? ""} className={`${p.className} font-mono`} />}
        </TextField>
      </div>

      {state.error && (
        <p ref={alertRef} role="alert" tabIndex={-1} className="rounded-lg border border-red-700 bg-white p-3 text-sm text-red-700 outline-none">
          {t.errors[state.error]}
        </p>
      )}

      <button type="submit" disabled={pending} className="inline-flex min-h-12 w-full items-center justify-center rounded-lg bg-bean px-6 font-medium text-cream hover:bg-clay-dark disabled:cursor-not-allowed disabled:bg-sand disabled:text-muted">
        {pending ? t.submitting : t.submit}
      </button>
    </form>
  );
}
