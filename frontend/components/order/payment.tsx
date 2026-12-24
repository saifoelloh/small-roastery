"use client";

import { useEffect, useState, type FormEvent } from "react";
import { TextField } from "@/components/checkout/ui";
import { fetchStore } from "@/lib/api/checkout";
import { whatsappLink, type PublicStore } from "@/lib/checkout";
import { formatRupiah } from "@/lib/format";
import { fmt, type Locale } from "@/lib/i18n";
import { claimUi, formatCountdown, formatMinSec, formatWib, formatWibTime, localInputToIso, remainingSeconds, type OrderView } from "@/lib/order";
import { Breakdown, CopyButton, h2, type T } from "./parts";

export type Actions = {
  acting: "claim" | "undo" | null;
  error: string | null;
  onClaim: (body: { sender_name?: string; transferred_at?: string }) => void;
  onUndo: () => void;
};

const primary = "inline-flex min-h-12 w-full items-center justify-center rounded-lg bg-bean px-6 font-medium text-cream hover:bg-clay-dark disabled:cursor-not-allowed disabled:bg-sand disabled:text-bean sm:w-auto";
const secondary = "inline-flex min-h-11 items-center justify-center rounded-lg border border-bean px-5 font-medium text-bean hover:bg-surface disabled:cursor-not-allowed disabled:opacity-60";

function ErrorLine({ code, t }: { code: string | null; t: T }) {
  if (!code) return null;
  const msg = (t.claim.errors as Record<string, string>)[code] ?? t.claim.errors.unknown;
  return <p role="alert" className="mt-3 text-sm text-red-700">{msg}</p>;
}

function Deadline({ o, t, lang, now }: { o: OrderView; t: T; lang: Locale; now: number }) {
  const left = now > 0 ? remainingSeconds(o.expires_at, now) : null;
  return (
    <section data-testid="deadline" aria-label={t.pay.deadlineTitle} className="mt-4 space-y-2 border-t border-sand pt-4">
      <h2 className="text-lg font-medium text-bean">
        <span className="text-muted">{t.pay.deadlineTitle}</span> <time dateTime={o.expires_at}>{formatWib(o.expires_at, lang)}</time>
      </h2>
      {left !== null && (
        <p className="flex flex-wrap items-baseline gap-x-3 text-bean">
          <span className="text-sm text-muted">{t.pay.timeLeft}</span>
          <span data-testid="countdown" role="timer" aria-live="off" className="font-mono text-2xl font-semibold tabular-nums">{formatCountdown(left)}</span>
        </p>
      )}
      {left === 0 && <p role="status" className="text-sm text-bean">{t.pay.deadlinePassed}</p>}
      {o.claim.extended && <p className="text-sm text-bean">{fmt(t.pay.extended, { when: formatWib(o.expires_at, lang) })}</p>}
    </section>
  );
}

