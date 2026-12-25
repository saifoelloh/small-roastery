# Catatan UX: portal, admin, dan keterbacaan mesin

Hasil riset (lima toko kopi: A Roastworks, Onward, NiR, Panna, SEY; panduan admin Shopify/Polaris; dokumentasi Google untuk merchant listing) dan keputusan yang diambil.

## Portal pembeli
- Beranda adalah landing (cerita, pilihan cara seduh, kopi pilihan, kenapa belanja, cara pesan, FAQ), bukan daftar produk. Katalog ada di `/{lang}/coffee`.
- Panna menyebut nomor resi dilihat lewat akun (sign up, login). Itu bahan keputusan akun pelanggan di bawah.

## Aturan visual & UI (storefront)
Supaya halaman baru tidak jatuh ke pola template generik.
- Tiga peran font, jangan dicampur: `font-serif` (Newsreader) untuk judul dan nama kopi; `font-sans` (DM Sans) untuk body dan UI; `font-mono tabular-nums` (IBM Plex Mono) untuk data teknis: origin/proses, berat gram, harga, jumlah facet, nomor langkah `01`–`04`.
- Anti card-itis: kotak kartu (`bg-white` + `rounded-2xl`) hanya untuk item yang bisa diklik/dibeli atau panel kontrol utama. Section informasional (Why shop here, How to order, FAQ) tanpa kotak: grid terbuka, `border-t border-sand` (hairline 1px), ruang kosong lega.
- Ikon hanya bila membawa arti: aksi (navigasi, filter, salin, tutup) atau pengganti label data (origin, proses, rest, kurir, bank) disertai nilainya. Tidak ada ikon hiasan di daftar keunggulan atau langkah order. Ikon tanpa teks: lihat NFR-13. Satu gaya garis, satu ukuran per konteks.
- Ringkas dulu: satu informasi tampil sekali; yang jarang dibaca dilipat; aksi utama tidak tertutup penjelasan (NFR-13).
- Semua section storefront memakai lebar container yang sama: `max-w-5xl`.
- Warna: palet `cream`, `sand`, `bean`, `muted`, `clay`, `clay-dark` sudah lolos WCAG; `surface` (`#f2ece2`) untuk latar netral gambar. Fokus keyboard: `:focus-visible` global (outline clay 2px). Target sentuh minimal 44x44px.

## Admin
- Beranda admin menjawab "apa yang perlu dikerjakan sekarang" (daftar langkah dari data nyata), bukan grafik.
- Navigasi sidebar berbasis tugas dan bergrup: Katalog, Stok & roasting, Penjualan, Toko. Modul yang belum ada tampil nonaktif berlabel "Segera" agar alur kerja utuh terlihat.
- Daftar memakai tab status dan pencarian; form dibagi per bagian dengan tombol simpan yang selalu terlihat di HP.
- Daftar pesanan bertab status, pencarian nominal/nomor/email, dan detail pesanan satu layar.

## SEO dan AI
- Google: structured data tidak wajib untuk AI search, tapi `Product`/`ProductGroup` + `Offer` (harga, IDR, availability) di HTML awal tetap jalur paling andal agar harga dan stok terbaca mesin. Isi markup harus sama dengan yang tampil.
- `llms.txt` hanyalah usulan (bukan standar) dan diabaikan Google Search; dibuat karena murah dan dibaca beberapa agen AI.
- Halaman pencarian tidak diindeks; kanonik ke `/{lang}/coffee`.

## Yang dipangkas (audit 2026-12-25, 390 px)

- Produk: tombol tambah jauh di bawah lipatan; rasa, seduh, dan rest tampil tiga kali (deskripsi, daftar tebal, tabel). Urutan baru: foto lebih pendek, nama, label data, ukuran + jumlah + tombol, lalu "Tentang kopi ini" dan "Resep" terlipat.
- Checkout: bantuan di hampir tiap field, penjelasan bayar lima baris, dua kalimat soal captcha.
- Footer: janji kirim satu paragraf panjang di tiap halaman; jadi dua baris berikon.
- Katalog sudah cukup ringkas.
- Belum difoto: keranjang, halaman order, admin.

