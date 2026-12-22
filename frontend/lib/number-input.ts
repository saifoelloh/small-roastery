// Both "50.000" and "50,000" are thousands separators here; Number() alone reads the first as 50.
const GROUPED = /^-?[1-9]\d{0,2}(?:(?:\.\d{3})+|(?:,\d{3})+)$/;

/** A whole-number field as typed. The caller still checks that the result is an integer in range. */
export function wholeNumber(raw: string): number {
  const s = raw.trim();
  return Number(GROUPED.test(s) ? s.replace(/[.,]/g, "") : s);
}
