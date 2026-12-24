# PRD — Small Roastery Online Store

Status: DRAFT v0.12 (menunggu review owner)
Perubahan v0.12: roast date hanya untuk backoffice (CAT-04, CAT-09, NFR-08). Pembeli melihatnya di label kemasan yang ditempel owner saat kirim; halaman produk, API publik, dan email order tidak menampilkannya. Keputusan owner 2026-12-23; kontrak API ikut berubah.
Perubahan v0.11: checkout menjelaskan cara bayar sebelum order, menampilkan foto kecil per item, memilih kurir reguler termurah otomatis, dan menyembunyikan kode pos bila area sudah memberinya (CHK-10..13). Keputusan owner 2026-12-23; `PublicStore` di GET /api/store bertambah `unique_code_range`.
Perubahan v0.10: roast level dihapus dari produk dan katalog (CAT-01, CAT-10, CAT-13); "roasted N hari lalu" diganti roast date sebagai tanggal biasa (CAT-09). Keputusan owner 2026-12-23; kontrak API dan skema database ikut berubah (migrasi 00600).
Perubahan v0.9: blog (BLG-01..08) dipindah ke fase 2, dikerjakan setelah rilis (keputusan owner 2026-12-22).
Perubahan v0.8: batasan input produk dan varian (CAT-13).
Perubahan v0.7: deskripsi produk berformat Markdown (CAT-12) dan blog untuk SEO/GEO (BLG-01..08). Perlu persetujuan owner sebelum `openapi.yaml` diubah; usulan kontrak ada di `docs/proposal-markdown-blog.md`.
Perubahan v0.2 (hasil riset Onward, Panna, NiR, A Roastworks, Tokopedia, Shopee Seller Education): CAT-07..09, SHP-11..13, NFR-07..08, tambahan setting ADM-05. Owner tidak jualan di marketplace, jadi stok tidak perlu sinkron lintas kanal.
Perubahan v0.6: akun admin dibuat lewat CLI (ADM-01, ADM-07, ADM-08).
Perubahan v0.5: "Saya sudah bayar" mengubah status ke PAYMENT_REVIEW dengan undo 3 menit satu kali (PAY-13..18, NTF-09).
Perubahan v0.4: tidak ada pembatalan order, kurir instan masuk MVP dengan jendela jam, klaim "Saya sudah bayar", format order ID dan Cek Pesanan, semua biaya final sebelum kode unik (ORD-04, ORD-09..12, SHP-10..16, PAY-13..15, CAP-06, DSC-08).
Perubahan v0.3: Espresso dan Filter adalah produk terpisah dari lot green yang sama (INV-12 per tipe, INV-15..17, E-13).
Acuan: `docs/brd.md`. Setiap acceptance criteria (AC) punya ID dan harus punya test bertag ID tersebut.
Prioritas: [MVP] wajib, [P2] fase 2.

## Istilah

- Green lot: pembelian green bean (supplier, kg, harga per kg).
- Roast batch: satu sesi roasting dari satu lot; punya berat green masuk, berat roasted keluar, roast date.
- Ledger stok: catatan append-only perubahan stok roasted (gram) per batch.
- Reservasi: stok yang dikunci oleh order yang belum dibayar.
- Nominal transfer: total yang harus dibayar pembeli termasuk kode unik.

## Aturan hitung (berlaku global)

- Semua uang integer rupiah.
- subtotal = jumlah(harga_varian x qty).
- diskon = hasil kode promo, dibulatkan ke bawah, tidak melebihi subtotal.
- nominal_transfer = subtotal - diskon + ongkir + kode_unik. Kode unik tidak dihitung sebagai pendapatan.
- Harga, ongkir, dan diskon selalu dihitung server; nilai dari client diabaikan.
- Semua komponen biaya (item, diskon, ongkir) dihitung dan dikunci sebelum order dibuat; kode unik ditambahkan terakhir. Tidak ada tagihan tambahan setelah order dibuat; seluruh biaya pengiriman ditanggung pembeli di dalam nominal transfer.

## 1. Katalog (CAT)

