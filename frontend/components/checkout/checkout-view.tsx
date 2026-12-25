"use client";

import dynamic from "next/dynamic";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { cartStore, subtotal } from "@/lib/cart";
import { announcementFor, announcementLang } from "@/lib/announcement";
import { type InputKind, guardInput } from "@/lib/number-input";
import { clearDraft, loadDraft, saveDraft } from "@/lib/checkout-draft";
import { cityCentre, nearCity, toPoint, type Cities, type Point } from "@/lib/map-pin";
import { ShopError, createOrder, fetchStore, getRates, validateVoucher } from "@/lib/api/checkout";
import {
  FAKE_CAPTCHA_TOKEN,
  FIELD_ORDER,
  NOTE_MAX,
  areaPostal,
  buildOrderRequest,
  cleanPhone,
  keyHolder,
  preselectRate,
  rateKey,
  shortageQty,
  validate,
  waitParts,
  whatsappLink,
  type FieldErrors,
  type OrderFailure,
  type PublicStore,
  type ShippingArea,
  type Totals,
  type Values,
} from "@/lib/checkout";
import type { Dict } from "@/lib/i18n/dict";
import { fmt, localePath, plural, type Locale } from "@/lib/i18n";
import { AreaSearch } from "./area-search";
import { ShippingOptions, type RatesState } from "./shipping-options";
import { OrderSummary, type VoucherState } from "./summary";
import { TotalChanged } from "./total-changed";
import { Section, TextField, labelCls } from "./ui";
import { useCart } from "../use-cart";
import { useCartCheck } from "../use-cart-check";

const EMPTY: Values = { name: "", phone: "", email: "", address: "", postal: "", note: "" };
const pinBtn = "inline-flex min-h-11 items-center rounded-lg border border-sand bg-white px-4 text-sm font-medium text-bean hover:border-bean disabled:opacity-60";
const FIELD_ID: Record<string, string> = { name: "name", phone: "phone", email: "email", area: "area-q", address: "address", postal: "postal", shipping: "shipping-group", note: "note" };

// Leaflet is fetched only when the buyer opens the map.
const PinMap = dynamic(() => import("./pin-map"), { ssr: false, loading: () => <div aria-hidden className="h-72 w-full rounded-lg border border-sand bg-surface" /> });

