import { createHash } from "node:crypto";
import { crc32, deflateSync } from "node:zlib";
import { expect, type APIRequestContext } from "@playwright/test";

export type Variant = { id: string; weight_g: number; price_idr: number; is_active: boolean };
export type Product = { id: string; slug: string; name: string; available: boolean; variants: Variant[] };

const today = () => new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Jakarta" });

// A valid 3x1 RGB PNG whose pixels come from a hash of the slug, so every seeded product gets its own photo (CAT-06 forbids repeats).
export function png(slug: string) {
  const chunk = (type: string, data: Buffer) => {
    const body = Buffer.concat([Buffer.from(type), data]);
    const len = Buffer.alloc(4);
    len.writeUInt32BE(data.length);
    const crc = Buffer.alloc(4);
    crc.writeUInt32BE(crc32(body));
    return Buffer.concat([len, body, crc]);
  };
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(3, 0);
  ihdr.writeUInt32BE(1, 4);
  ihdr[8] = 8;
  ihdr[9] = 2;
  const row = Buffer.concat([Buffer.from([0]), createHash("sha1").update(slug).digest().subarray(0, 9)]);
  return Buffer.concat([Buffer.from("89504e470d0a1a0a", "hex"), chunk("IHDR", ihdr), chunk("IDAT", deflateSync(row)), chunk("IEND", Buffer.alloc(0))]);
}

export async function csrf(request: APIRequestContext) {
  return { "X-CSRF-Token": (await (await request.get("/api/admin/me")).json()).csrf_token as string };
}

/** Creates `count` products (100 g and 250 g) and gives each 1,700 g of roasted stock through the admin API. Safe to re-run. */
export async function seedStocked(request: APIRequestContext, prefix: string, count: number, label = prefix): Promise<Product[]> {
  const headers = await csrf(request);
  const slugs = Array.from({ length: count }, (_, i) => `${prefix}-${String(i + 1).padStart(2, "0")}`);
  for (const slug of slugs) {
    const up = await request.post("/api/admin/uploads", { headers, multipart: { file: { name: "p.png", mimeType: "image/png", buffer: png(slug) } } });
    const { path } = await up.json();
    const res = await request.post("/api/admin/products", {
      headers,
      data: {
        slug,
        name: `${label} ${slug.slice(-2)}`,
        type: "FILTER",
        series: "DAILY",
        origin: "Cartland",
        process: "Washed",
        roast_level: "Medium",
        tasting_notes: "caramel, citrus",
        image_paths: [path],
        variants: [{ weight_g: 100, price_idr: 85000 }, { weight_g: 250, price_idr: 190000 }],
      },
    });
    expect([201, 409]).toContain(res.status());
  }
  const fetchAll = async () => {
    const out: Product[] = [];
    for (const slug of slugs) {
      const res = await request.get(`/api/products/${slug}`);
      expect(res.status()).toBe(200);
      out.push((await res.json()) as Product);
    }
    return out;
  };
  let found = await fetchAll();
  const unstocked = found.filter((p) => !p.available);
  if (unstocked.length > 0) {
    const lot = await request.post("/api/admin/green-lots", { headers, data: { supplier: "Checkout E2E", weight_g: 100_000, price_per_kg_idr: 150_000, received_at: today() } });
    expect(lot.status()).toBe(201);
    const lotId = ((await lot.json()) as { id: string }).id;
    for (const p of unstocked) {
      const plan = await request.post("/api/admin/batches", { headers, data: { green_lot_id: lotId, product_id: p.id, green_g: 2000, planned_for: today() } });
      expect(plan.status()).toBe(201);
      const done = await request.post(`/api/admin/batches/${((await plan.json()) as { id: string }).id}/complete`, { headers, data: { roasted_g: 1700, roast_date: today() } });
      expect(done.status()).toBe(200);
    }
    found = await fetchAll();
  }
  return found;
}
