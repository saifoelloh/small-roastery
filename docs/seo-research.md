# Checklist SEO small-roastery (riset 2026-12-22)

Dibuat dari halaman yang benar-benar dibuka dengan `web_extract` (daftar URL di bagian "Sumber"). Tidak ada file repo yang diubah dan `.env` tidak dibaca. Repo hanya dibaca (read-only) untuk mencocokkan checklist dengan kondisi kode sekarang.

## Cara baca

- **Prioritas**: P0 = wajib sebelum/saat deploy pertama. P1 = kerjakan di bulan pertama. P2 = nice to have.
- **Jenis**: `KODE` = developer/agen. `OWNER` = keputusan atau akun milik owner. `KODE+OWNER` = dua-duanya.
- **[S#]** = sumber otoritatif (Google, web.dev, Meta, Bing, IndexNow, Next.js docs). **[V#]** = artikel vendor (Ahrefs, Neil Patel, Backlinko, Moz). Klaim vendor yang tidak didukung Google diberi tanda **⚠ vendor**. Klaim tanpa halaman yang saya buka diberi tanda **⚠ tanpa sumber**.
- **Repo**: catatan kondisi kode sekarang (`frontend/app/...`, `frontend/lib/seo.ts`). Perlu diverifikasi ulang sebelum dikerjakan karena hanya hasil baca cepat.
- Google Search Central: tidak ada jaminan indeks, ranking, atau rich result [S27, S32]. Perubahan butuh hari sampai minggu untuk di-recrawl [S16, S4].

## Ringkasan kondisi repo (read-only)

Sudah ada: `robots.ts` (blok `/admin`, `/api/`, ada baris `Sitemap`), `sitemap.ts` (per bahasa + alternates + x-default), `alternatesFor()` (canonical + hreflang), JSON-LD `ProductGroup`+`Offer` per ukuran, `Organization`, `WebSite`, `BreadcrumbList`, `og:locale`, `noindex` untuk cart/checkout/order/cek-pesanan/admin, `noindex` untuk `?q=` dan `page>1`, `llms.txt`, proxy redirect `/` -> `/{lang}`.

Celah yang ketemu (detail di item masing-masing):
1. `siteUrl()` default ke `http://localhost:3100` kalau `SITE_URL` kosong -> A2.
2. Semua varian ukuran satu URL, `availability` produk dipakai untuk semua varian -> A12.
3. Belum ada `og:url`, belum ada gambar OG default untuk home/katalog -> A17.
4. `Organization` belum punya logo/kontak/sameAs/return policy; belum ada `shippingDetails` -> A12, A13.
5. `sitemap.ts` pakai `changeFrequency`/`priority` (diabaikan Google) dan belum ada `lastmod` -> A7.
6. Gambar produk `unoptimized` (satu ukuran untuk semua layar) dan `priority` sudah deprecated di Next 16 (diganti `preload`/`fetchPriority`) -> A15.
7. Isi produk satu bahasa, tapi ada `/en` dan `/id` + hreflang -> A9 (keputusan owner).
8. CR-05 (task-board): seluruh halaman produk dibungkus `<Suspense>`; status HTTP untuk slug tak dikenal harus dicek -> A4, A5.
9. PRD/ux menyebut `/kopi`, kode memakai `/coffee` -> A8.
10. Kode unik transfer menaikkan total di checkout; aturan Merchant Center soal harga naik di checkout -> B11.

---

## A. SEBELUM DEPLOY

### A1. Putuskan domain final + nama brand — P0 — OWNER
- Apa: pilih satu domain (apex atau `www`), satu brand. `site.name` di `lib/site.ts` masih placeholder.
- Kenapa: pindah domain setelah indeks butuh redirect permanen dan menyisakan sinyal lama [S25]. Nama brand masuk title, Organization, OG.
- Verifikasi: domain terdaftar, DNS siap, brand final dipakai di `site.name`.
- Sumber: S25, S15.

### A2. `SITE_URL` wajib di production — P0 — KODE
- Apa: build/start production gagal bila `SITE_URL` kosong atau berisi `localhost`.
- Kenapa: canonical, sitemap, hreflang, JSON-LD, OG semuanya dibangun dari `siteUrl()`. Default sekarang `http://localhost:3100`; kalau lupa diset, semua URL menunjuk localhost. Sitemap harus berisi URL absolut yang benar [S11]; alternates hreflang harus fully-qualified [S9].
- Verifikasi: `curl -s https://DOMAIN/sitemap.xml | grep -c localhost` = 0; sama untuk `robots.txt`, `<link rel=canonical>`, JSON-LD.
- Sumber: S11, S9, S15.

### A3. Staging jangan terindeks — P0 — KODE+OWNER
- Apa: staging (kalau ada) dilindungi HTTP basic auth atau IP allowlist; tambah `X-Robots-Tag: noindex` dan `robots.txt` `Disallow: /` sebagai lapis kedua. Jangan hanya mengandalkan robots.txt.
- Kenapa: robots.txt tidak mencegah URL muncul di hasil pencarian; yang benar adalah `noindex` atau password [S12]. `noindex` hanya terbaca kalau halaman boleh di-crawl, jadi kombinasi `Disallow` + `noindex` saling meniadakan [S13]. Password lebih kuat karena Googlebot tidak bisa masuk [S27].
- Risiko balik: konfigurasi noindex staging terbawa ke prod. Tambah test deploy: header/meta production tidak boleh memuat `noindex` untuk halaman publik.
- Verifikasi: `curl -sI https://staging... | grep -i x-robots`; `curl -sI https://PROD/en | grep -i x-robots` (harus kosong); URL Inspection di GSC setelah prod live.
- Sumber: S12, S13, S14, S27.

### A4. Status HTTP benar — P0 — KODE
- Apa: slug produk tak ada -> HTTP 404 sungguhan (bukan 200 dengan pesan "tidak ditemukan"); error server -> 5xx; halaman pribadi yang valid tetap 200 + noindex.
- Kenapa: hanya halaman 200 yang diindeks; 4xx (kecuali 429) dikeluarkan dari indeks; halaman error berstatus 200 menjadi `soft 404` [S26, S27, S23].
- Repo: CR-05 (produk dibungkus satu `<Suspense>`) + `cacheComponents` -> kalau `notFound()` dipanggil setelah shell di-stream, status bisa tetap 200. Wajib diuji. Halaman order token tak dikenal = 200 + noindex sudah diputuskan diterima (task-board).
- Verifikasi: `curl -sI https://DOMAIN/en/product/tidak-ada` -> `404`. Tambah e2e dengan tag requirement (CAT-11/NFR).
- Sumber: S26, S27, S23.

### A5. Konten + JSON-LD ada di HTML awal (tanpa JS) — P0 — KODE
- Apa: nama, harga, ukuran, ketersediaan, deskripsi, dan `<script type="application/ld+json">` harus ada di HTML respons pertama.
- Kenapa: Google bisa render JS, tapi markup `Product` yang dibuat via JS membuat crawl Shopping lebih jarang dan kurang andal untuk harga/stok [S24, S4]. Crawler AI lain belum tentu render JS (**⚠ vendor** [V6] hanya judul bagian "Avoid serving answers via JavaScript" yang saya baca; isinya tidak).
- Repo: CR-05 mencatat tanpa JS yang tampil hanya "..." (HTML mentah tetap memuat konten). Nilai ulang.
- Verifikasi: `curl -s URL | grep -c 'application/ld+json'` >= 1 dan harga ada di HTML; URL Inspection > View crawled page > HTML.
- Sumber: S23, S24, S4.

### A6. robots.txt — P0 — KODE
- Apa: pertahankan blok `/admin` dan `/api/`; JANGAN blok `/_next/` (CSS/JS untuk render) atau `/uploads/` (gambar produk); sertakan `Sitemap:` absolut; versi staging `Disallow: /`.
- Kenapa: resource yang dibutuhkan render tidak boleh diblok [S12]; robots bukan alat menyembunyikan halaman [S12]; `noindex` di robots.txt tidak didukung Google [S13].
- Repo: aturan sekarang sudah sesuai. `/admin` juga `noindex` di layout; karena `/admin` di-Disallow, meta noindex tidak akan terbaca, tapi `/admin` memang tidak ditautkan publik, jadi aman.
- Verifikasi: GSC > Settings > robots.txt report; `curl https://DOMAIN/robots.txt`.
- Sumber: S12, S13.

### A7. Sitemap — P0 isi benar / P1 lastmod — KODE
- Apa: hanya URL kanonis yang ingin muncul di Google (home, katalog, produk aktif, halaman kebijakan; blog nanti); absolut; per bahasa dengan alternates; tanpa halaman noindex, arsip, pencarian, `?page=`. Isi `lastmod` dari tanggal ubah konten asli (bukan `new Date()`). `changeFrequency`/`priority` boleh dibuang (diabaikan).
- Kenapa: Google memakai `lastmod` hanya bila konsisten dan bisa diverifikasi; `priority`/`changefreq` diabaikan [S11]. Bing juga meminta hanya URL kanonis + `lastmod` akurat [S45]. Batas 50.000 URL/50MB per file [S11].
- Repo: `sitemap.ts` memakai `changeFrequency`+`priority`, belum `lastmod`. Dokumen Next 16 menyebut `lastModified: new Date()` dengan Cache Components akan digenerate tiap request [Next docs lokal, `sitemap.md`]. Cek juga apakah `fetchAllProducts()` memuat produk arsip.
- Verifikasi: `curl` sitemap, ambil tiap URL -> semua 200 dan self-canonical; GSC > Sitemaps: status "Success" dan jumlah URL ditemukan.
- Sumber: S11, S45, S9.

### A8. Canonical + struktur URL — P0 — KODE
- Apa: setiap halaman indexable punya `<link rel="canonical">` ke dirinya sendiri (per bahasa); satu bentuk URL (huruf kecil, tanpa trailing slash ganda, tanpa parameter pelacak); URL yang sama dipakai di link internal, sitemap, canonical. Varian lewat path/parameter; kanonis = URL tanpa parameter opsional.
- Kenapa: Google menganjurkan self-referencing canonical di semua halaman indexable dan konsistensi URL di sitemap/link [S18, S15]. Fragment (`#`) tidak dipakai Google untuk membedakan halaman [S18].
- Repo: `alternatesFor()` sudah self-canonical per bahasa. Ketidakcocokan: PRD CAT-10 dan ux.md menulis `/kopi`, kode `/coffee`. Samakan dokumen atau kode.
- Soal paging: PRD CAT-10 menyuruh `page>1` noindex + canonical ke halaman 1. Google justru bilang jangan menjadikan halaman pertama sebagai canonical halaman lain dan beri URL unik tiap halaman [S19]. Untuk katalog kecil (12/halaman) dampaknya kecil; P2, catat sebagai deviasi sadar atau ubah ke noindex + self-canonical.
- Verifikasi: URL Inspection > "User-declared canonical" vs "Google-selected canonical"; crawl kecil dengan script.
- Sumber: S15, S18, S19.

### A9. hreflang `/en` dan `/id` — P0 — KODE (+ keputusan OWNER soal terjemahan)
- Apa: tiap halaman saling menunjuk (termasuk dirinya), URL absolut, `x-default` -> `/en`. Implementasi cukup satu metode (HTML head ATAU sitemap); keduanya setara dan tidak memberi tambahan manfaat, malah lebih sulit dirawat [S9]. Jika tetap keduanya, generate dari satu fungsi (seperti sekarang). Halaman yang tidak punya padanan jangan dipasangi hreflang.
- Kenapa: tanpa pasangan dua arah tag diabaikan [S9]. Google tidak memakai atribut `lang` atau hreflang untuk mendeteksi bahasa, tapi memakai algoritma teks [S9]. Jangan adaptasi konten berdasarkan IP/Accept-Language karena Googlebot kebanyakan dari AS tanpa header itu [S10].
- Isu owner: konten produk (nama, deskripsi) satu bahasa (I18N-01). Google: versi lokal baru dianggap duplikat bila konten utama tidak diterjemahkan [S9]; menerjemahkan hanya template bisa membuat hasil tampil ganda dengan bahasa boilerplate berbeda [S10]. Pilihan: (a) terjemahkan deskripsi produk (butuh kolom + keputusan), (b) biarkan dan terima kemungkinan Google memilih satu versi. Ini keputusan owner, P1.
- Repo: `alternatesFor()` benar secara struktur. Tag `<html lang>` sudah ada.
- Verifikasi: view-source tiap bahasa; cek resiprositas dengan script (EN menunjuk ID dan sebaliknya); GSC tidak lagi punya laporan International Targeting (**⚠ tanpa sumber**), jadi pakai URL Inspection + hasil pencarian `site:`.
- Sumber: S9, S10, V5 (Ahrefs: dua arah, self-referential, x-default direkomendasikan, tiga metode setara; ringkasan sama dengan Google).

### A10. Title, meta description, H1 — P1 — KODE+OWNER (copy)
- Apa: title unik per halaman, ringkas, berisi apa produknya (mis. "{Nama} — {origin}, {proses}, {roast} | {Brand}"), bahasa sama dengan konten; satu H1 jelas yang tampil paling menonjol; meta description ringkasan unik dari teks polos (CAT-06/CAT-12).
- Kenapa: Google menyusun title link dari title, heading, teks menonjol; title boilerplate dan keyword stuffing tidak disarankan; panjang tidak dibatasi tapi dipotong sesuai lebar layar [S16]. Meta description kadang dipakai untuk snippet jika lebih akurat dari isi halaman [S17]. Tidak ada panjang karakter "resmi".
- Repo: template `%s | Small Roastery` ada; home memakai `absolute`.
- Verifikasi: crawl semua URL -> cek title/description duplikat atau kosong; GSC > Performance > cek CTR halaman utama.
- Sumber: S16, S17, V3 (Backlinko: "optimize titles and meta descriptions for clicks", ringkas dan umum).

### A11. Halaman kebijakan & kepercayaan — P0 untuk Merchant Center, P1 untuk Search — KODE+OWNER (isi teks owner)
- Apa: About/cerita roastery, Kontak (email/WhatsApp/IG), Pengiriman (Biteship, estimasi), Pengembalian & refund (tulis eksplisit walau tidak menerima retur), Privasi, Syarat. Tautkan dari footer di semua halaman.
- Kenapa: Merchant Center mewajibkan info kontak jelas, kebijakan retur/refund mudah ditemukan (meski tidak ada retur, tetap nyatakan), biaya dan syarat transparan sebelum/sesudah beli [S41]. Google juga menyarankan menaruh return policy di Organization markup [S2, S5].
- Verifikasi: tautan footer 200; konten sama dengan data yang akan dimasukkan ke Merchant Center.
- Sumber: S41, S2, S5.

### A12. Structured data produk (Product/ProductGroup/Offer) — P0 dasar, P1 pelengkap — KODE
- Apa dan celah dibanding Google:
  1. Wajib untuk merchant listing: `name`, `image`, `offers` (harus `Offer`, bukan AggregateOffer) dengan `price` > 0 dan `priceCurrency` (IDR) [S3]. Sudah ada.
  2. Varian: situs harus bisa memilih tiap varian lewat URL berbeda (query param), termasuk gambar, harga, ketersediaan, tombol tambah ke keranjang [S4]. Repo sekarang: semua ukuran satu URL, `Offer.url` sama. Tambah dukungan `?size=250` (nama param bebas, konsisten) dan `url` per varian. P1.
  3. `availability` per varian. Repo: `availability(p)` memakai status produk untuk semua varian. Stok roasted dalam gram bisa membuat 1 kg habis sementara 250 g ada; markup harus sama dengan halaman [S3, S32, S42]. P1.
  4. Harga: contoh Google memakai angka (`119.99`), repo mengirim string (`String(v.price_idr)`). Kemungkinan tetap valid; uji di Rich Results Test, ubah ke number bila ada warning (P2). Rupiah integer, tanpa desimal.
  5. Rekomendasi tambahan: `brand`, `sku` (ada), `description`, `shippingDetails` (ongkir Biteship dinamis tidak bisa jadi satu angka; lihat opsi di B11), `hasMerchantReturnPolicy` (sebaiknya level Organization [S2]), `priceValidUntil` hanya bila promo dengan tanggal berakhir yang benar (tanggal lampau bisa membuat listing tidak tampil) [S3].
  6. GTIN/MPN: roastery sendiri biasanya tidak punya GTIN. Cara menandai "tanpa identifier" di Merchant Center: **⚠ belum terverifikasi**, halaman spesifikasi data [S43] terbuka tapi bagian identifier tidak sempat saya baca penuh. Cek langsung di akun Merchant Center.
  7. Review/AggregateRating hanya bila ada ulasan asli yang tampil di halaman. Jangan tulis rating karangan [S32 prinsip relevansi/akurasi].
- Kenapa: Isi markup harus sama dengan konten yang terlihat (sudah prinsip ux.md) [S32]. Rich result tidak dijamin walau valid [S32]. Product + feed Merchant Center bersama memaksimalkan kelayakan [S2, S31].
- Next.js: render JSON-LD sebagai `<script>` di `page.tsx` dan escape `<` (repo sudah: `jsonLdString`) [S49].
- Verifikasi: Rich Results Test pada URL live; GSC > Enhancements > Merchant listings / Product snippets; bandingkan harga markup dengan harga tampil (sudah ada test? tambah test dengan tag CAT-11).
- Sumber: S2, S3, S4, S24, S32, S49, S31.

### A13. Organization (+ LocalBusiness hanya bila ada toko fisik) — P1 — KODE+OWNER (data)
- Apa: `Organization` di home: `name`, `url`, `logo` (URL gambar), `contactPoint`/email/telepon, `sameAs` (Instagram, dll.), `address` jika ada alamat, dan return policy (`hasMerchantReturnPolicy`). `LocalBusiness` hanya jika ada lokasi fisik yang menerima pelanggan dengan jam buka.
- Kenapa: tidak ada properti wajib, tapi makin lengkap makin baik; mempengaruhi logo di hasil dan knowledge panel [S5]. `LocalBusiness` untuk toko fisik dan jam buka [S7, S8].
- `WebSite`+`SearchAction` (sudah di repo): Google mencabut tampilan sitelinks search box sejak 21 Nov 2024; markup tidak berbahaya tapi tidak berguna. P2: boleh dibuang [S34].
- Verifikasi: Rich Results Test; GSC > Enhancements > Logos (jika muncul).
- Sumber: S5, S7, S8, S34, S37.

### A14. BreadcrumbList — P1 — KODE
- Apa: ada di produk dan katalog. Pastikan urutan, `name`, `item` (URL absolut) cocok dengan breadcrumb yang tampil. Bahasa mengikuti halaman.
- Kenapa: membantu Google paham hierarki dan menampilkan jejak yang lebih bermakna [S8, S6].
- Verifikasi: Rich Results Test; GSC > Enhancements > Breadcrumbs.
- Sumber: S6, S8.

### A15. Gambar produk — P1 — KODE+OWNER (foto)
- Apa: pakai `<img>` (via `next/image`), bukan CSS background [S20]; `alt` deskriptif ("Kemasan 250 g {nama kopi}, biji sangrai medium"), nama file deskriptif; dimensi eksplisit (cegah CLS); beberapa ukuran via `srcset`/`sizes` dengan `src` fallback [S20]; format modern (WebP/AVIF) bila memungkinkan; beberapa foto tiap produk (kemasan putih/netral, foto biji); gambar produk harus crawlable dan tidak diblok robots [S3].
- Gambar LCP (foto utama produk): harus ditemukan di HTML awal dan diprioritaskan [S50, S51]. Next 16: `priority` deprecated, pakai `preload` (+ `fetchPriority="high"`) atau `loading="eager"` [Next docs lokal `image.md`].
- Repo: `ProductImage` memakai `unoptimized` (file sudah di-scale server) -> satu ukuran untuk HP dan desktop, tidak ada srcset. Putuskan: generate 2-3 ukuran di backend atau pakai optimizer. Cek bobot file di HP 4G.
- Image sitemap: opsional (P2), berguna bila gambar sulit ditemukan [S20].
- ⚠ vendor: Ahrefs bilang Google Images "20%+ dari semua pencarian" [V1] mengutip SparkToro; tidak diverifikasi. Tetap layak: foto produk adalah input untuk merchant listing di Google Images [S2].
- Verifikasi: Lighthouse (LCP element, "Properly size images"); GSC > Performance > Search type Image.
- Sumber: S20, S3, S50, S51, S2, V1.

### A16. Core Web Vitals / kecepatan — P1 — KODE+OWNER (VPS)
- Target: LCP <= 2,5 d, INP < 200 ms, CLS < 0,1 [S21]. Tidak ada satu "skor page experience"; sistem melihat banyak sinyal [S22].
- Praktik paling efektif (web.dev): LCP resource terlihat di HTML dan diprioritaskan, navigasi instan (prefetch), CDN untuk TTFB; INP: pecah long task, kurangi JS; CLS: ukuran eksplisit, bfcache, hindari animasi pemicu layout [S50, S51].
- Khusus proyek: letak VPS dekat pengguna (Jakarta/Singapura) dan CDN/proxy untuk aset statis; font (3 peran, `lib/fonts`) pakai `font-display` + preload yang benar; JS pihak ketiga (Turnstile, analytics) dimuat hanya di halaman yang perlu (Turnstile hanya checkout).
- Catatan: data lapangan (CrUX) baru ada setelah ada cukup trafik; sebelum itu pakai Lighthouse lab + RUM sendiri (`web-vitals`). **⚠ tanpa sumber** soal ambang trafik CrUX.
- Verifikasi: PageSpeed Insights (mobile), Lighthouse CI di pipeline (P2), GSC > Core Web Vitals setelah data ada.
- Sumber: S21, S22, S50, S51.

### A17. Open Graph / preview WhatsApp & Instagram — P0 — KODE
- Persyaratan WhatsApp: `og:title`, `og:description`, `og:url`, `og:image` di `<head>`; `<head>` harus muncul di 300 KB pertama HTML; title/desc/url tidak kosong; `og:description` cukup ~80 karakter (tampil 1-2 baris); `og:url` = URL kanonis tanpa session/parameter; `og:image` URL absolut, < 600 KB, lebar >= 300 px, rasio maksimal 4:1. WhatsApp mencoba memperlonggar tapi tidak dijamin [S48].
- Repo: produk punya title/description/image, **belum ada `og:url`** (di layout/halaman). Home dan katalog **tanpa `og:image`** -> tautan toko yang dibagikan di WhatsApp tanpa gambar. Tambah gambar default (mis. 1200x630, < 600 KB; ukuran 1200x630 itu praktik umum **⚠ tanpa sumber**, batas resmi yang tertera hanya >= 300 px dan < 600 KB).
- Pastikan crawler `WhatsApp/2.x` (UA) tidak diblok WAF/rate-limit/Turnstile dan `/uploads/...` bisa diambil publik tanpa auth [S48 menyebut UA].
- `og:locale` per bahasa sudah ada. Twitter card (`summary_large_image`) opsional (**⚠ tanpa sumber**).
- Verifikasi: kirim URL ke diri sendiri di WhatsApp (nomor baru/URL yang belum pernah dibagikan; cache preview **⚠ tanpa sumber**), `curl -A "WhatsApp/2.23" URL | head -c 300000 | grep og:`.
- Sumber: S48.

### A18. Domain, HTTPS, redirect — P0 — KODE+OWNER
- Apa: sertifikat otomatis (Caddy); `http` -> `https` dan host non-kanonis (`www`/apex) -> host kanonis dengan redirect permanen 301/308; satu aturan trailing slash. Jangan rantai redirect panjang.
- Kenapa: 301/308 = tanda halaman pindah permanen; redirect sementara tidak mengubah URL di indeks [S25]. HTTPS bagian dari page experience [S22]; checkout wajib SSL untuk Merchant Center [S42].
- Repo: `proxy.ts` redirect `/` -> `/{lang}` memakai `NextResponse.redirect` (kode status bawaan: **verifikasi**, kemungkinan 307 sementara). Untuk `/` itu wajar (tujuan tergantung cookie), dan `x-default` menunjuk `/en`; catat bahwa `/` akan muncul sebagai "Page with redirect" di GSC (normal).
- HSTS header: praktik umum **⚠ tanpa sumber** (tidak ada halaman yang saya buka); aktifkan setelah HTTPS stabil.
- Verifikasi: `curl -sIL http://DOMAIN`, `curl -sIL https://www.DOMAIN`; semua berakhir di satu URL dengan 200 dalam <= 1 redirect.
- Sumber: S25, S22, S42, S10.

### A19. Downtime/maintenance — P1 — KODE+OWNER (ops)
- Apa: saat maintenance kirim `503` (bukan 200 halaman "sedang perbaikan"); alert bila 5xx.
- Kenapa: 5xx/429 membuat Google memperlambat crawl; URL yang terus 5xx akhirnya dikeluarkan dari indeks [S26].
- Verifikasi: simulasikan di staging; uptime monitor.
- Sumber: S26.

### A20. Googlebot tidak terblok oleh pengamanan sendiri — P0 — KODE+OWNER
- Apa: WAF/rate-limit (TRUST_PROXY, XFF), Turnstile, fail2ban, firewall VPS tidak boleh memblok Googlebot/Bingbot/WhatsApp pada halaman publik; Turnstile hanya di checkout.
- Kenapa: syarat indeks: Googlebot tidak diblok dan respons 200 [S27]. 429 dianggap sinyal server overload [S26].
- Verifikasi: URL Inspection > Live test; pantau log akses untuk 403/429 ke UA Googlebot.
- Sumber: S27, S26.

### A21. Link internal dan navigasi crawlable — P1 — KODE
- Apa: semua halaman penting dicapai lewat `<a href>` biasa (home -> katalog -> produk, footer -> kebijakan); anchor text deskriptif; breadcrumb. Filter/pencarian jangan jadi satu-satunya jalan ke produk.
- Kenapa: Google menemukan URL dari `href` pada `<a>`; tidak "klik" tombol [S19]; anchor yang bermakna membantu [S28]. Bing menyebut hal serupa [S45].
- Verifikasi: crawl dari home tanpa JS; tiap produk aktif punya >= 1 link masuk.
- Sumber: S19, S28, S45.

### A22. Halaman katalog/kategori dan facet — P2 — KODE+OWNER (keputusan)
- Apa: facet `?type=`, `?process=` sekarang berkanonik ke `/coffee`; `?q=` dan `page>1` noindex. Jika riset keyword menunjukkan permintaan untuk "kopi single origin" atau "biji kopi arabika", buat halaman landing dengan URL sendiri, teks unik, self-canonical, dan masukkan sitemap.
- Kenapa: Google minta varian daftar yang tidak bernilai tidak diindeks (noindex atau blok pola URL) [S19]; Ahrefs menyarankan mengindeks facet yang punya permintaan **⚠ vendor** [V1].
- Verifikasi: GSC > Page indexing: "Duplicate, Google chose different canonical" jangan membengkak.
- Sumber: S19, V1.

### A23. Tes SEO otomatis di repo — P1 — KODE
- Apa: e2e/unit dengan tag ID (CAT-11, I18N-03, CAT-06): canonical per halaman, hreflang saling timbal balik, JSON-LD valid dan harganya sama dengan yang tampil, sitemap tidak berisi URL noindex/arsip, tidak ada `localhost`, status 404 untuk slug salah, `og:url` dan `og:image` ada, header prod tanpa `noindex`. Ikuti aturan proyek: tulis merah dulu, positif+negatif.
- Verifikasi: `go test`/`vitest`/Playwright sesuai alur proyek.

### A24. Keputusan analytics dan privasi — P1 — OWNER
- Apa: pilih alat (GA4 gratis, atau alternatif), tentukan event inti (`view_item`, `add_to_cart`, `begin_checkout`, `purchase` pada pesanan terbayar), tentukan banner persetujuan. Aspek hukum (UU PDP) **tidak saya riset**; tanyakan ahli hukum.
- Sumber: S44 (setup GA4: akun, properti, data stream, tag).

---

## B. SAAT / HARI DEPLOY

### B1. Smoke test SEO produksi — P0 — KODE
- `curl` untuk: `/robots.txt`, `/sitemap.xml`, `/en`, `/id`, satu produk di tiap bahasa: status 200, tidak ada `noindex`, canonical + hreflang benar, tidak ada `localhost`, JSON-LD ada, OG ada. Slug salah -> 404. `http://` -> https. Sumber: S27, S13, S9.

### B2. Verifikasi GSC (Domain property via DNS TXT) — P0 — OWNER
- Domain property mencakup semua protokol/subdomain, hanya bisa lewat DNS (domain name provider) [S36]. Tambahkan 1 properti saja; tidak perlu URL-prefix kecuali butuh metode verifikasi file. Beri akses pengguna kedua (cadangan). Sumber: S36, S35, S37.

### B3. Kirim sitemap dan uji URL — P0 — OWNER
- GSC > Sitemaps > kirim `https://DOMAIN/sitemap.xml`. URL Inspection > Test Live URL untuk home, katalog, 2 produk x 2 bahasa; lihat HTML hasil render dan JSON-LD; "Request indexing" boleh untuk URL kunci (bukan semua). Setelah itu urus sendiri: indeks tidak dijamin dan butuh waktu [S27, S3].
- Sumber: S3 (langkah 4-5), S35, S27.

### B4. Bing Webmaster Tools + IndexNow — P1 — OWNER (akun) + KODE (key file)
- Daftar BWT, verifikasi (boleh impor dari GSC **⚠ tanpa sumber**; langkah resmi: tambah & verifikasi situs lalu kirim sitemap [S46]); kirim sitemap. IndexNow: buat key (8-128 karakter hex/dash), taruh `{key}.txt` di root, kirim URL saat produk dibuat/diubah/dihapus (satu URL per request atau batch POST sampai 10.000) [S47]. Bing sendiri menyarankan IndexNow, sitemap akurat, ETag/lastmod [S45]. Nilai tambah kecil untuk pasar Indonesia (dominasi Google) — **⚠ tanpa sumber**, jadi P1/P2.
- Sumber: S45, S46, S47.

### B5. GA4 — P1 — OWNER + KODE
- Buat akun, properti, data stream web, pasang tag sesuai keputusan A24; tandai `purchase` sebagai key event; uji dengan DebugView. Google menyebut trafik dari Google Search (termasuk fitur AI) bisa diidentifikasi di analytics/log sendiri [S1]. Sumber: S44, S1.

### B6. Rich Results Test pada URL live — P0 — OWNER/KODE
- Uji 2 URL produk dan home; pastikan Product (merchant listing), Organization, Breadcrumb tanpa error kritis; warning non-kritis boleh dicicil [S3]. Sumber: S3.

### B7. Tes preview WhatsApp/Instagram — P0 — OWNER
- Kirim tautan produk dan home ke WhatsApp; gambar, judul, harga/deskripsi tampil. Sumber: S48.

### B8. PageSpeed baseline — P1 — KODE
- Catat skor lab mobile untuk home, katalog, produk; simpan sebagai pembanding (angka hanya acuan, bukan target; target resmi adalah CWV [S21]).

### B9. Google Business Profile — P1 (jika eligible) — OWNER
- **Syarat penting**: bisnis harus "melakukan kontak tatap muka dengan pelanggan pada jam yang tercantum"; "brand, organisasi, dan bisnis online-only" tidak eligible [S38]. Jika roastery hanya online tanpa tempat yang bisa didatangi (bahkan sekadar ambil di tempat dengan jam buka), jangan buat profil; membuat profil yang tidak eligible berisiko ditangguhkan (**⚠ tanpa sumber** untuk konsekuensi). Jika ada ruang roasting/pickup point dengan jam buka tetap: klaim lewat business.google.com, verifikasi, isi kategori spesifik, jam, foto, tautan ke toko [S39]. Bisa butuh hingga 30 hari untuk tampil konsisten [S39].
- Keputusan: owner (apakah ada pickup/kunjungan?). Sumber: S38, S39, S37.

### B10. Social profile — P2 — OWNER
- Instagram/WhatsApp Business dengan nama, deskripsi, dan tautan situs konsisten; masukkan ke `sameAs` (A13). Verifikasi akun sosial di GSC sebagai platform property untuk melihat performa konten (opsional) [S1].

### B11. Google Merchant Center (Indonesia) — P1 — OWNER (akun) + KODE (feed)
- **Ketersediaan**: Indonesia ada di daftar negara yang didukung dengan mata uang IDR, dan bahasa Indonesia serta Inggris didukung; tanda † = tab Shopping tersedia [S40]. (Cek lagi di akun; daftar bisa berubah.)
- Langkah: daftar Merchant Center, klaim/verifikasi domain, pilih free listings (opt-in), tambah sumber data (feed otomatis dari crawl markup untuk situs kecil, atau unggah feed manual/Content API untuk kontrol waktu stok) [S31]; tambah data pengiriman dan kebijakan retur [S41].
- **Bahasa**: data produk dan landing page harus bahasa yang sama; kirim data terpisah per bahasa dan tautkan ke halaman bahasa yang sama [S40, S41]. Karena `/en` dan `/id` berisi konten satu bahasa, tentukan sumber data per bahasa dengan hati-hati.
- **⚠ Risiko checkout**: aturan Merchant Center: harga tidak boleh naik saat checkout; biaya tambahan non-pemerintah harus dimasukkan lewat biaya pengiriman; menambah barang/jasa yang menaikkan total adalah pelanggaran [S42]. Kode unik transfer (PAY) menaikkan nominal. Pilihan: rancang kode unik sebagai pengurang (diskon kecil) atau masukkan ke deskripsi "pembulatan", atau tampilkan total final sebelum checkout. Keputusan owner; sebelum mengirim feed.
- Ongkir Biteship dinamis: Merchant Center boleh melebihkan estimasi ongkir selama di checkout tidak lebih tinggi [S42]; atur tarif flat/estimasi per wilayah.
- Metode bayar: persyaratan "minimal satu metode pembayaran konvensional" dicontohkan kartu kredit/debit, invoicing, bayar di tempat [S41]; **transfer bank manual tidak disebut eksplisit**. Cek apakah bisa lolos; kalau ditolak, tak apa, tetap bisa muncul lewat structured data biasa [S2, S31].
- Guest checkout: didukung dan sesuai syarat (individu harus bisa beli; field bisnis opsional) [S42].
- Ketersediaan di feed harus sama dengan halaman produk dan checkout [S42].
- Sumber: S40, S41, S42, S43, S31, S2.

### B12. Monitoring dasar — P1 — KODE+OWNER (ops)
- Uptime monitor, alert 5xx, simpan log akses untuk melihat Googlebot/Bingbot, cadangan DB. Sumber: S26.

---

## C. SETELAH DEPLOY / RUTIN

### C1. Mingguan (15-20 menit) — OWNER (+ KODE saat ada isu)
- GSC > Page indexing: tren "Indexed" naik; periksa "Crawled - currently not indexed", "Duplicate...", "Soft 404", "Blocked by robots.txt". Ini wajar untuk sebagian URL non-kanonis (home `/`, `?q=`).
- GSC > Sitemaps: terkirim, tanpa error.
- GSC > Performance: query, halaman, CTR, negara Indonesia; filter perangkat. Gunakan perbandingan periode [S1].
- Merchant Center > Diagnostics: item ditolak/peringatan; stok dan harga cocok.
- Enhancements: Merchant listings, Product snippets, Breadcrumbs: tidak ada error baru.
- Sumber: S35, S1, S2.

### C2. Bulanan — KODE+OWNER
- Tinjau laporan Core Web Vitals (bila ada data), Crawl Stats, Security & Manual actions.
- Audit teknis ringan: link rusak, redirect berantai, title/description duplikat, hreflang timbal balik, sitemap vs halaman aktif (script crawl, A23).
- Review query nyata di GSC -> perbarui judul/deskripsi/konten produk yang punya impresi tapi CTR rendah (pola "halaman CTR tinggi/rendah" [S1]).
- Tambah foto/teks asli (catatan cupping, batch roast) ke produk dengan trafik.
- Sumber: S1, S21, S28.

### C3. Siklus hidup produk — KODE
- Produk habis sementara: halaman tetap 200, `availability: OutOfStock`/tampil "habis" (sudah ada di `availability()`); jangan hapus.
- Produk dihentikan: `Discontinued` dengan penjelasan, atau 404/410 jika benar-benar hilang; bila ada pengganti, 301 ke produk/katalog yang relevan [S25, S26].
- Ganti slug: tabel redirect 301 lama -> baru (P1).
- `lastmod` sitemap hanya berubah bila konten/markup/tautan berubah signifikan, bukan hanya copyright date [S11].
- Sumber: S25, S26, S11, S3.

### C4. Ulasan pelanggan — P2 — KODE+OWNER
- Setelah pesanan terkirim, minta ulasan (email); tampilkan ulasan asli di halaman produk; baru setelah itu pakai `Review`/`AggregateRating` yang cocok dengan isi halaman [S3, S32]. Jangan menulis ulasan sendiri. Ulasan juga memperkuat pengenalan merek di AI/mesin (**⚠ vendor** [V6] hanya kutipan umum).

### C5. Riset keyword — P1 awal, rutin kuartalan — OWNER (+ alat)
- Mulai dari: nama produk sendiri + atribut (origin, proses, roast level, catatan rasa), istilah Indonesia dan Inggris (mis. "biji kopi arabika", "kopi single origin", "beli kopi sangrai", "kopi untuk V60/espresso"), pertanyaan pelanggan nyata (WhatsApp/DM), SERP kompetitor lokal, "People also ask". Pakai GSC (query nyata) setelah ada data. Petakan satu keyword utama per halaman agar tidak saling bersaing [V3].
- Alat: Ahrefs/Semrush/Ubersuggest berbayar atau freemium **⚠ vendor** — volume pencarian adalah estimasi, bukan data Google. Google Keyword Planner dan Google Trends: **⚠ tanpa sumber** (halaman tidak saya buka). Vendor menekankan long-tail untuk toko kecil [V2, V1]; Google tidak mengatur hal ini dan bilang kamu tidak perlu menangkap setiap variasi frasa karena sistem memahami sinonim [S1].
- Verifikasi: tiap halaman target punya 1 keyword utama di title, H1, dan teks, tanpa stuffing [S16].
- Sumber: S1, S16, V1, V2, V3.

### C6. Backlink dan sinyal lokal — P1 — OWNER
- Cara yang aman: komunitas kopi dan barista, café/reseller yang memakai biji Anda (tautan alami), media lokal/blog kuliner, kolaborasi roaster lain, listing di marketplace dan direktori kopi (tautan dengan nama dan tautan konsisten), konten asli yang layak dirujuk (panduan seduh, peta origin).
- **Aturan Google (link spam)**: jangan beli/tukar tautan, jangan kirim produk gratis sebagai imbalan tulisan yang wajib memuat tautan, jangan pakai program otomatis, jangan tautan footer massal [S29]. Beri produk untuk ulasan boleh, tapi jangan mensyaratkan tautan; tandai `rel="sponsored"` bila ada pembayaran (**⚠ tanpa sumber** untuk atribut itu di sesi ini).
- ⚠ vendor: V1 menyarankan "product feedback technique" dan klaim "unlinked mentions"; V2 menyebut komentar blog dan forum sebagai sumber tautan. Perlakukan dengan hati-hati: komentar blog massal berisiko masuk link spam [S29]; teknik product-feedback aman hanya jika tidak ada syarat tautan.
- NAP (nama, alamat, telepon) konsisten di situs, GBP (bila ada), Instagram, marketplace (**⚠ tanpa sumber**, praktik umum SEO lokal).
- Sumber: S29, V1, V2.

### C7. Pantau fitur AI di Search Console — P2 — OWNER
- Search Console punya laporan/insight untuk AI Overviews dan AI Mode: query group yang tren naik, impression share; situs harus "included in generative AI features" di Search Console agar layak tampil [S1]. Sumber: S1.

---

## D. NANTI SAAT BLOG DIBUAT (BLG-01..08)

### D1. Strategi konten — P0 saat blog mulai — OWNER
- Tulis konten non-commodity: sudut pandang unik, pengalaman langsung roastery (roast log, hasil cupping, foto sendiri, uji seduh), bukan ringkasan ulang artikel orang lain atau konten yang gampang dibuat model AI. Contoh Google: "7 Tips for First-Time Homebuyers" itu komoditas; versi pengalaman pribadi itu non-komoditas [S1].
- Jangan produksi massal variasi frasa/pertanyaan hanya demi ranking: melanggar kebijakan scaled content abuse [S1, S29]. Konten bantuan AI boleh bila tetap bernilai dan diperiksa manusia [S30]; BLG-02 (impor/AI selalu DRAFT) sudah sejalan.
- Sumber: S1, S29, S30.

### D2. Teknis per post — P0 — KODE
- Self-canonical, title/meta unik, `BlogPosting` JSON-LD sesuai isi (penulis, `datePublished`, `dateModified`, `inLanguage`, gambar) — BLG-05. Catatan: saya tidak membuka dokumen Google "Article/BlogPosting"; fitur rich result untuk Article **⚠ tidak diverifikasi di sesi ini**; markup tetap harus cocok dengan isi halaman [S32].
- `FAQPage` hanya jika FAQ benar-benar tampil (PRD BLG-05). Hak tampil FAQ rich result di Google sekarang terbatas **⚠ tanpa sumber** (pengetahuan umum; verifikasi di dokumen FAQ Google sebelum berharap).
- Breadcrumb, OG per post (gambar), tautan ke produk terkait dengan anchor deskriptif [S28]. Hreflang hanya bila post punya terjemahan nyata; post satu bahasa tidak diberi hreflang palsu [S9].
- Sitemap memuat post terbit + `lastmod` jujur (BLG-06) [S11]. Pecah jadi sitemap index bila besar.
- Sumber: S32, S28, S9, S11.

### D3. Versi `.md` dan `llms.txt` — P1 — KODE
- **Risiko duplikat**: `/{lang}/blog/{slug}.md` (BLG-06) adalah URL kedua berisi konten sama. Google tidak butuh file Markdown/AI khusus [S1]. Cegah dari indeks: `X-Robots-Tag: noindex` pada respons `.md` [S13] ATAU `Link: <URL-HTML>; rel="canonical"` header [S15], dan jangan masukkan `.md` ke sitemap. Jangan di-Disallow (noindex tak terbaca) [S13].
- `llms.txt`: lihat E1. Tetap murah, jangan investasi lebih.
- Sumber: S1, S13, S15.

### D4. Struktur dan internal link — P1 — KODE+OWNER
- Pilar topik (cara seduh, roast level, origin, penyimpanan, grind size) -> post detail -> tautan ke produk relevan; satu keyword utama per post [V3].
- Paging blog `?page=n` dengan `<a href>` urut dan canonical sendiri [S19]; halaman tag/arsip noindex kecuali bernilai.
- Sumber: S19, V3, S28.

### D5. Pengukuran dan perawatan — P1 — OWNER
- GSC per halaman: post dengan CTR tinggi dipelajari, impresi tinggi CTR rendah diperbaiki judul; Insights untuk topik tren [S1]. Perbarui isi yang usang dan ubah `dateModified` hanya bila berubah nyata [S1, S11]. ⚠ vendor: Ahrefs: 64% halaman yang dikutip ChatGPT diperbarui <12 bulan vs 50% yang dilewati; sampel dan metode milik Ahrefs, korelasi bukan bukti sebab [V6].
- Kadens realistis (1-2 post berkualitas/bulan) lebih baik daripada banyak post tipis [S1].

### D6. Etika tautan dan konten tamu — P1 — OWNER
- Guest post berbayar dengan tautan beranchor teknik = link spam [S29].

---

## E. MITOS / TIDAK PERLU DIKERJAKAN (atau jangan buang waktu)

1. **`llms.txt` dan markup/file khusus AI**: Google Search tidak memakainya dan tidak diperlukan agar tampil di AI Overviews/AI Mode [S1]. Studi Ahrefs 137K situs: 97% file llms.txt tidak pernah diminta; hanya ~1,1% permintaan dari bot retrieval AI **⚠ vendor** [V4]. Repo sudah punya `llms.txt` (CAT-11): biarkan (murah), jangan tambah usaha.
2. **"GEO/AEO hack"**: memecah konten jadi potongan kecil ("chunking"), menulis ulang khusus untuk AI, mengejar semua frasa fan-out, mencari "mention" tidak autentik: tidak perlu [S1].
3. **Structured data = syarat AI/ranking**: tidak diperlukan untuk AI search; tetap berguna untuk rich result dan identifikasi harga/stok [S1, S3]. Valid != tampil [S32].
4. **`priority`/`changefreq` sitemap**: diabaikan Google [S11]. **Meta keywords, geo meta tags**: diabaikan [S10].
5. **robots.txt sebagai penyembunyi halaman** atau `noindex` di robots.txt: tidak berfungsi [S12, S13].
6. **Sitemap = dijamin terindeks**: tidak ada jaminan [S27, S45].
7. **hreflang = naik ranking** atau atribut `lang` penentu bahasa: hreflang hanya membantu memilih versi; `lang`/hreflang tidak dipakai mendeteksi bahasa [S9].
8. **Crawl budget**: relevan untuk situs sangat besar; toko kecil tidak perlu repot [S1].
9. **Sitelinks search box markup**: ditiadakan sejak 21 Nov 2024; tak perlu menambah (menghapus pun tak wajib) [S34].
10. **Skor Lighthouse 100**: yang dinilai CWV (LCP/INP/CLS) di data lapangan [S21]; lab hanya alat bantu.
11. **Panjang konten/word count ideal**: tidak ada panjang ideal [S1].
12. **Keyword stuffing di title/alt/teks**: tidak disarankan [S16, S29].
13. **Beli backlink, tukar tautan, tautan footer massal, komentar blog massal**: link spam [S29]. Teknik di V1/V2 yang melibatkan itu jangan dipakai.
14. **Halaman HTML sitemap wajib**: bukan format yang bisa dikirim ke GSC; opsional untuk pengunjung [S11].
15. **Pindah ke ccTLD `.id` atau subdomain per bahasa**: tidak perlu; pola `/{lang}/` sudah salah satu metode yang didukung (locale-specific URLs + hreflang) [S10]. Jangan alihkan konten otomatis berdasarkan IP [S10].
16. **Indexing semua halaman filter/sort/pencarian**: tidak perlu; filter tak bernilai sebaiknya noindex atau diblok pola URL-nya [S19].
17. **Statistik umum vendor** (mis. "82% marketer bilang SEO berdampak positif", "ecommerce $8 triliun 2027" di V2) hanya konteks pemasaran, bukan panduan teknis.
18. **Moz (2012)**: artikel on-page e-commerce sudah usang dan hanya terbaca sebagian oleh ekstraktor; tidak dipakai sebagai dasar [V7].

---

## Keputusan owner yang menggantung (urut dampak)

1. Domain + nama brand final (A1).
2. Terjemahan konten produk ke dua bahasa atau tidak (A9) — mempengaruhi hreflang, duplikasi, dan data Merchant Center per bahasa.
3. Kode unik transfer vs aturan harga Merchant Center + apakah transfer manual diterima Merchant Center (B11).
4. Ada lokasi fisik/pickup dengan jam buka? (B9 GBP, A13 LocalBusiness).
5. Alat analytics + consent (A24).
6. Apakah halaman landing kategori (single origin, dll.) dibuat berdasarkan riset keyword (A22, C5).

## Pekerjaan kode yang bisa dijadikan tiket (usul urutan)

P0: A2 (SITE_URL guard), A3 (staging noindex), A4 (404 sejati), A5 (cek SSR/JSON-LD), A17 (`og:url`, OG default), A18 (redirect host), A20 (WAF/Googlebot), A23 (test SEO).
P1: A7 (lastmod), A10 (copy title/meta), A11 (halaman kebijakan), A12 (varian ber-URL, availability per varian, return/shipping markup), A13 (Organization lengkap), A15/A16 (gambar + CWV), B4 (IndexNow).
P2: A8 paging canonical, A13 buang WebSite SearchAction, A12 price number.

## Sumber (hanya halaman yang saya buka dengan web_extract; semuanya berhasil, kecuali dicatat)

Otoritatif:
- S1 https://developers.google.com/search/docs/fundamentals/ai-optimization-guide (diminta sebagai .../appearance/ai-features lalu dialihkan ke sini)
- S2 https://developers.google.com/search/docs/appearance/structured-data/product
- S3 https://developers.google.com/search/docs/appearance/structured-data/merchant-listing
- S4 https://developers.google.com/search/docs/appearance/structured-data/product-variants
- S5 https://developers.google.com/search/docs/appearance/structured-data/organization
- S6 https://developers.google.com/search/docs/appearance/structured-data/breadcrumb
- S7 https://developers.google.com/search/docs/appearance/structured-data/local-business
- S8 https://developers.google.com/search/docs/specialty/ecommerce/include-structured-data-relevant-to-ecommerce
- S9 https://developers.google.com/search/docs/specialty/international/localized-versions
- S10 https://developers.google.com/search/docs/specialty/international/managing-multi-regional-sites
- S11 https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap
- S12 https://developers.google.com/search/docs/crawling-indexing/robots/intro
- S13 https://developers.google.com/search/docs/crawling-indexing/block-indexing
- S14 https://developers.google.com/search/docs/crawling-indexing/robots-meta-tag
- S15 https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls
- S16 https://developers.google.com/search/docs/appearance/title-link
- S17 https://developers.google.com/search/docs/appearance/snippet
- S18 https://developers.google.com/search/docs/specialty/ecommerce/designing-a-url-structure-for-ecommerce-sites
- S19 https://developers.google.com/search/docs/specialty/ecommerce/pagination-and-incremental-page-loading
- S20 https://developers.google.com/search/docs/appearance/google-images
- S21 https://developers.google.com/search/docs/appearance/core-web-vitals
- S22 https://developers.google.com/search/docs/appearance/page-experience
- S23 https://developers.google.com/search/docs/crawling-indexing/javascript/javascript-seo-basics
- S24 https://developers.google.com/search/docs/appearance/structured-data/generate-structured-data-with-javascript
- S25 https://developers.google.com/search/docs/crawling-indexing/301-redirects
- S26 https://developers.google.com/search/docs/crawling-indexing/http-network-errors
- S27 https://developers.google.com/search/docs/essentials/technical
- S28 https://developers.google.com/search/docs/fundamentals/seo-starter-guide
- S29 https://developers.google.com/search/docs/essentials/spam-policies
- S30 https://developers.google.com/search/docs/fundamentals/using-gen-ai-content
- S31 https://developers.google.com/search/docs/specialty/ecommerce/share-your-product-data-with-google
- S32 https://developers.google.com/search/docs/appearance/structured-data/sd-policies
- S34 https://developers.google.com/search/blog/2024/10/sitelinks-search-box
- S35 https://developers.google.com/search/docs/monitor-debug/search-console-start
- S36 https://support.google.com/webmasters/answer/9008080
- S37 https://developers.google.com/search/docs/appearance/establish-business-details
- S38 https://support.google.com/business/answer/13763036?hl=en
- S39 https://support.google.com/business/answer/2911778
- S40 https://support.google.com/merchants/answer/160637?hl=en
- S41 https://support.google.com/merchants/answer/12756116?hl=en
- S42 https://support.google.com/merchants/answer/9158778?hl=en
- S43 https://support.google.com/merchants/answer/7052112 (diminta sebagai answer/188494, dialihkan; bagian identifier tidak terbaca penuh)
- S44 https://support.google.com/analytics/answer/9304153
- S45 https://www.bing.com/webmasters/help/webmaster-guidelines-30fba23a
- S46 https://www.bing.com/webmasters/help/getting-started-checklist-66a806de
- S47 https://www.indexnow.org/documentation.html
- S48 https://developers.facebook.com/documentation/business-messaging/whatsapp/link-previews
- S49 https://nextjs.org/docs/app/guides/json-ld
- S50 https://web.dev/articles/top-cwv
- S51 https://web.dev/articles/optimize-lcp
- Next.js 16.5.3 docs lokal (read-only): `frontend/node_modules/next/dist/docs/app/api-reference/components/image.md`, `.../file-conventions/metadata/sitemap.md`, `.../functions/generate-metadata.md`.

Vendor (pelengkap):
- V1 https://ahrefs.com/blog/ecommerce-seo/ (2023)
- V2 https://neilpatel.com/blog/seo-for-ecommerce-websites/ (diminta sebagai /seo-for-ecommerce, dialihkan)
- V3 https://backlinko.com/ecommerce-seo-audit
- V4 https://ahrefs.com/blog/llmstxt-study/
- V5 https://ahrefs.com/blog/hreflang-tags
- V6 https://ahrefs.com/blog/how-to-get-cited-by-chatgpt/ (hanya ~20.000 karakter pertama terbaca; kutipan terbatas pada bagian itu)
- V7 https://moz.com/blog/perfecting-onpage-optimization-for-ecommerce-websites (2012; hanya pembuka terbaca; tidak dipakai)

URL yang dicoba tapi gagal/tidak dipakai: `.../structured-data/merchant-return-policy` (404), `https://support.google.com/merchants/answer/14992574` (404). Tidak ada sumber untuk: Google Keyword Planner/Trends, HSTS, atribut `rel="sponsored"`, status FAQ rich result, dokumentasi Article/BlogPosting, UU PDP, Facebook Sharing Debugger; semuanya ditandai ⚠ di atas.

Catatan metode: sebagian halaman Google dikembalikan ekstraktor dalam bentuk ringkas ("..." pada bagian yang dipotong, mis. robots intro, title-link, consolidate-duplicate-urls, snippet). Klaim yang saya pakai hanya yang tertulis di teks yang terbaca; sisanya dijadikan ⚠.
