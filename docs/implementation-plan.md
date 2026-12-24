# Rencana Implementasi — Small Roastery

Status: USANG untuk requirement PRD v0.13. Antrean yang berlaku: `docs/task-board.md`. Acuan: `docs/brd.md`, PRD v0.13, TRD v0.5.
Ukuran: S (kurang dari setengah hari agent), M (sekitar satu hari), L (beberapa hari). Ini perkiraan kasar, bukan janji.
Prioritas: P0 = jalur kritis menuju MVP, P1 = wajib MVP tetapi tidak di jalur kritis, P2 = setelah MVP.

## 1. Hasil review dokumen

Sudah diperbaiki di dokumen (mekanis, tanpa mengubah keputusan owner):
- PRD `INV-02` masih menyebut shrink 15% tunggal; sekarang merujuk `INV-12` (per tipe).
- PRD `CAP-02` menghitung kuota dari status order, padahal REFUND_REQUIRED berasal dari EXPIRED yang slotnya sudah dilepas. Sekarang: counter harian satu-satunya sumber hitungan.
- TRD bagian 4 masih menyebut "cancelled"; bagian 15 masih menyebut `--diff` gremlins (tidak ada di v0.9.2); aturan "pricing tidak import database" dijaga lewat test `go list -deps`, bukan `depguard` (golangci-lint tidak dipakai).
- BRD: status dan B4 usang (kurir instan sudah MVP); O3 selesai.
- TRD bagian 6: ditambah **urutan lock global** (counter harian, lalu produk urut id, lalu lot, lalu order). Tanpa ini `recover` (kunci produk lalu counter) dan `createOrder` (counter lalu produk) bisa deadlock.

Belum diubah, butuh keputusan owner (usulan tambahan, bukan bagian PRD sekarang):
- U1 (SELESAI, keputusan owner). Akun admin dibuat lewat `server admin-create --email`, password acak dicetak sekali; ditambahkan sebagai `ADM-07` dan `ADM-08` (reset password lewat CLI, usulan agar tidak terkunci).
- U2. `est_ship_date` (`SHP-16`) perlu daftar hari libur, tetapi tidak ada sumbernya. Usulan: setting `closed_dates` yang diisi owner.
- U3. `PAY-09` memakai "N hari terakhir" tanpa setting. Usulan: `amount_collision_lookback_days` (default 7).
- U4. `ADM-05` tidak menyebut semua setting di TRD bagian 10 (mis. `order_prefix`, `unique_code_range`, `rate_cache_ttl_h`). Usulan: ADM-05 merujuk daftar TRD bagian 10.
- U5. Penyajian gambar produk (route `/uploads` lewat Caddy atau API) belum didesain di TRD.
- U6 (SELESAI, keputusan owner). Commit pertama diizinkan sesuai kebutuhan agent; commit berikutnya tetap menunggu izin. Format pesan: `type(scope): deskripsi`, tanpa atribusi AI.

Kosmetik (tidak diubah agar rujukan ID tidak bergeser): urutan ID tidak berurutan di beberapa tempat (CAP-06 sebelum CAP-05, DSC-08 sebelum DSC-06, PAY-16 setelah PAY-18, E-13 terakhir); NTF-08 tidak ada. Traceability bekerja dengan ID, jadi aman.

Lingkungan: `node -v` di terminal owner masih v26.8.1 dari Node bawaan Hermes (`~/.local/bin/node`), bukan dari Volta; `volta list` hanya berisi 18.20.5 dan 24.24.0. Versi itu memenuhi target (Node 26) tetapi bukan toolchain proyek.

## 2. Mode mock dan progres

Keputusan owner: akun layanan pihak ketiga menyusul dan kredensial tidak diberikan ke agent, jadi seluruh pihak ketiga dibangun **mock-first**. Backend memakai `PROVIDER_MODE=fake|live` (default `fake`):
- Biteship: fake deterministik (tarif reguler, tarif instan yang mewajibkan koordinat, kegagalan dan timeout yang bisa dipicu dari test).
- Email dan Telegram: fake menulis ke outbox dalam memori dan log; di mode dev tersedia halaman `/dev/outbox` untuk melihat email dan alert yang "terkirim".
- Turnstile: fake menerima token `dev-ok`.
Dengan begitu seluruh alur (checkout, bayar, klaim, approve, kirim) bisa dicoba end-to-end di laptop tanpa akun apa pun. Implementasi `live` ditambahkan belakangan sebagai LIVE-01..03 dan diuji dengan contract test terhadap sandbox setelah akun tersedia. OWN-02 tidak lagi memblokir task mana pun sampai OPS-02 dan G4.

Progres W0 (diverifikasi): BE-01, QA-01, QA-02, FE-01 selesai (lihat bagian 8). Yang menunggu keputusan owner: G1 (OWN-04), T4, T5, U1..U6.

