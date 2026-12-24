# Spesifikasi fungsional: aktor, alur, dan keputusan

Status: 2026-12-25, selaras PRD v0.13, disahkan owner. Bila bertentangan dengan PRD, PRD menang.
Dokumen ini menjelaskan perilaku yang **seharusnya**, bukan klaim tentang kode sekarang.
Tanda: `[v0.13]` requirement baru yang belum dibangun, `[TERBUKA]` belum diputuskan (bagian 8).
Format use case mengikuti Cockburn: skenario utama pendek, semua kegagalan ditulis sebagai cabang.

## 1. Aktor dan lingkup

Orangnya cuma dua (pembeli dan owner), tapi owner memakai empat topi dengan kebutuhan berbeda.

| Aktor | Tujuan | Boleh | Tidak boleh / di luar lingkup | Perangkat |
| --- | --- | --- | --- | --- |
| Pembeli (guest) | Dapat kopi tanpa bikin akun | Pilih, checkout, transfer, lacak | Batal order, ubah alamat sendiri, punya akun | HP |
| Owner: verifikator | Cocokkan uang dengan order | Approve, kembalikan ke menunggu, recover, refund | Cek mutasi otomatis | HP |
| Owner: roaster/gudang | Stok sesuai barang fisik | Lot, roast plan, hasil batch, koreksi stok | Ubah angka stok langsung | HP di dekat mesin |
| Owner: pengirim | Paket sampai tepat janji | Proses, input resi, koreksi teks alamat | Booking kurir dari sistem (fase 2) | HP |
| Owner: pengelola toko | Toko tampil benar | Produk, voucher, pengaturan, buka/tutup | Buat akun admin dari web | Laptop |
| Sistem (scheduler) | Tidak ada stok atau kuota tersandera | Expire, lepas stok/kuota/voucher, selesaikan order, kirim alert | Menyetujui uang | - |
| Pihak ketiga | - | Ongkir dan area (Biteship), email, captcha | Bank dicek manual di luar sistem | - |

## 2. Diagram use case

```mermaid
flowchart LR
  B((Pembeli))
  O((Owner))
  S((Sistem))
  B --- B1([Pilih kopi dan isi keranjang])
  B --- B2([Checkout])
  B --- B3([Bayar dan konfirmasi])
  B --- B4([Lacak pesanan])
  O --- O1([Verifikasi pembayaran])
  O --- O2([Roasting dan stok])
  O --- O3([Kemas dan kirim])
  O --- O4([Kelola toko])
  O --- O5([Tangani pesanan bermasalah])
  O --- O6([Lihat notifikasi])
  S --- S1([Expire dan lepas reservasi])
  S --- S2([Kirim email dan alert])
  S1 -.-> O6
  B2 -.-> O6
  B3 -.-> O6
```

## 3. Perjalanan satu pesanan

```mermaid
sequenceDiagram
  actor P as Pembeli
  participant T as Toko
  participant K as Ongkir
  actor O as Owner
  P->>T: pilih ukuran dan jumlah
  T-->>P: dibatasi sisa stok (CHK-14)
  P->>T: cari area tujuan
  T->>K: minta area dan tarif
  K-->>T: pilihan kurir
  P->>T: Buat Pesanan
  T->>T: cek ulang harga, stok, voucher, kuota lalu reservasi
  alt stok atau kuota tidak cukup
    T-->>P: sebut item dan sisanya, isian tetap ada
  else berhasil
    T-->>P: nominal unik, rekening, batas bayar
    T-->>O: alert order baru
  end
  P->>P: transfer di aplikasi bank
  P->>T: Saya sudah transfer
  T-->>O: alert klaim setelah jendela undo
  O->>O: cek mutasi bank
  alt uang ada
    O->>T: tandai lunas
    T-->>P: email pembayaran diterima
    O->>T: proses lalu input resi
    T-->>P: email pengiriman
  else uang belum ada
    O->>T: kembalikan ke menunggu dengan catatan
    T-->>P: catatan tampil di halaman order
  end
```

## 4. Status

### 4.1 Order

Sama dengan TRD bagian 5.

```mermaid
stateDiagram-v2
  [*] --> AWAITING_PAYMENT
  AWAITING_PAYMENT --> PAYMENT_REVIEW: klaim
  PAYMENT_REVIEW --> AWAITING_PAYMENT: undo atau dikembalikan
  AWAITING_PAYMENT --> PAID: admin
  PAYMENT_REVIEW --> PAID: admin
  AWAITING_PAYMENT --> EXPIRED: batas lewat
  PAYMENT_REVIEW --> EXPIRED: batas lewat
  EXPIRED --> PAID: recover
  EXPIRED --> REFUND_REQUIRED: admin
  PAID --> PROCESSING
  PROCESSING --> SHIPPED: resi
  SHIPPED --> COMPLETED
  PAID --> REFUND_REQUIRED: gagal dipenuhi
  PROCESSING --> REFUND_REQUIRED: gagal dipenuhi
  SHIPPED --> REFUND_REQUIRED: hilang atau rusak
  COMPLETED --> REFUND_REQUIRED: keluhan diterima
  REFUND_REQUIRED --> REFUNDED
  COMPLETED --> [*]
  REFUNDED --> [*]
```