function Accounts({ o, t, store }: { o: OrderView; t: T; store: PublicStore | null }) {
  const accounts = o.bank_accounts.slice(0, 5);
  const wa = store ? whatsappLink(store.whatsapp_number, fmt(t.expired.contactText, { number: o.order_number })) : null;
  return (
    <section aria-labelledby="accounts-h" className="border-t border-sand pt-6">
      <h2 id="accounts-h" className={h2}>{t.pay.accountsTitle}</h2>
      {accounts.length === 0 ? (
        <p className="mt-3 text-bean">
          {t.pay.noAccounts}{" "}
          {wa && <a href={wa} className="inline-flex min-h-11 items-center font-medium text-clay-dark underline">{t.expired.contact}</a>}
        </p>
      ) : (
        <ul aria-labelledby="accounts-h" className="mt-3 divide-y divide-sand border-y border-sand">
          {accounts.map((a, i) => (
            <li key={i} className="flex items-center justify-between gap-4 py-4">
              <div className="min-w-0 flex-1">
                <p className="font-medium text-bean">{a.bank}</p>
                <p className="break-all font-mono text-lg tabular-nums text-bean">{a.account_number}</p>
                <p className="text-sm text-muted">{t.pay.accountName}: {a.account_name}</p>
              </div>
              <div className="shrink-0">
                <CopyButton text={a.account_number.replace(/\D/g, "")} label={t.pay.copyNumber} doneLabel={t.pay.copied} ariaLabel={fmt(t.pay.copyNumberFor, { bank: a.bank })} />
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** PAY-06: a way back to this page from another device, and help when the transferred amount was wrong. */
function Help({ o, t, store }: { o: OrderView; t: T; store: PublicStore | null }) {
  const wa = store ? whatsappLink(store.whatsapp_number, fmt(t.pay.wrongAmountText, { number: o.order_number })) : null;
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
      <CopyButton text={typeof window === "undefined" ? "" : window.location.href} label={t.pay.copyLink} doneLabel={t.pay.copied} />
      {wa && <a href={wa} className="inline-flex min-h-11 items-center font-medium text-clay-dark underline">{t.pay.wrongAmount}</a>}
    </div>
  );
}

function ClaimForm({ t, a }: { t: T; a: Actions }) {
  const [sender, setSender] = useState("");
  const [at, setAt] = useState("");
  function submit(e: FormEvent) {
    e.preventDefault();
    const name = sender.trim();
    const iso = localInputToIso(at);
    a.onClaim({ ...(name ? { sender_name: name } : {}), ...(iso ? { transferred_at: iso } : {}) });
  }
  return (
    <form onSubmit={submit} className="space-y-4">
      <TextField id="sender" label={t.claim.sender} hint={t.claim.senderHint}>
        {(p) => <input {...p} name="sender_name" type="text" maxLength={100} autoCapitalize="words" enterKeyHint="next" value={sender} onChange={(e) => setSender(e.target.value)} autoComplete="off" />}
      </TextField>
      <TextField id="transferred-at" label={t.claim.transferredAt} hint={t.claim.transferredAtHint}>
        {(p) => <input {...p} name="transferred_at" type="datetime-local" value={at} onChange={(e) => setAt(e.target.value)} />}
      </TextField>
      <button type="submit" disabled={a.acting !== null} className={primary}>
        {a.acting === "claim" ? t.claim.sending : t.claim.submit}
      </button>
      <ErrorLine code={a.error} t={t} />
    </form>
  );
}

function ReviewPanel({ o, t, now, a }: { o: OrderView; t: T; now: number; a: Actions }) {
  const left = o.claim.can_undo && o.claim.undo_deadline && now > 0 ? remainingSeconds(o.claim.undo_deadline, now) : null;
  return (
    <section aria-labelledby="review-title" className="border-t border-sand pt-6">
      <h2 id="review-title" tabIndex={-1} className={`${h2} scroll-mt-32 outline-none`}>{t.claim.reviewTitle}</h2>
      <p className="mt-2 text-bean">{t.claim.reviewBody}</p>
      {o.claim.can_undo && (
        <div className="mt-4 space-y-3">
          {left !== null && <p className="text-sm text-bean">{fmt(t.claim.undoLeft, { time: formatMinSec(left) })}</p>}
          <button type="button" onClick={a.onUndo} disabled={a.acting !== null} className={secondary}>
            {a.acting === "undo" ? t.claim.undoing : t.claim.undo}
          </button>
        </div>
      )}
      <ErrorLine code={a.error} t={t} />
    </section>
  );
}

function ClaimArea({ o, t, now, a }: { o: OrderView; t: T; now: number; a: Actions }) {
  const ui = claimUi(o, now);
  return (
    <>
      {o.claim.admin_note && (
        <section data-testid="admin-note" className="border-l-4 border-clay bg-surface p-4 text-bean">
          <p className="text-sm font-semibold">{t.pay.adminNote}</p>
          <p className="mt-1 break-words">{o.claim.admin_note}</p>
        </section>
      )}
      <section aria-labelledby="claim-h" className="border-t border-sand pt-6">
        <h2 id="claim-h" className={h2}>{t.claim.title}</h2>
        {ui.kind === "claim" && (
          <div className="mt-3 space-y-4">
            <p className="text-bean">{t.claim.lead}</p>
            <ClaimForm t={t} a={a} />
          </div>
        )}
        {ui.kind === "limit" && <p className="mt-3 text-bean">{t.claim.limit}</p>}
        {ui.kind === "wait" && <p className="mt-3 text-bean">{fmt(t.claim.wait, { time: formatWibTime(ui.until) })}</p>}
        {ui.kind !== "claim" && <ErrorLine code={a.error} t={t} />}
      </section>
    </>
  );
}

/** AWAITING_PAYMENT and PAYMENT_REVIEW: the exact amount, where to send it, the deadline, and the claim controls. */
export function PaymentColumn({ o, t, lang, now, a, store }: { o: OrderView; t: T; lang: Locale; now: number; a: Actions; store: PublicStore | null }) {
  const review = o.status === "PAYMENT_REVIEW";
  return (
    <div data-testid="pay-column" className="space-y-8">
      <section aria-labelledby="amount-h" className="rounded-2xl border border-sand bg-white p-5">
        <h2 id="amount-h" className="text-sm font-medium text-muted">{t.pay.amountTitle}</h2>
        <div className="mt-1 flex flex-wrap items-center justify-between gap-3">
          <p data-testid="transfer-amount" className="font-mono text-3xl font-semibold tabular-nums text-bean sm:text-4xl">{formatRupiah(o.transfer_amount_idr, lang)}</p>
          <CopyButton text={String(o.transfer_amount_idr)} label={t.pay.copyAmount} doneLabel={t.pay.copied} />
        </div>
        <p className="mt-2 text-sm text-muted">{t.pay.amountHint}</p>
        <Deadline o={o} t={t} lang={lang} now={now} />
        <div className="mt-4 border-t border-sand pt-4">
          <Breakdown o={o} t={t} lang={lang} totalLabel={t.pay.total} note />
        </div>
      </section>
      <Accounts o={o} t={t} store={store} />
      <Help o={o} t={t} store={store} />
      {review ? <ReviewPanel o={o} t={t} now={now} a={a} /> : <ClaimArea o={o} t={t} now={now} a={a} />}
    </div>
  );
}

/** EXPIRED: no amount, no accounts. PAY-13 still lets the buyer report a late transfer, which only alerts the admin. */
export function ExpiredColumn({ o, t, now, a, store }: { o: OrderView; t: T; now: number; a: Actions; store: PublicStore | null }) {
  const wa = store ? whatsappLink(store.whatsapp_number, fmt(t.expired.contactText, { number: o.order_number })) : null;
  const heard = o.claim.claim_count > 0;
  const ui = claimUi(o, now);
  return (
    <div data-testid="expired-column" className="space-y-6">
      <section aria-labelledby="expired-h" className="border-t border-sand pt-6">
        <h2 id="expired-h" className={h2}>{t.expired.title}</h2>
        <p className="mt-2 text-bean">{t.expired.body}</p>
        <p className="mt-2 text-bean">{t.expired.late}</p>
        {heard && <p role="status" className="mt-3 font-medium text-bean">{t.expired.sent}</p>}
        <div className="mt-4 flex flex-wrap items-center gap-3">
          {ui.kind === "claim" && (
            <button type="button" onClick={() => a.onClaim({})} disabled={a.acting !== null} className={secondary}>
              {a.acting === "claim" ? t.claim.sending : t.expired.button}
            </button>
          )}
          {wa && (
            <a href={wa} className="inline-flex min-h-11 items-center font-medium text-clay-dark underline">{t.expired.contact}</a>
          )}
        </div>
        <ErrorLine code={a.error} t={t} />
      </section>
    </div>
  );
}

/** Loads the store contact once; null until it arrives or if it cannot be read. */
export function useStore(enabled: boolean): PublicStore | null {
  const [store, setStore] = useState<PublicStore | null>(null);
  useEffect(() => {
    if (!enabled) return;
    let live = true;
    void fetchStore().then((s) => live && setStore(s));
    return () => {
      live = false;
    };
  }, [enabled]);
  return store;
}