- CAT-01 [MVP] Owner membuat, mengubah, menonaktifkan produk: nama, slug, origin, process, tasting notes, deskripsi, foto.
- CAT-02 [MVP] Produk punya varian berat (gram) dengan harga sendiri; varian 100g dan 200g tersedia di seed, varian baru dapat ditambah tanpa ubah kode.
- CAT-03 [MVP] Tidak ada atribut gilingan di produk maupun order.
- CAT-04 [MVP] Halaman produk menampilkan ketersediaan (tersedia/habis) berdasarkan stok roasted, tanpa roast date. Detail pesanan di admin menampilkan roast date batch tiap item (bisa lebih dari satu) untuk label kemasan; batch yang stoknya sudah dilepas tidak muncul.
- CAT-05 [MVP] Produk nonaktif atau tanpa stok tidak bisa ditambahkan ke order.
- CAT-06 [MVP] Halaman produk punya metadata share (judul, deskripsi, gambar) untuk WhatsApp/Instagram.
- CAT-07 [MVP] Produk punya atribut tipe (FILTER/ESPRESSO), seri (DAILY/LIMITED), dan flag arsip. Produk arsip (past release) masih bisa dilihat tetapi tidak bisa dibeli.
- CAT-08 [MVP] Katalog dapat difilter berdasarkan tipe dan ketersediaan. Produk habis tetap tampil dengan badge "Habis", tidak disembunyikan.
- CAT-09 [MVP] Halaman produk menampilkan rekomendasi mulai seduh (hari, field per produk) dan resep seduh (teks bebas). Halaman dan kartu produk tidak menampilkan baris roast sama sekali.
- CAT-10 [MVP] Katalog publik (`/{lang}/coffee`) punya pencarian teks (semua kata harus cocok di nama, origin, proses, rasa, deskripsi), filter jenis/seri/proses/tersedia, urutan (rekomendasi, terbaru, harga, nama), dan paging (12 per halaman, maksimal 48). Semua state ada di URL. Halaman pencarian dan halaman >1 bernilai noindex dan berkanonik ke `/kopi`.
- CAT-11 [MVP] Keterbacaan mesin: setiap halaman produk memuat JSON-LD `ProductGroup` dengan `Offer` per ukuran aktif (harga IDR, ketersediaan) yang cocok dengan isi halaman; situs menyediakan `sitemap.xml`, `robots.txt` (memblokir `/admin` dan `/api/`), dan `llms.txt`.
- CAT-12 [MVP] Deskripsi produk disimpan sebagai Markdown (CommonMark + tabel GFM, tanpa raw HTML). Backend merender ke HTML dan menurunkan teks polos; frontend tidak merender atau menyanitasi Markdown sendiri. Teks polos dipakai untuk pencarian (CAT-10), meta/OG (CAT-06), dan JSON-LD (CAT-11), dan harus sama dengan isi halaman. Deskripsi lama (teks biasa) tetap valid tanpa migrasi. Admin mengisinya lewat editor WYSIWYG yang menyimpan Markdown.
- CAT-13 [MVP] Batasan input produk, dicek di backend (sumber kebenaran), di database (CHECK sebagai jaring pengaman), dan di form admin (atribut HTML + pesan). Teks satu baris (nama, origin, process, tasting notes) dirapikan sebelum disimpan (trim, spasi berulang jadi satu) dan tidak boleh berisi karakter kontrol atau UTF-8 tidak valid; deskripsi dan resep seduh boleh multibaris tetapi bebas karakter kontrol selain baris baru dan tab. Batas: nama 1-120, slug 1-80, origin/process 80, tasting notes 200, resep seduh 1.000, deskripsi 5.000 karakter, rest_days_hint 0-60, foto maksimal 8 tanpa duplikat, berat varian 1-10.000 g, harga varian Rp1-Rp100.000.000. Produk aktif (tampil di toko) wajib punya origin, process, dan tasting notes; produk nonaktif boleh belum lengkap sebagai draf, dan mengaktifkannya ditolak sampai lengkap. Pesan error menyebut field yang salah.

## 2. Stok dan roasting (INV)

