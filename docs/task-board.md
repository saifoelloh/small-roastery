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
- [ ] W3-G Review mendetail dari sisi pengguna (pembeli di HP, owner; nyaman, mudah, betah, a11y, tampilan). Setelah W3-F. Laporan dulu, tanpa mengubah kode sampai owner memilih.
- [ ] W3-E `make ci` penuh + mutation run paket uang/stok + review akhir (P0).

## State (disimpan 2026-12-22, untuk melanjutkan di sesi lain)
- Semua kerja W0-W3-A sudah di-commit di branch master (lihat `git log`). Gerbang terakhir hijau: backend `-race` semua paket, vitest 314, e2e 279. Tes uang/stok jalan di Postgres lokal lewat `TESTPG_DSN` (override di `internal/testutil/pg.go`); jangan bikin container testcontainers.
- Alat bantu ada di `scripts/dev/` (disalin dari scratch Hermes yang bisa terhapus): `gotest.sh <repo-root> [pkg...]` (go test -race ke Postgres lokal, kredensial diambil dari `docker inspect` ke variabel shell, tidak dicetak) dan `e2e.sh [spec...]` (DB sementara, API :18080, build produksi :3100, bersih-bersih otomatis; hanya SATU proses e2e pada satu waktu). Path scratch di dalam skrip perlu disesuaikan bila dipindah mesin.
- Rentang migrasi: inventori 00100-199, diskon 00200-299, order 00300-399 (sampai 00304), adapter 00500-599.
- E2E: build produksi seperti CI; spec yang butuh stok menyiapkannya lewat API inventori (tanpa DEMO_STOCK). Anggaran rate limit: 10 POST /api/orders per IP per jam, 20 lookup per jam; spec admin memakai bucket IP lain (API dual-stack, `API_ADDR=:18080`).
- Aturan untuk agent: jangan `grep -r` di folder besar, pakai search_files; beri timeout tiap perintah; e2e penuh dijalankan background; tidak boleh menghapus atau melemahkan test.

### Sesi obrolan 2026-12-22 (belum ada kode yang diubah)
- DIPUTUSKAN owner: blog lewat admin, dikerjakan SETELAH rilis. Nanti AI diberi satu key khusus hanya untuk menulis artikel, tanpa akses lain (usulan: hanya membuat DRAFT sesuai BLG-02, belum dikonfirmasi). `prd.md` belum diubah: BLG-01..08 masih bertanda MVP (bikin `make traceability` merah).
- Editor: usul pasang TableKit (`@tiptap/extension-table` 3.35.3) untuk tabel CAT-12, plus test bolak-balik Markdown. Tiptap Diagrams diusulkan dilewat (alpha, registry privat). Belum dikonfirmasi.
- Belum dites: tabel hilang saat deskripsi disimpan ulang di editor; `markdown.PlainText` mungkin membiarkan `&amp;` mentah.
- SEO: `docs/seo-research.md` (checklist + sumber) dan `docs/seo-audit.md` (kondisi kode), belum di-commit. Usul sebelum deploy: SITE_URL wajib di produksi dan masuk .env.example; meta description produk pakai `description_text` (CAT-12); Open Graph home/katalog + gambar default; optimasi gambar; status 404 produk tak dikenal (CR-05); mode noindex staging; halaman kebijakan/kontak (FE-41).
- MENUNGGU OWNER: (a) kode unik tetap menambah atau jadi potongan (Merchant Center melarang total naik saat checkout; mengubahnya berarti ubah PAY-01 dan kode uang); (b) ada tempat yang bisa didatangi pembeli dengan jam buka (syarat Google Business Profile); (c) domain dan nama brand final.
- Menunggu "gas" owner untuk mulai mengerjakan.

### Dikerjakan 2026-12-22 sore (di-commit setelah gate ulang: backend -race 24 paket, vitest 359, full Playwright 321)
- Selesai: TableKit (CAT-12), FE-41 (teks kebijakan masih DRAFT), SEO pra-deploy, CR-12, CR-13, CR-14 (hanya peringatan produk tanpa foto, tanpa checklist), batch openapi (biaya batch, `claim.extended`, `edit_*` di `allowed_actions`, `products_without_photo`), UI-nya, BLG jadi [P2].
- Gate ulang setelah perbaikan review (`images.localPatterns.search`, `SITE_URL` di ci.yml, .gitignore): hijau.
- Keputusan owner: kode unik tetap tambahan; green write-off dibiarkan; lot green manual, default tertua.
- Belum: E2E-01..05, audit UI/UX, W3-E (make ci, mutation, review akhir). `make lint` masih 2 temuan di file yang tidak diubah (ST1005 api.gen.go, `tokenOf` tak terpakai di track_test.go).
- Terbuka: biaya batch ikut harga lot terkini (usul: kunci saat roasting selesai); `canEditAddress`/`canEditShipment` tinggal dipakai test.

## CARA LANJUT (urutan kerja berikutnya)
1. FE-41: halaman kebijakan (NFR-06, teks DRAFT sampai owner mengisi), banner pengumuman, janji kirim di footer. Sekalian perbaikan SEO dan TableKit di atas.
2. E2E alur penuh (W3-C, E2E-01..05): checkout -> transfer -> klaim -> admin approve -> proses -> kirim dengan resi -> pembeli melihat tracking sampai COMPLETED; juga jalur expire dan recover.
3. Audit UI/UX nyata (W3-D) oleh agent terpisah dari penulis kode, 3 perspektif, terhadap checklist di `docs/ux.md`; perbaiki temuan.
4. W3-E: `make ci` penuh (gen-check, traceability), mutation run paket uang/stok (pricing, discount, inventory, checkout, orders, payment), review akhir.
5. Keputusan owner yang menunggu (blog sudah diputuskan: setelah rilis): satu batch perubahan `openapi.yaml` (CR-06 biaya per batch, `claim.extended`, CR-11 setup checklist dashboard, `edit_shipment`/`edit_address` di `allowed_actions`); batas order per IP lewat env (CR-12).
6. Di luar kode: HTTPS/backup (NFR-01/02), SPF/DKIM (NTF-06), teks kebijakan, teks instruksi simpan + aturan label PIRT, kredensial asli Biteship/email/Turnstile (LIVE-01..03).
- CR-14 [FE regresi] Dashboard baru menghapus kartu "What needs doing" (peringatan produk tanpa foto + "Daily workflow") dan dua test lamanya (`admin-shell.spec` dan `a11y.spec` Soon badges). ADM-03 dan docs/ux.md:18 terpenuhi oleh dashboard baru, tapi penghapusan test itu tidak disetujui owner: putuskan pulihkan peringatan "produk tanpa foto" (butuh data produk di dashboard) atau terima penghapusannya.
- Catatan lama (sudah tidak berlaku): worktree sr-wt/*, snapshot 30df655, patch sr-wt/patches.
- Rentang migrasi, baris lama: inventori 00100-199, diskon 00200-299, order 00300-399, adapter 00500-599.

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
