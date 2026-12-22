# TRD — Small Roastery Online Store

Status: DRAFT v0.4 (menunggu review owner; backend Go, frontend Next.js + Tailwind). Acuan: `docs/brd.md`, `docs/prd.md` v0.5.
Item bertanda (default) adalah usulan yang bisa diganti owner; lihat bagian 14.

## 1. Stack dan deployment

- Monorepo dua aplikasi. `backend/` (Go) memuat seluruh logika bisnis dan API; `frontend/` (Next.js App Router + Tailwind CSS) hanya tampilan dan validasi UX. Harga, ongkir, diskon, stok, dan status dihitung backend.
- Go (versi dipin di `go.mod`): stdlib `net/http` ServeMux (Go 1.22+), `oapi-codegen` spec-first (strict server, target std-http), `pgx` v5 + `sqlc`, `goose` untuk migrasi, `log/slog`. Alasan pemilihan: lihat bagian 15.
- Postgres 16. Migrasi goose berupa SQL biasa (partial unique index dan CHECK ditulis langsung), dijalankan sebagai langkah deploy terpisah, bukan otomatis saat app start; session locker goose diaktifkan.
- Satu VPS, Docker Compose: caddy (reverse proxy + HTTPS otomatis), web (Next.js, build standalone), api (Go), worker (binary yang sama dengan subcommand `worker`; satu instance dijamin lewat `pg_try_advisory_lock`), db (Postgres). Caddy mengarahkan `/api/*` ke api dan sisanya ke web, satu domain, sehingga cookie sesi same-site dan tanpa CORS. Halaman produk di-render server (SSR) agar preview share WhatsApp/Instagram jalan (CAT-06). Cloudflare gratis di depan untuk DNS dan Turnstile.
- Gambar produk di volume disk VPS (dioptimasi saat upload). Backup: `pg_dump` harian via cron ke storage luar VPS (object storage murah), dengan latihan restore.
- Email transaksional: Resend (default). Alert admin: Telegram bot (default). Captcha: Cloudflare Turnstile, diverifikasi di backend.
- Test: backend `go test -race`, Postgres asli lewat container untuk integration, property test, mutation testing `gremlins` (versi dipin); frontend Vitest dan Playwright (e2e). Detail di bagian 12.

Struktur repo:

```
backend/
  cmd/server/            # subcommand: api, worker
  cmd/traceability/      # PRD ID <-> test tag checker
  tools.mod              # tool versions pinned (go tool -modfile=tools.mod ...), main go.mod stays clean
  api/openapi.yaml       # kontrak, sumber kebenaran
  internal/{catalog,inventory,pricing,discount,shipping,checkout,payment,orders,notifications,scheduler,settings,auth}/
  db/migrations/         # goose, SQL
  db/queries/            # sqlc, SQL
frontend/                # Next.js + Tailwind; tipe TS digenerate dari openapi.yaml
```

## 2. Modul dan tanggung jawab (satu kalimat)

- catalog: menyimpan produk dan varian serta menyajikannya ke publik.
- inventory: mencatat green lot, roast batch, dan ledger stok roasted dalam gram.
- pricing: menghitung subtotal, diskon, dan nominal transfer dari input yang tervalidasi (fungsi murni).
- discount: memvalidasi dan menerapkan kode promo serta kuotanya.
- shipping: membungkus provider ongkir di balik antarmuka dan menyediakan cache serta fallback.
- checkout: membuat order secara atomik (stok, kuota harian, kuota diskon, kode unik).
- payment: membuat kode unik dan memproses approve, recover, dan refund manual.
- orders: memegang state machine order dan histori transisi.
- notifications: mengirim email dan alert admin, gagal tanpa membatalkan alur utama.
- scheduler: menjalankan expiry order secara idempoten.
- settings: menyimpan konfigurasi yang bisa diubah owner.
- admin: otentikasi akun admin (dibuat lewat CLI) dan layar pengelolaan; tidak berisi logika bisnis, hanya memanggil modul di atas.

