"use client";

import { ArrowLeft, ImagePlus, Plus, Trash2 } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import {
  type AdminProduct,
  ApiError,
  adminCreateProduct,
  adminCreateVariant,
  adminGetProduct,
  adminUpdateProduct,
  adminUpdateVariant,
  adminUploadImage,
} from "@/lib/api/admin";
import { MarkdownEditor } from "@/components/markdown-editor";
import { formatGrams, formatNumber, formatRupiah, slugify } from "@/lib/format";
import { type Dict } from "@/lib/i18n/dict";
import { fmt, type Locale } from "@/lib/i18n";
import { type ApiErrorText, localizeApiMessage } from "@/lib/api-error";
import { limits } from "@/lib/product-limits";
import { useT } from "../../i18n";
import { useAdminSession } from "../../session-context";
import { Field, input, label, type Messages } from "../settings/fields";
import type { Inv } from "../inventory-ui";
import { groupedLength, numericProps, wholeNumber } from "@/lib/number-input";


/** First failed native constraint of each Field, worded in the admin's language. The constraint attributes stay on the inputs. */
function fieldMessages(form: HTMLFormElement, e: Dict["admin"]["editor"], m: Inv["errors"], lang: Locale): Messages {
  const out: Messages = {};
  for (const el of form.querySelectorAll<HTMLInputElement>("input[data-field]")) {
    const v = el.validity;
    // valueMissing misses "   ", which str() trims to nothing and the API refuses.
    const blank = el.required && el.value.trim() === "";
    if (v.valid && !blank) continue;
    out[el.name] = blank || v.valueMissing ? m.required : v.patternMismatch ? e.errSlug : v.badInput ? m.number : v.stepMismatch ? m.integer : fmt(m.range, { min: el.min, max: formatNumber(Number(el.max), lang) });
  }
  return out;
}

function describe(err: unknown, e: Dict["admin"]["editor"], lang: Locale, api: ApiErrorText): string {
  if (err instanceof ApiError) {
    if (err.code === "conflict") return e.errConflict;
    // Validation messages come from the API in English.
    if (err.code === "validation") return localizeApiMessage(err.code, err.message, lang, api);
    if (err.status === 401) return e.errSession;
  }
  return e.errSave;
}

function str(data: FormData, key: string): string {
  return String(data.get(key) ?? "").trim();
}

