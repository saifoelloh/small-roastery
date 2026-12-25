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

/** capped: the 20 per size limit bit; stock: the product's shared grams did (CHK-14). */
export type AddStatus = "ok" | "capped" | "stock" | "full" | "invalid";
export type AddResult = { items: CartItem[]; status: AddStatus; added: number };
type Line = Pick<CartItem, "variantId" | "productSlug" | "weight_g">;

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

const fitQty = (availableG: number, usedG: number, weightG: number) => Math.max(0, Math.floor((availableG - usedG) / weightG));
const gramsOfOthers = (items: CartItem[], line: Line) =>
  items.reduce((g, i) => (i.productSlug === line.productSlug && i.variantId !== line.variantId ? g + i.qty * i.weight_g : g), 0);

/** Most units this line may hold: 20 per size, and the product's grams shared by all its sizes (CHK-14). Unknown stock: 20. */
export function lineMax(items: CartItem[], line: Line, availableG?: number): number {
  if (availableG === undefined) return MAX_QTY;
  return Math.min(MAX_QTY, fitQty(availableG, gramsOfOthers(items, line), line.weight_g));
}

/** Why a stopped stepper stopped: the stock bites before 20 units, or the 20 per size limit does. */
export function stopReason(items: CartItem[], line: Line, availableG?: number): "stock" | "size" {
  return availableG !== undefined && fitQty(availableG, gramsOfOthers(items, line), line.weight_g) < MAX_QTY ? "stock" : "size";
}

/** A remaining-grams text may show its number only below 1,000 g (CAT-14); null means the "maximum reached" wording. */
export const showGrams = (g: number): number | null => (g < 1000 ? g : null);

/**
 * Lines past the shared stock, as variantId -> units that still fit that line. Lines of one product are taken in order
 * and a flagged line counts only for what fits, so later lines get the rest. Products absent from the map are skipped.
 */
export function overStock(items: CartItem[], availableG: Record<string, number>): Record<string, number> {
  const out: Record<string, number> = {};
  const used: Record<string, number> = {};
  for (const i of items) {
    const stock = availableG[i.productSlug];
    if (stock === undefined) continue;
    const fits = Math.min(i.qty, fitQty(stock, used[i.productSlug] ?? 0, i.weight_g));
    used[i.productSlug] = (used[i.productSlug] ?? 0) + fits * i.weight_g;
    if (fits < i.qty) out[i.variantId] = fits;
  }
  return out;
}

/** Merges into an existing line of the same variant, adding as many as the limits allow; otherwise appends a line. */
export function addItem(items: CartItem[], item: CartItem, availableG?: number): AddResult {
  if (!validQty(item.qty)) return { items, status: "invalid", added: 0 };
  const at = items.findIndex((i) => i.variantId === item.variantId);
  if (at < 0 && items.length >= MAX_ITEMS) return { items, status: "full", added: 0 };
  const have = at >= 0 ? items[at].qty : 0;
  const roomSize = MAX_QTY - have;
  const roomStock = availableG === undefined ? Infinity : fitQty(availableG, gramsOfOthers(items, item), item.weight_g) - have;
  const added = Math.max(0, Math.min(item.qty, roomSize, roomStock));
  const status: AddStatus = added === item.qty ? "ok" : roomStock < roomSize ? "stock" : "capped";
  if (added === 0) return { items, status, added };
  const next = at >= 0 ? items.map((i, n) => (n === at ? { ...i, qty: have + added } : i)) : [...items, { ...item, qty: added }];
  return { items: next, status, added };
}

/** An increase stops at the limits; a decrease is never refused, so a line over the stock can be brought down. */
export function setQty(items: CartItem[], variantId: string, qty: number, availableG?: number): CartItem[] {
  if (!Number.isInteger(qty)) return items;
  return items.map((i) => {
    if (i.variantId !== variantId) return i;
    const top = qty > i.qty ? Math.max(i.qty, lineMax(items, i, availableG)) : MAX_QTY;
    return { ...i, qty: clampQty(Math.min(qty, top)) };
  });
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
  /** Adds what fits `availableG` (when known) to the cart as stored right now, so two tabs do not overwrite each other. */
  addFit(item: CartItem, availableG?: number): AddResult {
    const r = addItem(read(), item, availableG);
    if (r.added > 0) write(r.items);
    return r;
  },
  add: (item: CartItem): AddStatus => cartStore.addFit(item).status,
  setQty: (variantId: string, qty: number, availableG?: number) => write(setQty(read(), variantId, qty, availableG)),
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