Aturan dependensi: setiap modul adalah package di `backend/internal/`. `pricing` tidak boleh meng-import package database atau HTTP; aturan ini dijaga CI lewat test yang menjalankan `go list -deps ./internal/pricing` dan gagal bila ada package database atau HTTP, bukan sekadar kesepakatan. Handler (implementasi interface hasil oapi-codegen) dan admin hanya memanggil service modul, tidak menulis tabel langsung.

## 3. ERD (ringkas)

```mermaid
erDiagram
  PRODUCTS ||--o{ PRODUCT_VARIANTS : has
  PRODUCTS ||--o{ ROAST_BATCHES : produced_by
  GREEN_LOTS ||--o{ ROAST_BATCHES : consumed_by
  ROAST_BATCHES ||--o{ STOCK_LEDGER : records
  ORDERS ||--|{ ORDER_ITEMS : contains
  ORDER_ITEMS ||--o{ ORDER_ITEM_ALLOCATIONS : allocated
  ROAST_BATCHES ||--o{ ORDER_ITEM_ALLOCATIONS : supplies
  ORDERS ||--o{ ORDER_STATUS_LOGS : tracks
  ORDERS ||--o| SHIPMENTS : shipped_via
  VOUCHERS ||--o{ VOUCHER_USAGES : redeemed_as
  ORDERS ||--o| VOUCHER_USAGES : uses
  ORDERS ||--o{ STOCK_LEDGER : affects
```

Tabel inti (kolom penting saja; semua uang INTEGER rupiah, semua waktu `timestamptz`):

- products: id, slug UK, name, type (FILTER|ESPRESSO), series (DAILY|LIMITED), origin, process, roast_level, tasting_notes, brew_recipe, rest_days_hint, is_archived, is_active.
- product_variants: id, product_id, sku UK, weight_g, price_idr, is_active. UNIQUE(product_id, weight_g).
- green_lots: id, supplier, weight_g, price_per_kg_idr, received_at.
- roast_batches: id, green_lot_id, product_id, status (PLANNED|ROASTED|CANCELLED), green_g, expected_roasted_g, roasted_g NULL, shrink_pct_actual NULL, roast_date NULL, profile, planned_for.
  - CHECK(roasted_g <= green_g); CHECK(status='ROASTED' => roasted_g, roast_date NOT NULL).
- stock_ledger: id, batch_id, order_id NULL, kind (roast_in|reserve|release|sold|adjustment), available_delta_g, on_hand_delta_g, note, created_at. Append-only (tanpa UPDATE/DELETE, dijaga lewat trigger atau hak akses).
- orders: id, order_number UK, tracking_token UK (256-bit), status, customer_name, email, email_normalized, phone_e164, address, destination_area_id, postal_code, subtotal_idr, discount_idr, shipping_cost_idr, unique_code, transfer_amount_idr, total_weight_g, shipping_snapshot jsonb (asal, kurir, layanan, tarif), cap_date date, cap_released_at NULL, expires_at, paid_at, idempotency_key UK, courier_class (INSTANT|REGULAR), dest_lat NULL, dest_lng NULL, est_ship_date, payment_claimed_at NULL, claim_count, claim_sender_name NULL, claimed_transfer_at NULL, claim_extended_at NULL, claim_undone_at NULL, claim_alert_sent_at NULL, created_at.
- order_items: id, order_id, variant_id, name_snapshot, weight_g_snapshot, unit_price_idr, quantity, line_total_idr.
- order_item_allocations: order_item_id, batch_id, grams. Dasar untuk release dan sold yang tepat per batch.
- vouchers, voucher_usages: sesuai PRD bagian 6; voucher_usages menyimpan email_normalized dan phone_e164.
- shipments: order_id, provider (MANUAL|BITESHIP), courier, service, tracking_number, shipped_at.
- order_status_logs: order_id, from_status, to_status, actor (SYSTEM|BUYER|ADMIN), note, created_at.
- daily_order_counter: cap_date PK, count.
- shipping_rate_cache: key (asal|tujuan|berat), payload jsonb, expires_at.
- settings: key PK, value jsonb. audit_logs: actor, action, entity, before, after, created_at.

