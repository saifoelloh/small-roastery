// Seeds demo products with generated illustrations through the public admin API.
// Usage: DEMO_ADMIN_EMAIL=... DEMO_ADMIN_PASSWORD=... [API_BASE=http://127.0.0.1:8080] node scripts/seed-demo.mjs
import { chromium } from "@playwright/test";

const base = process.env.API_BASE ?? "http://127.0.0.1:8080";
const email = process.env.DEMO_ADMIN_EMAIL;
const password = process.env.DEMO_ADMIN_PASSWORD;
if (!email || !password) throw new Error("DEMO_ADMIN_EMAIL and DEMO_ADMIN_PASSWORD are required");

// name | origin | process | roast | notes | type | series | 100 g price | extra sizes | flags
const rows = [
  ["Ethiopia Guji Natural", "Guji, Ethiopia", "Natural", "Light", "Blueberry, jasmine, honey", "FILTER", "DAILY", 75000, [500, 1000]],
  ["Ethiopia Yirgacheffe Kochere", "Yirgacheffe, Ethiopia", "Washed", "Light", "Bergamot, lemon, peach tea", "FILTER", "DAILY", 78000, [500]],
  ["Ethiopia Sidamo Anaerobic", "Sidamo, Ethiopia", "Anaerobic", "Light", "Strawberry, wine, candy", "FILTER", "LIMITED", 120000, []],
  ["Kenya Kirinyaga AA", "Kirinyaga, Kenya", "Washed", "Light-Medium", "Blackcurrant, grapefruit, brown sugar", "FILTER", "LIMITED", 95000, []],
  ["Kenya Nyeri Peaberry", "Nyeri, Kenya", "Washed", "Light-Medium", "Tomato, blackberry, floral", "FILTER", "DAILY", 88000, [500]],
  ["Rwanda Nyamasheke", "Nyamasheke, Rwanda", "Washed", "Light", "Orange blossom, black tea, caramel", "FILTER", "DAILY", 72000, []],
  ["Colombia Huila Honey", "Huila, Colombia", "Honey", "Medium", "Red apple, caramel, almond", "FILTER", "DAILY", 68000, [500, 1000]],
  ["Colombia Pink Bourbon", "Nariño, Colombia", "Washed", "Light", "Rose, raspberry, honey", "FILTER", "LIMITED", 135000, []],
  ["Brazil Santos Natural", "Sul de Minas, Brazil", "Natural", "Medium", "Hazelnut, milk chocolate, sweet", "FILTER", "DAILY", 58000, [500, 1000]],
  ["Guatemala Huehuetenango", "Huehuetenango, Guatemala", "Washed", "Medium", "Cocoa, orange, brown sugar", "FILTER", "DAILY", 70000, [500]],
  ["Costa Rica Tarrazú Honey", "Tarrazú, Costa Rica", "Honey", "Light-Medium", "Peach, honey, sweet citrus", "FILTER", "DAILY", 82000, []],
  ["Panama Geisha Reserve", "Boquete, Panama", "Washed", "Light", "Jasmine, bergamot, mango", "FILTER", "LIMITED", 295000, []],
  ["Gayo Aceh Wih Ilang", "Gayo, Aceh", "Wet-hulled", "Medium", "Dark chocolate, cedar, spice", "FILTER", "DAILY", 62000, [500, 1000]],
  ["Kintamani Bali Honey", "Kintamani, Bali", "Honey", "Light-Medium", "Citrus, caramel, floral", "FILTER", "DAILY", 66000, []],
  ["Flores Bajawa Washed", "Bajawa, Flores", "Washed", "Medium", "Brown sugar, nutty, mild citrus", "FILTER", "DAILY", 64000, [500]],
  ["Toraja Sapan", "Sapan, Toraja", "Washed", "Medium-Dark", "Herbal, dark chocolate, tobacco", "FILTER", "DAILY", 69000, []],
  ["Java Preanger Natural", "Preanger, Jawa Barat", "Natural", "Medium", "Dried fruit, cacao, honey", "FILTER", "DAILY", 63000, [500, 1000]],
  ["Temanggung Carbonic", "Temanggung, Jawa Tengah", "Carbonic Maceration", "Light", "Lychee, rum raisin, floral", "FILTER", "LIMITED", 110000, []],
  ["House Espresso Blend", "Brazil & Sumatra", "Natural", "Medium-Dark", "Dark chocolate, hazelnut, toasted sugar", "ESPRESSO", "DAILY", 62000, [500, 1000]],
  ["Espresso Classic Italian", "Brazil, Vietnam & Uganda", "Natural", "Dark", "Bittersweet cocoa, caramel, smoky", "ESPRESSO", "DAILY", 52000, [500, 1000]],
  ["Espresso Fruity Blend", "Ethiopia & Colombia", "Washed", "Medium", "Berry, brown sugar, silky body", "ESPRESSO", "DAILY", 68000, [500]],
  ["Decaf Colombia Sugarcane", "Tolima, Colombia", "Washed", "Medium", "Brown sugar, cocoa, soft acidity", "ESPRESSO", "DAILY", 90000, []],
  ["Papua Wamena Reserve", "Wamena, Papua", "Washed", "Medium", "Cacao nibs, orange peel, tea-like", "FILTER", "LIMITED", 75000, [], { archived: true }],
  ["Yemen Haraaz Past Release", "Haraaz, Yemen", "Natural", "Light", "Raisin, spice, wine", "FILTER", "LIMITED", 160000, [], { archived: true }],
];
const palettes = [
  { bg: ["#f2ece2", "#ece4d6"], bag: "#c8553d", accent: "#fff3e0" },
  { bg: ["#f2ece2", "#ece4d6"], bag: "#4b2f6e", accent: "#f3e8ff" },
  { bg: ["#f2ece2", "#ece4d6"], bag: "#d9822b", accent: "#fff1e6" },
  { bg: ["#f2ece2", "#ece4d6"], bag: "#2b2420", accent: "#efe6dc" },
  { bg: ["#f2ece2", "#ece4d6"], bag: "#2f5d3a", accent: "#eaf5e6" },
  { bg: ["#f2ece2", "#ece4d6"], bag: "#244b6b", accent: "#eaf3fa" },
  { bg: ["#f2ece2", "#ece4d6"], bag: "#8c2f3d", accent: "#fdeef0" },
  { bg: ["#f2ece2", "#ece4d6"], bag: "#6b5a1c", accent: "#fbf6dc" },
];
const slugify = (n) => n.toLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
const sizePrice = { 200: 1.85, 500: 4.2, 1000: 8 };
const products = rows.map(([name, origin, process, roast_level, tasting_notes, type, series, p100, extra, flags = {}], i) => {
  const sizes = flags.archived ? [200] : [100, 200, ...extra];
  return {
    slug: slugify(name), name, type, series, origin, process, roast_level, tasting_notes,
    description: [
      `${name} from **${origin.split(",")[0]}**. ${process} process, ${roast_level.toLowerCase()} roast.`,
      `- **Tastes of:** ${tasting_notes.toLowerCase()}\n- **Best brewed:** ${type === "ESPRESSO" ? "as espresso or milk drinks" : "as pour-over or filter"}\n- **Rest:** ${type === "ESPRESSO" ? 7 : 5} days after roasting`,
    ].join("\n\n"),
    brew_recipe: type === "ESPRESSO" ? "Espresso: 18 g in, 36 g out, 28 seconds." : "V60: 15 g coffee, 250 ml water at 92°C, 2:30 minutes.",
    rest_days_hint: type === "ESPRESSO" ? 7 : 5,
    is_archived: !!flags.archived,
    variants: sizes.map((w) => ({ weight_g: w, price_idr: Math.round((p100 * (w === 100 ? 1 : sizePrice[w])) / 1000) * 1000 })),
    art: palettes[i % palettes.length],
  };
});