## 3. Aturan kerja paralel

- Satu task, satu branch, satu worktree (`git worktree add ../sr-<task> -b <task>`). Butuh commit awal (U6).
- `backend/api/openapi.yaml` hanya diedit oleh task SPEC-n, berurutan, dan disetujui owner. Task BE dan FE lain mengonsumsi hasil generate-nya.
- Nomor migrasi dipesan per task agar tidak bentrok: M1 0001-0099, M2 0100-0199, M3 0200-0299, M4 0300-0399, M5 0400-0499. Foreign key lintas milestone ditambahkan lewat migrasi `ALTER TABLE` di milestone yang menciptakan tabel tujuannya.
- `go.mod`, `tools.mod`, dan `package-lock.json` diubah satu task pada satu waktu (rebase sebelum merge).
- Urutan untuk kode uang dan stok: T (tulis test, buktikan merah) -> G2 (owner review test) -> I (implementasi) -> mutation run. Tidak boleh paralel di dalam satu task.
- Agent implementasi tidak mengedit file test (aktif setelah G2 pertama, lihat QA-03). Perubahan test lewat langkah T terpisah.
- Frontend berjalan paralel dengan backend setelah SPEC-n di-merge, memakai tipe hasil generate dan server mock dari spec (Prism atau MSW, dipilih di FE-01).
- Setiap task selesai bila: test bertag ID hijau, `make vet lint` hijau, `go test -race` hijau, self-review diff, lalu satu putaran review terpisah (read-only, QA-01). Tidak ada commit tanpa izin owner.

## 4. Gate

- G0 Lingkungan siap: Node 26 via Volta dan Docker jalan (OWN-01). Akun layanan tidak lagi bagian G0.
- G1 Owner menyetujui BRD/PRD/TRD dan kontrak SPEC-1: membuka semua task schema dan fitur.
- G2 Owner menyetujui test uang dan stok per milestone sebelum implementasinya (BE-21, BE-30, BE-31, BE-42, BE-43, BE-44).
- G3 Penerimaan MVP: semua `[MVP]` punya test hijau, 5 alur e2e hijau, mutation baseline tercatat.
- G4 Go-live: checklist OWN-06 selesai.

## 5. Gelombang dan jalur paralel

Setiap kolom adalah satu jalur (satu agent atau satu sesi). Dalam satu gelombang, task di jalur berbeda boleh berjalan bersamaan; tanda `->` berarti berurutan.

| Gelombang | Jalur BE | Jalur FE | Jalur OPS/QA | Jalur Owner |
| --- | --- | --- | --- | --- |
| W0 (sekarang) | BE-01 | FE-01 | QA-01, QA-02, OPS-01 (bagian api) | OWN-01, OWN-02, OWN-03, OWN-04 (G1) |
| W1 (setelah G1) | SPEC-1 -> BE-10 -> {BE-11, BE-12, BE-14} -> BE-13 -> BE-15 | FE-02 -> {FE-10, FE-11 -> FE-12} | QA-05, BE-52 (adapter notifikasi, independen) | OWN-05 (konten) |
| W2 | SPEC-2 -> BE-20 -> BE-21 (T -> G2 -> I) -> BE-22 | FE-20 | QA-03 (aktif setelah G2) | review test (G2) |
| W2 paralel | BE-30 (T -> G2 -> I), SPEC-3 -> BE-32; BE-31 setelah BE-30 | FE-30 bagian keranjang | - | - |
| W3 | SPEC-4 -> BE-40 -> BE-41 -> {BE-42, BE-45} -> BE-43 -> BE-44 | FE-30 sisa, FE-31 | QA-04 per paket | review test (G2) |
| W4 | SPEC-5 -> {BE-50, BE-51} ; BE-53 | FE-40, FE-41 | E2E-01..05 | - |
| W5 | - | - | OPS-02 -> OPS-03 -> OPS-04, QA-04 final | OWN-06 (G3, G4) |

Yang tidak boleh paralel:
- SPEC-1..5 satu sama lain (satu file kontrak).
- BE-10, BE-20, BE-40 (skema berurutan karena foreign key).
- BE-43 (`createOrder`) menyentuh inventori, pricing, diskon, shipping, order, dan kode unik: dikerjakan satu agent, dan baru dimulai setelah BE-21, BE-30, BE-31, BE-32, BE-41, BE-42 di-merge.
- T dan I pada task uang/stok.

Jalur kritis: G1 -> SPEC-1 -> BE-10 -> BE-20 -> BE-21 -> BE-40 -> BE-41 -> BE-42 -> BE-43 -> BE-51 -> E2E -> OPS-02 -> G4.

## 6. Daftar task

### Jalur Owner (OWN)

