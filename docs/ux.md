# Catatan UX: portal, admin, dan keterbacaan mesin

Hasil riset (lima toko kopi: A Roastworks, Onward, NiR, Panna, SEY; panduan admin Shopify/Polaris; dokumentasi Google untuk merchant listing) dan keputusan yang diambil.

## Portal pembeli
- Beranda adalah landing (cerita, pilihan cara seduh, kopi pilihan, kenapa belanja, cara pesan, FAQ), bukan daftar produk. Katalog ada di `/{lang}/coffee`.
- Panna menyebut nomor resi dilihat lewat akun (sign up, login). Itu bahan keputusan akun pelanggan di bawah.

## Admin
- Beranda admin menjawab "apa yang perlu dikerjakan sekarang" (daftar langkah dari data nyata), bukan grafik.
- Navigasi sidebar berbasis tugas dan bergrup: Katalog, Stok & roasting, Penjualan, Toko. Modul yang belum ada tampil nonaktif berlabel "Segera" agar alur kerja utuh terlihat.
- Daftar memakai tab status dan pencarian; form dibagi per bagian dengan tombol simpan yang selalu terlihat di HP.
- Berikutnya (saat modulnya ada): daftar pesanan dengan tab Belum bayar / Perlu dicek / Perlu dikirim, pencarian global (nominal, nomor pesanan, email), halaman detail pesanan satu layar.

## SEO dan AI
- Google: structured data tidak wajib untuk AI search, tapi `Product`/`ProductGroup` + `Offer` (harga, IDR, availability) di HTML awal tetap jalur paling andal agar harga dan stok terbaca mesin. Isi markup harus sama dengan yang tampil.
- `llms.txt` hanyalah usulan (bukan standar) dan diabaikan Google Search; dibuat karena murah dan dibaca beberapa agen AI.
- Halaman pencarian tidak diindeks; kanonik ke `/kopi`.

## Dua bahasa
- Toko: `/en` dan `/id` (Inggris bawaan). URL tanpa awalan diarahkan ke bahasa yang diingat atau Inggris. Admin berbagi cookie `lang` yang sama.
- Teks antarmuka ada di `frontend/lib/i18n/{en,id}.ts`; tipe memaksa kedua kamus punya kunci yang sama. Konten produk (nama, deskripsi, resep) masih satu bahasa; menerjemahkannya butuh kolom tambahan dan keputusan owner.

## Strategi paging
- Backend yang memotong data (`LIMIT/OFFSET`, `count`, ringkasan terpisah), frontend hanya meminta satu halaman. Query dan state ada di URL.
- Nomor halaman memakai jendela: halaman pertama, terakhir, dan tetangga halaman aktif, sisanya `…`. Maksimal 7 slot untuk 1.000 halaman. Untuk loncat jauh ada kotak "ke halaman" (muncul bila halaman > 7). Di HP hanya "Halaman X dari Y".
- Offset cukup sampai puluhan ribu baris. Untuk daftar yang terus tumbuh (order, ledger stok) pindah ke keyset: urut `(created_at, id)`, kursor "setelah baris ini", hanya Berikutnya/Sebelumnya, dan pencarian/rentang tanggal sebagai pengganti loncat halaman.
- Halaman di luar jangkauan tidak kosong tanpa penjelasan: ada pesan dan tautan ke halaman terakhir.

## Keputusan terbuka: akun pelanggan
PRD sekarang guest-only (permintaan awal owner). Usulan bila ingin akun: opsional, tidak pernah wajib saat checkout; login tanpa password (tautan atau kode lewat email, jadi tidak ada password untuk disimpan atau di-reset); manfaat: riwayat pesanan, alamat tersimpan, checkout lebih cepat; pesanan tamu dengan email yang sama otomatis tertaut saat verifikasi. Perlu keputusan owner sebelum dikodekan (mengubah BRD/PRD dan kontrak API).
