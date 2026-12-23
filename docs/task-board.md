# Papan tugas: checkout sampai barang diterima

Tujuan: pembeli guest bisa checkout, bayar (transfer manual), admin approve, kirim, dan pembeli melihat barang diterima; semua pihak ketiga lewat fake (`PROVIDER_MODE=fake`). Sumber kebenaran: `docs/prd.md`, `docs/trd.md`, `docs/implementation-plan.md` (ID task BE-xx/FE-xx di bawah merujuk ke sana). Status: [ ] belum, [~] jalan, [x] selesai dan terverifikasi.

## Aturan kerja agent
- Test dulu, buktikan merah, baru implementasi. Jangan ubah/hapus/lemahkan test yang ada. Tag ID requirement di nama test.
- Jangan commit/push. Jangan baca `.env`. Pihak ketiga hanya fake. Diff kecil, komentar minimal (Inggris).
- Uang `int64` rupiah, waktu bisnis Asia/Jakarta, `context.Context` pertama, error dibungkus konteks.
- Wajib hijau sebelum lapor: `gofmt`, `go vet`, `go test -race` paket sendiri; frontend: lint, typecheck, vitest, Playwright spec sendiri.
- Paket uang/stok: integration test Postgres asli, tes concurrency, mutation test manual (ubah satu baris penjaga, pastikan test merah, pulihkan).
- Frontend: baca `frontend/node_modules/next/dist/docs/` sebelum menulis kode Next, ikuti `docs/ux.md` (aturan visual), WCAG AA, target sentuh 44px, progressive enhancement. Uji UI sungguhan: Playwright alur nyata + screenshot desktop/mobile yang dilihat sendiri (vision) untuk cek tampilan, bukan hanya assertion.
- Keputusan yang butuh owner: jangan diputuskan sendiri; tulis di laporan sebagai `DECISION NEEDED: <opsi, dampak>`; orchestrator menjalankan debat 3 perspektif.

## Gelombang dan prioritas
P0 = jalur kritis checkout -> kirim. P1 = perlu sebelum rilis. P2 = sesudahnya.

### Wave 0 (paralel, berkas tidak beririsan)
- [x] W0-A CONTRACT (P0): SPEC-2..5 di `openapi.yaml` (inventori, vouchers admin, shipping, order publik, order admin, settings, dashboard), generate Go + TS, `stubs` dipecah per modul.
- [x] W0-B BE-30 `internal/pricing` (P0): fungsi murni + property test + aturan dependensi.
- [x] W0-C BE-32 `internal/shipping` (P0): interface Provider, FakeProvider, FlatRate fallback, cache + timeout, kelas INSTANT/REGULAR, est_ship_date (SHP-11/16), pembulatan instan (SHP-14).
- [x] W0-D BE-52 `internal/notify` (P1): Mailer/Alerter + fake + outbox, template email NTF-01..04 (id/en).

### Wave 1 (setelah W0-A; worktree terpisah, migrasi per rentang)
- [x] W1-A BE-20/21/22 inventori + FIFO ledger (P0), migrasi 00100-00199. Digabung ke tree utama.
- [x] W1-B BE-31 diskon/voucher + admin voucher (P0), migrasi 00200-00299. Digabung. HTTP voucher masih stub.
- [x] W1-C BE-11 settings + /api/store + shipping HTTP + halaman admin Pengaturan (P0). Digabung.
- [x] W1-D FE-20 admin inventori UI (P0). Selesai; biaya per batch ditunda (CR-06).
- [x] W1-D2 adapter Postgres (outbox, rate cache), captcha fake, rate limit order, /dev/outbox, migrasi 00500-00599. Digabung.
- [x] W1-E keranjang frontend (tree utama, frontend/ saja).
- [x] GATE W1 (2026-12-22): gofmt, vet, go test -race semua paket hijau (Postgres lokal via TESTPG_DSN); frontend lint, typecheck, vitest 155, gen:api:check hijau; Playwright penuh 133 hijau di DB sementara, API tanpa DEMO_STOCK.

### Wave 2
- [x] W2-A BE-40..44 order, state machine, kode unik, createOrder, expiry worker (P0).
- [x] W2-B BE-45/50/51 tracking, cek pesanan, klaim bayar, operasi admin order (P0).
- [x] W2-C BE-53 hardening, HTTP admin voucher dan dashboard selesai.
- [x] W2-D FE-30 checkout dan FE-31 halaman order/tracking + cek pesanan selesai.