Constraint kunci:

1. `CREATE UNIQUE INDEX uq_active_transfer_amount ON orders (transfer_amount_idr) WHERE status IN ('AWAITING_PAYMENT','PAYMENT_REVIEW');` (PAY-02)
2. Stok tersedia tidak negatif: dijaga di service di bawah lock produk (bagian 6), diverifikasi oleh invariant test; CHECK per baris tidak cukup untuk jumlah.
3. `daily_order_counter.count >= 0`; kenaikan hanya lewat UPDATE bersyarat (bagian 6).
4. Lot: SUM(green_g batch aktif) <= green_lots.weight_g dijaga di service di bawah lock baris lot (INV-15).

## 4. Ledger stok

- Stok batch: on_hand = SUM(on_hand_delta_g), available = SUM(available_delta_g), reserved = on_hand - available (tidak boleh negatif).
- roast_in: batch ROASTED menambah (+roasted_g, +roasted_g).
- reserve: order dibuat mengurangi available (-g, 0).
- release: order expired mengembalikan available (+g, 0).
- sold: order PAID mengubah reservasi jadi terjual (0, -g).
- adjustment: koreksi admin, alasan wajib (+/-).
- Alokasi FIFO: batch ROASTED dengan available > 0 diurut roast_date naik. Satu item order dapat memakai beberapa batch; tiap pecahan dicatat di order_item_allocations.
- Ketersediaan (rest_days): hanya batch dengan roast_date + rest_days <= hari ini yang dihitung.
- Produk menampilkan roast date batch pertama yang tersedia; email order menampilkan roast date batch yang benar-benar dialokasikan.

## 5. State machine

Order:

| Dari | Ke | Aktor | Efek |
| --- | --- | --- | --- |
| (baru) | AWAITING_PAYMENT | buyer | reserve stok, ambil slot kuota harian, pakai voucher, buat kode unik |
| AWAITING_PAYMENT, PAYMENT_REVIEW | PAID | admin | sold per alokasi, paid_at |
| AWAITING_PAYMENT, PAYMENT_REVIEW | EXPIRED | sistem | release stok, kembalikan voucher dan slot kuota |
| AWAITING_PAYMENT | PAYMENT_REVIEW | buyer | klaim bayar; perpanjang expires_at sekali |
| PAYMENT_REVIEW | AWAITING_PAYMENT | buyer (undo, maks 1x, dalam 3 menit) atau admin (catatan wajib) | - |
| EXPIRED | PAID | admin (recover) | reserve ulang dan sold; gagal bila stok tidak cukup; pindahkan cap_date ke hari recover, ambil ulang voucher (override) |
| EXPIRED | REFUND_REQUIRED | admin | tidak mengubah stok |
| PAID | PROCESSING | admin | - |
| PROCESSING | SHIPPED | admin | simpan kurir dan resi |
| SHIPPED | COMPLETED | admin/sistem (N hari) | - |
| REFUND_REQUIRED | REFUNDED | admin | catatan refund |

Terminal: COMPLETED, REFUNDED. Tidak ada status CANCELLED dan tidak ada pembatalan oleh pembeli atau admin; stok, voucher, dan slot kuota hanya dilepas lewat expiry. REFUND_REQUIRED hanya dari EXPIRED. EXPIRED tanpa transfer masuk dibiarkan (jalur pemulihan: recover atau refund). Transisi di luar tabel ditolak oleh satu fungsi `transition(order, to, actor)`.

Batch: PLANNED -> ROASTED (input hasil) atau PLANNED -> CANCELLED. ROASTED tidak bisa dibatalkan; koreksi lewat adjustment.