## Umpan balik dan gerak

Aturan: PRD NFR-09..11 dan SHP-17. Versi pertama, urut dampak:

| Interaksi | Yang terlihat |
| --- | --- |
| Tambah ke keranjang | Label tombol jadi "Masuk keranjang" sekitar 1,5 detik, angka keranjang bertambah, pesan mengambang di bawah dengan tautan keranjang. Sukses biasa hilang sendiri setelah 5 detik; "hanya N yang ditambahkan" menetap sampai ditutup |
| Jumlah mentok stok | Tombol + mati, sebabnya tertulis di dekatnya |
| Cari area | Petunjuk huruf, "Mencari…", jumlah hasil, kosong, gagal (SHP-17) |
| Buat Pesanan | Tombol sibuk seketika; galat diringkas di atas tombol, isian utuh. Tanpa jawaban 10 detik: "Belum ada jawaban", tombol aktif lagi, kirim ulang memakai Idempotency-Key yang sama |
| Saya sudah bayar | Tombol sibuk, lalu status dan batas waktu baru |
| Salin nominal atau tautan | "Tersalin" di tombolnya |
| Aksi admin | Konfirmasi untuk lunas dan refund; baris berubah dan ada pesan hasil |

Pesan mengambang tidak menutupi tombol WhatsApp atau area aman HP, dan diumumkan ke pembaca layar tanpa memindahkan fokus. Tidak ada skeleton berkilau, animasi lonceng, atau library animasi.

## Dua bahasa
- Toko: `/en` dan `/id` (Inggris bawaan). URL tanpa awalan diarahkan ke bahasa yang diingat atau Inggris. Admin berbagi cookie `lang` yang sama.
- Teks antarmuka ada di `frontend/lib/i18n/{en,id}.ts`; tipe memaksa kedua kamus punya kunci yang sama. Konten produk (nama, deskripsi, resep) masih satu bahasa; menerjemahkannya butuh kolom tambahan dan keputusan owner.

## Strategi paging
- Backend yang memotong data (`LIMIT/OFFSET`, `count`, ringkasan terpisah), frontend hanya meminta satu halaman. Query dan state ada di URL.
- Nomor halaman memakai jendela: halaman pertama, terakhir, dan tetangga halaman aktif, sisanya `…`. Maksimal 7 slot untuk 1.000 halaman. Untuk loncat jauh ada kotak "ke halaman" (muncul bila halaman > 7). Di HP hanya "Halaman X dari Y".
- Semua daftar memakai offset; keyset ditunda.
- Halaman di luar jangkauan tidak kosong tanpa penjelasan: ada pesan dan tautan ke halaman terakhir.

## Keputusan terbuka: akun pelanggan
PRD sekarang guest-only (permintaan awal owner). Usulan bila ingin akun: opsional, tidak pernah wajib saat checkout; login tanpa password (tautan atau kode lewat email, jadi tidak ada password untuk disimpan atau di-reset); manfaat: riwayat pesanan, alamat tersimpan, checkout lebih cepat; pesanan tamu dengan email yang sama otomatis tertaut saat verifikasi. Perlu keputusan owner sebelum dikodekan (mengubah BRD/PRD dan kontrak API).

## Checklist QA visual: checkout, pembayaran, dan pelacakan

Dipakai QA visual agent untuk menilai screenshot. Tiap item lulus atau gagal dengan bukti screenshot. Sumber: PRD v0.13, TRD v0.5, `backend/api/openapi.yaml`, dan aturan visual di atas. Item bertanda **ASUMSI** belum punya dasar di PRD; owner perlu memutuskan sebelum dipakai untuk menilai gagal.

### Route yang dipakai