| Status | Pembeli melihat | Owner harus | Kalau macet |
| --- | --- | --- | --- |
| AWAITING_PAYMENT | Nominal, rekening, hitung mundur | Menunggu | Expire otomatis |
| PAYMENT_REVIEW | Sedang dicek, undo 3 menit | Cek mutasi | Expire otomatis |
| PAID | Pembayaran diterima, perkiraan kirim | Proses | Ditandai telat (SHP-12); barang tidak bisa dipenuhi: perlu refund |
| PROCESSING | Sedang disiapkan | Kemas, input resi | Sama dengan PAID |
| SHIPPED | Kurir dan resi | - | Selesai otomatis setelah N hari |
| EXPIRED | Kedaluwarsa | Kalau uang masuk: recover atau refund | Dibiarkan bila tidak ada uang |
| REFUND_REQUIRED | Menunggu pengembalian dana, kontak WhatsApp | Transfer balik, catat | Tampil di dashboard |

### 4.2 Stok

```mermaid
flowchart LR
  L[Lot green] -->|roast plan| P[Batch PLANNED]
  P -->|hasil aktual dan roast date| R[Stok roasted tersedia]
  P -->|batal| X[Batch CANCELLED]
  R -->|order dibuat| V[Direservasi]
  V -->|expired| R
  V -->|lunas| J[Terjual]
  R -->|koreksi dengan alasan| A[Berkurang atau bertambah]
```

Semua ukuran satu produk memakai satu stok gram. Batas jumlah harus dihitung dari total gram
semua baris produk itu di keranjang, bukan per ukuran (CHK-14).

## 5. Use case pembeli

### UC-B1 Pilih kopi dan isi keranjang (CAT, CHK-01)
Prasyarat: produk aktif. Jaminan: isi keranjang selalu bisa dipenuhi, atau ditandai jelas.
1. Buka katalog, saring atau cari. 2. Buka produk, pilih ukuran dan jumlah. 3. Tambah ke keranjang.
4. Sistem memberi konfirmasi yang terlihat tanpa scroll `[v0.13]`. 5. Buka keranjang.

- 2a. Produk habis atau arsip: tombol tambah mati dan sebabnya tertulis.
- 2b. Jumlah melebihi sisa stok: ditahan di batas, sebabnya disebut (CHK-14) `[v0.13]`.
- 2c. Ukuran besar habis, ukuran kecil masih cukup: hanya ukuran besar yang ditandai (CAT-14) `[v0.13]`.
- 5a. Stok turun atau produk dinonaktifkan sejak ditambahkan: baris ditandai, tidak bisa lanjut, tidak dihapus diam-diam `[v0.13]`.
- 5b. Harga berubah: tampil harga baru; pemberitahuan `[TERBUKA]`.

### UC-B2 Checkout (CHK, SHP, DSC, CAP)
Prasyarat: keranjang tidak kosong, toko buka. Jaminan minimal: tidak ada order ganda, isian tidak hilang.
1. Isi nama, WhatsApp, email. 2. Cari area, setiap ketikan ada reaksi `[v0.13]`.
3. Isi alamat. 4. Kurir termurah terpilih, boleh ganti. 5. Voucher (opsional). 6. Captcha, Buat Pesanan.
7. Halaman order terbuka, keranjang kosong.

- 2a. Area tidak ditemukan atau layanan mati: pesan dan jalan lanjut lewat WhatsApp.
- 4a. Kurir instan: pasang pin di kota area; di luar kota ditolak.
- 4b. Tarif gagal: tarif cadangan. 4c. Tarif atau harga berubah saat submit: tunjukkan total baru dulu `[TERBUKA]`.
- 5a. Voucher tidak berlaku: alasan spesifik; kalau keranjang berubah, divalidasi ulang.
- 6a. Stok, kuota harian, atau toko tutup: sebut sebabnya dan apa yang bisa dilakukan.
- 6b. Klik dua kali, reload, Back: tetap satu order.

### UC-B3 Bayar dan konfirmasi (PAY)
1. Halaman order: nominal tepat dan rekening, tombol salin. 2. Transfer. 3. Tekan "Saya sudah bayar", tanpa isian (PAY-13). 4. Status Sedang dicek, bisa undo.

