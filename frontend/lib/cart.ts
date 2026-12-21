/** Buyer cart kept in localStorage. Prices here are for display only; the server recomputes them at checkout (CHK-04). */

export const CART_KEY = "roastery.cart";
const VERSION = 1;
/** Same limits as the order contract: 1-20 per line, at most 20 lines. */
export const MAX_QTY = 20;
export const MAX_ITEMS = 20;

export type CartItem = {
  variantId: string;
  productSlug: string;
  name: string;
  weight_g: number;
  unit_price_idr: number;
  qty: number;
  image?: string;
};

export type AddStatus = "ok" | "capped" | "full" | "invalid";

const validQty = (n: unknown): n is number => Number.isInteger(n) && (n as number) >= 1 && (n as number) <= MAX_QTY;
const clampQty = (n: number) => Math.min(MAX_QTY, Math.max(1, n));

function asItem(v: unknown): CartItem | null {
  if (typeof v !== "object" || v === null) return null;
  const o = v as Record<string, unknown>;
  if (typeof o.variantId !== "string" || !o.variantId) return null;
  if (typeof o.productSlug !== "string" || !o.productSlug) return null;
  if (typeof o.name !== "string") return null;
  if (!Number.isInteger(o.weight_g) || (o.weight_g as number) <= 0) return null;
  if (!Number.isInteger(o.unit_price_idr) || (o.unit_price_idr as number) < 0) return null;
  if (!validQty(o.qty)) return null;
  if (o.image !== undefined && typeof o.image !== "string") return null;
  const item: CartItem = {
    variantId: o.variantId,
    productSlug: o.productSlug,
    name: o.name,
    weight_g: o.weight_g as number,
    unit_price_idr: o.unit_price_idr as number,
    qty: o.qty,
  };
  if (o.image !== undefined) item.image = o.image as string;
  return item;
}

/** Reads a stored cart; anything unreadable or out of limits is dropped instead of throwing. */
export function parseCart(raw: string | null): CartItem[] {
  if (!raw) return [];
  let data: unknown;
  try {
    data = JSON.parse(raw);
  } catch {
    return [];
  }
  if (typeof data !== "object" || data === null || (data as { v?: unknown }).v !== VERSION) return [];
  const list = (data as { items?: unknown }).items;
  if (!Array.isArray(list)) return [];
  const out: CartItem[] = [];
  for (const entry of list) {
    const item = asItem(entry);
    if (!item) continue;
    const same = out.find((i) => i.variantId === item.variantId);
    if (same) same.qty = clampQty(same.qty + item.qty);
    else if (out.length < MAX_ITEMS) out.push(item);
  }
  return out;
}

export const serializeCart = (items: CartItem[]) => JSON.stringify({ v: VERSION, items });

/** Merges into an existing line of the same variant; otherwise appends a line. */
export function addItem(items: CartItem[], item: CartItem): { items: CartItem[]; status: AddStatus } {
  if (!validQty(item.qty)) return { items, status: "invalid" };
  const at = items.findIndex((i) => i.variantId === item.variantId);
  if (at >= 0) {
    const sum = items[at].qty + item.qty;
    const next = items.map((i, n) => (n === at ? { ...i, qty: clampQty(sum) } : i));
    return { items: next, status: sum > MAX_QTY ? "capped" : "ok" };
  }
  if (items.length >= MAX_ITEMS) return { items, status: "full" };
  return { items: [...items, item], status: "ok" };
}

export function setQty(items: CartItem[], variantId: string, qty: number): CartItem[] {
  if (!Number.isInteger(qty)) return items;
  return items.map((i) => (i.variantId === variantId ? { ...i, qty: clampQty(qty) } : i));
}

export const removeItem = (items: CartItem[], variantId: string): CartItem[] => items.filter((i) => i.variantId !== variantId);

export const totalQty = (items: CartItem[]): number => items.reduce((n, i) => n + i.qty, 0);

/** Integer rupiah; lines in `exclude` (unavailable) are skipped. */
export const subtotal = (items: CartItem[], exclude?: ReadonlySet<string>): number =>
  items.reduce((sum, i) => (exclude?.has(i.variantId) ? sum : sum + i.qty * i.unit_price_idr), 0);

// --- external store for useSyncExternalStore ---

const EMPTY: CartItem[] = [];
const listeners = new Set<() => void>();
let cache: { raw: string | null; items: CartItem[] } = { raw: null, items: EMPTY };
// Used only when localStorage is unavailable or full, so the cart still works for this page view.
let memory: CartItem[] | null = null;

function read(): CartItem[] {
  if (memory) return memory;
  let raw: string | null = null;
  try {
    raw = localStorage.getItem(CART_KEY);
  } catch {
    return cache.items;
  }
  if (raw === cache.raw) return cache.items;
  const items = parseCart(raw);
  cache = { raw, items: items.length ? items : EMPTY };
  return cache.items;
}

function write(items: CartItem[]) {
  const raw = items.length ? serializeCart(items) : null;
  try {
    if (raw === null) localStorage.removeItem(CART_KEY);
    else localStorage.setItem(CART_KEY, raw);
    memory = null;
    cache = { raw, items: items.length ? items : EMPTY };
  } catch {
    memory = items.length ? items : EMPTY;
  }
  listeners.forEach((l) => l());
}

function onStorage(e: Event) {
  const key = (e as StorageEvent).key;
  if (key !== null && key !== CART_KEY) return;
  memory = null;
  listeners.forEach((l) => l());
}

export const cartStore = {
  getSnapshot: read,
  getServerSnapshot: (): CartItem[] => EMPTY,
  subscribe(listener: () => void) {
    if (listeners.size === 0) window.addEventListener("storage", onStorage);
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
      if (listeners.size === 0) window.removeEventListener("storage", onStorage);
    };
  },
  add(item: CartItem): AddStatus {
    const r = addItem(read(), item);
    if (r.status === "ok" || r.status === "capped") write(r.items);
    return r.status;
  },
  setQty: (variantId: string, qty: number) => write(setQty(read(), variantId, qty)),
  remove: (variantId: string) => write(removeItem(read(), variantId)),
  /** Replaces the lines, used when a re-check refreshed their display fields. */
  replace: (items: CartItem[]) => write(items),
  clear: () => write([]),
  /** Drops cached state; tests only. */
  reset() {
    cache = { raw: null, items: EMPTY };
    memory = null;
    listeners.clear();
  },
};