- Checkout: `/{lang}/checkout` (sudah ditautkan dari cart).
- Pembayaran dan tracking: `/{lang}/order/{token}`. Satu route (ORD-05). Bagian pembayaran tampil saat AWAITING_PAYMENT, PAYMENT_REVIEW, atau EXPIRED; timeline dan resi tampil di state setelahnya.
- Cek Pesanan: `/{lang}/cek-pesanan` (ORD-10).

### Konvensi lintas halaman

- Lebar yang dinilai: 320, 390, dan 1280 px. Di 320 dan 390 tidak ada scroll horizontal.
- Tipografi: `font-serif` untuk judul; `font-sans` untuk UI; `font-mono tabular-nums` untuk harga, gram, nominal transfer, dan nomor order (ASUMSI untuk nomor order).
- Target sentuh minimal 44x44 px (`min-h-11`); tombol utama `min-h-12` seperti cart.
- Kontras memakai palet yang sudah lolos WCAG (bean, muted, clay di atas cream). Teks muted di atas `sand` dianggap gagal.
- Kotak (`bg-white rounded-2xl`) hanya untuk panel utama. Field dan section memakai hairline `border-t border-sand`.
- Fokus keyboard `:focus-visible` (outline clay 2px) terlihat di screenshot.
- Locale `/en` dan `/id` keduanya diuji. Teks `id` lebih panjang; tidak boleh terpotong atau bertumpuk di 320.

### Halaman 1: Checkout (`/{lang}/checkout`)

Checklist (14 item):
1. Urutan dari atas: judul, banner status toko (jika ada), 01 Pemesan, 02 Alamat, 03 Pengiriman, catatan, captcha, tombol Buat Pesanan. Di 1280 ringkasan ada di kanan dan sticky. Di 390 dan 320 ringkasan ada di atas tombol submit. Tidak ada elemen yang tertutup.
2. Di 1280 layout dua kolom `lg:grid-cols-[1fr_20rem]` dalam `max-w-5xl`, seperti cart. Di 390 dan 320 satu kolom tanpa scroll horizontal.
3. Nomor section 01, 02, 03 memakai `font-mono`. Header section tanpa ikon dekoratif. Section dipisah `border-t border-sand`, bukan kotak per section (ASUMSI: section bernomor dipakai di checkout).
4. Setiap field punya label terlihat, bukan hanya placeholder. Field: Nama, WhatsApp, Email, Alamat lengkap; Kode pos hanya tampil bila area terpilih tidak punya kode pos 5 digit (CHK-13).
5. Field WhatsApp memakai `type="tel"` dan helper "08xx atau +62" terlihat. Pesan error muncul di bawah field dan menyebut field yang salah.
6. Pencarian area mengikuti SHP-17. Hasil maksimal 20 baris; tiap baris menampilkan nama, kota, provinsi, dan kode pos.
7. Pengiriman: radio group dengan legend. Kurir reguler termurah sudah terpilih saat tarif muncul (CHK-12). Tiap opsi menampilkan kurir + layanan, kelas (INSTANT atau REGULAR), biaya dalam mono, perkiraan hari kirim, dan etd. Teks janji kirim per kelas (jendela jam untuk INSTANT, cut-off untuk REGULAR) ada di dalam opsi, bukan di footnote (SHP-11, SHP-16).
8. Catatan "berat sudah termasuk kemasan" (SHP-13) terlihat di section pengiriman tanpa perlu diklik.
9. Opsi tarif cadangan (`is_fallback`) diberi label dari setting. Jika `need_manual_confirmation` true, tampil tombol WhatsApp dan submit tidak aktif (SHP-06).
10. Voucher: input dan tombol "Pakai" (min 44 px). Kode valid menambah baris diskon di ringkasan. Kode tidak valid menampilkan alasan spesifik sesuai DSC-03: tidak ada, nonaktif, belum mulai, kedaluwarsa, di bawah minimum, kuota habis, atau batas pemakaian.
11. Ringkasan: daftar item (foto kecil, nama, gram, qty, total baris; CHK-11), subtotal, diskon (tidak tampil jika 0), ongkir, total. Tidak ada baris kode unik di checkout (ASUMSI). Di bawah total ada kalimat cara bayar: transfer bank manual dan kode unik (rentang umum dari server) ditambahkan saat order dibuat (CHK-10).
12. Captcha: slot berlabel di atas tombol submit. Submit tidak aktif sebelum token captcha ada (ASUMSI). Dalam mode fake, slot menampilkan placeholder bertulisan, bukan area kosong.
13. Tombol "Buat Pesanan" lebar penuh di mobile, `min-h-12`. Saat submit: tombol tidak aktif, status loading tampil, dan klik kedua tidak membuat pesanan kedua (E-04, CHK-05).
14. State error dan kosong: banner toko tutup (CHK-09); "kuota hari ini penuh" (CAP-03); daftar kekurangan stok dengan nama produk dan sisa (out_of_stock); "coba lagi dalam N detik" (rate_limited). Keranjang kosong: form tidak tampil, ada pesan dan tautan ke `/coffee`. Tanpa JS: pesan "perlu JavaScript" tampil dan layout tidak rusak. Baris melebihi stok ditandai dengan jumlah yang masih muat dan tombol Buat Pesanan mati sampai disesuaikan (CHK-14).