**OWN-01 Node 26 via Volta** [P0, S, G0]. `volta install node@26`; tambahkan `export PATH="$HOME/.volta/bin:$PATH"` setelah baris `~/.local/bin` di `~/.zshrc` (sebelum blok SDKMAN); cek `which -a node | head -3` dan `node -v`. Jangan hapus `~/.local/bin/node` (milik Hermes). Selesai bila Volta di urutan pertama dan versi 26.x.

**OWN-02 Akun layanan** [P1, M, ditunda atas keputusan owner; tidak memblokir pengembangan karena mock-first, wajib sebelum OPS-02 dan G4; beberapa punya waktu tunggu]. Biteship (cek kurir tersedia di kota asal, termasuk instan lewat API di paket Starter), Resend (verifikasi domain: SPF/DKIM, `NTF-06`), Telegram bot (token + chat id), Cloudflare (DNS, Turnstile), VPS, object storage untuk backup, domain. Secret disimpan di password manager dan nanti di environment server, bukan di repo. Selesai bila setiap akun punya kredensial sandbox/uji.

**OWN-03 Keputusan terbuka** [P0, S]. T4 (target mutation 80%), T5 (kurir final), O2 (bukti transfer tetap P2), U1 sampai U6.

**OWN-04 Review BRD/PRD/TRD** [P0, M, G1]. Baca terutama PRD bagian INV, PAY, DSC, CAP dan TRD bagian 5 sampai 7. Keluaran: persetujuan atau daftar koreksi.

**OWN-05 Konten** [P1, L, paralel]. Foto produk, deskripsi, tasting notes, resep seduh, rekening, teks kebijakan (`NFR-06`), nomor PIRT bila ada, tarif flat cadangan, tare dan dimensi kardus (timbang paket jadi).

**OWN-06 Checklist go-live** [P0, M, G4]. Domain dan email terverifikasi, rekening benar, satu order nyata dari awal sampai resi, backup dan restore pernah dicoba, owner dapat login admin dari HP.

### Jalur QA

**QA-01 Checklist reviewer** [P0, S]. Tulis `docs/review-checklist.md` hasil adaptasi lensa `pre-push-adversary` untuk repo ini: assertion melemah atau dihapus, test bisa lolos karena alasan lain, state sebagai kontrak (daftar pembaca/penulis status), jalur pemulihan tiap state non-terminal, kebocoran data pribadi, kode uang non-integer. Reviewer hanya melaporkan; perbaikan menunggu persetujuan.

**QA-02 `make ci` dan traceability per prefix** [P0, S]. Tambah flag `-prefix` ke `cmd/traceability` (mis. `-prefix INV,PAY`) agar gate bisa diaktifkan per milestone; tambah target `make ci` (gen-check, vet, lint, test -race, traceability). Test dulu untuk flag baru. Selesai bila `make ci` hijau pada pohon sekarang. CI hosting (mis. GitHub Actions) menunggu keputusan owner.

**QA-03 Kunci file test** [P0, S, setelah G2 pertama]. Tambah `permissions.deny` untuk `Edit` pada `**/*_test.go`, `backend/**/testdata/**`, `frontend/**/*.test.ts(x)`, `frontend/e2e/**` di `.claude/settings.json`. Sebelum itu agent masih perlu menulis test.

**QA-04 Mutation run per paket** [P1, S per paket]. Setelah paket uang/stok selesai: `go tool -modfile=tools.mod gremlins unleash --threshold-efficacy 80 ./internal/<paket>`. Catat efficacy dan mutan ekuivalen yang diterima di PR. Paket: pricing, discount, inventory, payment (kode unik), orders (state machine), shipping (est_ship_date), checkout.

**QA-05 Aturan idiom Go modern** [P1, S]. Dokumentasikan versi Go di `CLAUDE.md` (sudah), tambah test `go list -deps ./internal/pricing` (aturan dependensi), dan cek apakah ada analyzer resmi untuk idiom baru yang bisa dimasukkan ke `tools.mod`. Selesai bila `make lint` mencakup keduanya.

### Jalur Backend (BE) dan kontrak (SPEC)

**BE-01 Test helper** [P0, S, W0]. `internal/testutil`: pembuat container Postgres 16 (testcontainers, satu container per paket test, skema ditambahkan lewat goose), fake clock (interface `Clock`), pembangkit data. Ubah `docker-compose.dev.yml` ke port 5433 (port 5432 dipakai container lain owner). Test: helper menjalankan migrasi kosong dan menutup container. Selesai bila `go test -race ./internal/testutil` hijau.

**SPEC-1 Kontrak M1** [P0, S, setelah G1]. Path: `POST /api/admin/login|logout`, `GET /api/admin/me`, CRUD `/api/admin/products` dan `/variants`, `POST /api/admin/uploads` (gambar produk), `GET/PUT /api/admin/settings`, `GET /api/products` dan `/api/products/{slug}` (filter type, series, availability). Skema error seragam. Handler strict server mengembalikan 501. Regenerate Go dan TS. Selesai bila `go build` dan `make ci` hijau dan owner menyetujui diff spec.