- 2a. Nominal salah: pembeli diarahkan menghubungi WhatsApp (PAY-06).
- 3a. Klaim berulang: ditolak, sebut kapan boleh lagi. 3b. Sudah kedaluwarsa: klaim jadi alert untuk recover.
- *a. Tab ditutup, email gagal: Cek Pesanan dengan nomor order; halaman order menyediakan salin tautan (PAY-06); admin bisa kirim ulang email (NTF-05).

### UC-B4 Lacak (ORD-05, ORD-10, ORD-11)
1. Buka tautan atau Cek Pesanan. 2. Lihat status, langkah berikutnya, resi.
- 1a. Data salah: satu pesan yang sama, ada batas percobaan.

## 6. Use case owner dan sistem

### UC-O1 Verifikasi pembayaran (PAY-07..11)
1. Lihat lonceng atau antrean. 2. Cari nominal dari mutasi. 3. Tandai lunas, konfirmasi nominal dan nama (PAY-08).
- 2a. Tidak ketemu: nominal salah, selesaikan lewat WhatsApp; approve dengan catatan selisih bila layak. 2b. Cocok lebih dari satu: peringatan.
- 3a. Order baru saja expired: arahkan ke recover. 3b. Stok habis saat recover: tandai refund.

### UC-O2 Roasting dan stok (INV)
1. Catat lot. 2. Buat roast plan. 3. Input hasil aktual dan roast date. 4. Stok jual bertambah.
- 3a. Hasil lebih berat dari green: ditolak. 
- *a. Kopi rusak atau salah hitung: koreksi dengan alasan (ditolak bila menyentuh stok yang sedang dipesan); order dibayar yang tidak bisa dipenuhi: perlu refund (PAY-10).

### UC-O3 Kemas dan kirim (SHP-08, SHP-15, CAT-04)
1. Antrean perlu diproses, urut janji kirim. 2. Proses, tulis roast date di label. 3. Input kurir dan resi.
- 2a. Alamat perlu dibetulkan: ubah teks sebelum dikirim. 3a. Resi salah: koreksi kurir dan resi (SHP-08).

### UC-O4 Kelola toko (CAT-13, DSC, ADM-05)
1. Ubah produk, voucher, atau pengaturan. 2. Simpan, lihat hasilnya.
- 1a. Data tidak lengkap: sebut kolomnya. 1b. Dampak ke order lama: tidak ada (ORD-08).
- 1c. Tutup toko: hanya checkout baru yang berhenti; order lama tetap bisa dibayar (CHK-09).

### UC-O6 Lihat notifikasi `[v0.13]` (diminta owner 2026-12-25)
Order baru dan klaim bayar di lonceng admin (NTF-10..13).

### UC-S1 Expire dan UC-S2 kabari
Scheduler meng-expire, melepas stok, kuota, voucher tepat sekali. Email dan alert dikirim setelah
data tersimpan; gagal kirim tidak membatalkan apa pun dan bisa dikirim ulang (NTF-05).

## 7. Perilaku layar yang wajib di semua alur `[v0.13]`

| Saat | Wajib |
| --- | --- |
| Aksi ditekan | Reaksi dalam 0,1 detik di tempat yang ditekan |
| Menunggu server | Indikator di elemen itu, tombol tidak bisa ditekan dua kali |
| Berhasil | Terlihat di layar 390x844 tanpa scroll |
| Gagal | Apa yang salah dan apa yang bisa dilakukan, isian tetap ada |
| Kosong | Penjelasan dan satu jalan keluar |
| Gerak | Pendek, hanya untuk menjelaskan perubahan, mati bila reduced motion |

Batas waktu reaksi 0,1 detik mengikuti Nielsen (response times).

## 8. Keputusan

Sudah diputuskan (rapat fondasi 2026-12-25, lihat notulen): batas keranjang (CHK-14), refund dari order dibayar (PAY-10), konfirmasi lunas tanpa pembatalan (PAY-08), undo klaim pembeli dipertahankan (PAY-17), klaim satu tombol (PAY-13), nominal salah lewat WhatsApp, tautan tidak disimpan di perangkat, toko tutup tidak membekukan order lama.

`[TERBUKA]`:

| ID | Pertanyaan |
| --- | --- |
| T-1 | DIPUTUSKAN 2026-12-25: tampilkan total baru dan minta persetujuan (CHK-15). |

Sumber luar: template use case Cockburn (cs.otago.ac.nz/coursework/cosc461/uctempla.htm), keranjang
dengan stok kurang (ecommerce-guidelines.org/guidelines/cart/cart-sr-avail-01), stok habis sementara
(baymard.com/research-articles/handling-out-of-stock-products).