Screenshot yang diambil:
- 1280, normal, form terisi sebagian, dua kolom.
- 390, normal, scroll sampai ringkasan dan tombol.
- 320, normal, pilihan pengiriman terbuka.
- 390, pencarian area dengan hasil dan dengan hasil kosong.
- 390, voucher invalid (satu alasan) dan voucher valid.
- 390, error submit: kuota penuh dan kekurangan stok.
- 1280, banner toko tutup dengan tombol submit tidak aktif.
- 390, `/id`, semua label dan pesan error (cek teks tidak terpotong).
- 1280, keranjang kosong.

Tidak boleh tampil di checkout: rekening bank, nilai kode unik sebuah order (hanya penjelasan dan rentang umumnya, CHK-10), API key atau token, koordinat mentah, ID internal, data pembeli lain, atau angka kuota harian selain pesan penuh.

### Halaman 2: Konfirmasi pembayaran (`/{lang}/order/{token}`, state AWAITING_PAYMENT, PAYMENT_REVIEW, EXPIRED)

Checklist (14 item):
1. Di atas: nomor order (mono) dan badge status. Badge "Menunggu pembayaran" untuk AWAITING_PAYMENT, "Sedang dicek" untuk PAYMENT_REVIEW, "Kedaluwarsa" untuk EXPIRED (ORD-11).
2. Nominal transfer tepat adalah elemen paling besar di section pembayaran, `font-mono tabular-nums`, dan terlihat tanpa scroll di 390x844.
3. Rincian di bawah nominal: subtotal, diskon (jika ada), ongkir, kode unik. Subtotal − diskon + ongkir + kode unik sama dengan nominal transfer. Kode unik diberi label jelas dan bukan dihitung sebagai pendapatan (PRD: nominal_transfer).
4. Rekening tujuan: tiap rekening menampilkan bank, nomor rekening (mono), dan atas nama. Maksimal 5 rekening dalam satu daftar.
5. Tombol "Salin nominal" ada di dekat nominal, min 44 px, dan memberi umpan balik "Tersalin" yang terlihat (PAY-06).
6. Batas bayar: "Bayar sebelum" dalam tanggal dan jam WIB (Asia/Jakarta) dan sisa waktu hitung mundur. Countdown tidak menampilkan angka negatif.
7. Tombol "Saya sudah bayar" adalah aksi utama, di bawah rekening. Tidak ada isian apa pun (PAY-13).
8. Setelah klaim: status berubah ke "Sedang dicek" dan tombol klaim berubah. Tombol "Batalkan klaim" (undo) tampil dengan sisa waktu selama `claim_undo_seconds` (PAY-17).
9. Undo hilang setelah jendela habis atau setelah admin memproses order, dan tidak muncul lagi setelah dipakai sekali (PAY-17).
10. Setelah klaim pertama tampil keterangan batas bayar diperpanjang (`claim_extension_hours`), dengan jam baru (PAY-15) (ASUMSI: teks keterangan).
11. Batas klaim: setelah 3 klaim, tombol tidak aktif dengan alasan terlihat. Saat jeda 10 menit belum habis, tampil "bisa klaim lagi pukul hh:mm" (PAY-14).
12. Catatan admin (`admin_note`, PAY-18) tampil sebagai blok terpisah di atas aksi, dengan label "Catatan admin". Blok tidak tampil jika catatan kosong.
13. State EXPIRED: badge "Kedaluwarsa", tidak ada countdown dan rekening tidak tampil; tombol klaim untuk transfer terlambat tetap ada (PAY-13) beserta kontak WhatsApp.
14. Layout 320: nominal mono tidak melebihi lebar layar, label rekening tidak terpotong, dan tombol klaim tetap min 44 px.