- INV-01 [MVP] Owner mencatat green lot: supplier, berat kg, harga per kg, tanggal terima.
- INV-02 [MVP] Owner membuat roast plan: pilih lot, berat green (gram), produk target, profile, tanggal rencana. Sistem menampilkan perkiraan hasil = green x (1 - shrink default sesuai tipe produk, INV-12).
- INV-03 [MVP] Plan tidak menambah stok jual.
- INV-04 [MVP] Saat roasting selesai owner menginput berat roasted aktual dan roast date; sistem menghitung penyusutan aktual = 1 - roasted/green.
- INV-05 [MVP] Menyelesaikan batch mengurangi sisa green lot sebesar berat green dan menambah stok roasted sebesar berat aktual, secara atomik (keduanya atau tidak sama sekali).
- INV-06 [MVP] Berat green yang melebihi sisa lot ditolak.
- INV-07 [MVP] Stok roasted dicatat dalam gram per batch lewat ledger append-only; stok saat ini = jumlah ledger. Tidak ada update langsung pada angka stok.
- INV-08 [MVP] Jenis ledger: roast_in, reserve, release, sold, adjustment (dengan alasan wajib).
- INV-09 [MVP] Stok tersedia = stok batch - reservasi aktif. Tidak pernah negatif.
- INV-10 [MVP] Pengambilan stok memakai FIFO (roast date tertua dulu); order yang melintasi batch dialokasikan per batch.
- INV-11 [MVP] Setting rest_days (default 0): batch baru bisa dijual setelah roast date + rest_days.
- INV-12 [MVP] Persen shrink default adalah setting per tipe produk (FILTER dan ESPRESSO, keduanya awal 15%); bisa diubah owner. Hanya dipakai untuk perkiraan.
- INV-13 [MVP] Owner melihat laporan: sisa green, stok roasted per batch, penyusutan aktual per batch.
- INV-14 [P2] HPP per gram per batch dari harga green dan penyusutan aktual.
- INV-15 [MVP] Satu lot green dapat dipecah ke banyak batch. Total berat green semua batch aktif (PLANNED dan ROASTED, bukan CANCELLED) dari satu lot tidak boleh melebihi berat lot; pelanggaran ditolak, termasuk saat dua batch dibuat bersamaan.
- INV-16 [MVP] Satu batch menunjuk tepat satu produk. Versi espresso dan filter dari lot yang sama adalah dua produk terpisah dengan stok, harga, dan roast date sendiri.
- INV-17 [P2] Halaman produk menautkan "versi lain" dari lot yang sama.

## 3. Keranjang dan checkout guest (CHK)

- CHK-01 [MVP] Pembeli tanpa login dapat menambah item, mengubah qty, dan checkout.
- CHK-02 [MVP] Checkout meminta: nama, nomor WhatsApp, email, alamat lengkap, kecamatan/kode pos.
- CHK-03 [MVP] Nomor HP dinormalisasi ke format 62xxx; email dinormalisasi (huruf kecil, trim).
- CHK-04 [MVP] Server memvalidasi ulang harga, stok, kode diskon, dan ongkir saat membuat order.
- CHK-05 [MVP] Pembuatan order idempoten: Idempotency-Key yang sama mengembalikan order yang sama, tidak membuat dua order.
- CHK-06 [MVP] Membuat order mereservasi stok dalam satu transaksi database; jika stok kurang, order gagal dengan pesan jelas dan tidak ada reservasi parsial.
- CHK-07 [MVP] Dua checkout bersamaan untuk stok terakhir: tepat satu berhasil.
- CHK-08 [MVP] Rate limit pembuatan order per IP dan captcha pada checkout.
- CHK-09 [MVP] Toko dapat ditutup lewat saklar store_open; saat tutup checkout ditolak dengan pesan dan banner.
- CHK-10 [MVP] Sebelum order dibuat, ringkasan checkout (di bawah Total) menjelaskan bahwa pembayaran lewat transfer bank manual dan kode unik ditambahkan ke total saat order dibuat, dengan rentang umum kode dari server (`unique_code_range` di GET /api/store: rentang utama dari setting, awal 101-999; rentang cadangan dan rekening tidak pernah dikirim). Tanpa data toko kalimat tampil tanpa angka. Nilai kode order itu sendiri tetap hanya di halaman order.
- CHK-11 [MVP] Tiap baris ringkasan checkout menampilkan foto kecil produk; keranjang lama tanpa jalur foto tetap tampil dengan placeholder.
- CHK-12 [MVP] Saat tarif ongkir dimuat, kurir reguler termurah dipilih otomatis (termurah dari semua bila tidak ada yang reguler) dan total langsung memakainya. Pilihan pembeli tidak ditimpa selama opsinya masih ada setelah ganti area atau pin; bila sudah tidak ada, dipilih ulang yang termurah. Server tetap memvalidasi (CHK-04).
- CHK-13 [MVP] Field kode pos disembunyikan bila area terpilih memberi kode pos 5 digit (nilainya tetap dikirim); tampil hanya bila area terpilih tidak punya kode pos valid, dengan validasi 5 digit. Sebelum area dipilih field tidak tampil dan tidak ada error kode pos.