export function CheckoutView({ lang, t }: { lang: Locale; t: Dict["checkout"] }) {
  const router = useRouter();
  const { items, ready } = useCart();
  const check = useCartCheck(items, ready, false);
  const [restored] = useState(loadDraft);
  const [store, setStore] = useState<PublicStore | null>(null);
  const [values, setValues] = useState<Values>(restored?.values ?? EMPTY);
  const [area, setArea] = useState<ShippingArea | null>(restored?.area ?? null);
  const [pin, setPin] = useState<Point | null>(null);
  const [geo, setGeo] = useState<"idle" | "locating" | "denied">("idle");
  const [mapOpen, setMapOpen] = useState(false);
  const [rates, setRates] = useState<RatesState>({ status: "idle" });
  const [ratesTick, setRatesTick] = useState(0);
  const [selected, setSelected] = useState<string | null>(null);
  const [voucherInput, setVoucherInput] = useState("");
  const [voucher, setVoucher] = useState<VoucherState | null>(null);
  const [captcha, setCaptcha] = useState<string | null>(null);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [failure, setFailure] = useState<{ f: OrderFailure; wait?: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [waitUntil, setWaitUntil] = useState<number | null>(null);
  const [now, setNow] = useState(0);
  const [summaryTick, setSummaryTick] = useState(0);
  // The totals the server computed when they differed from what the buyer saw, waiting for an explicit OK (CHK-15).
  const [pending, setPending] = useState<{ seen: Totals; fresh: Totals } | null>(null);
  const [panelTick, setPanelTick] = useState(0);
  // Units left per cart line, as the server last reported them (CHK-14).
  const [short, setShort] = useState<Record<string, number>>({});
  const inFlight = useRef(false);
  const key = useRef<ReturnType<typeof keyHolder>>(null);
  const summaryRef = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const noAnswerRef = useRef<HTMLDivElement>(null);
  // A location answer that arrives after the area changed belongs to the old area and is dropped (SHP-10).
  const geoRun = useRef(0);
  // The courier the buyer chose themselves; an automatic pick is not kept (CHK-12).
  const picked = useRef<string | null>(null);

  const itemsKey = useMemo(() => items.map((i) => `${i.variantId}:${i.qty}`).join(","), [items]);
  const cartItems = useMemo(() => items.map((i) => ({ variant_id: i.variantId, qty: i.qty })), [items]);
  // The city table is loaded once an area is chosen; until then the server alone checks the pin (SHP-10).
  const [cities, setCities] = useState<Cities | null>(null);
  useEffect(() => {
    if (area && !cities) import("@/lib/cities.json").then((m) => setCities(m.default), () => {});
  }, [area, cities]);
  const farPin = !!(pin && area && cities && !nearCity(cities, area.city, pin));
  const coords = farPin ? null : pin;
  const coordsKey = coords ? `${coords.lat},${coords.lng}` : "";

  useEffect(() => {
    void fetchStore().then(setStore);
  }, []);

  // Keep the typed fields and the area for refresh and cart -> back; cleared once the order is placed.
  useEffect(() => {
    if (!done) saveDraft({ values, area });
  }, [values, area, done]);

  // Rates follow the area, the pin and the cart; INSTANT options only exist when a pin was given (SHP-10).
  useEffect(() => {
    if (!area || !itemsKey) return;
    const ac = new AbortController();
    queueMicrotask(() => !ac.signal.aborted && setRates({ status: "loading" }));
    getRates({ destination_area_id: area.id, items: cartItems, ...(coords ? { dest_lat: coords.lat, dest_lng: coords.lng } : {}) }, ac.signal).then(
      (r) => {
        setRates({ status: "ok", rates: r.rates, manual: r.need_manual_confirmation });
        const pick = preselectRate(r.rates, picked.current);
        if (pick !== picked.current) picked.current = null;
        setSelected(pick);
      },
      (err: unknown) => {
        if (ac.signal.aborted) return;
        setRates({ status: err instanceof ShopError ? (err.status === 429 ? "limited" : err.code === "timeout" ? "slow" : "failed") : "failed" });
        setSelected(null);
      },
    );
    return () => ac.abort();
    // coords is derived from coordsKey; cartItems from itemsKey.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [area, itemsKey, coordsKey, ratesTick]);

  useEffect(() => {
    if (waitUntil === null) return;
    const id = setInterval(() => {
      setNow(Date.now());
      if (Date.now() >= waitUntil) setWaitUntil(null);
    }, 1000);
    return () => clearInterval(id);
  }, [waitUntil]);

  useEffect(() => {
    if (summaryTick > 0) (noAnswerRef.current ?? summaryRef.current)?.focus();
  }, [summaryTick]);

  useEffect(() => {
    if (panelTick > 0) panelRef.current?.focus();
  }, [panelTick]);

  // Another tab changed the cart: what the server said about the old lines no longer applies.
  useEffect(() => {
    queueMicrotask(() => {
      setPending(null);
      setShort({});
    });
  }, [itemsKey]);

  const rate = rates.status === "ok" ? (rates.rates.find((r) => rateKey(r) === selected) ?? null) : null;
  const shippingCost = rate?.cost_idr ?? null;
  // An area that supplies a valid postal code makes the field unnecessary; it is still sent (CHK-13).
  const fromArea = areaPostal(area);

  const voucherAc = useRef<AbortController | null>(null);
  const checkVoucher = useCallback(
    (code: string) => {
      voucherAc.current?.abort();
      const ac = new AbortController();
      voucherAc.current = ac;
      const email = values.email.trim();
      const phone = cleanPhone(values.phone.trim());
      setVoucher({ code, status: "checking", discount: 0 });
      validateVoucher(
        {
          code,
          items: cartItems,
          ...(/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email) ? { email } : {}),
          ...(/^(\+?62|0)8[1-9][0-9]{7,11}$/.test(phone) ? { phone } : {}),
          ...(shippingCost !== null ? { shipping_cost_idr: shippingCost } : {}),
        },
        ac.signal,
      ).then(
        (r) => setVoucher(r.valid ? { code, status: "valid", discount: r.discount_idr } : { code, status: "invalid", discount: 0, reason: r.reason }),
        (err) => !ac.signal.aborted && setVoucher({ code, status: err instanceof ShopError && err.code === "timeout" ? "slow" : "unavailable", discount: 0 }),
      );
    },
    [cartItems, shippingCost, values.email, values.phone],
  );

  // A valid code is checked again when the shipping cost changes, because shipping vouchers depend on it.
  const validCode = voucher?.status === "valid" ? voucher.code : null;
  const lastCost = useRef<number | null>(null);
  useEffect(() => {
    if (lastCost.current === shippingCost) return;
    lastCost.current = shippingCost;
    if (validCode) queueMicrotask(() => checkVoucher(validCode));
  }, [shippingCost, validCode, checkVoucher]);

  if (!ready) {
    return (
      <p className="min-h-40 text-muted">
        {t.loading}
        <noscript> {t.needsJs}</noscript>
      </p>
    );
  }
  if (done) {
    return (
      <p role="status" className="min-h-40 text-bean">
        {t.redirecting}
      </p>
    );
  }
  if (items.length === 0) {
    return (
      <div className="space-y-3 border-t border-sand py-10">
        <h2 className="font-serif text-xl font-semibold text-bean">{t.empty}</h2>
        <p className="text-muted">{t.emptyHint}</p>
        <Link href={localePath(lang, "/coffee")} className="inline-flex min-h-11 items-center font-medium text-bean underline hover:text-clay">
          {t.browse}
        </Link>
      </div>
    );
  }

  const set = (name: keyof Values, kind?: InputKind) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
    if (kind) guardInput(e.target as HTMLInputElement, kind);
    setValues((v) => ({ ...v, [name]: e.target.value }));
    setErrors((prev) => (name in prev ? { ...prev, [name]: undefined } : prev));
  };

  const fieldMessage = (name: keyof FieldErrors): string | undefined => {
    const e = errors[name];
    if (!e) return undefined;
    const group = t.fieldErrors[name as keyof typeof t.fieldErrors] as Record<string, string>;
    return fmt(group[e.code] ?? "", { min: e.min ?? 0, max: e.max ?? 0 });
  };

  const sub = subtotal(items);
  // What the buyer sees now (CHK-15): the server's new amounts while they wait for an OK, else what the form shows.
  const onScreen: Totals = { subtotal_idr: sub, discount_idr: voucher?.status === "valid" ? voucher.discount : 0, shipping_idr: shippingCost ?? 0 };
  const shown = pending?.fresh ?? onScreen;
  // Lines that cannot be ordered: found on opening or on a re-check, or too big on their own according to the server.
  // The server rates each line against the whole stock, so lines that only run short together come from the re-check.
  const left: Record<string, number> = {
    ...Object.fromEntries(items.filter((i) => short[i.variantId] < i.qty).map((i) => [i.variantId, short[i.variantId]])),
    ...check.excess,
  };
  const notes: Record<string, string> = Object.fromEntries([
    ...items.filter((i) => left[i.variantId] !== undefined).map((i) => [i.variantId, left[i.variantId] > 0 ? fmt(t.rowOver, { n: left[i.variantId] }) : t.rowNone]),
    ...items.filter((i) => check.issues[i.variantId]).map((i) => [i.variantId, check.issues[i.variantId] === "soldout" ? t.rowNone : t.rowGone]),
  ]);
  const overStock = Object.keys(notes).length > 0;
  const closed = store?.store_open === false;
  const capFull = store?.daily_cap_full === true;
  const announcement = announcementFor(store, lang);
  const manual = rates.status === "ok" && rates.manual;
  const waiting = waitUntil !== null && waitUntil > now;
  const disabledReason = closed
    ? t.closedTitle
    : capFull
      ? t.capFullTitle
      : manual
        ? t.reasonManual
        : check.checking
          ? t.reasonChecking
          : overStock
            ? t.reasonStock
            : !captcha
              ? t.reasonCaptcha
              : waiting
                ? fmt(t.reasonWait, { wait: waitText(Math.ceil(((waitUntil ?? 0) - now) / 1000)) })
                : null;
  const blocked = busy || disabledReason !== null;
  // No answer is not a refusal: the message sits above the button it is about, so both fit on one screen (NFR-09).
  const noAnswer = failure?.f.code === "unknown";

  function waitText(seconds: number): string {
    const w = waitParts(seconds);
    return plural(lang, w.unit === "seconds" ? t.waitSeconds : t.waitMinutes, w.n);
  }

  function applyVoucher() {
    const code = voucherInput.trim();
    if (code) {
      setPending(null);
      checkVoucher(code);
    }
  }

  /** Anything the buyer does to the pin also drops a location answer still on its way. */
  function choosePin(p: Point | null) {
    geoRun.current++;
    setPin(p);
    setGeo("idle");
  }

  function usePin() {
    if (!("geolocation" in navigator)) return setGeo("denied");
    const run = ++geoRun.current;
    setGeo("locating");
    navigator.geolocation.getCurrentPosition(
      (p) => {
        if (run !== geoRun.current) return;
        const pt = toPoint(p.coords.latitude, p.coords.longitude);
        if (pt) setPin(pt);
        setGeo(pt ? "idle" : "denied");
      },
      () => run === geoRun.current && setGeo("denied"),
      { timeout: 10000, maximumAge: 60000 },
    );
  }

  function fail(f: OrderFailure) {
    const wait = f.code === "rate_limited" && f.retryAfter !== undefined ? waitText(f.retryAfter) : undefined;
    setFailure({ f, wait });
    if (f.code === "captcha_failed") setCaptcha(null);
    if (f.code === "idempotency_conflict") key.current?.renew();
    if (f.code === "store_closed" || f.code === "daily_cap_full") void fetchStore().then((s) => s && setStore(s));
    if (f.code === "shipping_unavailable") {
      picked.current = null;
      setSelected(null);
      setRatesTick((n) => n + 1);
    }
    if (f.code === "voucher_invalid") setVoucher({ code: voucherInput.trim(), status: "invalid", discount: 0, reason: f.voucherReason });
    if (f.code === "rate_limited" && f.retryAfter !== undefined) {
      setNow(Date.now());
      setWaitUntil(Date.now() + f.retryAfter * 1000);
    }
    setSummaryTick((n) => n + 1);
  }

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (inFlight.current || blocked) return;
    const form = fromArea ? { ...values, postal: fromArea } : values;
    const found = validate(form, area?.id ?? null, rate !== null);
    if (Object.keys(found).length > 0) {
      setErrors(found);
      setFailure(null);
      setSummaryTick((n) => n + 1);
      return;
    }
    if (!area || !rate || !captcha) return;
    inFlight.current = true;
    setBusy(true);
    setErrors({});
    setFailure(null);
    key.current ??= keyHolder();
    const code = voucherInput.trim() || null;
    const outcome = await createOrder(key.current.current(), buildOrderRequest({ items, values: form, areaId: area.id, rate, coords, voucher: code, captchaToken: captcha, expected: shown }));
    if (outcome.ok) {
      clearDraft();
      setDone(true);
      cartStore.clear();
      router.push(localePath(lang, `/order/${outcome.order.tracking_token}`));
      return;
    }
    inFlight.current = false;
    setBusy(false);
    const f = outcome.failure;
    if (f.code === "total_changed" && f.totals) {
      // Nothing was created. The captcha token was used up by this try, so it has to be given again.
      setPending({ seen: shown, fresh: f.totals });
      setCaptcha(null);
      if (code) setVoucher({ code, status: "valid", discount: f.totals.discount_idr });
      setPanelTick((n) => n + 1);
      check.recheck(true); // so the summary lines show the prices the new total is built on
      return;
    }
    if (f.code === "out_of_stock") {
      setShort(shortageQty(f.shortages));
      check.recheck(false);
    }
    fail(f);
  }

  const fieldErrorList = FIELD_ORDER.filter((k) => errors[k]).map((k) => ({ k, text: fieldMessage(k) ?? "" }));
  const focusField = (k: string) => (ev: React.MouseEvent) => {
    ev.preventDefault();
    document.getElementById(FIELD_ID[k])?.focus();
  };

  return (
    <>
      {(closed || capFull || announcement !== "") && (
        <div id="store-banner" role="status" className="mb-8 space-y-1 border-l-4 border-clay bg-white px-4 py-3">
          {closed && <p className="font-medium text-bean">{t.closedTitle}. <span className="font-normal text-muted">{t.closedHint}</span></p>}
          {!closed && capFull && <p className="font-medium text-bean">{t.capFullTitle}. <span className="font-normal text-muted">{t.capFullHint}</span></p>}
          {announcement && <p lang={announcementLang(store, lang)} className="text-sm text-bean">{announcement}</p>}
        </div>
      )}

      <form onSubmit={onSubmit} noValidate aria-busy={busy} className="grid grid-cols-1 gap-x-10 gap-y-8 lg:grid-cols-[1fr_20rem]">
        <div className="space-y-10 lg:col-start-1">
          <div ref={summaryRef} tabIndex={-1} role={fieldErrorList.length > 0 || (failure && !noAnswer) ? "alert" : undefined} className="space-y-2 text-sm outline-none empty:hidden">
            {fieldErrorList.length > 0 && (
              <div className="border-l-4 border-red-700 bg-white px-4 py-3">
                <p className="font-medium text-red-700">{t.errorsTitle}</p>
                <ul className="mt-1 space-y-1">
                  {fieldErrorList.map(({ k, text }) => (
                    <li key={k}>
                      <a href={`#${FIELD_ID[k]}`} onClick={focusField(k)} className="inline-flex min-h-11 items-center text-bean underline">
                        {text}
                      </a>
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {failure && !noAnswer && (
              <div className="border-l-4 border-red-700 bg-white px-4 py-3">
                <p className="font-medium text-red-700">{t.errorsOrderTitle}</p>
                <p className="mt-1 text-bean">{fmt(t.orderErrors[failure.f.code], { wait: failure.wait ?? "" })}</p>
                {failure.f.code === "voucher_invalid" && failure.f.voucherReason && <p className="mt-1 text-bean">{t.voucherReasons[failure.f.voucherReason]}</p>}
                {failure.f.code === "out_of_stock" && failure.f.shortages.length > 0 && (
                  <>
                    <ul className="mt-2 list-disc space-y-1 pl-5 text-bean">
                      {failure.f.shortages.map((s) => (
                        <li key={s.variant_id}>{fmt(t.shortage, { name: s.product_name, weight: s.weight_g, requested: s.requested_qty, available: s.available_qty })}</li>
                      ))}
                    </ul>
                    <Link href={localePath(lang, "/cart")} className="mt-1 inline-flex min-h-11 items-center font-medium text-bean underline hover:text-clay">
                      {t.shortageFix}
                    </Link>
                  </>
                )}
              </div>
            )}
          </div>

          <Section n="01" id="sec-customer" title={t.sectionCustomer}>
            <TextField id="name" label={t.name} error={fieldMessage("name")}>
              {(p) => <input {...p} name="name" required autoComplete="name" autoCapitalize="words" enterKeyHint="next" value={values.name} onChange={set("name")} maxLength={100} />}
            </TextField>
            <TextField id="phone" label={t.phone} hint={t.phoneHint} error={fieldMessage("phone")}>
              {(p) => <input {...p} name="phone" type="tel" inputMode="tel" required autoComplete="tel" enterKeyHint="next" value={values.phone} onChange={set("phone", "phone")} className={`${p.className} font-mono tabular-nums`} />}
            </TextField>
            <TextField id="email" label={t.email} hint={t.emailHint} error={fieldMessage("email")}>
              {(p) => <input {...p} name="email" type="email" required autoComplete="email" autoCapitalize="none" spellCheck={false} enterKeyHint="next" maxLength={254} value={values.email} onChange={set("email")} />}
            </TextField>
          </Section>

          <Section n="02" id="sec-address" title={t.sectionAddress}>
            <AreaSearch
              lang={lang}
              t={t}
              area={area}
              onPick={(a) => {
                setPending(null);
                setArea(a);
                choosePin(null); // the pin was set for the previous area (SHP-10)
                setSelected(null);
                setRates({ status: "idle" });
                setValues((v) => ({ ...v, postal: "" }));
                setErrors((prev) => ({ ...prev, area: a ? undefined : prev.area, postal: undefined }));
              }}
              error={fieldMessage("area")}
              errorId="area-err"
              whatsapp={store ? whatsappLink(store.whatsapp_number, t.manualMessage) : null}
            />
            <TextField id="address" label={t.address} hint={t.addressHint} error={fieldMessage("address")}>
              {(p) => <textarea {...p} name="address" rows={3} required minLength={10} autoComplete="street-address" value={values.address} onChange={set("address")} maxLength={500} />}
            </TextField>
            {area && fromArea === null && (
              <TextField id="postal" label={t.postal} error={fieldMessage("postal")}>
                {(p) => <input {...p} name="postal" type="text" inputMode="numeric" pattern="[0-9]{5}" required autoComplete="postal-code" enterKeyHint="next" maxLength={5} value={values.postal} onChange={set("postal", "digits")} className={`${p.className} max-w-40 font-mono tabular-nums`} />}
              </TextField>
            )}
            {area && (
              <div className="space-y-1">
                <p className={labelCls}>{t.pinTitle}</p>
                <p id="pin-hint" className="text-xs text-muted">{t.pinHint}</p>
                <div className="flex flex-wrap items-center gap-3">
                  <button type="button" onClick={usePin} disabled={geo === "locating"} aria-describedby="pin-hint" className={pinBtn}>
                    {geo === "locating" ? t.pinLocating : t.pinUse}
                  </button>
                  <button type="button" onClick={() => setMapOpen((o) => !o)} aria-expanded={mapOpen} aria-controls="pin-map" className={pinBtn}>
                    {mapOpen ? t.pinMapHide : t.pinMap}
                  </button>
                  {pin && (
                    <button type="button" onClick={() => choosePin(null)} className="inline-flex min-h-11 items-center rounded-lg px-2 text-sm font-medium text-bean underline hover:text-clay">
                      {t.pinRemove}
                    </button>
                  )}
                </div>
                {pin && !farPin && <p role="status" className="text-sm text-bean">{t.pinSet}</p>}
                {farPin && <p role="alert" className="text-sm text-clay">{t.pinFar.replace("{city}", area.city)}</p>}
                {geo === "denied" && <p role="status" className="text-sm text-muted">{t.pinDenied}</p>}
                {mapOpen && (
                  <div id="pin-map">
                    <PinMap t={t} pin={pin} far={farPin} centre={cities ? cityCentre(cities, area.city) : null} onPick={choosePin} />
                  </div>
                )}
              </div>
            )}
          </Section>

          <Section n="03" id="sec-shipping" title={t.sectionShipping}>
            <ShippingOptions
              lang={lang}
              t={t}
              store={store}
              state={rates}
              selected={selected}
              onSelect={(k) => {
                setPending(null);
                picked.current = k;
                setSelected(k);
                setErrors((prev) => ({ ...prev, shipping: undefined }));
              }}
              onRetry={() => setRatesTick((n) => n + 1)}
              hasArea={area !== null}
              error={fieldMessage("shipping")}
              errorId="shipping-err"
            />
          </Section>

          <div className="border-t border-sand pt-6">
            <TextField id="note" label={t.note} hint={fmt(t.noteHint, { max: NOTE_MAX })} error={fieldMessage("note")}>
              {(p) => <textarea {...p} name="note" rows={3} maxLength={NOTE_MAX} value={values.note} onChange={set("note")} />}
            </TextField>
          </div>
        </div>

        <div className="lg:col-start-2 lg:row-span-2 lg:row-start-1">
          <OrderSummary
            lang={lang}
            t={t}
            items={items}
            store={store}
            subtotal={shown.subtotal_idr}
            shipping={pending ? shown.shipping_idr : shippingCost}
            voucher={voucher}
            notes={notes}
            voucherInput={voucherInput}
            onVoucherInput={(v) => {
              voucherAc.current?.abort();
              setPending(null);
              setVoucherInput(v);
              setVoucher(null);
            }}
            onApply={applyVoucher}
            onRemove={() => {
              voucherAc.current?.abort();
              setPending(null);
              setVoucher(null);
              setVoucherInput("");
            }}
          />
        </div>

        <div className="space-y-5 lg:col-start-1 lg:row-start-2">
          {pending && <TotalChanged lang={lang} t={t} seen={pending.seen} fresh={pending.fresh} voucherCode={voucherInput.trim() || null} panelRef={panelRef} />}
          <div className="space-y-2 border-t border-sand pt-6">
            <p id="captcha-label" className={labelCls}>{t.captchaLabel}</p>
            <div role="group" aria-labelledby="captcha-label" className="space-y-2">
              <p className="text-sm text-muted">{t.captchaPlaceholder}</p>
              <div className="flex flex-wrap items-center gap-x-4">
                <label className="flex min-h-11 cursor-pointer items-center gap-3 text-bean">
                  <input type="checkbox" name="captcha" checked={captcha !== null} onChange={(e) => setCaptcha(e.target.checked ? FAKE_CAPTCHA_TOKEN : null)} className="size-5 accent-clay" />
                  {t.captchaVerify}
                </label>
                <p role="status" className="text-sm text-muted empty:hidden">{captcha ? t.captchaDone : null}</p>
              </div>
            </div>
          </div>
          {noAnswer && failure && (
            <div ref={noAnswerRef} tabIndex={-1} role="alert" className="border-l-4 border-clay bg-white px-4 py-3 text-sm outline-none">
              <p className="font-medium text-bean">{t.errorsNoAnswerTitle}</p>
              <p className="mt-1 text-bean">{t.orderErrors.unknown}</p>
            </div>
          )}
          <button
            type="submit"
            disabled={blocked}
            aria-describedby={disabledReason ? "submit-reason" : undefined}
            className="inline-flex min-h-12 w-full items-center justify-center rounded-lg bg-bean px-6 font-medium text-cream hover:bg-clay-dark disabled:cursor-not-allowed disabled:bg-sand disabled:text-bean disabled:hover:bg-sand"
          >
            {busy ? t.submitting : pending ? t.approve : t.submit}
          </button>
          <p id="submit-reason" role="status" className="text-sm text-muted empty:hidden">{busy ? null : disabledReason}</p>
          {overStock && !busy && (
            <Link href={localePath(lang, "/cart")} className="inline-flex min-h-11 items-center font-medium text-bean underline hover:text-clay">
              {t.shortageFix}
            </Link>
          )}
        </div>
      </form>
    </>
  );
}
