"use client";

import { useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { ApiError, adminOrderAction, adminSetAddress, adminSetShipment } from "@/lib/api/admin";
import { type ActionSpec, type AdminOrder, buildAddressInput, buildNoteInput, buildShipmentInput, visibleActions } from "@/lib/admin-orders";
import type { InvErrors } from "@/lib/inventory-form";
import { formatRupiah } from "@/lib/format";
import { useT } from "../../i18n";
import { ErrorText, Field, input, label } from "../settings/fields";
import { Summary, ghostBtn, messagesFor, panel, primaryBtn, useInvForm } from "../inventory-ui";
import { type OrdersText, mono } from "./order-ui";

const dangerBtn = "inline-flex min-h-11 items-center justify-center rounded-lg bg-red-800 px-6 font-medium text-white hover:bg-red-900 disabled:opacity-60";

type Form = ReturnType<typeof useInvForm>;
type Built<T> = { input: T } | { errors: InvErrors };
type Saved = (order: AdminOrder, message: string) => void;

/** Turns the API's English text into the admin's language for the codes this screen knows. */
function localized(o: OrdersText) {
  return (e: unknown): never => {
    if (e instanceof ApiError) throw new ApiError(e.status, e.code, o.errors[e.code as keyof OrdersText["errors"]] ?? e.message);
    throw e;
  };
}

/** Validate, send, and hand the saved order back; a failure keeps the form open with the API's reason. */
async function save<T>(form: Form, el: HTMLFormElement, built: Built<T>, call: (csrf: string, body: T) => Promise<AdminOrder>, message: string, o: OrdersText, onSaved: Saved) {
  const got: { order?: AdminOrder } = {};
  const ok = await form.run(el, built, async (csrf, body) => void (got.order = await call(csrf, body).catch(localized(o))), message);
  if (ok && got.order) onSaved(got.order, message);
}

function TextBox({ name, text, hint, defaultValue, rows, min, max, messages }: { name: string; text: string; hint?: string; defaultValue: string; rows: number; min?: number; max: number; messages: Record<string, string | undefined> }) {
  const err = messages[name];
  const describedBy = [hint ? `${name}-hint` : "", err ? `${name}-err` : ""].filter(Boolean).join(" ") || undefined;
  return (
    <div>
      <label htmlFor={name} className={label}>{text}</label>
      <textarea id={name} name={name} data-field={name} rows={rows} minLength={min} maxLength={max} defaultValue={defaultValue} autoFocus aria-invalid={err ? true : undefined} aria-describedby={describedBy} className={input} />
      {hint && <p id={`${name}-hint`} className="mt-1 text-xs text-muted">{hint}</p>}
      <ErrorText id={`${name}-err`} message={err} />
    </div>
  );
}

function FormShell({ name, children, submit, onCancel, form, intro, danger }: { name: string; children?: React.ReactNode; submit: string; onCancel: () => void; form: Form; intro?: string; danger?: boolean }) {
  const { t } = useT();
  const o = t.admin.orders;
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    // Fields grab focus themselves; a confirmation without a field starts at its heading.
    if (!heading.current?.closest("form")?.querySelector("[data-field]")) heading.current?.focus();
  }, []);
  return (
    <>
      <h3 ref={heading} tabIndex={-1} className="font-medium text-bean outline-none">{name}</h3>
      {intro && <p className="text-sm text-muted">{intro}</p>}
      {children}
      <div className="flex flex-wrap items-center gap-3">
        <button type="submit" disabled={form.busy} className={danger ? dangerBtn : primaryBtn}>{form.busy ? o.act.saving : submit}</button>
        <button type="button" onClick={onCancel} className={ghostBtn}>{o.act.cancel}</button>
      </div>
      <Summary text={form.summary} />
    </>
  );
}

type FormProps = { order: AdminOrder; onSaved: Saved; onCancel: () => void };

/** Confirmation for the actions that move money or stock; the API has the final say. */
function NoteForm({ order, spec, onSaved, onCancel }: FormProps & { spec: ActionSpec }) {
  const { lang, t } = useT();
  const o = t.admin.orders;
  const form = useInvForm(t.admin.inventory);
  const messages = messagesFor(form.errors, t.admin.inventory, lang);
  const title = o.act[spec.action];
  async function onSubmit(ev: React.FormEvent<HTMLFormElement>) {
    ev.preventDefault();
    const el = ev.currentTarget;
    const built = buildNoteInput(String(new FormData(el).get("note") ?? ""), spec.note === "required");
    await save(form, el, built, (csrf, body) => adminOrderAction(csrf, order.id, spec.path, body), o.act.done, o, onSaved);
  }
  return (
    <form aria-label={title} method="post" onSubmit={onSubmit} onChange={form.onChange} noValidate className="space-y-3 border-t border-sand pt-4">
      <FormShell name={title} submit={o.act.confirm} onCancel={onCancel} form={form} danger={spec.tone === "danger"} intro={o.act.why[spec.action as keyof OrdersText["act"]["why"]]}>
        <p className="text-sm text-bean">
          <span className={mono}>{order.order_number}</span> · {o.detail.transfer}: <span className={`${mono} font-medium`}>{formatRupiah(order.transfer_amount_idr, lang)}</span>
        </p>
        {spec.note !== "none" && <TextBox name="note" text={spec.note === "required" ? o.act.note : o.act.noteOptional} defaultValue="" rows={3} max={500} messages={messages} />}
      </FormShell>
    </form>
  );
}