## 4. Kapasitas harian (CAP)

- CAP-01 [MVP] Setting daily_order_cap (default 20).
- CAP-02 [MVP] Slot kuota diambil saat order dibuat (tanggal Asia/Jakarta) dan dilepas tepat sekali saat order EXPIRED; counter harian adalah satu-satunya sumber hitungan, bukan status order.
- CAP-03 [MVP] Jika kuota penuh, checkout ditolak dengan pesan "kuota hari ini penuh".
- CAP-04 [MVP] Order yang expired melepas slot kuota.
- CAP-06 [MVP] Order EXPIRED yang di-recover memindahkan tanggal kuotanya ke tanggal recover dan menambah counter hari itu; boleh melebihi batas (override admin, tercatat di audit log).
- CAP-05 [MVP] Dua checkout bersamaan pada slot terakhir: tepat satu berhasil.

## 5. Ongkir (SHP)

- SHP-01 [MVP] Akses ongkir lewat antarmuka ShippingProvider; implementasi awal Biteship. Mengganti provider tidak mengubah kode checkout.
- SHP-02 [MVP] Pencarian area tujuan (kecamatan/kode pos) di-proxy lewat server; API key tidak pernah sampai ke browser.
- SHP-03 [MVP] Berat yang dikirim ke API = jumlah gram kopi + tare kemasan (setting). Dimensi kardus (p x l x t) adalah setting dan ikut dikirim bila provider mendukung.
- SHP-04 [MVP] Asal pengiriman (area ID, alamat) adalah setting; order menyimpan snapshot asal dan tarif yang dipilih.
- SHP-05 [MVP] Hasil tarif di-cache untuk kombinasi (asal, tujuan, berat) dengan TTL yang dikonfigurasi.
- SHP-06 [MVP] Timeout API (default 5 detik) atau error: tampilkan tarif flat cadangan atau opsi konfirmasi manual via WhatsApp; checkout tidak terblokir total.
- SHP-07 [MVP] Ongkir pada order tidak berubah setelah order dibuat, walau setting asal berubah.
- SHP-08 [MVP] Owner menginput nomor resi dan kurir secara manual; status order menjadi SHIPPED.
- SHP-09 [P2] Membuat order pengiriman, pickup, dan cetak resi lewat Order API; webhook status pengiriman.
- SHP-10 [MVP] Kurir instan (Gojek/Grab): checkout meminta titik koordinat lewat pin peta; koordinat disimpan di order. Pin berlaku untuk area saat dibuat; ganti area menghapus pin. Pin harus berada di kota/kabupaten area tujuan (toleransi sekitar 10 km): pin di luar itu tidak dipakai di checkout dan order instan ditolak (bila server gagal mencari data area, hanya cek di browser yang berlaku); peta dibuka di kota area tersebut (keputusan owner 2026-12-25). Tarif instan tidak di-cache (selalu live).
- SHP-11 [MVP] Janji pengiriman adalah setting per kelas kurir: INSTANT (jendela jam, awal 08:00-14:00, hari kirim) dan REGULAR (cut-off, hari kirim). Waktu patokan adalah paid_at (saat admin menandai PAID). Di luar jendela, order dikirim pada hari kirim berikutnya. Ditampilkan di halaman produk dan checkout.
- SHP-12 [MVP] Dashboard admin menandai order PAID yang belum dikirim melewati janji tersebut.
- SHP-13 [MVP] Checkout menampilkan catatan bahwa berat paket sudah termasuk kemasan.
- SHP-14 [MVP] Tarif instan dibulatkan ke atas ke kelipatan setting instant_rounding (default Rp1.000). Selisih tarif aktual saat booking ditanggung pembeli melalui tarif yang sudah dikunci; tidak ada tagihan susulan.
- SHP-15 [MVP] Booking kurir instan dilakukan manual oleh admin lewat dashboard Biteship; admin mencatat kurir dan nomor resi/tautan tracking di sistem.
- SHP-16 [MVP] Sistem menghitung perkiraan hari kirim (est_ship_date) saat order dibuat dan menghitung ulang saat PAID; ditampilkan di checkout dan halaman order.

## 6. Diskon (DSC)