**BE-10 Skema M1** [P0, M, 0001-0099]. goose: `products`, `product_variants`, `settings`, `audit_logs`, `admin_users`, `admin_sessions`; seed varian 100g/200g dan setting default (TRD bagian 10). sqlc config + query dasar. Test integration: migrasi naik dan turun, UNIQUE(product_id, weight_g), CHECK nilai tipe dan seri. Selesai bila `sqlc generate` bersih dan test hijau.

**BE-11 Settings** [P1, S, setelah BE-10]. `internal/settings`: getter bertipe dengan nilai default, validasi (tare >= 0, kuota >= 1, jam jendela valid), cache singkat di memori dengan invalidasi saat tulis. Test: nilai default muncul, nilai tidak valid ditolak, perubahan terbaca. Req: `ADM-05`, `CAP-01`, `INV-12`.

**BE-12 Auth admin** [P0, M, setelah BE-10]. argon2id (`x/crypto`), sesi acak 256-bit dengan hash di `admin_sessions`, cookie httpOnly/secure/sameSite, CSRF token untuk method mengubah data, rate limit login (per IP, tabel atau memori terbatas), subcommand `server admin-create --email` dan `admin-reset-password --email` (`ADM-07`, `ADM-08`): password acak dari `crypto/rand`, dicetak sekali, hanya hash argon2id yang disimpan, email ditolak bila sudah ada atau tidak valid, reset mencabut semua sesi. Test: login benar/salah, rate limit, sesi kedaluwarsa, CSRF ditolak, endpoint admin tanpa sesi 401; CLI: password acak berbeda tiap panggilan dan memenuhi panjang/alfabet, password tidak ada di stdout log selain satu baris hasil, email duplikat ditolak, email dinormalisasi (`A@B.com` sama dengan `a@b.com`), reset mencabut sesi lama. Req: `ADM-01, 07, 08`.

**BE-13 Katalog** [P0, M, setelah BE-10 dan SPEC-1]. `internal/catalog`: CRUD produk dan varian, flag arsip dan aktif, kolom tipe/seri/resep/hint istirahat, query publik dengan filter. Ketersediaan sementara dari stub interface `Availability` (diisi BE-21). Test: produk arsip tidak bisa dibeli (`CAT-07`), produk nonaktif disembunyikan, produk habis tetap tampil (`CAT-08`), slug unik. Req: `CAT-01..09` (sisi data).

**BE-15 Upload gambar produk** [P1, M, setelah BE-13 dan SPEC-1]. Endpoint multipart: batas ukuran, validasi tipe dari isi file (bukan ekstensi), pengecilan dan konversi ke format web (library gambar dipilih dan diverifikasi di task ini), nama file acak, simpan di volume, penyajian lewat route statis (U5). Test: file bukan gambar dan file terlalu besar ditolak, file hasil punya dimensi maksimum, nama asli tidak dipakai. Req: `CAT-01` (foto), `NFR-05`.

**BE-14 Audit log** [P1, S, setelah BE-10]. Helper `audit.Record(ctx, actor, action, entity, before, after)` yang dipanggil dari service uang/stok. Test: baris tercatat dalam transaksi yang sama dan ikut rollback. Req: `ADM-06`.

**BE-52 Adapter notifikasi** [P1, M, independen, W1]. Implementasi fake dan outbox dulu (termasuk `/dev/outbox`); Resend dan Telegram live menjadi LIVE-02. Interface `Mailer` dan `Alerter`; implementasi Resend dan Telegram (HTTP client dengan timeout dan retry terbatas); fake untuk test; template email NTF-01..04 sebagai fungsi murni; tabel outbox sederhana agar kegagalan tercatat dan bisa dikirim ulang. Test: kegagalan tidak melempar ke pemanggil dan tercatat (`NTF-05`), template memuat nominal tepat dan link tracking. Req: `NTF-01..07`.

**SPEC-2 Kontrak inventori** [P0, S]. `/api/admin/green-lots`, `/batches` (plan, complete, cancel), `/stock/adjust`, laporan `INV-13`.

**BE-20 Skema inventori** [P0, S, 0100-0199]. `green_lots`, `roast_batches` (CHECK roasted <= green, CHECK status ROASTED mewajibkan roasted dan tanggal), `stock_ledger` (trigger yang menolak UPDATE/DELETE), `order_item_allocations` ditunda ke BE-40. Test: constraint dan trigger append-only.