## 6. Alur kritis (semuanya satu transaksi DB)

Implementasi: transaksi `pgx`; SAVEPOINT lewat transaksi bersarang (`tx.Begin`); query berupa SQL di `db/queries` (sqlc), termasuk `SELECT ... FOR UPDATE` dan `UPDATE ... WHERE status = ... RETURNING`. Worker memakai `pg_try_advisory_lock` agar tidak berjalan ganda.

Urutan lock global (semua alur wajib mengikuti, mencegah deadlock): daily_order_counter -> baris produk (urut id) -> baris lot -> baris order. Mis. `recover` mengambil counter dulu sebelum mengunci produk.

Idempotensi dengan compare-and-set: setiap transisi memakai `UPDATE orders SET status=... WHERE id=$1 AND status=$2 RETURNING *`. Bila 0 baris, tidak ada efek samping. Ini yang menjamin expiry dan approve aman dijalankan dua kali (ORD-03, E-06).

createOrder:
1. Cek Idempotency-Key; bila sudah ada, kembalikan order itu.
2. Validasi toko buka, input, tarif ongkir (panggil provider di luar transaksi, simpan hasil di snapshot). Tarif reguler boleh dari cache; tarif instan selalu live dan dibulatkan ke atas (instant_rounding). Semua biaya dikunci di sini.
3. Ambil slot kuota harian: `INSERT ... ON CONFLICT DO UPDATE SET count = count + 1 WHERE count < cap RETURNING`. 0 baris berarti kuota penuh.
4. Lock baris produk yang terlibat berurutan menurut id (hindari deadlock), hitung available per batch, alokasikan FIFO, tulis ledger reserve dan order_item_allocations. Kurang berarti rollback dengan pesan jelas.
5. Voucher: `UPDATE vouchers SET used_count = used_count + 1 WHERE id=$1 AND used_count < max_total_uses RETURNING`, cek batas per pembeli, tulis voucher_usages.
6. Hitung harga lewat modul pricing; ambil kode unik (bagian 7); INSERT order.
7. Commit. Email dan alert dikirim setelah commit (gagal tidak membatalkan order).

expireOrders (worker tiap 5 menit): untuk tiap order AWAITING_PAYMENT atau PAYMENT_REVIEW yang lewat expires_at, jalankan transisi EXPIRED dengan compare-and-set; bila berhasil: ledger release sesuai alokasi, kurangi used_count dan hapus voucher_usages, kurangi daily_order_counter bila cap_released_at masih NULL lalu set cap_released_at.

approve: transisi PAID; ledger sold per alokasi; tulis audit log.

claimPayment (tombol "Saya sudah bayar"): compare-and-set AWAITING_PAYMENT -> PAYMENT_REVIEW; catat payment_claimed_at, claim_count, nama pengirim dan waktu transfer opsional. Batas: maksimal 3 klaim, jeda 10 menit, rate limit per IP. Klaim pertama memperpanjang expires_at sebesar claim_extension_hours (default 6) sekali saja (claim_extended_at); klaim berikutnya tidak memperpanjang. Pada EXPIRED hanya membuat alert (status tetap).

undoClaim: compare-and-set PAYMENT_REVIEW -> AWAITING_PAYMENT dengan syarat now - payment_claimed_at <= claim_undo_seconds (default 180) dan claim_undone_at IS NULL; set claim_undone_at. expires_at tidak dikembalikan (perpanjangan tetap satu kali). Bila admin sudah approve atau mengembalikan order, compare-and-set gagal dan undo ditolak.

returnToPending (admin): PAYMENT_REVIEW -> AWAITING_PAYMENT dengan catatan wajib. Order tidak pernah macet di PAYMENT_REVIEW: jalurnya approve, dikembalikan admin, atau expiry.

claimAlert (worker tiap 1 menit): kirim alert admin (Telegram/email) untuk order PAYMENT_REVIEW dengan payment_claimed_at + claim_undo_seconds sudah lewat dan claim_alert_sent_at IS NULL, lalu set claim_alert_sent_at. Klaim yang di-undo tidak pernah memicu alert.