- DSC-01 [MVP] Tipe kode promo: persentase (dengan batas maksimal rupiah), potongan nominal tetap, subsidi ongkir.
- DSC-02 [MVP] Atribut: minimum belanja, periode aktif, kuota total, batas pemakaian per pembeli.
- DSC-03 [MVP] Validasi menolak kode yang nonaktif, di luar periode, di bawah minimum, atau kuota habis, dengan alasan spesifik.
- DSC-04 [MVP] Batas per pembeli memakai email ternormalisasi dan nomor HP ternormalisasi; kecocokan salah satunya dihitung sebagai pembeli yang sama. Alias Gmail (titik dan +suffix) dinormalisasi.
- DSC-05 [MVP] Pemakaian kuota dicatat saat order dibuat; saat order EXPIRED, kuota dan catatan pemakaian dikembalikan.
- DSC-08 [MVP] Order yang di-recover mengambil kembali pemakaian voucher (override batas, tercatat di audit log).
- DSC-06 [MVP] Diskon dibulatkan ke bawah dan tidak melebihi subtotal; subsidi ongkir tidak melebihi ongkir.
- DSC-07 [MVP] Preview diskon sebelum checkout dihitung server dengan fungsi yang sama dengan saat order dibuat.

## 7. Pembayaran manual (PAY)

- PAY-01 [MVP] Kode unik acak 101-999, ditambahkan terakhir setelah semua biaya final, dipilih dari kode yang tidak membuat nominal transfer bentrok dengan order aktif.
- PAY-02 [MVP] Constraint database: tidak ada dua order aktif (AWAITING_PAYMENT atau PAYMENT_REVIEW) dengan nominal transfer sama.
- PAY-03 [MVP] Jika semua kode di rentang habis, rentang diperluas otomatis (konfigurasi), atau order ditolak dengan pesan jelas bila tetap tidak ada.
- PAY-04 [MVP] Kode dipakai ulang setelah order PAID atau EXPIRED (nominal tidak lagi aktif).
- PAY-05 [MVP] Order punya batas bayar 24 jam (setting payment_ttl_hours).
- PAY-06 [MVP] Halaman order menampilkan rekening tujuan, nominal tepat, tombol salin nominal, dan hitung mundur batas bayar.
- PAY-07 [MVP] Admin mencari order berdasarkan nominal tepat dan melihat daftar order menunggu bayar.
- PAY-08 [MVP] Admin menandai LUNAS (approve) mencatat waktu dan aktor; order menjadi PAID dari AWAITING_PAYMENT atau PAYMENT_REVIEW; reservasi menjadi sold.
- PAY-09 [MVP] Jika satu nominal cocok lebih dari satu order (mis. order expired lama), admin diberi peringatan.
- PAY-10 [MVP] Order EXPIRED yang menerima transfer telat: admin dapat recover (jika stok masih ada, jadi PAID; slot kuota harian dan voucher diambil ulang sesuai CAP-06 dan DSC-08) atau menandai REFUND_REQUIRED. REFUND_REQUIRED hanya dapat dicapai dari EXPIRED.
- PAY-11 [MVP] Refund dicatat manual oleh admin (status REFUNDED dengan catatan).
- PAY-12 [P2] Pembeli mengunggah bukti transfer; hash file dicek duplikasi.
- PAY-13 [MVP] Tombol "Saya sudah bayar" pada order AWAITING_PAYMENT mengubah status menjadi PAYMENT_REVIEW (label "Sedang dicek") dan mencatat payment_claimed_at, nama pengirim (opsional), dan waktu transfer (opsional). Pada order EXPIRED tombol hanya membuat alert untuk jalur recover; status tetap. Order PAYMENT_REVIEW tampil paling atas di antrean admin.
- PAY-14 [MVP] Batas klaim: maksimal 3 klaim per order, jeda 10 menit antar klaim, dan rate limit per IP.
- PAY-15 [MVP] Klaim pertama memperpanjang expires_at sekali sebesar claim_extension_hours (default 6); klaim berikutnya (termasuk setelah undo atau setelah dikembalikan admin) tidak memperpanjang lagi. Order PAYMENT_REVIEW tetap menjadi EXPIRED bila melewati expires_at. Klaim pada order EXPIRED tidak mereservasi stok.
- PAY-17 [MVP] Undo klaim: dalam claim_undo_seconds (default 180) sejak klaim, pembeli dapat mengembalikan status ke AWAITING_PAYMENT. Hanya satu kali per order. Setelah jendela habis, atau bila admin sudah memproses order, tombol undo hilang dan permintaan undo ditolak.
- PAY-18 [MVP] Admin dapat mengembalikan PAYMENT_REVIEW ke AWAITING_PAYMENT dengan catatan (mis. "pembayaran belum ditemukan"); catatan tampil di halaman order. Admin dapat approve langsung dari AWAITING_PAYMENT maupun PAYMENT_REVIEW.
- PAY-16 [MVP] Dua order dengan isi, diskon, dan ongkir yang identik mendapat nominal transfer berbeda.

