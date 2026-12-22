# Audit kesiapan SEO small-roastery (read-only, 2026-12-22)

Metode: baca kode + docs Next 16.5.3 di `frontend/node_modules/next/dist/docs`. Tidak ada app/test/build yang dijalankan. "Belum dites" = butuh app jalan atau build produksi.
Path relatif ke `frontend/` kecuali disebut lain. Status: ADA / KURANG / BELUM ADA / SALAH.

## Ringkasan prioritas

P0 sebelum deploy:
1. **SITE_URL** tidak ada di `.env.example`, fallback diam-diam ke `http://localhost:3100` (SALAH-berisiko). Kemungkinan besar nilainya terbakar saat `next build` (lihat #1).
2. **Meta description produk** tidak sama dengan `description_text` (melanggar CAT-12), dan bisa kosong (#6).
3. **Tidak ada not-found/global-not-found** dan **tidak ada OG image default** (#12, #8).

P1: gambar produk tidak dioptimasi (NFR-05, #17), JSON-LD tanpa shipping/return, halaman kebijakan belum ada, crawler AI tanpa JS (#14), header cache belum diatur (#19), noindex staging (#13).

---

## 1. Base URL produksi — SALAH (berisiko)
- Bukti: `lib/site.ts:5-7` (`process.env.SITE_URL ?? "http://localhost:3100"`). `../.env.example` hanya memuat `PUBLIC_BASE_URL` (untuk backend, baris 13-15), tidak ada `SITE_URL`. Tidak ada Dockerfile/Caddyfile/compose produksi di repo (hanya `docker-compose.dev.yml`).
- Dampak: bila SITE_URL lupa diisi, canonical, hreflang, sitemap, robots `Sitemap:`, `og:image`, JSON-LD semua menunjuk ke localhost, tanpa error. Halaman statis (home, `robots.txt`) dirender saat build (`generateStaticParams` di `app/[lang]/layout.tsx:10`, `cacheComponents: true` di `next.config.ts:12`), jadi nilainya kemungkinan terbakar saat build, bukan saat start. **Belum dites**.
- Perbaikan terkecil: (a) tambah `SITE_URL=https://shop.example.com` ke `.env.example` dengan catatan "wajib ada saat `next build` dan saat run"; (b) di `siteUrl()` lempar error bila `NODE_ENV==="production"` dan SITE_URL kosong; (c) putuskan satu variabel saja (SITE_URL dan PUBLIC_BASE_URL nilainya sama).

## 2. sitemap.xml — ADA, ada kekurangan kecil
- Bukti: `app/sitemap.ts:7-17`. Home, `/coffee`, dan tiap produk, per bahasa, dengan `alternates.languages` + `x-default` ke EN. Dites di `e2e/seo.spec.ts:43-52`.
- Kekurangan:
  - Tidak ada `lastmod` (Google hanya memakai bila akurat; produk punya waktu ubah di API? belum diperiksa). `changeFrequency`/`priority` diabaikan Google, tidak merusak.
  - Memuat produk arsip (`fetchAllProducts` → `lib/api/public.ts:52-60`, openapi baris 1305: arsip ikut). Halaman arsip masih bisa diindeks (Discontinued). Keputusan owner: tetap atau keluarkan.
  - Halaman kebijakan/kontak belum ada, jadi belum bisa masuk (FE-41).
  - fetch ke API tanpa cache dari route sitemap. Saat `next build` di Docker tanpa API hidup, bisa gagal atau menghasilkan sitemap kosong. **Belum dites**. `e2e.sh` membangun saat API hidup, jadi tidak membuktikan skenario Docker.
- Perbaikan terkecil: pastikan langkah build punya API (atau tandai route `export const dynamic = "force-dynamic"`, cek kompatibilitas dengan cacheComponents); tambah `lastModified` dari `updated_at` bila ada di kontrak.

## 3. robots.txt — ADA
- Bukti: `app/robots.ts:4-9`: `allow /`, `disallow /admin`, `/api/`, `Sitemap: <SITE_URL>/sitemap.xml`. Sesuai CAT-11. Dites `e2e/seo.spec.ts:36-41`.
- Benar tidak memblokir `/cart`, `/checkout`, `/order/` (supaya `noindex` terbaca; kalau di-disallow, meta noindex tidak pernah dilihat). `/uploads/` tidak diblokir, bagus untuk gambar.
- Catatan: tidak ada mode staging (lihat #13). PRD menyebut `/kopi` (CAT-10), kode memakai `/coffee`; dokumen perlu dikoreksi, bukan kode.

## 4. Redirect dari root — ADA
- Bukti: `proxy.ts:5-12` (307 ke `/{cookie lang}` atau `/en`), matcher `proxy.ts:15` mengecualikan admin, api, uploads, `_next`, dan path ber-titik. Tes `proxy.test.ts`.
- 307 benar (tujuan bergantung cookie). Googlebot tanpa cookie ke `/en`. Respons 307 tidak memuat `Vary: Cookie`; bila nanti ada CDN yang menyimpan 307, pengguna bisa dapat bahasa orang lain. Cloudflare default tidak menyimpan HTML/3xx. **Belum dites** di belakang Caddy+Cloudflare.
- Belum ada redirect host (www→apex, http→https): bagian OPS-02/Caddy, belum ada kodenya di repo.

## 5. Title — ADA
- Bukti: `app/[lang]/layout.tsx:19` (template `%s | Small Roastery`); home `page.tsx:18` (absolute); produk `product/[slug]/page.tsx:28` (nama produk); katalog `coffee/page.tsx:28`.
- Kekurangan kecil: judul produk hanya nama (tanpa origin/jenis); brand "Small Roastery" masih placeholder (`lib/site.ts:2`).

## 6. Meta description — KURANG
- Bukti: home `page.tsx:18` ok (`t.site.description`); katalog `coffee/page.tsx:29` ok; produk `product/[slug]/page.tsx:25` = `origin · process · tasting_notes`.
- **Masalah**: CAT-12 bilang teks polos deskripsi dipakai untuk meta/OG dan harus sama dengan isi halaman. Kode produk memakai gabungan field, bukan `description_text`. Sedangkan JSON-LD memakai `description_text` dulu (`lib/seo.ts:30`). Meta dan JSON-LD jadi berbeda untuk produk yang punya deskripsi. Bila ketiga field kosong, `description` jadi `""` (apakah Next membuang atau mewariskan dari layout: **belum dites**).
- Perbaikan terkecil: pakai satu helper `productDescription(p)` (`description_text` dipotong ±155 karakter, fallback ke gabungan field, lalu ke `site.description`) di `lib/seo.ts`, dipakai oleh `generateMetadata`, OG, dan JSON-LD.

## 7. Canonical — ADA
- Bukti: `lib/seo.ts:94-99` (`alternatesFor`), dipakai home, katalog, produk. Path relatif jadi absolut lewat `metadataBase` (`layout.tsx:18`). Dites `e2e/seo.spec.ts:54-66`.
- Katalog: semua varian filter/cari/paging berkanonik ke `/{lang}/coffee` (`coffee/page.tsx:31`), sesuai CAT-10.
- Tidak ada canonical di cart/checkout/order/cek-pesanan (tidak perlu, noindex).
- Risiko kecil: halaman `?page=2` = noindex + canonical ke halaman 1 (sinyal campur, tapi sesuai PRD). Saat produk >12, produk di halaman 2+ hanya ditemukan lewat sitemap (noindex,follow lama-lama dianggap nofollow). Evaluasi bila katalog membesar.

## 8. Hreflang / x-default — ADA
- Bukti: `lib/seo.ts:96-98`; sitemap `app/sitemap.ts:10-13`; pengalih bahasa memakai `hrefLang` (`components/language-switcher.tsx:19`); `<html lang>` (`layout.tsx:30`). Dites `e2e/seo.spec.ts:54-66`.
- Catatan: konten produk satu bahasa (I18N-01), jadi `/id/product/x` dan `/en/product/x` bedanya hanya UI. Wajar, tapi Google bisa memilih satu.
- `cart`, `checkout`, `order`, `cek-pesanan` tanpa hreflang: benar karena noindex.

## 9. JSON-LD — sebagian
- **Product/ProductGroup + Offer — ADA** (`lib/seo.ts:19-64`): `ProductGroup`, `hasVariant` per ukuran aktif, `Offer` dengan harga string integer, `IDR`, availability (InStock/OutOfStock/Discontinued), `NewCondition`. Dipakai di `product/[slug]/page.tsx:55-65`. Harga dicocokkan dengan teks halaman di `e2e/seo.spec.ts:94-99`.
  - KURANG: tidak ada `shippingDetails` dan `hasMerchantReturnPolicy` (Google merchant listing menandainya sebagai rekomendasi; halaman kebijakan juga belum ada), tidak ada `gtin/mpn` (wajar untuk roaster kecil), `priceValidUntil` tidak ada. `inLanguage` pada Product bukan properti schema.org yang valid untuk Product (Google mengabaikan; PRD I18N-03 memintanya, jadi biarkan).
  - `brand.name` = placeholder brand.
  - Availability memakai status produk, bukan per ukuran; selama stok dihitung per produk (gram), ini konsisten.
- **Organization — ADA tapi tipis** (`lib/seo.ts:81-83`, hanya di home `page.tsx:93`): hanya name, url, description. Tidak ada `logo`, `sameAs` (Instagram), `contactPoint`. Tidak ada aset logo di `public/` (kosong). 
- **WebSite + SearchAction — ADA** (`lib/seo.ts:66-79`). Google sudah menghentikan sitelinks searchbox (2024), tidak berbahaya; boleh dihapus.
- **BreadcrumbList — ADA** untuk produk (3 item) dan katalog (2 item): `lib/seo.ts:85-91`, `coffee/page.tsx:145-148`. Teks breadcrumb juga tampil di halaman.
- Serialisasi aman (`<` di-escape, `lib/seo.ts:9-11`).
- Perbaikan terkecil: tambah `logo` + `sameAs` ke Organization saat aset ada; `shippingDetails`/`hasMerchantReturnPolicy` setelah teks kebijakan (OWN-05/FE-41) final, lalu cek di Rich Results Test (**belum dites**).

## 10. Open Graph — KURANG
- Bukti: layout `layout.tsx:21` (siteName, locale, type website); produk `product/[slug]/page.tsx:32` (title, description, images=[path pertama], siteName, locale).
- Kekurangan:
  - Home dan katalog **tidak punya `og:title`/`og:description`/`og:image`/`og:url`**. Next tidak mengisi otomatis dari `title` (tidak ditemukan fallback di `dist/lib/metadata/resolve-metadata.js`). Preview WhatsApp/IG ke home jelek (biasanya jatuh ke `<title>` tanpa gambar).
  - Produk tanpa foto: tidak ada `og:image` sama sekali.
  - Tidak ada `og:url`, `og:image:width/height/alt`, dan tidak ada `twitter:card`.
  - Gambar OG = JPEG 1600px sampai ±beberapa ratus KB (`backend/internal/media/media.go:25-26`, quality 82). WhatsApp kadang membuang gambar besar (>±300 KB): **belum dites**.
- Metadata untuk bot HTML-terbatas (WhatsApp, facebookexternalhit/Instagram, Twitterbot, LinkedInBot, Slack, Discord, Bing) berada di `<head>` karena Next menunggu `generateMetadata` untuk UA tersebut (`node_modules/next/dist/shared/lib/router/utils/html-bots.js`). Jadi CAT-06 secara desain jalan. **Belum dites** dengan scraper asli.
- Perbaikan terkecil: tambah `app/[lang]/opengraph-image` atau satu gambar statis default (1200x630) di layout `openGraph.images`; tambah `title`/`description`/`url` di `openGraph` home dan katalog; set `images` produk dengan `{url, width, height, alt}` dan fallback ke gambar default; tambah `twitter: { card: "summary_large_image" }`.

## 11. Favicon / ikon — KURANG
- Bukti: hanya `app/favicon.ico`. Tidak ada apple-touch-icon, manifest, atau logo. `public/` kosong. Dampak kecil, tapi Google Search memakai favicon di hasil. Perbaikan: `app/icon.png` + `app/apple-icon.png`.

## 12. 404 / 410 — KURANG
- Produk tak dikenal: `notFound()` dipanggil di dalam `<Suspense>` (`product/[slug]/page.tsx:41,135`). Dengan Cache Components, shell terkirim dulu, status **200** + `<meta name="robots" content="noindex">` (docs `loading.md` bagian Status codes; e2e `catalog.spec.ts:114` mengakui). Google bisa melaporkan soft 404; noindex menutupnya. Diterima per task-board, tapi bukan 404 sungguhan.
- 410: BELUM ADA. Tidak ada hard-delete produk, arsip tetap 200 + Discontinued, jadi tidak diperlukan sekarang.
- Tidak ada `app/not-found.tsx` maupun `global-not-found.tsx` (`experimental.globalNotFound` tidak diaktifkan, `next.config.ts`). Aplikasi punya dua root layout (`[lang]` dan `admin`), kasus yang dijelaskan docs `not-found.md` baris 57-62. URL di luar rute (mis. `/admin/xyz`, `/foo.png`) memakai 404 bawaan Next, Inggris dan tanpa gaya. `/en/xyz` kemungkinan 404 sungguhan (tidak ada Suspense). **Belum dites**.
- Perbaikan terkecil: aktifkan `experimental.globalNotFound` + `app/global-not-found.tsx` dwibahasa sederhana; opsional cek slug di `proxy.ts` untuk 404 sungguhan (docs menyarankan, tapi menambah fetch ke API per request produk, jadi tunda).

## 13. Noindex admin/cart/checkout/order/staging
- Admin — ADA: `app/admin/layout.tsx:7` (`index:false, follow:false`) + `robots.txt` disallow `/admin`.
- Cart — ADA: `cart/page.tsx:11` (`noindex, follow`).
- Checkout — ADA: `checkout/page.tsx:10`; dites `e2e/checkout.spec.ts:765-768`.
- Order — ADA: `order/[token]/page.tsx:11`; dites `e2e/order.spec.ts:217,638`. Order token tak dikenal tetap 200 + noindex (keputusan di task-board).
- Cek pesanan — ADA: `cek-pesanan/page.tsx:10`.
- `/api/*` tidak punya header `X-Robots-Tag`, tetapi diblokir di robots.txt; respons JSON tidak diindeks. Cukup.
- **Staging — BELUM ADA**: tidak ada mode noindex berbasis environment (tidak ada `X-Robots-Tag`, `robots.ts` tidak membaca env). Bila ada staging, harus ditambahkan. Perbaikan terkecil: di Caddy staging `header X-Robots-Tag "noindex, nofollow"` dan `robots.ts` mengembalikan `disallow: "/"` bila `process.env.ALLOW_INDEXING !== "true"`.

## 14. Render server vs client (CR-05) — KURANG
- Bukti: `product/[slug]/page.tsx:132-140`: seluruh isi dalam satu `<Suspense fallback="…">`. Home dan katalog juga memuat produk di dalam Suspense (`page.tsx:105-125`, `coffee/page.tsx:155-157`).
- Fakta (docs): dengan Cache Components shell dikirim dulu; konten yang menunggu data dialirkan dalam respons yang sama dan ditukar oleh skrip inline. HTML mentah memuat konten (di blok tersembunyi), jadi Googlebot (render JS) aman. Untuk **pengunjung tanpa JS** (sebagian crawler AI: GPTBot, ClaudeBot, PerplexityBot; tidak termasuk daftar `htmlLimitedBots`), shell hanya "…" dan konten ada di blok `hidden`; metadata (title, description, canonical, hreflang) juga dialirkan ke `<body>`, bukan `<head>` (docs `generate-metadata.md` "Streaming metadata"). Parser HTML tetap bisa membacanya, tapi ekstraktor teks yang membuang `hidden` bisa tidak melihat apa pun. **Belum dites**.
- Dampak SEO Google: rendah. Dampak AI crawler dan LCP: sedang. `JSON-LD` ikut di dalam Suspense.
- Perbaikan terkecil, urut dari murah: (1) setelah deploy, uji `curl -A GPTBot` dan lihat HTML mentah; (2) bila perlu, perluas `htmlLimitedBots` di `next.config.ts` (regex bawaan + `GPTBot|ClaudeBot|PerplexityBot|OAI-SearchBot`) agar metadata ada di `<head>`; (3) solusi struktural: `generateStaticParams` untuk slug + `"use cache"` pada `fetchProduct` dengan `cacheLife` pendek sehingga halaman produk dapat di-prerender tanpa Suspense (butuh API saat build dan keputusan invalidasi; bukan perubahan kecil).

## 15. Paging / filter URL — ADA
- Bukti: `lib/catalog-query.ts:22-60` (state di URL, parameter tak valid jatuh ke default, q dibatasi 100 karakter), `components/pagination.tsx` (tautan `<a>` nyata, `rel=prev/next`), `coffee/page.tsx:32` (noindex untuk `q` atau `page>1`), canonical ke `/coffee`.
- Hanya `q` dan `page>1` yang noindex; filter/sort saja (mis. `?type=FILTER&sort=name`) tetap bisa diindeks tetapi berkanonik ke `/coffee`. Sesuai PRD, tidak perlu diubah. Footer dan home menaut ke `?type=FILTER|ESPRESSO` (sinyal canonical menyatukannya).
- `?page=999` beyond-range: 200 + halaman kosong + noindex. Cukup.
- Catatan: `page_size` tetap 12 (`coffee/page.tsx:19`); PRD menyebut maksimal 48, dan UI tidak mengeksposnya (tidak memengaruhi SEO).

## 16. llms.txt — ADA
- Bukti: `app/llms.txt/route.ts:5-8`, `lib/llms.ts:6-26`; `text/plain; charset=utf-8`; dites `e2e/seo.spec.ts:68-75`. Memuat semua produk (termasuk arsip, ditandai), harga mulai, ukuran, status, tautan `/en/coffee`, `/id`, sitemap.
- Kekurangan kecil: kalimat "24-hour payment window", "Regular and instant courier" ditulis keras di `lib/llms.ts:12`, bisa menyimpang dari setting. Tidak ada tautan kebijakan/kontak (belum ada halaman), tidak ada blog (ditunda sengaja, BLG-06 akan menambahkan). Tidak ada `Cache-Control` (tiap hit memanggil API, 1+ request).
- Ini usulan non-standar; nilai SEO kecil.

## 17. Optimasi gambar (NFR-05) — KURANG
- Bukti: `components/product-image.tsx:20-21` memakai `next/image` dengan `unoptimized`. Akibatnya tidak ada `srcset`, tidak ada WebP/AVIF; atribut `sizes` tidak berguna. Backend menyimpan satu ukuran: JPEG, sisi terpanjang 1600 px, quality 82 (`backend/internal/media/media.go:25-27`, `Save` baris 48-105).
- Dampak: kartu katalog 2 kolom di HP mengunduh gambar 1600 px (±200-500 KB per kartu, 12 kartu per halaman). Bertentangan dengan semangat NFR-05 dan FE-10 ("ukuran responsif"). **Belum diukur** (Lighthouse).
- Yang sudah baik: `priority` hanya untuk gambar hero/produk (`page.tsx:54`, `product/[slug]/page.tsx:75`); kontainer `aspect-square` mencegah CLS; `/uploads/*` dilayani dengan `Cache-Control: public, max-age=31536000, immutable` dan nama acak (`backend/internal/httpserver/upload_http.go:57`); `alt` = nama produk.
- Perbaikan terkecil: hapus `unoptimized` dan beri `images.localPatterns` untuk `/uploads/**` di `next.config.ts` (optimizer Next membuat WebP/AVIF + srcset, cache di disk VPS; cek `sharp` terpasang di image Docker standalone). Alternatif tanpa optimizer: backend membuat varian 400 dan 800 px. Hati-hati: header `immutable` dari upload dipakai optimizer sebagai TTL.

## 18. Font — ADA
- Bukti: `lib/fonts.ts:3-5` (`next/font/google`: Newsreader opsz, DM Sans, IBM Plex Mono 400/500; subset latin saja, cukup untuk EN/ID). `next/font` menyajikan font dari domain sendiri (tanpa request ke Google saat runtime) dan memakai `display: swap` bawaan.
- Catatan: tiga keluarga di-preload di semua halaman termasuk admin (`app/admin/layout.tsx:2`). Mono bisa `preload: false`. Build mengunduh font dari Google: **belum dites** (sandbox memblokir jaringan; di CI/Docker perlu internet saat build).

## 19. Header cache — BELUM ADA / belum dites
- `/uploads/*`: ADA (immutable 1 tahun, `upload_http.go:57`). Tidak diketahui apakah Caddy atau rewrite Next (`next.config.ts:9`) meneruskannya (rewrite biasanya meneruskan header; **belum dites**).
- Halaman HTML, `sitemap.xml`, `robots.txt`, `llms.txt`: tidak ada `Cache-Control` yang diset di kode, tidak ada `"use cache"`/`cacheLife`/`revalidate` di mana pun (hasil pencarian: nol). Setiap kunjungan produk/katalog/sitemap/llms.txt memanggil API Go tanpa cache (`lib/api/public.ts:36,46,64`). Header aktual dari Next untuk shell yang di-prerender dan respons streaming: **belum dites**.
- Dampak: TTFB bergantung pada API dan Postgres di satu VPS; bot yang agresif membebani API. Aset `_next/static` sudah immutable oleh Next.
- Perbaikan terkecil: `Cache-Control: public, max-age=3600` pada `llms.txt`; `sitemap` dan `robots` cukup di-cache oleh Next; uji header nyata setelah build (`curl -I`). Cache respons produk (`"use cache"` + `cacheLife` menit) hanya bila diputuskan menerima data stale (stok harus tetap akurat, jadi keputusan owner).

## 20. Halaman statis kebijakan/kontak — BELUM ADA
- Tidak ada rute kebijakan, syarat, privasi, kontak (FE-41, NFR-06, belum dikerjakan; task-board baris 53). Bukan hanya kewajiban hukum: Google merchant listing dan kepercayaan pembeli membutuhkan kebijakan pengembalian dan kontak. Footer (`components/site-header.tsx:59-69`) belum menaut ke sana.

## 21. Blog — sengaja ditunda
- BLG-01..08 belum ada. Sitemap, `llms.txt`, RSS, dan versi `.md` perlu ditambah saat blog masuk (BLG-06). Tidak dinilai.

---

## Yang tidak bisa dipastikan tanpa menjalankan app (belum dites)
- Nilai SITE_URL terbakar saat build; sitemap/llms.txt saat `next build` tanpa API.
- Header cache nyata HTML dan `/uploads` lewat rewrite/Caddy.
- Status 404 untuk `/en/xyz`, `/admin/xyz`, `/foo.png`.
- Isi HTML mentah untuk UA AI crawler (GPTBot dkk) dan scraper WhatsApp/Instagram sungguhan.
- `<meta name="description">` ketika produk tak punya origin/process/notes.
- Rich Results Test untuk ProductGroup; ukuran/bobot OG image di WhatsApp.
- Lighthouse/LCP/CLS (NFR-05); unduhan font saat build.
- Redirect host (www/https) dan `Vary` di balik Caddy + Cloudflare.

## Urutan kerja yang disarankan (diff kecil, satu tujuan per commit)
1. SITE_URL: `.env.example` + fail-fast di `siteUrl()`.
2. Helper `productDescription()` untuk meta, OG, JSON-LD (CAT-12).
3. OG default + `og:title/description/url` di home dan katalog; twitter card.
4. `global-not-found.tsx` + `experimental.globalNotFound`.
5. Gambar: aktifkan optimizer atau buat varian ukuran (NFR-05).
6. Kebijakan/kontak (FE-41), lalu `shippingDetails`/`hasMerchantReturnPolicy`, logo/sameAs Organization.
7. Setelah deploy staging: `curl -I`/`curl -A` untuk semua item "belum dites", Rich Results Test, Lighthouse seluler.
8. Mode noindex staging (env + Caddy).