recover (EXPIRED -> PAID): lock produk, alokasi ulang FIFO, bila kurang gagal dan admin diarahkan ke REFUND_REQUIRED. Bila berhasil: set cap_date ke hari recover dan naikkan daily_order_counter hari itu tanpa batas (override), ambil ulang voucher_usages dan used_count tanpa batas (override), tulis audit log.

completeBatch: lock baris lot dan produk; validasi roasted_g <= green_g dan INV-15; set ROASTED; ledger roast_in; hitung shrink aktual. Perubahan batch dan ledger atomik.

## 7. Kode unik

1. base = subtotal - diskon + ongkir (semua komponen sudah final; tidak ada biaya tambahan setelah order dibuat).
2. Ulangi maksimal 20 kali: pilih kode acak 101..999, coba INSERT order dengan transfer_amount = base + kode di dalam SAVEPOINT. Pelanggaran `uq_active_transfer_amount` berarti rollback ke savepoint lalu pilih ulang.
3. Bila 20 percobaan gagal, perluas rentang (konfigurasi, default 1001..1999) dan ulangi; bila tetap gagal, order ditolak.
4. Constraint database yang menjamin keunikan; pemilihan acak hanya mengurangi percobaan ulang.
5. PAY-09: sebelum approve, admin melihat order lain (aktif atau expired dalam N hari terakhir) dengan nominal sama.
6. Dua order identik mendapat nominal berbeda karena kode unik acak ditambahkan terakhir dan dijaga unique index (PAY-16).

Nomor order: `{PREFIX}-{YYMMDD}-{4 karakter}` dari alfabet 32 karakter tanpa 0/O/1/I. INSERT dengan UNIQUE(order_number); bentrok diulang. Nomor ini bukan rahasia; akses ke data lewat tracking_token atau halaman Cek Pesanan (nomor order + email atau 4 digit terakhir HP, rate limit, pesan error seragam).

## 8. Kontrak API

Public (tanpa login):

- GET /api/products, GET /api/products/:slug (filter type, series, availability).
- GET /api/shipping/areas?q= ; POST /api/shipping/rates {destination_area_id, items[{variant_id, qty}]}.
- POST /api/vouchers/validate {code, items, email, phone}.
- POST /api/orders (header Idempotency-Key; body: items, customer, address, destination, shipping choice, voucher_code, captcha token). Respons: tracking_token, nominal, rekening, expires_at.
- GET /api/orders/track/:tracking_token ; POST /api/orders/lookup {order_number, email|phone_last4} ; POST /api/orders/track/:tracking_token/claim-payment {sender_name?, transferred_at?} ; POST /api/orders/track/:tracking_token/claim-payment/undo.

Admin (sesi, rate limit login):

- CRUD /api/admin/products, variants, vouchers, green-lots, settings.
- POST /api/admin/batches (plan), POST /api/admin/batches/:id/complete {roasted_g, roast_date}, POST /api/admin/batches/:id/cancel.
- POST /api/admin/stock/adjust {batch_id, grams, reason}.
- GET /api/admin/orders?status=&amount= ; POST /api/admin/orders/:id/approve|return-to-pending|recover|process|refund-required|refunded ; PATCH /api/admin/orders/:id/shipment ; PATCH /api/admin/orders/:id/address (hanya teks, sebelum SHIPPED).

Kontrak ditulis di `backend/api/openapi.yaml` (spec-first) dan menjadi sumber kebenaran. Server Go dan tipe TypeScript frontend digenerate dari file ini; CI gagal bila hasil generate tidak sama dengan yang di-commit. Perubahan spec adalah perubahan kontrak dan harus disetujui owner. Input divalidasi terhadap spec dan ditambah validasi domain di service. Server mengabaikan harga, ongkir, diskon dari client.