## 8. Order dan pelacakan (ORD)

- ORD-01 [MVP] Status: AWAITING_PAYMENT, PAYMENT_REVIEW, PAID, PROCESSING, SHIPPED, COMPLETED, EXPIRED, REFUND_REQUIRED, REFUNDED. Transisi di luar tabel di TRD ditolak.
- ORD-02 [MVP] Setiap transisi dicatat (dari, ke, aktor, catatan, waktu).
- ORD-03 [MVP] Scheduler berjalan berkala: order AWAITING_PAYMENT atau PAYMENT_REVIEW yang melewati batas menjadi EXPIRED, stok dilepas, kuota diskon dikembalikan, slot kuota harian dilepas; idempoten bila dijalankan dua kali.
- ORD-04 [MVP] Tidak ada pembatalan order oleh pembeli maupun admin. Stok, voucher, dan slot kuota hanya dilepas lewat expiry.
- ORD-05 [MVP] Halaman /track/{token}: token acak 256-bit; tampil status, item, nominal, resi. Alamat dan nomor HP dimasking; alamat tampil sebagai kecamatan/kota dan kode pos (kode pos saja bila nama area tidak didapat).
- ORD-06 [MVP] Order tidak dapat diakses dengan nomor order atau ID berurutan.
- ORD-07 [MVP] Order yang SHIPPED menjadi COMPLETED otomatis setelah N hari (setting) atau oleh admin.
- ORD-08 [MVP] Item order menyimpan snapshot nama, berat, dan harga; perubahan produk tidak mengubah order lama.
- ORD-09 [MVP] Nomor order berformat {PREFIX}-{YYMMDD}-{4 karakter acak} (contoh RST-261221-7KQ4), alfabet tanpa karakter ambigu (tanpa 0/O, 1/I), unik; prefix adalah setting.
- ORD-10 [MVP] Halaman "Cek Pesanan": nomor order + email (atau 4 digit terakhir HP) membuka halaman tracking. Salah nomor atau salah email menghasilkan pesan error yang sama; ada rate limit per IP.
- ORD-11 [MVP] Halaman tracking menampilkan timeline status dari log transisi, nominal tepat, resi, dan perkiraan hari kirim.
- ORD-12 [MVP] Admin dapat mengubah teks alamat order sebelum SHIPPED (bukan area tujuan atau koordinat); perubahan tercatat di audit log.

## 9. Notifikasi (NTF)

- NTF-01 [MVP] Email konfirmasi order: ringkasan, rekening, nominal tepat, batas bayar, link tracking.
- NTF-02 [MVP] Email pembayaran diterima.
- NTF-03 [MVP] Email pengiriman dengan kurir dan nomor resi.
- NTF-04 [MVP] Email order expired.
- NTF-05 [MVP] Kegagalan kirim email tidak membatalkan order; kegagalan dicatat dan bisa dikirim ulang oleh admin.
- NTF-06 [MVP] Domain email terverifikasi (SPF/DKIM) sebagai prasyarat go-live.
- NTF-07 [MVP] Alert ke admin (email atau Telegram) saat order baru dibuat.
- NTF-09 [MVP] Alert klaim bayar dikirim ke admin hanya setelah jendela undo berakhir dan order masih PAYMENT_REVIEW; klaim yang di-undo tidak mengirim alert.

## 10. Admin (ADM)

- ADM-01 [MVP] Login admin dengan email dan password; rate limit dan sesi aman; semua halaman admin butuh login. Tidak ada halaman daftar, tidak ada role: semua akun admin setara.
- ADM-02 [MVP] Layar admin dapat dipakai di layar HP.
- ADM-03 [MVP] Dashboard: order menunggu bayar, order perlu diproses, stok roasted per produk, kuota hari ini.
- ADM-04 [MVP] Kelola produk, varian, lot green, roast plan/batch, diskon, order, setting.
- ADM-05 [MVP] Setting yang bisa diubah: rekening, kota asal, tare kemasan, TTL bayar, kuota harian, shrink default, rest_days, store_open, banner/jadwal roast, tarif flat cadangan, janji pengiriman (cut-off, hari kirim, jam), dimensi kardus, nomor WhatsApp, nomor PIRT/izin edar.
  Banner pengumuman punya dua teks: `announcement` (tampil di /id) dan `announcement_en` (opsional, 0..500 karakter; tampil di /en bila terisi, jika kosong /en memakai `announcement`).
