# Skenario uji (klik di browser, bukan baca kode)

Disusun 2026-12-25 dari PRD/BRD/ux oleh penguji yang tidak melihat kode. Jalankan di demo (HP 390x844) sebelum sebuah wave dinyatakan aman; tambah skenario tiap ada temuan baru.
Status: GAGAL = terbukti, kosong = belum diuji. "PRD diam" = perilakunya belum pernah diputuskan.

## Stok dan keranjang
1. Stok 1600 g, ukuran 1000 g, qty 5: berhenti di 1 dengan sebab tertulis (CHK-14). GAGAL
2. Stok 1600 g, keranjang 1x1000 g + 4x200 g: ditahan, semua ukuran berbagi satu stok (CHK-14)
3. Tombol + ditekan terus: berhenti di batas, ada penjelasan (CHK-14)
4. Stok 600 g: ukuran 1000 g ditandai habis, 200 g masih bisa dibeli (CAT-14)
5. Stok habis/nonaktif saat barang di keranjang: ditandai, tidak bisa checkout (CHK-14)
6. Dua tab rebutan stok terakhir: satu berhasil, yang lain dapat pesan jelas, keranjang utuh (CHK-06/07)
7. Satu dari tiga item kurang stok saat submit: pesan menyebut item dan sisanya, isian tidak hilang (CHK-06)
8. Koreksi stok minus melebihi yang belum dipesan: ditolak (INV-09)
9. HP: konfirmasi "masuk keranjang" terlihat tanpa scroll (NFR-09). GAGAL
10. Harga berubah saat barang di keranjang: harga baru tampil (CHK-04); bila berubah saat submit, total baru disetujui dulu (CHK-15)

## Checkout
11. Klik Buat Pesanan dua kali: satu order (CHK-05)
12. Sukses lalu Back dan submit lagi: tidak ada order kedua (CHK-05)
13. Reload saat/sesudah submit: tidak ada order ganda (CHK-05)
14. Dua order identik: nominal beda (PAY-16)
15. Kuota harian penuh saat form terisi: pesan + arahan, isian tetap (CAP-03)
16. Toko ditutup saat mengisi: diberi tahu, data tetap (CHK-09)
17. Toko tutup, order lama masih bisa dibayar dan diklaim (CHK-09)
18. Cari area, 1-2 huruf dan saat mencari: ada reaksi seketika (SHP-17). GAGAL
19. Pencarian area gagal: pesan + jalan lanjut (SHP-06)
20. Tarif berubah antara tampil dan submit: order tidak dibuat, total baru tampil, disetujui dulu (CHK-15)
21. Pin di luar kota area: ditolak (SHP-10)
22. Kurir instan tanpa pin: ditahan dengan pesan (SHP-10)
23. Ganti area setelah pilih kurir/pin: pin hilang, pilih ulang, diberi tahu (CHK-12)
24. Order instan jam 15:00 atau Minggu: tanggal kirim bergeser, tertulis (SHP-11)
25. Tarif timeout: tarif cadangan atau WhatsApp (SHP-06)
26. WA "0812", email tanpa @, alamat 1 huruf, emoji: pesan di kolom yang salah (CHK-02/03)
27. Voucher salah/kuota habis/di bawah minimum: alasan spesifik (DSC-03/04)
28. Qty dikurangi di bawah minimum voucher: diskon gugur dan diberi tahu (DSC-07)
29. Kuota voucher terakhir dipakai berdua: satu berhasil (DSC-02/05)

## Pembayaran
30. Batas bayar lewat saat halaman terbuka: jadi expired tanpa reload (PAY-05)
31. Konfirmasi transfer cukup satu tombol (PAY-13). GAGAL
32. Klaim berulang: ditolak dengan alasan dan kapan boleh lagi (PAY-14)
33. Undo di 179 dan 181 detik, undo kedua, undo setelah disetujui (PAY-17)
34. Transfer setelah expired, stok ada/habis: recover atau refund (PAY-10)
35. Nominal transfer salah: pembeli menemukan WhatsApp, admin bisa approve dengan catatan (PAY-06, PAY-08)
36. Tab ditutup dan email gagal: order masih bisa ditemukan (NTF-05, ORD-10)
37. Ubah alamat setelah bayar: admin bisa edit (ORD-12)

## Admin
38. Approve order yang baru expired: pesan jelas, diarahkan ke recover (ORD-03)
39. Dua nominal sama: peringatan sebelum approve (PAY-09)
40. Tandai lunas di HP: dialog berisi nomor, nama, nominal; fokus di Batal (PAY-08)
41. Salah resi/kurir: bisa dikoreksi setelah dikirim atau selesai, resi lama tercatat (SHP-08)
42. Order lunas sampai selesai tapi gagal dipenuhi: perlu refund, stok tidak berubah, pembeli diemail (PAY-10, NTF-14)
43. Produk dinonaktifkan/harga diubah: order lama tidak berubah (ORD-08)
44. Ubah batas bayar/kuota: hanya order baru (PRD diam)
45. Daftar order di HP: filter, cari nominal, halaman, Back tetap di posisi (ADM-09)

## Lonceng dan operasional
46. Order baru muncul di lonceng dalam 30 detik, klaim setelah jendela undo + 30 detik; hilang setelah ditangani (NTF-10..12)
47. HP: lonceng terlihat tanpa membuka menu, angka terbaca (NTF-13)
48. Email gagal: detail order menampilkan status dan bisa dikirim ulang (NTF-05)
49. Worker mati lebih dari 30 menit lalu hidup: order lewat batas dapat tambahan 2 jam sekali (ORD-13)