**BE-21 Inventori** [P0, L, T -> G2 -> I]. `internal/inventory`: lot, plan, `completeBatch` (kunci lot lalu produk sesuai urutan lock TRD; validasi `INV-06`, `INV-15`; ledger `roast_in`; shrink aktual), `reserve` / `release` / `sold` / `adjust`, ketersediaan per batch (`rest_days`), alokasi FIFO.
- Test (T): ledger tidak bisa diubah; available tidak pernah negatif dan available <= on_hand (property, `rapid`); `completeBatch` atomik (gagal di tengah = tidak ada perubahan); dua batch bersamaan dari satu lot, tepat satu berhasil (`E-13`); FIFO lintas batch; `rest_days` menahan batch; adjustment butuh alasan.
- Selesai bila test hijau, mutation >= target pada `internal/inventory`.
Req: `INV-01..13, 15, 16`, `CHK-06/07` (dasar).

**BE-22 API inventori** [P1, M, setelah BE-21 dan SPEC-2]. Implementasi handler admin, laporan sisa green, stok per batch, shrink aktual. Test: handler memetakan error domain ke kode HTTP sesuai spec.

**BE-30 Pricing** [P0, M, T -> G2 -> I, W2 paralel]. `internal/pricing` murni (tanpa db/http): `subtotal`, `discountAmount` (persentase dengan batas, nominal, subsidi ongkir; dibulatkan ke bawah; tidak melebihi subtotal), `transferAmount`.
- Test: tabel kasus per tipe diskon; property: hasil integer dan tidak negatif, diskon <= subtotal, total = subtotal - diskon + ongkir + kode; tidak ada float; test `go list -deps` (QA-05).
Req: `DSC-06`, aturan hitung global.

**BE-31 Diskon** [P0, M, T -> G2 -> I, setelah BE-30, 0200-0299]. Skema `vouchers`, `voucher_usages` (kolom `order_id` tanpa FK dulu; FK ditambahkan di BE-40). `internal/discount`: validasi (nonaktif, periode, minimum, kuota), normalisasi email (titik dan +suffix Gmail) dan HP (`62xxx`), batas per pembeli (email atau HP cocok), `take` dan `release` kuota dengan `UPDATE ... WHERE used_count < max RETURNING`.
- Test: alias email dan format HP berbeda tetap satu pembeli (`E-05`); kuota terakhir diperebutkan dua transaksi, tepat satu berhasil; `release` idempoten; preview memakai fungsi yang sama dengan order (`DSC-07`).
Req: `DSC-01..05, 07, 08`.

**SPEC-3 Kontrak shipping dan diskon** [P0, S]. `GET /api/shipping/areas`, `POST /api/shipping/rates`, `POST /api/vouchers/validate`.

**BE-32 Shipping adapter** [P0, L, setelah SPEC-3]. Dikerjakan dengan `FakeProvider` sebagai implementasi utama; `BiteshipProvider` live menjadi LIVE-01. Interface `Provider`; `BiteshipProvider` (Rates, Maps) dengan timeout 5 detik, `FlatRateProvider` fallback; cache tarif reguler (tabel `shipping_rate_cache`, TTL setting), tarif instan live dan dibulatkan ke atas (`instant_rounding`); berat = gram kopi + tare; dimensi kardus; fungsi murni `EstShipDate(class, paidAt, settings, closedDates)` dengan `Clock`.
- Test (fake dari contoh response resmi Biteship): timeout beralih ke fallback (`E-07`); cache hit tidak memanggil provider; tarif instan tidak pernah dari cache; pembulatan; berat mendekati batas kg (`E-08`); `EstShipDate` di dalam dan di luar jendela, hari tidak diizinkan, hari libur (`E-16`), property: hasil selalu hari kirim valid.
Req: `SHP-01..07, 10, 11, 13, 14, 16`. Tidak ada kunci API di repo; kredensial dari environment.

**SPEC-4 Kontrak order publik** [P0, S]. `POST /api/orders` (header `Idempotency-Key`), `GET /api/orders/track/{token}`, `POST /api/orders/lookup`, `POST .../claim-payment`, `POST .../claim-payment/undo`.

**BE-40 Skema order** [P0, M, 0300-0399]. `orders` (semua kolom TRD, `uq_active_transfer_amount`, UNIQUE order_number, tracking_token, idempotency_key), `order_items`, `order_item_allocations`, `order_status_logs`, `shipments`, `daily_order_counter`; FK `voucher_usages.order_id`. Test: unique index menolak dua order aktif nominal sama dan menerima PAID dengan nominal sama; counter tidak negatif.

**BE-41 State machine order** [P0, M, T -> G2 -> I]. `internal/orders`: tabel transisi TRD bagian 5 sebagai data; satu fungsi `Transition` dengan compare-and-set `UPDATE ... WHERE status = $2 RETURNING`; log transisi dalam transaksi yang sama.
- Test: setiap transisi pada tabel diterima oleh aktor yang benar; setiap pasangan di luar tabel ditolak (diuji dengan matriks seluruh pasangan status); transisi dobel tidak menggandakan efek (idempotensi); tidak ada status CANCELLED.
Req: `ORD-01, 02, 04`.