function svg(p) {
  const { bg, bag, accent } = p.art;
  const words = p.name.split(" ");
  const mid = Math.ceil(words.length / 2);
  const line1 = words.slice(0, mid).join(" ");
  const line2 = words.slice(mid).join(" ");
  return `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="1200" viewBox="0 0 1200 1200">
  <defs>
    <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="${bg[0]}"/><stop offset="1" stop-color="${bg[1]}"/></linearGradient>
    <linearGradient id="shade" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#000" stop-opacity=".16"/><stop offset=".25" stop-color="#000" stop-opacity="0"/><stop offset=".8" stop-color="#000" stop-opacity="0"/><stop offset="1" stop-color="#000" stop-opacity=".2"/></linearGradient>
  </defs>
  <rect width="1200" height="1200" fill="url(#bg)"/>
  <clipPath id="bagclip"><path d="M330 230 L870 230 L900 1010 Q900 1030 880 1030 L320 1030 Q300 1030 300 1010 Z"/></clipPath>
  <g transform="translate(600 620) scale(1.3) translate(-600 -620)">
    <ellipse cx="600" cy="1032" rx="310" ry="34" fill="#000" opacity=".18"/>
    <path d="M330 230 L870 230 L900 1010 Q900 1030 880 1030 L320 1030 Q300 1030 300 1010 Z" fill="${bag}"/>
    <rect x="300" y="230" width="600" height="800" fill="url(#shade)" clip-path="url(#bagclip)"/>
    <path d="M330 230 L870 230 L870 300 L330 300 Z" fill="#000" opacity=".12"/>
    <rect x="385" y="470" width="430" height="360" rx="22" fill="${accent}"/>
    <circle cx="600" cy="560" r="46" fill="${bag}"/>
    <path d="M600 520 C575 545 575 575 600 600 C625 575 625 545 600 520 Z" fill="${accent}"/>
    <text x="600" y="690" text-anchor="middle" font-family="Georgia, serif" font-size="44" font-weight="700" fill="${bag}">${line1}</text>
    <text x="600" y="742" text-anchor="middle" font-family="Georgia, serif" font-size="44" font-weight="700" fill="${bag}">${line2}</text>
    <text x="600" y="792" text-anchor="middle" font-family="Helvetica, Arial, sans-serif" font-size="24" letter-spacing="4" fill="${bag}" opacity=".8">${p.origin.split(",")[0].toUpperCase()}</text>
    <text x="600" y="900" text-anchor="middle" font-family="Helvetica, Arial, sans-serif" font-size="22" letter-spacing="6" fill="${accent}" opacity=".85">SMALL ROASTERY</text>
  </g>
</svg>`;
}