### Wave 3
- [x] W3-A FE-40 admin order, admin voucher UI, dashboard asli selesai (P0). Catatan regresi: lihat CR-14.
- [x] W3-B FE-41 halaman statis + banner + janji kirim (P1). Teks kebijakan masih DRAFT.
- [x] W3-C E2E-01..05 (P0): `frontend/e2e/flow-0{1..5}-*.spec.ts`; full Playwright 341 lolos. CI belum pernah dijalankan (belum push).
- [x] W3-D Audit UI/UX nyata (3 perspektif), perbaiki temuan (P0). Temuan terberat: "50.000" di field admin tersimpan 50 (voucher, harga produk, lot); diperbaiki 37140b8. Sisanya e491d59 (admin) dan c7dab7e (storefront). KEPUTUSAN OWNER 2026-12-23: field angka menolak karakter non-angka saat diketik (berat lot kg: koma untuk desimal); banner pengumuman dapat kolom Inggris; halaman order menampilkan kecamatan/kota (dua terakhir: ubah openapi disetujui). MENUNGGU OWNER: pangkas/ekstrak kode dari dua review (backend ~550 baris, frontend ~700).
- [x] W3-F Lengkapi sisa fitur: input angka/atribut (a5e7232), banner dua bahasa dan kecamatan/kota (sudah commit), satuan gram, layar stok, teks screen reader.
- Mutation 2026-12-23 (semua >= 80%): pricing 94, payment 97, orders 96, shipping 95, inventory 85, checkout 89, orderflow 92, discount 99 (39 timeout: 1 sampel terbukti test panic lalu pool.Close() menggantung).
- [x] W3-G Review dari sisi pengguna, 4 penilai: `docs/ux-review-2026-12-23.md` (bernomor, menunggu pilihan owner; belum ada kode yang diubah dari temuannya).
- [x] W3-E gate penuh + mutation uang/stok + review akhir (P0). Sisa merah: `make traceability` untuk NFR-01/02 dan NTF-06 (butuh server).

## State (2026-12-23 siang, dihentikan atas permintaan owner)
- Commit lokal terakhir: `284d782` (FAQ satu terbuka), `beb4178` (roast level dan "roasted N days ago" dihapus, migrasi 00600), `984195a` (checkout CHK-10..13 + pin dihapus saat area ganti). Belum di-push; CI belum pernah jalan.
- Tree bersih kecuali `mutants.sh`, `mutate.sh` (lama, jangan di-commit).
- Gate terakhir: Playwright penuh 394, lalu checkout + numeric 62 setelah fix pin; vitest 434; `make lint` OK; backend `-race` semua paket di perubahan roast level, `httpserver` + `settings` di perubahan checkout.
- Demo lokal mati dan DB demo sudah dihapus. Nyalakan lagi: skill `small-roastery-frontend-verification`, `scripts/demo-stack.sh` (web 127.0.0.1:3100, API 18080).
- Alat: `scripts/dev/gotest.sh <repo-root> [pkg...]`, `scripts/dev/e2e.sh [spec...]` (satu run sekaligus). Jangan bikin container testcontainers.
- Disk laptop hampir penuh: e2e butuh sekitar 1,3 GB bebas; `go clean -cache` di `backend/` sesudahnya. Cache lain hanya dihapus kalau owner setuju.
- Migrasi: inventori 00100-199, diskon 00200-299, order 00300-399 (sampai 00305), adapter 00500-599, 00600 (hapus roast level).

## CARA LANJUT
1. SELESAI (e279c85): tanggal sangrai hanya untuk backoffice (PRD v0.12). Gate: backend `-race` semua paket, `make lint`, gen-check, vitest 431, Playwright penuh 393. Sisa kecil: `catalog.Stock.RoastDate` tidak lagi dibaca produksi (dipertahankan karena test inventori memakainya).
2. SELESAI: email bergaya toko (`notify/email.html`) dan pin peta kurir instan (SHP-10, Leaflet + OSM). Dicek: `map-pin` 8/8, `checkout` + `admin-orders` lolos, peta dilihat di 390px, notify `-race`, `go vet`, tsc, vitest 437.
   - BELUM, kerjakan pertama: Playwright PENUH, `go test -race` semua paket, dan `make lint` untuk dua commit ini (dihentikan owner 2026-12-23, pindah task).
   - Email belum dicoba di Gmail/Outlook asli. App belum punya adapter SMTP (LIVE-02); lihat hasil di Mailpit (`docker start mailpit`, UI 127.0.0.1:8025) pakai pengirim sementara di test.
   - Saran peta: terbuka se-Jakarta (zoom 11) sehingga ketukan bisa meleset ratusan meter; zoom otomatis ke 16 setelah pin pertama.
   - Keputusan owner: sumber tile (OSM publik vs berbayar), link admin (OSM vs Google Maps), pusat peta awal Jakarta.
