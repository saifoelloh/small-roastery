# Catatan kontrak API (W0-A, SPEC-2..5 + BE-11)

Sumber: `backend/api/openapi.yaml`. Semua uang `int64` rupiah, tanggal ISO, snake_case. Admin = sesi + CSRF. Semua stub 501 `not_implemented` ada di `internal/httpserver/stubs_<modul>.go`; hapus file saat modul diimplementasi.

## Endpoint
- Inventori (admin): `/api/admin/green-lots` (GET, POST), `/{id}` (GET, PUT, DELETE); `/api/admin/batches` (GET, POST), `/{id}/complete`, `/{id}/cancel`; `POST /api/admin/stock/adjust`; `GET /api/admin/inventory/report`.
- Voucher (admin): `/api/admin/vouchers` (GET, POST), `/{id}` (GET, PUT, DELETE).
- Publik: `GET /api/store`, `GET /api/shipping/areas?q=`, `POST /api/shipping/rates`, `POST /api/vouchers/validate`.
- Order publik: `POST /api/orders` (header `Idempotency-Key`), `GET /api/orders/track/{token}`, `POST /api/orders/lookup`, `POST .../claim-payment`, `POST .../claim-payment/undo`.
- Order admin: `GET /api/admin/orders`, `GET /{id}`, `POST /{id}/approve|return-to-pending|recover|process|refund-required|refunded|complete`, `PATCH /{id}/shipment`, `PATCH /{id}/address`; `GET /api/admin/dashboard`.
- Settings: `GET/PUT /api/admin/settings` (bertipe, semua key TRD bagian 10; PUT = `SettingsUpdate`, semua key opsional, objek/array diganti utuh).

## Kode error (body `{code,message}`)
- Umum: `validation` 400, `unauthenticated` 401, `csrf_invalid` 403, `not_found` 404, `conflict` 409, `not_implemented` 501.
- `POST /api/orders` (schema `OrderError`, ada `shortages[]`, `voucher_reason`): `validation` 400, `captcha_failed` 403, `store_closed|daily_cap_full|out_of_stock|idempotency_conflict` 409, `voucher_invalid|shipping_unavailable` 422, `rate_limited` 429, `unique_code_exhausted` 503.
- Klaim: `claim_not_allowed|claim_limit|claim_too_soon` 409; undo: `undo_not_allowed` 409; lookup salah nomor/email: `not_found` 404 seragam.
- Admin order: transisi tidak valid = 409 `invalid_transition`; recover stok kurang = 409 `out_of_stock`; edit alamat setelah SHIPPED = 409.

## Asumsi
- Idempotent replay `POST /api/orders` = 200 dengan body sama; order baru 201. Body beda dengan key sama = 409 `idempotency_conflict`.
- Voucher tak valid di `/vouchers/validate` = 200 `valid:false` + `reason` (bukan error).
- Satuan gram: field `*_g` (`on_hand_g`, `reserved_g`, `available_g`, `green_g`); lot dalam gram (`weight_g`), harga `price_per_kg_idr`.
- Voucher: `percent` (PERCENT), `amount_idr` (FIXED), `max_discount_idr` (batas PERCENT dan SHIPPING; null di SHIPPING = subsidi penuh). Kode disimpan huruf besar. Hapus voucher hanya bila `used_count=0`; lot hanya bila tanpa batch.
- `GET /api/store` memberi `packaging_tare_g` (FE menyusun kalimat SHP-13 sendiri, i18n), `pirt_number` (NFR-08), `daily_cap_full`, `unique_code_range` `{min,max}` (hanya rentang utama; FE menyusun kalimat CHK-10, rentang cadangan tidak dikirim), dan `shipping_promise` terstruktur + `text`. Rekening tidak ada di sini.
- Kunci objek settings huruf kecil (`shrink_default_pct.filter|espresso`, `shipping_promise.instant|regular`); `ship_days` = hari ISO 1-7 (1 = Senin); jam `HH:MM` Asia/Jakarta.
- `unique_code_range` = `{min,max,extended_min,extended_max}` (default 101-999, diperluas 1001-1999).
- `flat_rate_fallback` = `{enabled,cost_idr,label}` hanya untuk REGULAR; INSTANT tanpa tarif live = `need_manual_confirmation`.
- Respons lacak: token tidak membocorkan catatan internal; hanya `claim.admin_note` (catatan return-to-pending) yang tampil. `bank_accounts` selalu ada di OrderView (FE menyembunyikan bila tidak relevan).
- `allowed_actions` di `AdminOrder` diturunkan server dari state machine supaya FE tidak menduplikasi aturan. `ship` = aksi lewat PATCH shipment.
- Validasi skema (min/max/pattern) hanya dokumentasi + TS; penegakan tetap di service (strict server tidak memvalidasi otomatis).
- Pola HP: `^(\+?62|0)8[1-9][0-9]{7,11}$`, dinormalisasi ke 62xxx di server. Item keranjang 1-20 qty, maks 20 item.
- Enum `OrderStatus` (9 status) dan paging default 20 (maks 100) dipakai di semua daftar admin.
- `publicRoutes` di `httpserver.go` ditambah 9 rute publik baru; `{token}` tidak disubstitusi oleh `specOperations` di test lama (tetap lolos karena mux mencocokkan literal).

## DECISION NEEDED
- Tidak ada yang memblokir. Opsional: konfirmasi status HTTP `422` (voucher/shipping) dan `503` (kode unik habis) di `POST /api/orders`, serta nama `ship_days` ISO 1-7.