**BE-42 Nomor order dan kode unik** [P0, M, T -> G2 -> I, setelah BE-40]. Generator nomor order (alfabet 32 karakter, retry saat UNIQUE bentrok); `payment.AllocateUniqueCode` (kode acak 101..999, SAVEPOINT per percobaan, 20 percobaan, perluasan rentang, penolakan jelas).
- Test integration (Postgres asli): 50 order identik paralel mendapat nominal berbeda (`E-02`, `E-14`, `PAY-16`); rentang penuh memicu perluasan; kode dipakai ulang setelah PAID atau EXPIRED (`PAY-04`); property: nominal = base + kode dan kode dalam rentang.
Req: `PAY-01..05`, `ORD-09`.

**BE-43 createOrder** [P0, L, T -> G2 -> I, satu agent]. `internal/checkout` mengikuti TRD bagian 6 langkah 1 sampai 7: idempotency, validasi toko buka dan input, panggilan provider di luar transaksi, slot kuota harian, kunci produk dan alokasi FIFO, voucher, hitung harga lewat pricing, kode unik, INSERT, commit, lalu kirim email dan alert setelah commit. Urutan lock global dipatuhi.
- Test integration: dua checkout stok terakhir (`CHK-07`, `E-01`); dua checkout slot kuota terakhir (`CAP-05`); stok kurang tidak meninggalkan reservasi parsial (`CHK-06`); Idempotency-Key sama mengembalikan order sama (`E-04`); nilai harga/ongkir/diskon dari client diabaikan (`E-10`); toko tutup dan kuota penuh ditolak dengan pesan benar; setting berubah tidak mengubah order lama (`E-12`); kegagalan email tidak membatalkan order.
- Mutation pada `internal/checkout` dan paket yang dipanggilnya.
Req: `CHK-01..09`, `CAP-01..03, 05`, `SHP-04, 07`, `ORD-08`.

**BE-44 Expiry worker** [P0, M, T -> G2 -> I, setelah BE-43]. Subcommand `worker`: `pg_try_advisory_lock`, loop tiap 5 menit dengan `Clock`, `expireOrders` sesuai TRD (compare-and-set, release ledger per alokasi, kembalikan voucher, kurangi counter sekali lewat `cap_released_at`), email order expired.
- Test: expiry dijalankan dua kali tidak menggandakan release (`E-06`); order PAYMENT_REVIEW yang lewat batas juga expired (`ORD-03`); dua worker bersamaan, satu yang berjalan; order yang sudah PAID tidak tersentuh.
Req: `ORD-03`, `CAP-04`, `DSC-05`.

**BE-45 Tracking dan Cek Pesanan** [P1, M, setelah BE-41, SPEC-4]. Handler `GET /track/{token}` dengan masking alamat dan HP, `POST /lookup` (rate limit, error seragam), timeline dari `order_status_logs`.
- Test: token salah dan nomor order tidak membuka data (`E-11`, `ORD-06`); error seragam untuk salah nomor atau salah email (`ORD-10`); alamat dan HP termasking.
Req: `ORD-05, 06, 10, 11`.

**SPEC-5 Kontrak order admin** [P0, S]. `GET /api/admin/orders` (filter status dan nominal), aksi `approve|return-to-pending|recover|process|refund-required|refunded`, `PATCH shipment`, `PATCH address`, dashboard.

**BE-50 Klaim bayar dan undo** [P0, M, T -> G2 -> I, setelah BE-41, BE-43]. `claimPayment`, `undoClaim`, worker `claimAlert` (tiap 1 menit).
- Test dengan fake clock: klaim ke-4 ditolak, jeda 10 menit, perpanjangan hanya sekali, undo pada detik 179 berhasil dan 181 ditolak, undo kedua ditolak, undo setelah admin approve ditolak, klaim yang di-undo tidak memicu alert (`E-15`, `E-18`); klaim pada EXPIRED hanya alert.
Req: `PAY-13..15, 17, 18`, `NTF-09`.

**BE-51 Operasi order admin** [P0, L, T -> G2 -> I, setelah BE-43, SPEC-5]. `approve` (sold per alokasi, `paid_at`, hitung ulang `est_ship_date`), `return-to-pending`, `recover` (lock counter dulu, alokasi ulang, pindahkan `cap_date`, ambil ulang voucher dengan override, audit log), `process`, `refund-required` dan `refunded` (hanya dari EXPIRED), input resi (`SHP-08`, `SHP-15`), edit alamat (`ORD-12`), peringatan nominal ganda (`PAY-09`), order PAID yang melewati janji kirim (`SHP-12`).
- Test: transfer telat dan stok sudah habis menghasilkan REFUND_REQUIRED, bukan PAID (`E-03`); recover pada hari berbeda menambah counter hari recover dan voucher (`E-17`); approve dua kali tidak menggandakan `sold`; refund hanya dari EXPIRED.
Req: `PAY-07..11`, `ORD-07, 12`, `SHP-08, 12, 15`, `CAP-06`, `DSC-08`.

