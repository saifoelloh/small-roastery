/** Page numbers to show: first, last, and a window around the current page, with gaps as null. */
export function pageWindow(current: number, last: number): (number | null)[] {
  const keep = new Set([1, last, current - 1, current, current + 1].filter((n) => n >= 1 && n <= last));
  const out: (number | null)[] = [];
  let prev = 0;
  for (const n of [...keep].sort((a, b) => a - b)) {
    if (n - prev > 1) out.push(null);
    out.push(n);
    prev = n;
  }
  return out;
}

export const pageCount = (total: number, size: number): number => Math.max(1, Math.ceil(total / size));

/** 1-based range shown on a page; 0-0 when the page is empty. */
export function pageRange(page: number, size: number, _total: number, shown: number): { from: number; to: number } {
  return shown === 0 ? { from: 0, to: 0 } : { from: (page - 1) * size + 1, to: (page - 1) * size + shown };
}