- ADM-06 [MVP] Aksi yang mengubah uang atau stok dicatat di audit log.
- ADM-07 [MVP] Akun admin dibuat lewat perintah CLI `server admin-create --email <email>`: email dinormalisasi (huruf kecil, trim) dan divalidasi, akun disimpan di database, dan password acak dibangkitkan (crypto/rand, minimal 20 karakter, tanpa karakter ambigu) lalu dicetak sekali ke terminal. Hanya hash argon2id yang disimpan; password tidak masuk log. Email yang sudah ada ditolak.
- ADM-08 [MVP] Perintah CLI `server admin-reset-password --email <email>` membangkitkan password baru dengan aturan yang sama dan mencabut semua sesi akun itu; email yang tidak ada ditolak.
- ADM-09 [MVP] Daftar di back-office memakai paging, pencarian, filter status, dan urutan di sisi server (database), bukan memuat semua baris. State ada di URL (bisa dibagikan, tahan reload dan tombol back). Ukuran halaman 10/20/50/100 (bawaan 20). Navigasi halaman memakai jendela angka (pertama, terakhir, tetangga halaman aktif) dan kotak "ke halaman" untuk daftar panjang. Halaman di luar jangkauan menawarkan halaman terakhir. Daftar yang bisa mencapai puluhan ribu baris (order, ledger stok) beralih ke keyset (cursor) bila offset mulai lambat.
- ADM-10 [MVP] Sidebar admin bisa dilipat menjadi ikon; pilihan tersimpan di browser; label tetap tersedia untuk pembaca layar dan tooltip; blok akun (bahasa, lihat toko, keluar) tetap terlihat di layar pendek; di HP memakai menu buka-tutup.

## 11. Non-fungsional

- NFR-01 [MVP] Halaman publik memakai HTTPS.
- NFR-02 [MVP] Backup database harian ke penyimpanan di luar VPS; prosedur restore teruji.
- NFR-03 [MVP] Monitoring uptime dan alert saat situs mati.
- NFR-04 [MVP] Secret tidak pernah ada di repo atau log; data pribadi tidak muncul di log.
- NFR-05 [MVP] Halaman publik pertama dimuat cepat pada koneksi seluler (gambar dioptimasi).
- NFR-06 [MVP] Halaman kebijakan: pengembalian, syarat dan ketentuan, privasi, kontak.
- NFR-07 [MVP] Tombol WhatsApp (nomor dari setting) tersedia di semua halaman publik.
- NFR-08 [MVP] Halaman produk dan email order menampilkan berat bersih, instruksi penyimpanan, dan nomor PIRT/izin edar bila diisi. Roast date tercantum di label kemasan (CAT-04). Kewajiban hukumnya perlu dicek owner ke instansi terkait.

## Bahasa (I18N)

- I18N-01 [MVP] Seluruh antarmuka (toko dan admin) tersedia dalam dua bahasa: Inggris (bawaan) dan Indonesia. Kamus bertipe, sehingga kunci kedua bahasa selalu sama dan tiap teks punya placeholder yang sama. Konten produk (nama, deskripsi, resep) satu bahasa sampai ada keputusan terjemahan konten.
- I18N-02 [MVP] Toko memakai awalan URL bahasa (`/en`, `/id`). URL tanpa awalan diarahkan ke bahasa yang diingat (cookie `lang`) atau Inggris. Pengalih bahasa menjaga halaman dan filter. Admin memakai cookie yang sama dan berganti seketika. Format angka dan harga mengikuti bahasa.
- I18N-03 [MVP] SEO multibahasa: canonical per bahasa, hreflang antar terjemahan dengan `x-default` Inggris, sitemap dengan alternates, `inLanguage` di JSON-LD, dan `og:locale`.

## Blog (BLG)

Tujuan: konten yang bisa diindeks mesin pencari dan dibaca agen AI. Konten kemungkinan besar dibuat dengan bantuan AI, jadi aturan penulisan dan validasi harus eksplisit dan terbaca mesin. Satu bahasa per post.