**BE-53 Hardening keamanan** [P1, M, W4]. Verifikasi Turnstile lewat interface dengan fake (`dev-ok`); versi live menjadi LIVE-03. Verifikasi Turnstile di backend, rate limit `POST /api/orders` per IP (`CHK-08`), header keamanan, batas ukuran upload dan tipe gambar, pemeriksaan log tidak memuat data pribadi (`NFR-04`). Test: IDOR, rate limit, captcha palsu ditolak.

### Jalur Frontend (FE)

**FE-01 Scaffold** [P0, M, W0]. `frontend/` dengan Next.js 16 (App Router), Tailwind 4, TypeScript, Vitest, Playwright; `volta pin node@26`; `openapi-typescript` menghasilkan tipe dari `backend/api/openapi.yaml`; skrip `npm run gen:api` dan pemeriksaan "hasil generate sama dengan yang di-commit"; server mock dari spec (Prism atau MSW; pilih satu setelah dicoba). Selesai bila `npm run build`, `npm test`, dan skrip generate berjalan di Node 26.

**FE-02 Kerangka dan klien API** [P0, S]. Layout publik dan admin, token desain Tailwind, klien `fetch` bertipe (cookie sesi, header CSRF), halaman error, tombol WhatsApp global dari setting (`NFR-07`).

**FE-10 Katalog publik** [P0, M, setelah SPEC-1]. Gambar lewat `next/image` dengan ukuran responsif (`NFR-05`). Daftar produk dengan filter tipe dan ketersediaan, badge Habis, halaman produk SSR dengan metadata share (`CAT-06`), tanpa roast date (`CAT-04`), resep dan hint seduh, berat bersih dan info label (`NFR-08`). Test: render badge dan produk arsip tidak bisa dibeli (komponen), `[CAT-xx]` tag.

**FE-11 Login admin dan shell** [P0, S, setelah BE-12 contract]. Halaman login, guard sesi, navigasi admin responsif untuk layar HP (`ADM-02`).

**FE-12 Admin produk dan setting** [P1, M]. Req: `ADM-04`, `ADM-05`. Form produk dan varian, upload gambar, halaman setting dengan validasi UX (server tetap otoritatif).

**FE-20 Admin inventori** [P1, M, setelah SPEC-2]. Req: `ADM-04`, `INV-13`. Lot green, daftar dan form roast plan, form selesai-batch (input berat hasil dan tanggal), adjustment dengan alasan, laporan sisa green dan penyusutan.

**FE-30 Keranjang dan checkout** [P0, L, setelah SPEC-3, SPEC-4]. Keranjang (state klien), form pembeli, pencarian area, pin peta Leaflet untuk kelas instan (aturan tile dicek), pilihan kurir dengan perkiraan hari kirim, kode diskon (preview dari server), catatan berat paket sudah termasuk kemasan (`SHP-13`), Turnstile, Idempotency-Key per sesi checkout, tombol dinonaktifkan saat submit. Test: double-click tidak mengirim dua request; semua angka berasal dari respons server.

**FE-31 Halaman order dan tracking** [P0, M, setelah SPEC-4]. Req: `PAY-06`, `ORD-05`, `ORD-11`. Halaman `/track/{token}`: rekening, nominal tepat dengan tombol salin, hitung mundur, timeline, tombol "Saya sudah bayar" dengan form opsional, tombol undo dengan hitung mundur 3 menit yang hilang setelahnya (`PAY-17`), halaman Cek Pesanan.

**FE-40 Admin order** [P0, L, setelah SPEC-5]. Req: `ADM-03`, `ADM-04`, `PAY-07`. Antrean (PAYMENT_REVIEW paling atas, pencarian nominal tepat, peringatan nominal ganda), aksi approve, kembalikan, recover, proses, kirim (resi), refund, edit alamat, dashboard `ADM-03`.

**FE-41 Halaman statis** [P1, S]. Kebijakan, syarat, privasi, kontak (`NFR-06`), banner pengumuman dan jadwal roast, teks janji kirim.

### Jalur Uji Ujung ke Ujung

**E2E-01..05** [P0, M, W4]. Playwright terhadap stack lokal lengkap: (1) beli sampai lunas lalu kirim, (2) order expired, (3) transfer telat lalu recover, (4) kuota harian penuh, (5) satu lot dipecah menjadi espresso dan filter lalu dijual. Fake Biteship dan Resend dijalankan sebagai server HTTP lokal di test.

### Jalur LIVE (setelah akun tersedia)

**LIVE-01 Biteship live** [P1, M]. `BiteshipProvider` dengan kredensial dari environment, contract test terhadap sandbox, perbandingan bentuk response dengan fake (fake diperbarui bila beda). **LIVE-02 Resend dan Telegram live** [P1, M]: kirim ke alamat uji, verifikasi SPF/DKIM (`NTF-06`). **LIVE-03 Turnstile live** [P1, S]. Tiap task selesai bila `PROVIDER_MODE=live` lolos satu skenario nyata di lingkungan uji dan mode `fake` tetap hijau.