async function call(method, path, { csrf, cookie, body, form } = {}) {
  const headers = {};
  if (cookie) headers.Cookie = cookie;
  if (csrf) headers["X-CSRF-Token"] = csrf;
  if (body) headers["Content-Type"] = "application/json";
  const res = await fetch(base + path, { method, headers, body: form ?? (body ? JSON.stringify(body) : undefined) });
  return res;
}

const login = await call("POST", "/api/admin/login", { body: { email, password } });
if (!login.ok) throw new Error(`login failed: ${login.status}`);
const cookie = login.headers.get("set-cookie").split(";")[0];
const { csrf_token: csrf } = await login.json();

async function allProducts() {
  const out = [];
  for (let page = 1; ; page++) {
    const body = await (await call("GET", `/api/admin/products?page=${page}&page_size=100`, { cookie })).json();
    out.push(...body.items);
    if (out.length >= body.total || body.items.length === 0) return out;
  }
}

const existing = new Map((await allProducts()).map((p) => [p.slug, p]));

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1200, height: 1200 } });
for (const p of products) {
  const current = existing.get(p.slug);
  if (current) {
    // Re-running updates the text fields (descriptions are Markdown now); photos, sizes, and the active flag stay as they are.
    const fields = { ...p };
    delete fields.art;
    delete fields.variants;
    const res = await call("PUT", `/api/admin/products/${current.id}`, { cookie, csrf, body: { ...fields, image_paths: current.image_paths ?? [], is_active: current.is_active } });
    if (!res.ok) throw new Error(`update ${p.slug}: ${res.status} ${await res.text()}`);
    console.log("updated:", p.slug);
    continue;
  }
  await page.setContent(`<body style="margin:0">${svg(p)}</body>`);
  const png = await page.screenshot({ type: "png" });
  const form = new FormData();
  form.append("file", new Blob([png], { type: "image/png" }), `${p.slug}.png`);
  const up = await call("POST", "/api/admin/uploads", { cookie, csrf, form });
  if (!up.ok) throw new Error(`upload ${p.slug}: ${up.status} ${await up.text()}`);
  const { path } = await up.json();
  const fields = { ...p };
  delete fields.art;
  const res = await call("POST", "/api/admin/products", { cookie, csrf, body: { ...fields, image_paths: [path], is_active: true } });
  if (!res.ok) throw new Error(`create ${p.slug}: ${res.status} ${await res.text()}`);
  console.log("created:", p.slug, path);
}
await browser.close();