Screenshot yang diambil:
- 390x844, AWAITING_PAYMENT, di atas tanpa scroll (nomor order, status, nominal).
- 390, AWAITING_PAYMENT, scroll ke rekening dan tombol salin.
- 390, setelah klaim (PAYMENT_REVIEW) dengan undo aktif.
- 390, PAYMENT_REVIEW dengan undo sudah habis.
- 390, klaim ke-3 (tombol tidak aktif, alasan tampil).
- 390, EXPIRED.
- 390, catatan admin tampil (PAYMENT_REVIEW dikembalikan ke AWAITING_PAYMENT).
- 320, AWAITING_PAYMENT.
- 1280, AWAITING_PAYMENT dengan rincian dan rekening.
- 390, `/id`, AWAITING_PAYMENT dan PAYMENT_REVIEW.

Tidak boleh tampil di halaman pembayaran: order pembeli lain, nominal atau rekening milik order lain, email atau nomor admin, ID internal, dan token dalam teks yang terlihat selain URL.

### Halaman 3: Tracking (`/{lang}/order/{token}`, state PAID sampai COMPLETED)

Checklist (13 item):
1. Status terbaru paling atas dengan label, lalu nomor order (mono) dan perkiraan hari kirim "Perkiraan kirim: {tanggal}" (ORD-11, SHP-16).
2. Timeline vertikal dari log transisi, urut waktu. Tiap entri menampilkan label status dan waktu WIB. Tidak ada ikon dekoratif; titik penanda boleh (ASUMSI: urutan lama ke baru).
3. Timeline hanya memuat transisi dari log. Status yang belum dicapai tidak tampil sebagai langkah abu-abu kosong (ASUMSI).
4. Resi: jika shipment ada, tampil kurir, layanan, nomor resi (mono, bisa dipilih teks), dan waktu kirim. Jika belum ada, tampil "Resi belum tersedia" (ORD-11).
5. Item: nama, gram, qty, total baris. Nominal: subtotal, diskon (jika ada), ongkir, total transfer, dan kode unik tampil dalam satu rincian (ASUMSI: rincian tetap tampil setelah bayar).
6. Data pengiriman masked: nama, nomor HP dengan hanya 4 digit terakhir terlihat, email dengan sebagian karakter disamarkan, dan alamat hanya kecamatan/kota dan kode pos tanpa nama jalan (ORD-05; format masking ASUMSI).
7. Kelas dan kurir pengiriman (INSTANT atau REGULAR, kurir, layanan, etd) tampil di section pengiriman.
8. State COMPLETED: timeline berakhir di "Selesai". State REFUND_REQUIRED dan REFUNDED punya label dan teks singkat (ASUMSI: label dan teks).
9. Loading: teks loading dengan `min-h` supaya layout tidak loncat saat data datang. Error jaringan: pesan dan tombol coba lagi.
10. Token tidak ada atau salah: halaman 404 dengan pesan yang sama untuk token acak dan order yang tidak ada (ORD-06, E-11). Rate limit 429: pesan terpisah.
11. Di 1280: `max-w-5xl`, status dan timeline di kiri, rincian item dan pengiriman di kanan (ASUMSI: dua kolom). Di 390 dan 320: satu kolom, urutan sama.
12. Di 320: nominal mono dan baris timeline tidak overflow; nomor resi panjang membungkus atau scroll dalam area sendiri, tidak melebarkan halaman.
13. Halaman memuat `robots` noindex (ASUMSI: PRD tidak menyebut; data pesanan pribadi).