## 9. Shipping adapter

```go
type Provider interface {
    SearchAreas(ctx context.Context, query string) ([]Area, error)
    GetRates(ctx context.Context, in RateInput) ([]Rate, error)
}
// RateInput: OriginAreaID, DestAreaID string; WeightG int; Dims *Dims; DestCoord *Coord (wajib untuk kelas instan)
// Rate.Class: ClassInstant | ClassRegular
```

- Implementasi: BiteshipProvider; FlatRateProvider (fallback).
- Cache hasil rates reguler per (asal, tujuan, berat), TTL dari setting; tarif instan tidak di-cache. Timeout default 5 detik; saat gagal pakai fallback (SHP-06).
- Peta checkout: Leaflet dengan pin yang bisa digeser; sumber tile dan aturan pemakaian dicek sebelum produksi. Pencarian alamat memberi titik awal.
- Kurir awal di Biteship Starter (maks 3 aktif): 2 reguler (JNE dan SiCepat atau J&T) dan 1 instan (Gojek atau Grab); ketersediaan instan lewat API di Starter dan di kota owner diverifikasi saat daftar.
- Order menyimpan shipping_snapshot; perubahan setting tidak mengubahnya (SHP-07).
- API key hanya di environment server.
- Kuota Starter Biteship (100 pengiriman/bulan, 3 kurir aktif) dicek ulang di halaman harga saat daftar.

## 10. Settings (key utama)

bank_accounts, origin (area_id, alamat), packaging_tare_g, box_dims, payment_ttl_hours (24), daily_order_cap (20), shrink_default_pct (FILTER 15, ESPRESSO 15), rest_days (0), store_open, announcement, announcement_en, flat_rate_fallback, shipping_promise (per kelas: INSTANT jendela jam dan hari kirim, REGULAR cut-off dan hari kirim), instant_rounding (1000), claim_extension_hours (6), claim_undo_seconds (180), order_prefix, whatsapp_number, pirt_number, completed_after_days, rate_cache_ttl_h, unique_code_range.

## 11. Keamanan

- HTTPS wajib. Cookie sesi admin httpOnly, secure, sameSite. Rate limit login admin dan POST /api/orders (per IP) plus Turnstile.
- Tracking token 256-bit, tidak berurutan; alamat dan HP dimasking di halaman publik.
- Upload gambar produk dibatasi tipe dan ukuran. Log tanpa data pribadi. Secret hanya di environment, tidak di repo.
- Admin: akun dibuat lewat CLI (`admin-create`, password acak dicetak sekali), password di-hash (argon2id; library dipilih dan diverifikasi di M0), sesi di Postgres, 2FA dipertimbangkan setelah MVP. Cookie same-site; endpoint yang mengubah data tetap dilindungi token CSRF.

## 12. Strategi test

Konvensi: nama test memuat ID requirement, mis. `t.Run("[PAY-02] ...")` di Go dan `it('[PAY-02] ...')` di frontend. `backend/cmd/traceability` membaca ID [MVP] di PRD dan gagal bila ada yang tidak punya test.

| Area | Unit | Integration (Postgres asli) | Property | Mutation | E2E |
| --- | --- | --- | --- | --- | --- |
| pricing, discount | ya | - | ya (total = subtotal - diskon + ongkir + kode, integer, tidak negatif) | wajib | - |
| inventory ledger | ya | ya | ya (reserved >= 0, available <= on_hand) | wajib | - |
| unique code | ya | ya (balapan) | - | wajib | - |
| checkout (stok, kuota, voucher) | - | ya (request paralel: E-01) | - | wajib | ya |
| order state machine | ya (tabel transisi) | ya (idempotensi expiry: E-06) | - | wajib | - |
| shipping adapter | ya (fake dari contoh response resmi) | ya (cache, timeout, fallback) | - | - | - |
| notifications | ya (fake) | ya (gagal tidak membatalkan) | - | - | - |
| shipping promise (est_ship_date) | ya (jam palsu: di dalam dan di luar jendela, hari libur) | - | ya (hasil selalu hari kirim valid) | wajib | - |
| klaim bayar, nomor order, Cek Pesanan | ya | ya (batas klaim, perpanjangan sekali, undo satu kali dalam 3 menit dengan jam palsu, error seragam) | - | - | ya |
| admin, tracking, keamanan | - | ya (IDOR, rate limit) | - | - | ya |

