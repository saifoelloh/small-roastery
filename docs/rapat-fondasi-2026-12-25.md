# Notulen rapat fondasi, 2026-12-25

Peserta (agent, read-only, dua ronde): Produk, Tech lead, UX, Owner roastery (simulasi).
Status: K-1..K-4 disetujui owner 2026-12-25. Sampai PRD/TRD/ux.md diperbarui dan disetujui, tidak ada wave kode baru.

## Vonis
Inti uang, stok, dan kode unik solid. Fondasi belum layak dibangun lanjut: PRD hanya mengatur jalur normal,
dan BRD/TRD/rencana masih mengacu PRD v0.5 (PRD sudah v0.12).

## Terbukti di kode (dicek orkestrator)
- "Tersedia" berarti ada batch dengan sisa, bukan cukup untuk ukuran yang dipilih (`inventory/ledger.go`, `For`).
- NTF-05: `Notifier.Resend` hanya dipanggil test. Admin tidak bisa mengirim ulang, padahal lolos traceability.
- REFUND_REQUIRED hanya dari EXPIRED: order lunas yang gagal dipenuhi buntu.
- Worker expire mengambil semua order menunggu yang lewat batas. Setelah server mati, pembeli yang sudah
  transfer tapi belum disetujui ikut di-expire (`orderflow/expire.go`).
- Kode unik dilepas begitu PAID (`uq_active_transfer_amount`), jadi "batalkan lunas" bisa bentrok nominal.

## Sudah sepakat (boleh di-veto owner)
| Topik | Keputusan |
| --- | --- |
| Stok di keranjang | Batasi per total gram semua ukuran; roast-to-order ditolak |
| Klaim bayar | Satu tombol, tanpa isian; field API tetap opsional |
| Klaim di order expired | Ikut PRD PAY-13 (boleh, untuk transfer telat); ux.md yang diubah |
| Lonceng | Tanpa tabel baru: daftar order yang masih perlu ditangani, hilang sendiri; penanda "terakhir dilihat"; polling; tanpa email/Telegram |
| Nominal salah | WhatsApp + approve dengan catatan; tanpa tabel baru |
| Tautan order | Tombol salin dan Cek Pesanan; tidak disimpan di perangkat (produk dan owner; UX dan tech lead ingin disimpan) |
| Toko tutup | Order lama tetap bisa dibayar |
| NTF-05 | Wajib selesai sebelum rilis |
| "Hidup" versi pertama | Tombol berubah + badge + toast di layar; status "Mencari…"; tombol sibuk; "Tersalin". CSS saja, hormati reduced motion |
| Dipotong | Skeleton berkilau, animasi lonceng, keyset pagination, Web Push |
| Grace setelah server mati | Dikerjakan (kecil, risiko uang). Produk menolak: dianggap rumit |

Lonceng sudah pernah dirancang (task board W6b) dan hasilnya sejalan. Satu temuan dari sana ikut
dikerjakan (T6b.2): klaim yang expired sebelum jendela undo habis tidak pernah dialert.

Risiko yang diterima: tanpa platform lain, order baru hanya terlihat saat admin dibuka; salah menandai "perlu refund" tidak bisa ditarik (dicegah dialog dan catatan wajib).

## Keputusan owner
| ID | Pertanyaan | Saran | Yang berbeda pendapat |
| --- | --- | --- | --- |
| K-1 | Tambah sisa stok (dibatasi) dan status per ukuran di API publik? Mengubah openapi.yaml | Ya | - |
| K-2 | Order lunas sampai selesai boleh ditandai perlu refund? Membalik aturan PAY-10 | Ya, catatan wajib, stok/kuota/voucher tidak otomatis kembali | Owner roastery: setelah kirim cukup catatan |
| K-3 | Undo klaim pembeli (3 menit) dipertahankan? | Pertahankan: sudah teruji; menghapus kena ±20 file, kontrak, dan test | UX: hapus |
| K-4 | Cegah salah tandai lunas? | Konfirmasi dengan nominal dan nama pembeli | Produk: jendela batal 10 menit sesudah rilis. UX: undo bila email bisa ditahan dan nominal dikunci |

## Urutan kerja sesudah disetujui
1. Perbarui PRD, TRD, ux.md, spek, BRD (S).
2. Stok di kontrak, keranjang, checkout (M).
3. Refund dari order lunas, hitungan di dashboard, email refund (M).
4. Umpan balik layar, cari alamat, form klaim (M).
5. Lonceng dan konfirmasi lunas (S).
6. Kirim ulang email gagal (M), grace expiry (S).
7. Rilis: TRUST_PROXY, DEMO_STOCK ditolak saat live, heartbeat worker, deploy, backup DB dan foto, LIVE-01..03.

Ditunda sesudah rilis: "kedaluwarsakan sekarang" untuk order belum bayar, tanggal libur, catatan internal per order.

## Batas rapat ini
Produk dan owner tidak memuat skill di ronde 1. Angka waktu UX (300 ms, 5 s, 30 s) penilaian, bukan sumber.
Skenario di `skenario-uji.md` belum semuanya dijalankan.