Screenshot yang diambil:
- 390, PAID, di atas (status, perkiraan kirim).
- 390, PROCESSING, timeline penuh.
- 390, SHIPPED dengan resi terisi.
- 390, SHIPPED tanpa resi (ASUMSI: cek hanya jika state ini ada di data).
- 390, COMPLETED.
- 390, REFUNDED atau REFUND_REQUIRED (ASUMSI: label).
- 1280, SHIPPED, dua kolom.
- 320, SHIPPED dengan resi panjang dan rincian item.
- 390, 404 untuk token salah.
- 390, `/id`, PAID dan SHIPPED.

Tidak boleh tampil di tracking: alamat jalan, nomor HP penuh, email penuh, nama admin atau aktor, ID internal, rekening bank (ASUMSI: disembunyikan setelah bayar), order pembeli lain, atau token di teks yang terlihat.

### Halaman 4: Cek Pesanan (`/{lang}/cek-pesanan`)

Checklist (12 item):
1. Judul "Cek Pesanan" (`font-serif`) dan satu kalimat petunjuk: nomor order ada di email konfirmasi.
2. Field nomor order berlabel. Placeholder berisi contoh format `RST-YYMMDD-XXXX` (ASUMSI: contoh pakai prefix tanpa nomor nyata).
3. Pilihan verifikasi berupa radio atau segmented control: "Email" atau "4 digit terakhir HP". Hanya satu field verifikasi tampil sesuai pilihan (ORD-10; ASUMSI bentuk kontrol).
4. Tombol "Cek Pesanan" `min-h-12`, lebar penuh di mobile. Saat submit: loading tampil dan tombol tidak aktif.
5. Salah nomor dan salah email/HP menampilkan pesan error yang sama persis, teks dan posisinya sama di kedua kasus (ORD-10, E-11). Screenshot dua kasus dibandingkan.
6. Pesan error tidak menyebut field mana yang salah dan tidak mengatakan apakah email terdaftar.
7. Rate limit (429) menampilkan pesan berbeda dari pesan salah data, dengan instruksi tunggu sebentar (ASUMSI: teks).
8. Validasi sisi klien untuk format (nomor order kosong, email tidak valid, 4 digit bukan angka) menampilkan pesan di bawah field. Pesan ini tidak mengungkap apakah data ada.
9. Sukses: halaman pindah ke tracking `/{lang}/order/{token}`. Halaman cek pesanan tidak menampilkan daftar hasil di dirinya sendiri.
10. Urutan fokus keyboard: nomor order, pilihan verifikasi, field verifikasi, tombol. Fokus terlihat (outline clay 2px). Enter pada field mengirim form.
11. Di 1280 form dalam `max-w-5xl` tapi kolom input tidak melebar penuh (ASUMSI: lebar sempit, sekitar 28rem). Di 320 input dan label tidak terpotong.
12. Tanpa JS: form tetap bisa dikirim (ASUMSI: form server-side). Jika tidak, pesan "perlu JavaScript" tampil.