Alur e2e (Playwright): (1) beli sampai lunas lalu kirim; (2) order expired; (3) transfer telat lalu recover; (4) kuota harian penuh; (5) satu lot dipecah jadi espresso dan filter lalu dijual.

Anti test hijau palsu (berlaku untuk semua milestone):

- Test ditulis dulu dan dibuktikan merah sebelum implementasi; bukti dicatat di pesan commit.
- Agent implementasi tidak boleh mengedit file test: `**/*_test.go`, `backend/**/testdata/**`, `frontend/**/*.test.ts(x)`, dan `frontend/e2e/**` (di Go, test berada di samping kode, bukan di folder `tests/`). Kunci diaktifkan di fase implementasi lewat `.claude/settings.json`.
- Mutation testing `gremlins` (versi dipin; masih 0.x sehingga flag bisa berubah) hanya pada paket uang dan stok, dengan `--threshold-efficacy` per run (exit code 10 bila di bawah). Hasil spike (gremlins v0.9.2): alat mendeteksi test lemah (efficacy 60% pada test yang hanya mengecek diskon 0), tetapi `--diff` tidak ada di CLI versi ini, dan mutan ekuivalen (mis. `>` menjadi `>=` pada batas yang hasilnya sama) tetap LIVED sehingga 100% tidak realistis. Karena gremlins hanya memutasi kode yang tercakup test, paket yang sama juga punya gate coverage minimum. Target awal 80%, mutan ekuivalen yang diterima dicatat manual di PR.
- Lint melarang `t.Skip` tanpa alasan tertaut, `.skip`/`.only` di frontend, dan test tanpa assertion. `go vet`, `gofmt`, dan `go test -race` wajib hijau. CI memeriksa diff yang menghapus atau melemahkan assertion.
- Integration test tanpa mock database. Pihak ketiga hanya lewat fake berbasis contoh response resmi.
- Reviewer terpisah (read-only) memakai lensa: assertion melemah, test bisa lolos karena alasan lain, state sebagai kontrak, kebocoran data pribadi.

## 13. Milestone

- M0 Fondasi: monorepo, CI untuk backend dan frontend, Docker Compose, `openapi.yaml` awal + generate (Go dan TS), infrastruktur test, `cmd/traceability`, dan spike tooling: verifikasi gremlins (baseline pada paket contoh), library property test, container Postgres untuk test, argon2, dan sesi.
- M1 Katalog dan admin: skema DB, settings, login admin, CRUD produk dan varian, katalog publik (CAT, ADM dasar).
- M2 Inventori: lot, plan, batch, ledger, FIFO (INV).
- M3 Shipping dan diskon: adapter, cache, fallback, kurir instan (pin peta, tarif live, jendela jam); modul pricing dan voucher (SHP, DSC).
- M4 Checkout dan order: createOrder, kode unik, nomor order, kuota harian, expiry, tracking publik dan Cek Pesanan (CHK, CAP, PAY, ORD).
- M5 Verifikasi dan hardening: klaim bayar, approve, recover, resi, email, alert, keamanan, e2e penuh (PAY, NTF, NFR).
- M6 Go-live: deploy VPS, HTTPS, backup dan uji restore, monitoring, halaman kebijakan.

Tiap milestone diakhiri review owner. Test uang dan stok (M2, M3, M4) direview owner sebelum implementasinya dimulai.

## 14. Keputusan terbuka

