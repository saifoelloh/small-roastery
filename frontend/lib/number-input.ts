// Both "50.000" and "50,000" are thousands separators here; Number() alone reads the first as 50.
const GROUPED = /^-?[1-9]\d{0,2}(?:(?:\.\d{3})+|(?:,\d{3})+)$/;

const PLAIN = /^-?\d+(?:\.\d+)?$/;

/** A whole-number field as typed. The caller still checks that the result is an integer in range. */
export function wholeNumber(raw: string): number {
  const s = raw.trim();
  if (GROUPED.test(s)) return Number(s.replace(/[.,]/g, ""));
  // Number() would read "075.000", "50.00", "1e3" or "0x1F4" as some other amount.
  return PLAIN.test(s) && !/\.(\d{3}|0+)$/.test(s) ? Number(s) : NaN;
}

export type InputKind = "whole" | "signed" | "decimal1" | "kg" | "phone" | "digits" | "account";

const DIGITS = /^\d*$/;
const SIGNED = /^-?\d*$/;
const KG = /^(?:\d+(?:,\d{0,3})?)?$/;
const DECIMAL1 = /^(?:\d{1,2}(?:\.\d?)?)?$/;

/**
 * The value an edit may leave in a field. Amounts (whole, signed, decimal1, kg) refuse the whole edit and keep
 * `prev`, so a stray character never turns into another amount; identifiers (phone, digits, account) drop the bad characters.
 */
export function acceptInput(kind: InputKind, prev: string, next: string): string {
  switch (kind) {
    case "whole":
    case "signed": {
      // A price copied from the page or a spreadsheet cell with a trailing space is still that number.
      const s = next.replace(/^\s*Rp\s*|\s+$/g, "");
      if ((kind === "whole" ? DIGITS : SIGNED).test(s)) return s;
      const unsigned = s.replace(/^-/, "");
      return GROUPED.test(s) && (kind === "signed" || unsigned === s) ? s.replace(/[.,]/g, "") : prev;
    }
    case "decimal1":
      return DECIMAL1.test(next) ? next : prev;
    case "kg": {
      // "." reads as the decimal mark: refusing it would keep the digits typed after it and turn 12.5 into 125.
      const s = next.replace(".", ",");
      return KG.test(s) ? s : prev;
    }
    case "phone":
      return next.replace(/[^\d+ ().-]/g, "");
    case "digits":
      return next.replace(/\D/g, "");
    case "account":
      return next.replace(/[^\d .-]/g, "");
  }
}

/** maxlength for a grouped number up to `max`, with slack: a browser truncates, and "100.000" cut to "100" would pass the range check. */
export function groupedLength(max: number): number {
  const digits = String(max).length;
  return digits + Math.floor((digits - 1) / 3) + 8;
}

type Props = { type: "text" | "tel" | "number"; inputMode: "numeric" | "decimal" | "tel" | "text"; autoComplete: string; pattern?: string };
const PROPS: Record<InputKind, Props> = {
  whole: { type: "text", inputMode: "numeric", autoComplete: "off", pattern: "[0-9]*" },
  signed: { type: "text", inputMode: "text", autoComplete: "off", pattern: "-?[0-9]*" },
  decimal1: { type: "number", inputMode: "decimal", autoComplete: "off" },
  kg: { type: "text", inputMode: "decimal", autoComplete: "off", pattern: "[0-9]*(,[0-9]{0,3})?" },
  phone: { type: "tel", inputMode: "tel", autoComplete: "tel" },
  digits: { type: "text", inputMode: "numeric", autoComplete: "off", pattern: "[0-9]*" },
  account: { type: "text", inputMode: "numeric", autoComplete: "off" },
};

// What each field held after its last accepted edit; focus refreshes it so a form reset cannot leave a stale value.
const last = new WeakMap<HTMLInputElement, string>();

/** Applies acceptInput to a live field and keeps the caret where the user was typing. Safe on type=number. */
export function guardInput(el: HTMLInputElement, kind: InputKind): void {
  const next = el.value;
  const accepted = acceptInput(kind, last.get(el) ?? el.defaultValue, next);
  last.set(el, accepted);
  if (accepted === next) return;
  const caret = el.type === "number" ? null : el.selectionStart;
  el.value = accepted;
  if (caret !== null) {
    const at = Math.max(0, Math.min(accepted.length, caret - (next.length - accepted.length)));
    el.setSelectionRange(at, at);
  }
}

// A number input lets e, +, - and the decimal mark through as text; whole fields have no use for any of them.
const NUMBER_KEYS = { whole: /^[eE+\-.,]$/, signed: /^[eE+.,]$/, decimal1: /^[eE+-]$/ } as Partial<Record<InputKind, RegExp>>;

/** type, inputMode, autoComplete, pattern and the handlers that refuse bad input. Spread first, so a caller can still override an attribute. */
export function numericProps(kind: InputKind) {
  // Snapshot before each edit: a form reset empties a focused field without any event seen here.
  const snap = (e: { currentTarget: HTMLInputElement }) => void last.set(e.currentTarget, e.currentTarget.value);
  return {
    ...PROPS[kind],
    onFocus: snap,
    onPaste: snap,
    onDrop: snap,
    onChange: (e: { currentTarget: HTMLInputElement }) => guardInput(e.currentTarget, kind),
    onKeyDown: (e: { key: string; currentTarget: HTMLInputElement; preventDefault: () => void }) => {
      snap(e);
      if (e.currentTarget.type === "number" && NUMBER_KEYS[kind]?.test(e.key)) e.preventDefault();
    },
  };
}
