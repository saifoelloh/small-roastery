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