3. Demo untuk owner: `scripts/demo-stack.sh` di skill `small-roastery-frontend-verification` (sekarang mati).
4. Sisa `docs/ux-review-2026-12-23.md` menunggu pilihan owner (saran: semua A). Dari daftar itu yang sudah: B3, dan bagian "pilih termurah" di B6.
5. Menunggu owner: pangkas/ekstrak kode (sekitar 550 baris backend, 700 frontend); helper test `internal/testutil/pg.go` menggantung saat test gagal dengan transaksi terbuka.
6. Sebelum rilis: HTTPS, backup, SPF/DKIM, isi halaman kebijakan, nama brand dan domain, foto produk, kredensial asli Biteship/email/Turnstile (LIVE-01..03).
7. Blog (BLG-01..08) setelah rilis. Payment gateway tidak dulu (BRD B1: tanpa fee).
- CR-14 [FE regresi] Dashboard baru menghapus kartu "What needs doing" (peringatan produk tanpa foto + "Daily workflow") dan dua test lamanya (`admin-shell.spec` dan `a11y.spec` Soon badges). ADM-03 dan docs/ux.md:18 terpenuhi oleh dashboard baru, tapi penghapusan test itu tidak disetujui owner: putuskan pulihkan peringatan "produk tanpa foto" (butuh data produk di dashboard) atau terima penghapusannya.

## Alur wave (disepakati owner)
Agent utama jadi orkestrator. Tiap wave menjalankan agent per peran (BE, FE, product, design, tech-lead, QA; tidak semua tiap wave). Agent peran lapor ke orkestrator. Gerbang: orkestrator memverifikasi ulang sendiri (build, vet, test penuh, diff); lanjut ke wave berikut hanya jika hijau. Ada isu atau ambigu: debat 3 sudut pandang (penjaga integritas test, maintainer pragmatis, reviewer keamanan/keandalan), orkestrator memutuskan dan mencatat di bawah. QA terpisah dari penulis kode (fungsional, E2E, visual/UI terhadap checklist designer, a11y/performa).

## Change requests / backlog (triase: sekarang | wave berikut | backlog | tolak)
- CR-01 [dari owner] Barang rusak tidak boleh dijual: write-off stok green dan roasted dengan alasan + jejak audit. Cek dulu: `POST /api/admin/stock/adjust` (grams negatif + reason) mungkin sudah menutup roasted; green belum dicek.
- CR-02 [dari owner] Restock green yang sama dengan harga naik: lot terpisah dengan `price_per_kg_idr` sendiri tampaknya sudah dimodelkan; verifikasi di triase (HPP per batch lewat FIFO).
- CR-03 [dari owner] Riset kasus roastery di Reddit, saring, putuskan mana yang perlu masuk. Jalankan setelah wave yang berjalan.
- CR-04 [tech-lead W1] `ListProducts` dan `AdminSearchProducts` memakai `SELECT *` sehingga tiap baris list membawa description (<=5.000 char) dan resep seduh; `ListProducts` tanpa LIMIT. Buat query list ramping + DTO sesuai kebutuhan FE, paging di DB.
- CR-05 [QA W1] Isi halaman produk seluruhnya dibungkus satu `<Suspense>` (`app/[lang]/product/[slug]/page.tsx`); tanpa JavaScript hanya "..." yang tampil (HTML mentah tetap memuat konten). Bukan requirement PRD; nilai ulang untuk first paint/SEO.

