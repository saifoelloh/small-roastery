"use client";

import { useEffect, useRef, useState } from "react";
import { ApiError, adminGetSettings, adminUpdateSettings } from "@/lib/api/admin";
import { localizeApiMessage } from "@/lib/api-error";
import { fmt } from "@/lib/i18n";
import { type BankRow, type FieldErrors, type Settings, buildSettingsUpdate, toBankRows } from "@/lib/settings-form";
import { useT } from "../../i18n";
import { useAdminSession } from "../../session-context";
import { Check, Days, Field, type Messages, Section, messagesFor } from "./fields";
import { AreaPicker, BankAccounts, nextRowKey } from "./parts";

export function SettingsForm() {
  const { t } = useT();
  const [settings, setSettings] = useState<Settings | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    adminGetSettings().then(setSettings, () => setFailed(true));
  }, []);

  if (failed) return <p role="alert" className="text-red-700">{t.admin.settings.loadError}</p>;
  if (!settings) return <p className="text-muted">{t.admin.loading}</p>;
  return <Loaded initial={settings} />;
}

function Loaded({ initial }: { initial: Settings }) {
  const { lang, t } = useT();
  const s = t.admin.settings;
  const csrf = useAdminSession().csrf_token;
  const formRef = useRef<HTMLFormElement>(null);
  const saveRef = useRef<HTMLButtonElement>(null);
  const summaryRef = useRef<HTMLParagraphElement>(null);
  const refocusSave = useRef(false);

  const [settings, setSettings] = useState(initial);
  const [version, setVersion] = useState(0); // remounts the inputs so they show what the server stored
  const [banks, setBanks] = useState<BankRow[]>(() => toBankRows(initial.bank_accounts, nextRowKey));
  const [area, setArea] = useState({ id: initial.origin.area_id, name: null as string | null });
  const [announceLen, setAnnounceLen] = useState([...initial.announcement].length);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (refocusSave.current) {
      refocusSave.current = false;
      saveRef.current?.focus();
    }
  }, [version]);

  const messages: Messages = messagesFor(errors, s);
  const count = Object.keys(errors).length;
  const p = settings.shipping_promise;

  function focusFirstInvalid(bad: FieldErrors) {
    const fields = [...(formRef.current?.querySelectorAll<HTMLElement>("[data-field]") ?? [])];
    const first = fields.find((el) => el.dataset.field && bad[el.dataset.field]);
    (first ?? summaryRef.current)?.focus();
  }

  async function onSubmit(ev: React.FormEvent<HTMLFormElement>) {
    ev.preventDefault();
    setSaved(false);
    setServerError(null);
    const built = buildSettingsUpdate(new FormData(ev.currentTarget), banks);
    if ("errors" in built) {
      setErrors(built.errors);
      focusFirstInvalid(built.errors);
      return;
    }
    setErrors({});
    setSaving(true);
    try {
      const next = await adminUpdateSettings(csrf, built.update);
      setSettings(next);
      setBanks(toBankRows(next.bank_accounts, nextRowKey));
      setArea((a) => ({ id: next.origin.area_id, name: a.id === next.origin.area_id ? a.name : null }));
      setAnnounceLen([...next.announcement].length);
      refocusSave.current = true;
      setVersion((v) => v + 1);
      setSaved(true);
    } catch (err) {
      setServerError(err instanceof ApiError && err.status === 401 ? s.errSession : err instanceof ApiError && err.code === "validation" ? localizeApiMessage(err.code, err.message, lang, t.admin.apiErrors) : s.errSave);
      requestAnimationFrame(() => summaryRef.current?.focus());
    } finally {
      setSaving(false);
    }
  }

  const days = (list: number[]) => list;
  const summary = serverError ?? (count > 0 ? fmt(count === 1 ? s.errSummary : s.errSummaryMany, { n: count }) : null);

  return (
    <div className="space-y-6">
      <header className="space-y-1">
        <h1 className="font-serif text-2xl font-bold text-bean">{s.title}</h1>
        <p className="text-sm text-muted">{s.intro}</p>
      </header>

      <form ref={formRef} key={version} method="post" onSubmit={onSubmit} noValidate className="space-y-5">
        <Section id="sec-store" title={s.groups.store.title} hint={s.groups.store.hint}>
          <Check name="store_open" text={s.storeOpen} hint={s.storeOpenHint} defaultChecked={settings.store_open} />
          <div>
            <label htmlFor="announcement" className="block text-sm text-bean">{s.announcement}</label>
            <textarea
              id="announcement"
              name="announcement"
              data-field="announcement"
              rows={2}
              maxLength={500}
              defaultValue={settings.announcement}
              onChange={(ev) => setAnnounceLen([...ev.target.value].length)}
              aria-invalid={messages.announcement ? true : undefined}
              aria-describedby={`announcement-hint${messages.announcement ? " announcement-err" : ""}`}
              className="mt-1 w-full min-h-11 rounded-lg border border-sand bg-white px-3 py-2 aria-[invalid=true]:border-red-700"
            />
            <p id="announcement-hint" className="mt-1 text-xs text-muted">{fmt(s.announcementHint, { count: announceLen })}</p>
            {messages.announcement && <p id="announcement-err" className="mt-1 text-sm text-red-700">{messages.announcement}</p>}
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field name="order_prefix" text={s.orderPrefix} hint={s.orderPrefixHint} messages={messages} defaultValue={settings.order_prefix} attrs={{ minLength: 2, maxLength: 6, pattern: "[A-Za-z]{2,6}", autoComplete: "off", autoCapitalize: "characters", spellCheck: false, required: true }} />
            <Field name="daily_order_cap" text={s.dailyCap} hint={s.dailyCapHint} messages={messages} type="number" defaultValue={settings.daily_order_cap} attrs={{ min: 1, max: 1000, step: 1, required: true }} />
            <Field name="rest_days" text={s.restDays} hint={s.restDaysHint} messages={messages} type="number" defaultValue={settings.rest_days} attrs={{ min: 0, max: 30, step: 1, required: true }} />
            <Field name="completed_after_days" text={s.completedAfter} hint={s.completedAfterHint} messages={messages} type="number" defaultValue={settings.completed_after_days} attrs={{ min: 1, max: 60, step: 1, required: true }} />
            <Field name="shrink_filter" text={s.shrinkFilter} hint={s.shrinkHint} messages={messages} type="number" defaultValue={settings.shrink_default_pct.filter} attrs={{ min: 0, max: 50, step: 0.1, required: true }} />
            <Field name="shrink_espresso" text={s.shrinkEspresso} messages={messages} type="number" defaultValue={settings.shrink_default_pct.espresso} attrs={{ min: 0, max: 50, step: 0.1, required: true }} />
          </div>
        </Section>

        <Section id="sec-bank" title={s.groups.bank.title} hint={s.groups.bank.hint}>
          <BankAccounts rows={banks} onChange={setBanks} messages={messages} />
        </Section>

        <Section id="sec-shipping" title={s.groups.shipping.title} hint={s.groups.shipping.hint}>
          <AreaPicker areaId={area.id} areaName={area.name} onPick={(a) => setArea({ id: a.id, name: a.name })} error={messages.origin_area_id} />
          <div className="grid gap-4 sm:grid-cols-3">
            <Field name="origin_address" text={s.originAddress} messages={messages} defaultValue={settings.origin.address} className="sm:col-span-2" attrs={{ maxLength: 300, autoComplete: "off", required: true }} />
            <Field name="origin_postal_code" text={s.originPostal} hint={s.originPostalHint} messages={messages} kind="digits" defaultValue={settings.origin.postal_code ?? ""} attrs={{ maxLength: 5, pattern: "[0-9]{5}", autoComplete: "postal-code" }} />
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field name="packaging_tare_g" text={s.tare} hint={s.tareHint} messages={messages} type="number" defaultValue={settings.packaging_tare_g} className="sm:col-span-2" attrs={{ min: 0, max: 5000, step: 1, required: true }} />
            <div className="grid grid-cols-3 gap-3 sm:col-span-2">
              <Field name="box_length" text={s.boxLength} messages={messages} type="number" defaultValue={settings.box_dims.length_cm} attrs={{ min: 1, max: 200, step: 1, required: true }} />
              <Field name="box_width" text={s.boxWidth} messages={messages} type="number" defaultValue={settings.box_dims.width_cm} attrs={{ min: 1, max: 200, step: 1, required: true }} />
              <Field name="box_height" text={s.boxHeight} messages={messages} type="number" defaultValue={settings.box_dims.height_cm} attrs={{ min: 1, max: 200, step: 1, required: true }} />
            </div>
            <Field name="instant_rounding" text={s.instantRounding} hint={s.instantRoundingHint} messages={messages} type="number" defaultValue={settings.instant_rounding} attrs={{ min: 1, max: 100000, step: 1, required: true }} />
            <Field name="rate_cache_ttl_h" text={s.rateCache} hint={s.rateCacheHint} messages={messages} type="number" defaultValue={settings.rate_cache_ttl_h} attrs={{ min: 1, max: 168, step: 1, required: true }} />
          </div>
          <div className="space-y-3 border-t border-sand pt-4">
            <Check name="flat_enabled" text={s.flatEnabled} hint={s.flatEnabledHint} defaultChecked={settings.flat_rate_fallback.enabled} />
            <div className="grid gap-4 sm:grid-cols-2">
              <Field name="flat_cost" text={s.flatCost} messages={messages} type="number" defaultValue={settings.flat_rate_fallback.cost_idr} attrs={{ min: 0, max: 1000000, step: 1, required: true }} />
              <Field name="flat_label" text={s.flatLabel} messages={messages} defaultValue={settings.flat_rate_fallback.label} attrs={{ maxLength: 60, autoComplete: "off", required: true }} />
            </div>
          </div>
        </Section>

        <Section id="sec-schedule" title={s.groups.schedule.title} hint={s.groups.schedule.hint}>
          <div className="space-y-3">
            <h3 className="text-sm font-medium text-bean">{s.instantTitle}</h3>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field name="instant_start" text={s.instantStart} hint={s.timeHint} messages={messages} type="time" defaultValue={p.instant.window_start} attrs={{ required: true }} />
              <Field name="instant_end" text={s.instantEnd} hint={s.timeHint} messages={messages} type="time" defaultValue={p.instant.window_end} attrs={{ required: true }} />
            </div>
            <Days name="instant_days" legend={s.daysLegend} names={s.weekdaysShort} selected={days(p.instant.ship_days)} message={messages.instant_days} />
          </div>
          <div className="space-y-3 border-t border-sand pt-4">
            <h3 className="text-sm font-medium text-bean">{s.regularTitle}</h3>
            <Field name="regular_cutoff" text={s.regularCutoff} hint={s.timeHint} messages={messages} type="time" defaultValue={p.regular.cutoff} className="sm:max-w-xs" attrs={{ required: true }} />
            <Days name="regular_days" legend={s.daysLegend} names={s.weekdaysShort} selected={days(p.regular.ship_days)} message={messages.regular_days} />
          </div>
        </Section>

        <Section id="sec-payment" title={s.groups.payment.title} hint={s.groups.payment.hint}>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field name="payment_ttl_hours" text={s.paymentTtl} hint={s.paymentTtlHint} messages={messages} type="number" defaultValue={settings.payment_ttl_hours} attrs={{ min: 1, max: 168, step: 1, required: true }} />
            <div className="hidden sm:block" aria-hidden />
            <Field name="claim_extension_hours" text={s.claimExtension} hint={s.claimExtensionHint} messages={messages} type="number" defaultValue={settings.claim_extension_hours} attrs={{ min: 0, max: 48, step: 1, required: true }} />
            <Field name="claim_undo_seconds" text={s.claimUndo} hint={s.claimUndoHint} messages={messages} type="number" defaultValue={settings.claim_undo_seconds} attrs={{ min: 0, max: 3600, step: 1, required: true }} />
          </div>
          <div className="space-y-3 border-t border-sand pt-4">
            <h3 className="text-sm font-medium text-bean">{s.codeTitle}</h3>
            <p className="text-xs text-muted">{s.codeHint}</p>
            <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
              <Field name="code_min" text={s.codeMin} messages={messages} type="number" defaultValue={settings.unique_code_range.min} attrs={{ min: 1, max: 9999, step: 1, required: true }} />
              <Field name="code_max" text={s.codeMax} messages={messages} type="number" defaultValue={settings.unique_code_range.max} attrs={{ min: 1, max: 9999, step: 1, required: true }} />
              <Field name="code_ext_min" text={s.codeExtMin} messages={messages} type="number" defaultValue={settings.unique_code_range.extended_min} attrs={{ min: 1, max: 99999, step: 1, required: true }} />
              <Field name="code_ext_max" text={s.codeExtMax} messages={messages} type="number" defaultValue={settings.unique_code_range.extended_max} attrs={{ min: 1, max: 99999, step: 1, required: true }} />
            </div>
          </div>
        </Section>

        <Section id="sec-contact" title={s.groups.contact.title} hint={s.groups.contact.hint}>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field name="whatsapp_number" text={s.whatsapp} hint={s.whatsappHint} messages={messages} type="tel" defaultValue={settings.whatsapp_number} attrs={{ minLength: 8, maxLength: 20, autoComplete: "off" }} />
            <Field name="pirt_number" text={s.pirt} hint={s.pirtHint} messages={messages} defaultValue={settings.pirt_number} attrs={{ maxLength: 60, autoComplete: "off" }} />
          </div>
        </Section>

        <div className="sticky bottom-0 -mx-4 space-y-2 border-t border-sand bg-cream/95 px-4 py-3 backdrop-blur md:static md:mx-0 md:border-0 md:bg-transparent md:p-0">
          <div className="flex flex-wrap items-center gap-3">
            <button ref={saveRef} type="submit" disabled={saving} className="min-h-11 rounded-lg bg-bean px-6 font-medium text-cream hover:bg-bean/90 disabled:opacity-60">
              {saving ? s.saving : s.save}
            </button>
            {saved && <p role="status" className="text-sm text-green-800">{s.saved}</p>}
          </div>
          <p ref={summaryRef} tabIndex={-1} role={summary ? "alert" : undefined} className="text-sm text-red-700 outline-none">{summary}</p>
        </div>
      </form>
    </div>
  );
}