- T1 (SELESAI) Backend Go, frontend Next.js + Tailwind CSS; Postgres, Resend, Telegram, Turnstile. Pilihan tooling Go di bagian 15.
- T2 (SELESAI) Recover memindahkan kuota ke hari recover (override batas) dan mengambil ulang voucher.
- T3 (SELESAI) Tidak ada pembatalan; REFUND_REQUIRED hanya dari EXPIRED.
- T6 (SELESAI) Jendela instan dihitung dari paid_at; klaim mengubah status ke PAYMENT_REVIEW dan memperpanjang expiry sekali 6 jam, undo satu kali dalam 3 menit; selisih tarif instan ditanggung pembeli lewat tarif terkunci.
- T4 (default) Mutation score target 80% untuk paket uang dan stok, disesuaikan setelah baseline gremlins di M0.
- T5 (default) 2 kurir reguler + 1 instan; pilihan akhir diputuskan saat daftar akun Biteship setelah cek ketersediaan di kota owner.
- O2 dari BRD (upload bukti transfer di P2) ditunda ke P2 sesuai owner.

## 15. Pilihan tooling Go dan alasannya

Hasil riset (sumber banyak berupa blog perbandingan, sebagian ditulis vendor; harga/versi dicek ulang saat M0):

- Router: stdlib `net/http` ServeMux (method dan path parameter sejak Go 1.22), tanpa framework dengan tipe context sendiri. Alasan: tidak ada drift versi framework untuk agent, dependensi nol. Cadangan: chi (100% kompatibel stdlib) bila middleware per grup menjadi rumit. Gin, Echo, Fiber tidak dipakai.
- Kontrak: `oapi-codegen` spec-first dengan strict server. Alasan: spec bisa direview sebagai artefak kontrak, drift menjadi error kompilasi, dan tipe frontend digenerate dari spec yang sama. Alternatif ditolak: Huma (code-first, framework tersendiri).
- Akses data: `pgx` v5 + `sqlc`. Alasan: logika kritis berupa SQL (partial unique index, `FOR UPDATE`, compare-and-set, upsert kuota) dan reviewer dapat membacanya langsung; kesalahan kolom ketahuan saat generate. GORM ditolak (error tipe saat runtime, SQL tersembunyi, jebakan zero-value pada update); Ent terlalu berat; Bun tidak seketat sqlc. Kekurangan sqlc: filter dinamis kurang nyaman, ditangani dengan parameter nullable atau query terpisah.
- Migrasi: `goose` (satu file Up/Down, transaksi per migrasi, `NO TRANSACTION` untuk index concurrent, bisa dibaca sqlc). golang-migrate ditolak karena status "dirty" saat gagal; Atlas ditunda (batasan edisi dan lisensi).
- Mutation testing: `gremlins` (paling aktif dirawat; threshold dan laporan JSON; `--diff` tidak ada di v0.9.2). Batasan: 0.x, cocok untuk modul kecil, kode tanpa test tidak dimutasi. Hasil spike M0 menentukan apakah dipakai atau diganti daftar mutasi manual pada paket uang/stok.
- Hasil spike M0 (dijalankan di proyek sementara, lolos dengan `-race`): `testcontainers-go` (modul postgres) menjalankan Postgres 16 asli; `pgx` v5 menegakkan partial unique index `WHERE status IN ('AWAITING_PAYMENT','PAYMENT_REVIEW')` (nominal sama ditolak dengan kode 23505, sedangkan baris PAID dengan nominal sama diterima); `pgregory.net/rapid` untuk property test; `golang.org/x/crypto/argon2` untuk hash password. Sesi admin dibuat sendiri di Postgres (token acak, hash disimpan), tanpa library sesi.
- Belum diverifikasi: linter idiom modern (staticcheck proyek sudah berjalan, tetapi belum ada aturan khusus idiom baru).
- Agent cenderung menulis gaya Go lama; aturan Go di `CLAUDE.md` mengikat versi di `go.mod` dan mewajibkan linter idiom modern.