- BLG-01 [P2] Post punya: judul, slug unik, ringkasan, deskripsi meta (maks 160 karakter), `lang` (`en`/`id`), penulis, gambar sampul dengan teks alt, isi Markdown (CAT-12), slug produk terkait (opsional), daftar FAQ (opsional), `published_at`, `updated_at`. URL publik `/{lang}/blog/{slug}`; daftar di `/{lang}/blog` dengan paging dan state di URL.
- BLG-02 [P2] Post berstatus DRAFT atau PUBLISHED. Draf tidak tampil di publik (404), tidak masuk sitemap, RSS, atau `llms.txt`. Post yang dibuat dari impor/AI selalu masuk sebagai DRAFT; hanya admin yang menerbitkan.
- BLG-03 [P2] Validasi di backend dengan error terstruktur (kode, field, pesan) agar penulis atau AI bisa memperbaiki sendiri: tanpa raw HTML, tepat satu judul (H1 = judul post, tidak diulang di isi), hierarki heading tidak loncat, tiap gambar punya alt, deskripsi meta dalam batas, slug unik dan URL-safe, tautan internal ke produk mengarah ke slug yang ada.
- BLG-04 [P2] Rendering Markdown di backend (goldmark, mode aman bawaan: tanpa raw HTML, URL `javascript:` disaring). Test XSS wajib: payload skrip, atribut event, dan URL berbahaya tidak muncul di HTML hasil.
- BLG-05 [P2] Halaman post memuat JSON-LD `BlogPosting` (penulis, `datePublished`, `dateModified`, `inLanguage`, gambar) yang cocok dengan isi halaman; `FAQPage` hanya bila FAQ tampil di halaman. Memuat canonical, Open Graph, breadcrumb, dan tautan ke produk terkait.
- BLG-06 [P2] Sitemap memuat post terbit dengan `lastmod`; ada RSS per bahasa; `llms.txt` mencantumkan post terbit; tiap post punya versi `text/markdown` (`/{lang}/blog/{slug}.md`) berisi isi yang sama.
- BLG-07 [P2] Admin: daftar post (tab status, pencarian, paging sesuai ADM-09), editor WYSIWYG (Markdown), dan impor Markdown dengan front matter yang divalidasi sama seperti BLG-03. Endpoint dengan token API untuk AI ditunda sampai ada keputusan keamanan kredensial.
- BLG-08 [P2] `docs/blog-authoring.md` adalah kontrak penulisan yang bisa ditempel ke prompt AI: skema field, aturan BLG-03, struktur artikel (jawaban di awal, heading deskriptif, tautan produk), dan larangan (klaim tak terverifikasi, konten massal tanpa nilai tambah sesuai kebijakan spam Google). Dokumen ini diuji: contoh valid lolos validasi, contoh tiap pelanggaran ditolak dengan kode yang tepat.

## 12. Kasus tepi yang wajib diuji (ringkas)

- E-01 Dua checkout bersamaan untuk stok atau slot kuota terakhir.
- E-02 Dua order aktif akan menghasilkan nominal sama.
- E-03 Transfer telat setelah expired, dan stok sudah habis.
- E-04 Double-click Buat Pesanan (idempotensi).
- E-05 Alias email dan format HP berbeda untuk batas diskon.
- E-06 Order expired mengembalikan stok, kuota diskon, dan slot harian tepat sekali.
- E-07 API ongkir timeout atau error.
- E-08 Berat total mendekati batas pembulatan kurir.
- E-09 Batch selesai dengan berat roasted melebihi berat green (ditolak).
- E-10 Client mengirim harga, ongkir, atau diskon yang dimanipulasi.
- E-11 Akses tracking dengan token salah atau nomor order.
- E-12 Perubahan setting asal, tare, atau harga tidak mengubah order lama.
- E-14 Dua order identik dibuat bersamaan: nominal transfer berbeda.
- E-15 Klik "Saya sudah bayar" berulang atau dari banyak IP: batas klaim dan perpanjangan satu kali berlaku.
- E-18 Undo pada detik ke-179 berhasil, detik ke-181 ditolak, undo kedua ditolak, undo setelah admin approve ditolak, dan klaim yang di-undo tidak mengirim alert.
- E-16 Order instan dibayar di luar jendela jam: est_ship_date jatuh pada hari kirim berikutnya.
- E-17 Order EXPIRED di-recover pada hari berbeda: kuota hari recover bertambah, voucher diambil ulang.
- E-13 Dua batch dari lot yang sama dibuat bersamaan dan totalnya melebihi sisa lot: tepat satu berhasil.