### Jalur Operasi (OPS)

**OPS-01 Dockerfile dan compose produksi** [P1, M, W0 bagian api]. Dockerfile api (multi-stage, distroless atau alpine), web (Next standalone), `docker-compose.yml` (caddy, web, api, worker, db), `Caddyfile` (`/api/*` ke api, sisanya ke web, route `/uploads`, U5). Test: `docker compose config` valid dan image build.

**OPS-02 Deploy** [P0, M, W5]. Req: `NFR-01`. Provision VPS (hardening dasar, firewall), DNS Cloudflare, HTTPS lewat Caddy, variabel environment, migrasi goose sebagai langkah terpisah, smoke test `/api/health`.

**OPS-03 Backup dan restore** [P0, S]. Cron `pg_dump` harian ke object storage, retensi, dan latihan restore ke database sementara (`NFR-02`). Selesai hanya bila restore pernah berhasil.

**OPS-04 Monitoring** [P1, S]. Uptime check pada `/api/health` (`NFR-03`), alert Telegram, pemantauan disk dan kegagalan worker.

## 7. Ringkasan prioritas

- P0 (jalur kritis): OWN-01..04, QA-01, QA-02, BE-01, SPEC-1..5, BE-10, BE-12, BE-13, BE-20, BE-21, BE-30, BE-31, BE-32, BE-40..44, BE-50, BE-51, FE-01, FE-02, FE-10, FE-11, FE-30, FE-31, FE-40, E2E, OPS-02, OPS-03, OWN-06.
- P1: BE-11, BE-14, BE-15, BE-22, BE-45, BE-52, BE-53, FE-12, FE-20, FE-41, QA-03..05, OPS-01, OPS-04, OWN-05.
- P2 (setelah MVP): `INV-14`, `INV-17`, `SHP-09`, `PAY-12`, 2FA admin.

## 9. Cara kerja berkelanjutan

1. Selesaikan G0 dan G1; gelombang berikutnya hanya dimulai setelah gate-nya terbuka.
2. Dalam satu gelombang, jalankan task pada jalur berbeda di worktree berbeda; satu agent per task.
3. Untuk task T -> G2 -> I: agent menulis test dan membuktikan merah, owner mereview, lalu implementasi dikerjakan tanpa menyentuh test.
4. Setiap akhir task: self-review diff, satu putaran reviewer terpisah (QA-01), test terarah, lalu suite penuh sekali. Satu tujuan per commit; commit hanya dengan izin owner.
5. Setiap akhir gelombang: `make ci` penuh, mutation run paket uang/stok yang baru selesai, dan laporan singkat ke owner (apa selesai, apa terverifikasi, apa tersisa).

## 8. Hasil W0 (diverifikasi)

- BE-01: `internal/clock` (Clock, System, Fake; aman konkuren) dan `internal/testutil.NewDB` (satu container Postgres 16 per binary test, database baru per test, dihapus saat selesai; dilewati dengan `-short`). Test ditulis dulu dan gagal (build error), lalu hijau dengan `-race`. `docker-compose.dev.yml` belum diubah ke port 5433 karena compose dev belum dipakai testutil (testcontainers memakai port acak); ubah saat compose dev benar-benar dibutuhkan.
- QA-02: `cmd/traceability -prefix` dengan test (cocok persis, bukan substring); `make ci` menjalankan gen-check, vet, lint, test, dan traceability bila `PREFIX` diisi (mis. `make ci PREFIX=NFR`).
- QA-01: `docs/review-checklist.md`.
- FE-01: `frontend/` Next.js 16.5.3 + Tailwind 4 + TypeScript, Vitest, Playwright (belum install browser), `openapi-typescript` (`npm run gen:api` dan `gen:api:check`), rewrite `/api/*` ke API Go (variabel `API_ORIGIN`), pin Node 26.8.1 (`volta` dan `engines`). `typecheck`, `lint`, `test`, dan `build` lolos di Node 26; di smoke test, `GET /api/health` lewat proxy Next mencapai server Go dan mengembalikan 200.
- Catatan Next.js: `create-next-app` memuat `frontend/AGENTS.md` yang menyatakan versi ini punya perubahan besar (mis. `cacheComponents` dan `partialPrefetching` aktif di config, loader `@tailwindcss/turbopack`) dan meminta agent membaca `node_modules/next/dist/docs/` sebelum menulis kode. Aturan ini diikuti di FE-02 dan seterusnya.
- Pengganti: Prism/MSW untuk server mock tidak dipakai; mock dilakukan di backend (mode `fake`), sehingga frontend menguji backend sungguhan.