// Optional filler to try paging, filters and search with a long list: SEED_BULK=100 node scripts/seed-demo.mjs
const bulk = Number(process.env.SEED_BULK ?? 0);
if (bulk > 0) {
  const photos = (await allProducts()).flatMap((p) => p.image_paths ?? []);
  const origins = ["Huila, Colombia", "Sidamo, Ethiopia", "Gayo, Aceh", "Cerrado, Brazil", "Antigua, Guatemala", "Bali, Indonesia"];
  const procs = ["Washed", "Natural", "Honey", "Anaerobic", "Wet-hulled"];
  const roasts = ["Light", "Light-Medium", "Medium", "Medium-Dark", "Dark"];
  let made = 0;
  for (let i = 1; i <= bulk; i++) {
    const n = String(i).padStart(3, "0");
    if (existing.has(`sample-coffee-${n}`)) continue;
    const res = await call("POST", "/api/admin/products", {
      cookie, csrf,
      body: {
        slug: `sample-coffee-${n}`, name: `Sample Coffee ${n}`, type: i % 4 === 0 ? "ESPRESSO" : "FILTER", series: i % 7 === 0 ? "LIMITED" : "DAILY",
        origin: origins[i % origins.length], process: procs[i % procs.length], roast_level: roasts[i % roasts.length],
        tasting_notes: "Sample data for testing lists", description: "Filler product for testing paging and search.", brew_recipe: "V60: 15 g coffee, 250 ml water.",
        image_paths: photos.length ? [photos[i % photos.length]] : [], is_active: true,
        variants: [{ weight_g: 100, price_idr: 50000 + (i % 40) * 1500 }, { weight_g: 200, price_idr: 95000 + (i % 40) * 2500 }],
      },
    });
    if (!res.ok) throw new Error(`bulk ${n}: ${res.status} ${await res.text()}`);
    made++;
  }
  console.log("bulk created:", made);
}

// Active products need origin, process, roast level, and tasting notes (CAT-13); older rows may not have them.
const incomplete = (await allProducts()).filter((p) => p.is_active && ["origin", "process", "roast_level", "tasting_notes"].some((k) => !String(p[k] ?? "").trim()));
if (incomplete.length > 0) {
  console.warn(`WARNING: ${incomplete.length} active product(s) are missing origin, process, roast level, or tasting notes; edit them in the admin before saving:`);
  for (const p of incomplete) console.warn(`  - ${p.slug}`);
}