## Log keputusan
- Shipping (usulan agent W0-C, belum final): batas jam inklusif; bayar sebelum jendela tetap dikirim hari itu; instan di luar jendela hanya menggeser tanggal (opsi disembunyikan atau tidak: BELUM diputuskan); IsLate mulai 00:00 hari kirim+1; hari libur hanya ClosedDates manual; provider sukses tapi kosong dianggap gagal -> fallback flat.
- Kontrak (W0-A): POST /api/orders 201 baru/200 replay; 403 captcha_failed; 409 store_closed|daily_cap_full|out_of_stock|idempotency_conflict; 422 voucher_invalid|shipping_unavailable; 429 rate_limited; 503 unique_code_exhausted. Voucher tak valid = 200 valid:false.
(diisi saat ada keputusan: tanggal, opsi, perspektif, dampak, keputusan)
- 2026-12-22 Merge W1: test lama boleh disesuaikan hanya untuk (a) jumlah tabel di `TestMigrationsCycle` jadi 13 (dihitung dari `CREATE TABLE` di bagian Up migrasi, 6+3+2+2+0, setelah test terbukti merah dengan angka lama) dan (b) wiring `Inventory`/`Settings` di `newEnv` agar handler asli diuji. Tanpa fallback nil di kode produksi. Debat 3 agent: semua memilih opsi A.
- 2026-12-22 Test baru agent yang belum pernah hijau dikoreksi bila salah, dengan syarat sama atau lebih ketat: `MAX_ITEMS` 21 -> 20 sesuai kontrak (bug produksi, test unit lolos karena memakai konstanta; ditambah test yang mengunci angka 20); `<output>` stepper -> `<span aria-live>`; ikon cari mobile disembunyikan di bawah 360px agar header 320px muat; locator "Bank" dibuat exact; fixture rekening tidak bertumpuk dengan nomor WA; cart spec memberi foto unik per produk dan menyiapkan stok lewat API inventori.
- 2026-12-22 W2-A1 (BE-40/41/42) lolos gerbang: gofmt, vet, `-race` semua paket hijau; 19 tabel = 6+3+2+6+2 dihitung dari CREATE TABLE. Keputusan atas DECISION NEEDED agent: (1) FK `voucher_usages.order_id` dan (2) FK `stock_ledger.order_id`/`order_item_allocations` DITUNDA ke BE-43 (opsi B): test discount/inventory yang sudah hijau memakai order_id acak, mengubahnya sekarang melemahkan bukti; BE-43 wajib menambah FK lewat migrasi 00301+ dan menyesuaikan test dengan order nyata, diumumkan di laporan. (3) Catatan wajib: admin PAYMENT_REVIEW->AWAITING_PAYMENT (PAY-18) dan REFUND_REQUIRED->REFUNDED (PAY-11); undo pembeli tanpa catatan. (4) Batas undo 3 menit/1x (PAY-17) ada di layanan klaim W2-B, bukan Transition. Mutan P8 (cek ctx.Err) ekuivalen, diterima.
- 2026-12-22 UX W2: checklist QA visual ada di `docs/ux.md` (4 halaman, 30 ASUMSI A1-A30). Diterima sebagai draf kerja; ASUMSI ditriase sebelum FE checkout (W2-D). Satu route `/{lang}/order/{token}` untuk bayar+tracking (A1).
- 2026-12-22 Test "tanpa JavaScript" diubah dari browser JS-mati ke pemeriksaan HTML server (status 200, text/html, regex terikat struktur `<noscript><p>`, link keranjang, tombol, locale id, slug tak ada), karena seluruh halaman produk memang butuh JS untuk tampil (CR-05). Debat 3 agent: semua memilih B; merah terbukti dengan merusak `<noscript>`.
- 2026-12-22 W2-A2 (BE-43 createOrder) + W1-D (FE-20 admin inventori) lolos gerbang. Keputusan: (1) diskon voucher SHIPPING tetap di-clamp ke subtotal (sesuai PRD + CHECK DB); `/vouchers/validate` WAJIB memakai fungsi hitung yang sama supaya preview = order (DSC-07), dikerjakan di W2-C. (2) `note` pembeli disimpan: kolom `orders.note` (maks 500) + tampil di admin order (BE-51). (3) `PUBLIC_BASE_URL` diterima, dicatat di README/.env.example tanpa nilai rahasia. (4) FE memakai kode error dan i18n sendiri, bukan pesan server. (5) dest_lat/lng float32 diterima (presisi ~1 cm). (6) FK order `DEFERRABLE INITIALLY DEFERRED` diterima; BE-44 `expireOrders` wajib kunci `daily_order_counter` lebih dulu (anti deadlock). (7) Kolom biaya per batch di UI FE-20 dihitung di klien (melanggar aturan logika di backend): dihapus dari UI sekarang; INV-14 (P2) masuk backlog CR-06 menunggu perubahan kontrak oleh owner. (8) Asumsi checklist UX A1-A30 dipakai sebagaimana ditulis agent design, kecuali bila bentrok dengan PRD (agent FE wajib melapor).
- CR-06 [FE-20] biaya per batch (FIFO) di laporan inventori: butuh `cost_idr`/`cost_per_kg_roasted_idr` di kontrak (butuh persetujuan owner) lalu tampil di UI.
- CR-07 [FE-20] dashboard masih bertuliskan "coming soon" untuk langkah catat lot green; ukuran halaman 10/20/50/100 (ADM-09) di daftar lot/batch belum ada; edit/hapus lot belum ada UI.
- 2026-12-22 W2-B (BE-44/45/50/51) + FE-30 lolos gerbang (backend -race semua paket; frontend vitest 216, e2e 184). Keputusan: audit action `order.shipment_edit` untuk koreksi resi diterima; rate limit voucher 60/jam/IP diterima; `playwright workers: 1` diterima (spec berbagi satu baris settings); captcha site key tetap `dev-ok` di FE sampai LIVE-03, CR-08: API perlu mengekspos mode captcha; CR-09: endpoint kutipan total sebelum order (total checkout kini hitungan tampilan); CR-10: peta pin sungguhan butuh library+tile (owner), sekarang tombol "Pakai lokasi saya"; teks janji kirim /api/store hanya Inggris, FE menyusun dari field terstruktur. Test voucher-stub di checkout.spec diganti ke perilaku API asli (unknown code -> not_found). 
- 2026-12-22 `make traceability` exit 1: 16 requirement MVP belum bertag (BLG-01..08, CAT-03, NFR-01/02/04/06/08, NTF-06, SHP-12). Wajib dituntaskan sebelum W3-E (implementasi + tag, atau putuskan di luar MVP dengan alasan).
- Catatan: e2e.sh memakai port tetap 18080/3100, jadi satu agent e2e pada satu waktu.
- 2026-12-22 W2-C/FE-31 lolos gerbang (backend 24 paket -race; vitest 247; e2e 224). Keputusan: PAY-13 menang atas A7 (tombol "sudah terlanjur transfer" tampil di EXPIRED bila `can_claim`); halaman order tak dikenal 200 + noindex diterima; state EXPIRED/REFUND diuji dengan response yang ditulis ulang (tak ada hook waktu); TRUST_PROXY + XFF per spec di harness e2e (dikerjakan W3-A).
- MENUNGGU OWNER (perubahan kontrak, tidak dikerjakan tanpa persetujuan; ditanya 2026-12-22, belum dijawab): (a) BLG-01..08 blog MVP, dasar docs/proposal-markdown-blog.md; (b) satu batch openapi: CR-06 biaya per batch, `claim.extended`, CR-11 setup checklist dashboard. Sisa traceability setelah itu: NFR-01/02/NTF-06 (ops/LIVE, bukan kode), NFR-06/08 (FE-41 + email NFR-08 sedang dikerjakan), BLG-01..08.
- 2026-12-22 FE-40 (admin order UI) lolos gerbang: vitest 304, e2e 250. Keputusan: (1) harness e2e memakai API dual-stack (`API_ADDR=:18080`) agar spec admin memakai bucket rate-limit IP lain dari spec checkout; `TRUST_PROXY=true` DIBATALKAN karena merusak test 429 di order.spec. Batas order 10/jam/IP tetap hard-coded; konfigurasi lewat env = perubahan backend, backlog CR-12. (2) `edit_shipment`/`edit_address` belum ada di `allowed_actions`; UI memakai `canEditShipment`/`canEditAddress` berdasarkan status dan API tetap memutuskan lewat 409. Tambah ke `allowed_actions` = perubahan kontrak, ikut batch openapi yang menunggu owner. (3) Pesan error validasi API selain kode yang diterjemahkan tampil apa adanya (Inggris): CR-13.
- Pola agent: 4 percobaan agent mati karena respons model macet ~900 detik dan satu karena `grep -r` yang menggantung. Aturan untuk prompt agent: jangan grep rekursif, pakai search_files, beri timeout tiap perintah terminal, e2e penuh dijalankan background.