Screenshot yang diambil:
- 390, form kosong.
- 390, error validasi format.
- 390, error salah data (email) dan error salah nomor, untuk dibandingkan teksnya.
- 390, rate limit 429.
- 390, pilihan verifikasi HP (4 digit) dengan field terbuka.
- 1280, form kosong.
- 320, form dengan pesan error.
- 390, `/id`, form dan pesan error.

Tidak boleh tampil di cek pesanan: daftar pesanan, petunjuk yang membedakan nomor salah dari email salah, nomor order nyata sebagai contoh, dan data pembeli.

## Keputusan turunan (A1..A30)

Semula asumsi; dicocokkan dengan aplikasi 2026-12-25 dan berlaku sebagai keputusan, kecuali diubah owner. Tag "ASUMSI" di checklist merujuk ke daftar ini.

- A1. Tracking dan pembayaran di satu route `/{lang}/order/{token}` (ORD-05).
- A2. Cek Pesanan di `/{lang}/cek-pesanan` (ORD-10).
- A3. Masking: HP tampil 4 digit terakhir; email disamarkan sebagian; alamat hanya kecamatan/kota dan kode pos.
- A4. Halaman tracking `robots` noindex.
- A5. Rekening bank disembunyikan setelah pembayaran (PAID dan seterusnya). OpenAPI mengembalikannya di semua state.
- A6. PAYMENT_REVIEW tetap menampilkan rekening dan nominal.
- A7 (diputuskan). EXPIRED: rekening tidak tampil; tombol klaim terlambat tetap ada (PAY-13).
- A8. Nilai kode unik tidak tampil di checkout; di sana hanya penjelasan dan rentang umumnya (CHK-10). Nilainya ada di halaman pembayaran setelah order dibuat.
- A9. Submit checkout tidak aktif sebelum token captcha ada; dalam mode fake tampil placeholder.
- A10. Ringkasan checkout memakai panel kotak (seperti cart); section form memakai hairline.
- A11. Section checkout diberi nomor 01–03 dalam mono.
- A12. Field catatan (`note`, openapi) tampil sebagai field opsional.
- A13. Kontrol pin muncul setelah area dipilih (tarif instan butuh koordinat); koordinat hanya dikirim untuk order instan dan tidak ditampilkan sebagai angka.
- A14. Ringkasan di mobile ditaruh di atas tombol submit, bukan sticky.
- A15. Waktu WIB; tanggal kirim dengan nama hari ("Rabu, 23 Des 2026").
- A16. Label status: lihat ORD-11.
- A17. Timeline urut dari lama ke baru; aktor (SYSTEM, BUYER, ADMIN) tidak ditampilkan.
- A18. "Batalkan klaim" dengan hitung mundur undo; jeda klaim ditampilkan sebagai jam.
- A19. Setelah klaim pertama, teks batas diperpanjang ditampilkan dengan jam baru.
- A20. Voucher dapat dipreview sebelum email dan HP diisi (validate memakai field opsional).
- A21. Jika tarif tidak ada dan `need_manual_confirmation` true, submit tidak aktif dan tombol WhatsApp menggantikannya.
- A22. Setelah submit gagal, ringkasan error dan fokus pindah ke ringkasan (aksesibilitas).
- A23. Toko tutup: submit tidak aktif, bukan klik lalu error.
- A24. Hitung mundur HH:MM:SS.
- A25. Cek Pesanan memakai radio atau segmented control, bukan tab.
- A26. Cek Pesanan tetap berfungsi tanpa JS (form server-side).
- A27. Tracking: status PAID dan seterusnya menampilkan rincian nominal lengkap termasuk kode unik.
- A28. Tracking: dua kolom di 1280 (status dan timeline kiri, rincian kanan).
- A29. Tracking: nomor order memakai mono (ASUMSI di konvensi).
- A30. Tracking: state SHIPPED tanpa resi mungkin tidak terjadi; screenshot hanya bila data ada.
