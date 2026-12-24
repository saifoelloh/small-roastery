# BRD — Small Roastery Online Store

Status: v0.3, disahkan owner 2026-12-25 (selaras dengan PRD v0.13 dan TRD v0.5)
Sumber: percakapan owner + `Blueprint E-Commerce Roastery.pdf` (hasil Gemini, dipakai sebagai bahan mentah, bukan kebenaran).

## 1. Latar belakang

Owner memulai usaha roastery (jual roasted beans) dan ingin berjualan lewat platform sendiri, bukan marketplace. Dikerjakan sendirian oleh owner, budget infrastruktur minim: hanya VPS, database, dan domain. Pembayaran lewat transfer bank manual, diverifikasi owner dengan cek mutasi.

## 2. Tujuan bisnis

- B1. Jualan roasted beans online di domain sendiri, tanpa fee marketplace/payment gateway.
- B2. Verifikasi pembayaran semudah mungkin untuk satu orang (nominal transfer unik per order).
- B3. Stok akurat dari green bean sampai terjual, sehingga tidak overselling.
- B4. Ongkir real-time ke berbagai kota, dengan opsi kurir reguler dan kurir instan.
- B5. Biaya operasional mendekati nol di luar VPS, database, dan domain.
- B6. Dibangun dan dirawat secara otonom oleh AI agent dengan kontrol kualitas yang tidak bisa dipalsukan (lihat bagian 8).

## 3. Scope

Masuk (MVP):
- Katalog roasted beans dengan varian berat (awal: 100g, 200g; data-driven, bisa ditambah dari database/admin).
- Manajemen stok: lot green bean, roast plan, hasil roasting, ledger stok roasted dalam gram.
- Guest checkout (tanpa akun), pelacakan order via link rahasia.
- Kode diskon.
- Pembayaran transfer manual dengan nominal unik, batas bayar 24 jam.
- Ongkir via aggregator (Biteship) untuk kurir reguler dan instan (pin peta, jendela jam kirim), notifikasi email transaksional.
- Tombol "Saya sudah bayar" untuk memicu pengecekan owner.
- Lonceng notifikasi di admin untuk order baru dan klaim bayar.
- Pencatatan refund, termasuk untuk order dibayar yang tidak bisa dipenuhi.
- Admin panel (akun setara, dibuat lewat CLI), nyaman di HP.
- Batas kapasitas order per hari (awal 20).
- Backup database dan monitoring dasar.

Tidak masuk:
- Opsi gilingan (hanya roasted beans / whole bean).
- B2B / reseller (owner dikontak langsung di luar platform).
- Akun pembeli, langganan, referral, bundle otomatis.
- Payment gateway dan otomasi cek mutasi.
- Role dan manajemen admin lewat antarmuka (akun admin hanya dibuat lewat CLI; semua akun setara).
- Pembatalan order oleh pembeli atau admin (order tidak dibayar berakhir lewat expiry).

## 4. Aktor

- Pembeli (guest): melihat katalog, checkout, transfer, melacak order.
- Owner/admin: mengelola produk, stok, roasting, diskon, order, pembayaran, pengiriman.
- Sistem (scheduler): expire order, lepas stok dan kuota.
- Pihak ketiga: Biteship (ongkir/kurir), penyedia email transaksional, bank (di luar sistem, dicek manual).

## 5. Batasan dan asumsi

- Infrastruktur: satu VPS + Postgres + domain. Tidak ada Kubernetes/microservices.
- Kapasitas awal: maksimal 20 order per hari (setting, bukan hardcode).
- Batas bayar order: 24 jam (setting).
- Roasted beans langsung bisa dijual setelah hasil roasting diinput (tanpa masa istirahat). Di desain tetap tersedia setting `rest_days` default 0 supaya bisa diubah tanpa ubah kode.
- Persen penyusutan roasting default 15% per tipe (FILTER, ESPRESSO; setting; hanya perkiraan untuk roast plan, stok memakai berat aktual).
- Espresso dan filter dari lot green yang sama dijual sebagai produk terpisah.
- Kota asal pengiriman, berat kemasan (tare), nomor rekening, dan kapasitas harian adalah setting yang diubah owner di admin.
- Satu mata uang (IDR), semua nominal integer rupiah.
- Zona waktu bisnis Asia/Jakarta.
- Data pribadi pembeli (nama, HP, email, alamat) dilindungi sesuai UU PDP: akses hanya lewat link rahasia dan admin.

## 6. Metrik keberhasilan

- 0 kejadian overselling (stok roasted tidak pernah negatif).
- 0 dua order aktif dengan nominal transfer sama.
- Owner memverifikasi satu pembayaran dalam kurang dari 1 menit (cari nominal di mutasi, klik approve).
- Biaya bulanan di luar VPS/DB/domain di bawah Rp50.000 pada volume awal.
- Seluruh requirement PRD punya minimal satu test otomatis yang lolos mutation check pada modul uang dan stok.

## 7. Risiko utama

| Risiko | Dampak | Mitigasi |
| --- | --- | --- |
| Transfer telat setelah order expired | Uang masuk, stok sudah dilepas | Order expired tidak dihapus; admin bisa recover atau tandai refund |
| Nominal transfer ambigu | Salah approve | Unique index pada total nominal aktif |
| Overselling saat checkout bersamaan | Pembeli kecewa, refund | Reservasi stok dalam transaksi DB dengan lock |
| Bot memborong stok | Stok terkunci order palsu | Rate limit per IP + captcha di checkout + batas order harian |
| API ongkir down | Checkout tidak bisa | Timeout, cache, tarif flat cadangan |
| Tarif instan berubah antara checkout dan booking | Selisih biaya | Tarif instan live (tanpa cache), dibulatkan ke atas, dikunci di nominal transfer; ditanggung pembeli, tanpa tagihan susulan |
| Kuota Biteship Starter (100 pengiriman/bulan, 3 kurir) | Terbatas saat order naik | Pakai Rates API pay-per-use; upgrade Grow bila perlu; adapter bisa diganti |
| Test AI "hijau palsu" | Bug uang/stok lolos | Lihat bagian 8 |
| Data hilang | Usaha berhenti | Backup harian ke luar VPS |

## 8. Prinsip kualitas (berlaku untuk pengembangan oleh AI agent)

- Spesifikasi dulu: setiap requirement PRD punya ID dan acceptance criteria; setiap test diberi tag ID tersebut.
- Test ditulis dan terbukti merah sebelum implementasi; agent implementasi tidak boleh mengubah test tanpa persetujuan owner.
- Modul uang dan stok wajib lolos mutation testing dan integration test dengan Postgres asli (termasuk concurrency).
- Reviewer terpisah (read-only) memeriksa melemahnya assertion, test yang bisa lolos karena alasan lain, dan kebocoran data.
- Owner mereview BRD, PRD, dan test uang/stok; sisanya otonom.

## 9. Keputusan terbuka

- O1 (SELESAI). Kurir instan masuk MVP; jendela jam kirim (awal 08:00-14:00, dihitung dari waktu PAID) adalah setting; di luar jendela diproses hari berikutnya. Booking manual, otomasi P2.
- O2 (SELESAI). Upload bukti transfer pembeli ditunda ke P2.
- O3 (SELESAI, diubah 2026-12-25). Resend untuk email pembeli. Alert admin lewat Telegram/email ditunda ke P2; MVP memakai lonceng di admin.
- O4 (SELESAI). Order expired melepas slot kuota; recover mengambil slot hari recover.