export function ShipForm({ order, mode, onSaved, onCancel }: FormProps & { mode: "ship" | "edit" }) {
  const { lang, t } = useT();
  const o = t.admin.orders;
  const d = o.detail;
  const form = useInvForm(t.admin.inventory);
  const messages = messagesFor(form.errors, t.admin.inventory, lang);
  const title = mode === "ship" ? o.act.ship : o.act.editTracking;
  const cur = mode === "edit" && order.shipment ? order.shipment : order.shipping;
  async function onSubmit(ev: React.FormEvent<HTMLFormElement>) {
    ev.preventDefault();
    const el = ev.currentTarget;
    await save(form, el, buildShipmentInput(new FormData(el)), (csrf, body) => adminSetShipment(csrf, order.id, body), o.act.done, o, onSaved);
  }
  return (
    <form aria-label={title} method="post" onSubmit={onSubmit} onChange={form.onChange} noValidate className="space-y-3 border-t border-sand pt-4">
      <FormShell name={title} submit={mode === "ship" ? o.act.saveShip : o.act.saveTracking} onCancel={onCancel} form={form}>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field name="courier" text={d.courier} messages={messages} defaultValue={cur.courier} attrs={{ maxLength: 60, autoComplete: "off", required: true }} />
          <Field name="service" text={d.service} messages={messages} defaultValue={cur.service} attrs={{ maxLength: 60, autoComplete: "off", required: true }} />
        </div>
        <Field name="tracking_number" text={d.tracking} messages={messages} defaultValue={mode === "edit" ? (order.shipment?.tracking_number ?? "") : ""} attrs={{ maxLength: 100, autoComplete: "off", autoCapitalize: "characters", spellCheck: false, required: true, autoFocus: true }} />
      </FormShell>
    </form>
  );
}

export function AddressForm({ order, onSaved, onCancel }: FormProps) {
  const { lang, t } = useT();
  const o = t.admin.orders;
  const form = useInvForm(t.admin.inventory);
  const messages = messagesFor(form.errors, t.admin.inventory, lang);
  async function onSubmit(ev: React.FormEvent<HTMLFormElement>) {
    ev.preventDefault();
    const el = ev.currentTarget;
    await save(form, el, buildAddressInput(new FormData(el)), (csrf, body) => adminSetAddress(csrf, order.id, body), o.act.addressDone, o, onSaved);
  }
  return (
    <form aria-label={o.act.changeAddress} method="post" onSubmit={onSubmit} onChange={form.onChange} noValidate className="mt-3 space-y-3">
      <FormShell name={o.act.changeAddress} submit={o.act.saveAddress} onCancel={onCancel} form={form}>
        <TextBox name="text" text={o.act.addressLabel} hint={o.act.addressHint} defaultValue={order.address.text} rows={4} min={10} max={500} messages={messages} />
      </FormShell>
    </form>
  );
}

/** Buttons come straight from allowed_actions; this panel never works out which transition is legal. */
export function ActionPanel({ order, onUpdated }: { order: AdminOrder; onUpdated: Saved }) {
  const { t } = useT();
  const o = t.admin.orders;
  const [open, setOpen] = useState<ActionSpec | null>(null);
  const [done, setDone] = useState<string | null>(null);
  const doneRef = useRef<HTMLParagraphElement>(null);
  const direct = useInvForm(t.admin.inventory);
  const specs = visibleActions(order.allowed_actions);

  const saved: Saved = (next, message) => {
    flushSync(() => {
      setOpen(null);
      setDone(message);
    });
    onUpdated(next, message);
    doneRef.current?.focus();
  };
  function close(spec: ActionSpec) {
    flushSync(() => setOpen(null));
    document.getElementById(`act-${spec.action}`)?.focus();
  }

  return (
    <section aria-labelledby="order-actions" className={panel}>
      <h2 id="order-actions" className="font-medium text-bean">{o.detail.actions}</h2>
      <p ref={doneRef} tabIndex={-1} role="status" className={`text-sm text-green-800 outline-none ${done ? "" : "hidden"}`}>{done}</p>
      {specs.length === 0 && <p className="text-sm text-muted">{o.detail.noActions}</p>}
      <div className="flex flex-wrap gap-2">
        {specs.map((s) => {
          const asksFirst = s.confirm || s.kind === "ship";
          return (
            <button
              key={s.action}
              id={`act-${s.action}`}
              type="button"
              disabled={direct.busy}
              aria-expanded={asksFirst ? open?.action === s.action : undefined}
              onClick={(e) => {
                setDone(null);
                if (asksFirst) setOpen(s);
                else void save(direct, e.currentTarget.closest("section")! as unknown as HTMLFormElement, { input: {} }, (csrf, body) => adminOrderAction(csrf, order.id, s.path, body), o.act.done, o, saved);
              }}
              className={s.tone === "danger" ? dangerBtn : s.tone === "primary" ? primaryBtn : ghostBtn}
            >
              {o.act[s.action]}
            </button>
          );
        })}
      </div>
      {open?.kind === "ship" && <ShipForm order={order} mode="ship" onSaved={saved} onCancel={() => close(open)} />}
      {open?.kind === "post" && <NoteForm key={open.action} order={order} spec={open} onSaved={saved} onCancel={() => close(open)} />}
      <Summary text={direct.summary} />
    </section>
  );
}