export function ProductEditor({ id }: { id?: string }) {
  const router = useRouter();
  const session = useAdminSession();
  const { lang, t } = useT();
  const e = t.admin.editor;
  const [product, setProduct] = useState<AdminProduct | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const [priced, setPriced] = useState<{ id: string; price: number } | null>(null);
  const [slug, setSlug] = useState("");
  const [slugTouched, setSlugTouched] = useState(false);
  const [images, setImages] = useState<string[]>([]);
  const [uploading, setUploading] = useState(false);
  const [active, setActive] = useState(true);
  const [errors, setErrors] = useState<Messages>({});

  useEffect(() => {
    if (id) {
      adminGetProduct(id).then((p) => {
        setProduct(p);
        setSlug(p.slug);
        setImages(p.image_paths ?? []);
        setActive(p.is_active ?? true);
      }, () => setError(e.errNotFound));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  if (id && !product) {
    return error ? (
      <div className="space-y-4">
        <h1 className="font-serif text-2xl font-bold text-bean">{e.editTitle}</h1>
        <p role="alert" className="text-red-700">{error}</p>
      </div>
    ) : (
      <p className="text-muted">{t.admin.loading}</p>
    );
  }
  const csrf = session.csrf_token;

  function fieldsFrom(data: FormData) {
    const hint = str(data, "rest_days_hint");
    return {
      slug: str(data, "slug"),
      name: str(data, "name"),
      description: str(data, "description"),
      type: str(data, "type") as "FILTER" | "ESPRESSO",
      series: str(data, "series") as "DAILY" | "LIMITED",
      origin: str(data, "origin"),
      process: str(data, "process"),
      tasting_notes: str(data, "tasting_notes"),
      brew_recipe: str(data, "brew_recipe"),
      rest_days_hint: hint === "" ? null : Number(hint),
      image_paths: images,
      is_active: data.get("is_active") === "on",
      is_archived: data.get("is_archived") === "on",
    };
  }

  /** The typed price or weight, or null (with the error shown) when it is not a whole number in range. */
  function whole(data: FormData, key: string, max: number): number | null {
    const n = wholeNumber(str(data, key));
    if (Number.isInteger(n) && n >= 1 && n <= max) return n;
    setError(e.errWhole);
    return null;
  }

  async function onSubmit(ev: React.FormEvent<HTMLFormElement>) {
    ev.preventDefault();
    const form = ev.currentTarget;
    const data = new FormData(form);
    setError(null);
    setSaved(false);
    const bad = fieldMessages(form, e, t.admin.inventory.errors, lang);
    setErrors(bad);
    if (Object.keys(bad).length > 0) {
      [...form.querySelectorAll<HTMLElement>("[data-field]")].find((f) => bad[f.dataset.field ?? ""])?.focus();
      return;
    }
    if ([...str(data, "description")].length > limits.description) return setError(e.errDescriptionLong);
    if (!id && str(data, "price_100") === "" && str(data, "price_200") === "") return setError(e.errNeedPrice);
    try {
      if (id) {
        setProduct(await adminUpdateProduct(csrf, id, fieldsFrom(data)));
        setSaved(true);
      } else {
        const variants: { weight_g: number; price_idr: number }[] = [];
        for (const w of [100, 200]) {
          if (str(data, `price_${w}`) === "") continue;
          const price_idr = whole(data, `price_${w}`, limits.priceIdr);
          if (price_idr === null) return;
          variants.push({ weight_g: w, price_idr });
        }
        const created = await adminCreateProduct(csrf, { ...fieldsFrom(data), variants });
        router.replace(`/admin/products/${created.id}`);
      }
    } catch (err) {
      setError(describe(err, e, lang, t.admin.apiErrors));
    }
  }

  async function onPickImage(ev: React.ChangeEvent<HTMLInputElement>) {
    const file = ev.target.files?.[0];
    ev.target.value = "";
    if (!file) return;
    setError(null);
    setUploading(true);
    try {
      const path = await adminUploadImage(csrf, file);
      setImages((prev) => [...prev, path]);
    } catch (err) {
      setError(
        err instanceof ApiError && err.code === "invalid_image" ? e.errImageType : err instanceof ApiError && err.code === "too_large" ? e.errImageSize : describe(err, e, lang, t.admin.apiErrors),
      );
    } finally {
      setUploading(false);
    }
  }

  async function changeVariant(variantId: string, update: { price_idr?: number; is_active?: boolean }) {
    setError(null);
    setPriced(null);
    try {
      await adminUpdateVariant(csrf, variantId, update);
      setProduct(await adminGetProduct(id!));
      if (update.price_idr !== undefined) setPriced({ id: variantId, price: update.price_idr });
      return true;
    } catch (err) {
      setError(describe(err, e, lang, t.admin.apiErrors));
      return false;
    }
  }

  async function addVariant(ev: React.FormEvent<HTMLFormElement>) {
    ev.preventDefault();
    const form = ev.currentTarget;
    const data = new FormData(form);
    setError(null);
    const weight_g = whole(data, "weight_g", limits.weightG);
    const price_idr = weight_g === null ? null : whole(data, "price_idr", limits.priceIdr);
    if (weight_g === null || price_idr === null) return;
    try {
      await adminCreateVariant(csrf, id!, { weight_g, price_idr });
      setProduct(await adminGetProduct(id!));
      form.reset();
    } catch (err) {
      setError(describe(err, e, lang, t.admin.apiErrors));
    }
  }

  const p = product;
  const section = "space-y-4 rounded-2xl border border-sand bg-white p-5";
  const heading = "font-medium text-bean";
  const count = Object.keys(errors).length;
  const alertText = error ?? (count > 0 ? fmt(count === 1 ? t.admin.inventory.errSummary : t.admin.inventory.errSummaryMany, { n: count }) : null);
  /** Editing a field drops its own message; switching Active changes which fields are required, so it drops them all. */
  const clearField = (ev: React.ChangeEvent<HTMLFormElement>) => {
    const name = ev.target.name;
    setErrors((prev) => (name === "is_active" ? {} : name in prev ? Object.fromEntries(Object.entries(prev).filter(([k]) => k !== name)) : prev));
  };
  return (
    <div className="space-y-6">
      <header className="space-y-1">
        <Link href="/admin/products" className="inline-flex min-h-11 items-center gap-1.5 text-sm text-muted hover:text-bean">
          <ArrowLeft aria-hidden size={16} /> {e.back}
        </Link>
        <h1 className="font-serif text-2xl font-bold text-bean">{id ? (p?.name ?? e.editTitle) : e.newTitle}</h1>
      </header>

      <form method="post" onSubmit={onSubmit} onChange={clearField} noValidate className="space-y-5">
        <section className={section} aria-labelledby="sec-basic">
          <h2 id="sec-basic" className={heading}>{e.basic}</h2>
          <Field name="name" text={e.name} messages={errors} defaultValue={p?.name} attrs={{ required: true, maxLength: limits.name, autoComplete: "off", onChange: (ev) => { if (!id && !slugTouched) setSlug(slugify(ev.target.value)); } }} />
          <Field name="slug" text={e.slug} hint={fmt(e.slugHint, { slug: slug || "…" })} messages={errors} defaultValue={undefined} attrs={{ required: true, maxLength: limits.slug, autoComplete: "off", autoCapitalize: "none", spellCheck: false, value: slug, pattern: "[a-z0-9]+(-[a-z0-9]+)*", onChange: (ev) => { setSlug(ev.target.value); setSlugTouched(true); } }} />
          <div className="grid grid-cols-2 gap-3">
            <label className={label}>{e.type}
              <select name="type" defaultValue={p?.type ?? "FILTER"} className={input}>
                <option value="FILTER">{t.labels.type.FILTER}</option><option value="ESPRESSO">{t.labels.type.ESPRESSO}</option>
              </select>
            </label>
            <label className={label}>{e.series}
              <select name="series" defaultValue={p?.series ?? "DAILY"} className={input}>
                <option value="DAILY">{t.labels.series.DAILY}</option><option value="LIMITED">{t.labels.series.LIMITED}</option>
              </select>
            </label>
          </div>
          <div className={label}>
            <span>{e.description}</span>
            <MarkdownEditor name="description" label={e.description} defaultValue={p?.description} labels={e.toolbar} />
            <p className="mt-1 text-xs text-muted">{e.descriptionHint}</p>
          </div>
        </section>

        <section className={section} aria-labelledby="sec-photo">
          <h2 id="sec-photo" className={heading}>{e.photos}</h2>
          <label className={label}>
            <span className="inline-flex items-center gap-1.5"><ImagePlus aria-hidden size={16} /> {e.photoField}</span>
            <input type="file" name="photo" accept="image/jpeg,image/png,image/webp" onChange={onPickImage} disabled={uploading || images.length >= limits.images} className={input} />
          </label>
          {uploading && <p className="text-sm text-muted">{e.uploading}</p>}
          {images.length >= limits.images && <p className="text-sm text-muted">{fmt(e.photosFull, { max: limits.images })}</p>}
          <ul className="flex flex-wrap gap-3" aria-label={e.uploaded}>
            {images.map((src) => (
              <li key={src} className="space-y-1 text-center">
                <Image src={src} alt="" width={96} height={96} unoptimized className="h-24 w-24 rounded-lg object-cover" />
                <button type="button" className="inline-flex min-h-11 items-center gap-1 px-2 text-xs underline" onClick={() => setImages((prev) => prev.filter((x) => x !== src))}>
                  <Trash2 aria-hidden size={14} /> {e.remove}
                </button>
              </li>
            ))}
          </ul>
          {images.length === 0 && <p className="text-xs text-muted">{e.firstPhotoHint}</p>}
        </section>

        <section className={section} aria-labelledby="sec-coffee">
          <h2 id="sec-coffee" className={heading}>{e.details}</h2>
          <p className="text-xs text-muted">{e.requiredHint}</p>
          <div className="grid grid-cols-2 gap-3">
            <Field name="origin" text={e.origin} messages={errors} defaultValue={p?.origin} attrs={{ required: active, maxLength: limits.fact, autoComplete: "off" }} />
            <Field name="process" text={e.process} messages={errors} defaultValue={p?.process} attrs={{ required: active, maxLength: limits.fact, autoComplete: "off" }} />
            {/* A native number input, so min and max are enforced by the browser's own checks too. */}
            <Field name="rest_days_hint" text={e.restDays} type="number" messages={errors} defaultValue={p?.rest_days_hint ?? ""} attrs={{ type: "number", min: 0, max: limits.restDays, step: 1 }} />
          </div>
          <Field name="tasting_notes" text={e.notes} messages={errors} defaultValue={p?.tasting_notes} attrs={{ required: active, maxLength: limits.notes, autoComplete: "off" }} />
          <label className={label}>{e.recipe}<textarea name="brew_recipe" maxLength={limits.recipe} defaultValue={p?.brew_recipe} rows={2} className={input} /></label>
        </section>

        {!id && (
          <section className={section} aria-labelledby="sec-price">
            <h2 id="sec-price" className={heading}>{e.price}</h2>
            <p className="text-sm text-muted">{e.priceHint}</p>
            <div className="grid grid-cols-2 gap-3">
              {[100, 200].map((w) => (
                <label key={w} className={label}>{fmt(e.priceLabel, { weight: w })}
                  <input name={`price_${w}`} {...numericProps("whole")} min={1} max={limits.priceIdr} step={1} maxLength={groupedLength(limits.priceIdr)} className={input} />
                </label>
              ))}
            </div>
          </section>
        )}

        <section className={section} aria-labelledby="sec-status">
          <h2 id="sec-status" className={heading}>{e.status}</h2>
          <div className="space-y-1 text-sm text-bean">
            <label className="flex min-h-11 items-center gap-3"><input name="is_active" type="checkbox" className="h-6 w-6 accent-bean" checked={active} onChange={(ev) => setActive(ev.target.checked)} /> {e.active} <span className="text-xs text-muted">{e.activeHint}</span></label>
            <label className="flex min-h-11 items-center gap-3"><input name="is_archived" type="checkbox" className="h-6 w-6 accent-bean" defaultChecked={p?.is_archived ?? false} /> {e.archived} <span className="text-xs text-muted">{e.archivedHint}</span></label>
          </div>
        </section>

        <div data-save-bar className="sticky bottom-0 -mx-4 flex flex-wrap items-center gap-3 border-t border-sand bg-cream/95 px-4 py-3 backdrop-blur md:static md:mx-0 md:border-0 md:bg-transparent md:p-0">
          <button type="submit" className="min-h-11 rounded-lg bg-bean px-6 font-medium text-cream hover:bg-bean/90">{e.save}</button>
          <Link href="/admin/products" className="inline-flex min-h-11 items-center text-sm text-muted underline">{e.cancel}</Link>
          {alertText && <p role="alert" className="text-sm text-red-700">{alertText}</p>}
          {saved && <p role="status" className="text-sm text-green-700">{e.saved}</p>}
        </div>
      </form>

      {p && (
        <section className={section} aria-labelledby="sec-variants">
          <h2 id="sec-variants" className={heading}>{e.sizesTitle}</h2>
          <ul className="space-y-2">
            {p.variants.map((v) => (
              <li key={v.id} className={`flex flex-wrap items-center gap-x-3 gap-y-1 rounded-xl border border-sand p-3 text-sm ${v.is_active ? "bg-white" : "bg-cream opacity-70"}`}>
                <span className="w-20 font-medium">{formatGrams(v.weight_g, lang)}</span>
                <span className="w-28 text-muted">{formatRupiah(v.price_idr, lang)}</span>
                <form noValidate className="flex flex-wrap items-end gap-2" onSubmit={async (ev) => {
                  ev.preventDefault();
                  setError(null);
                  const form = ev.currentTarget;
                  const price_idr = whole(new FormData(form), "price", limits.priceIdr);
                  if (price_idr !== null && (await changeVariant(v.id, { price_idr }))) form.reset();
                }}>
                  <label className="flex flex-col text-muted">
                    {e.newPriceLabel}
                    <input name="price" {...numericProps("whole")} min={1} max={limits.priceIdr} step={1} maxLength={groupedLength(limits.priceIdr)} required aria-label={fmt(e.newPrice, { weight: v.weight_g })} className="min-h-11 w-28 rounded-lg border border-sand bg-white px-2 text-bean" />
                  </label>
                  <button className="min-h-11 px-2 underline">{e.changePrice}</button>
                </form>
                <button className="ml-auto min-h-11 px-2 underline" onClick={() => changeVariant(v.id, { is_active: !v.is_active })}>
                  {v.is_active ? e.deactivate : e.activate}
                </button>
                {priced?.id === v.id && <p role="status" className="basis-full text-green-700">{fmt(e.priceSaved, { size: formatGrams(v.weight_g, lang), price: formatRupiah(priced.price, lang) })}</p>}
              </li>
            ))}
          </ul>
          <form onSubmit={addVariant} noValidate className="flex flex-wrap items-end gap-3 border-t border-sand pt-4 text-sm">
            <label className={label}>{e.weight}<input name="weight_g" {...numericProps("whole")} min={1} max={limits.weightG} step={1} maxLength={groupedLength(limits.weightG)} required className={`${input} w-32`} /></label>
            <label className={label}>{e.priceRp}<input name="price_idr" {...numericProps("whole")} min={1} max={limits.priceIdr} step={1} maxLength={groupedLength(limits.priceIdr)} required className={`${input} w-40`} /></label>
            <button className="inline-flex min-h-11 items-center gap-1.5 rounded-lg bg-bean px-4 text-cream"><Plus aria-hidden size={16} /> {e.addSize}</button>
          </form>
        </section>
      )}
    </div>
  );
}
