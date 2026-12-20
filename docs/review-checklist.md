# Checklist reviewer (read-only)

Dipakai satu putaran per task, oleh reviewer terpisah dari agent implementasi. Reviewer hanya melaporkan; perbaikan menunggu persetujuan owner. Temuan hanya dilaporkan setelah diverifikasi di kode (baca barisnya, grep pemakaiannya, jalankan pemeriksaannya).

Laporan: (1) hasil gate (`make ci`, `npm run build`, test), (2) temuan urut tingkat keparahan dengan `path:baris`, skenario gagal, bukti, saran satu-dua baris, (3) lensa yang diperiksa dan bersih.
Tingkat: Blocker (uang/stok/data salah, kontrak rusak, gate gagal), Major (celah perilaku, test menyesatkan), Minor (kebersihan).

## Lensa

1. **Test**: assertion dilemahkan atau dihapus? Setiap kondisi punya kasus positif dan negatif? Bisa lolos karena alasan lain (mock yang menelan predikat, guard yang memotong lebih dulu)? Tag `[ID]` sesuai isi test? Ada `t.Skip` atau `.only`? Test ditulis merah dulu (bukti di pesan commit)?
2. **State sebagai kontrak**: untuk tiap status atau kolom yang ditulis, daftar semua pembaca (guard, filter, laporan, email, UI). Setiap state non-terminal punya jalur keluar? Transisi baru ada di tabel TRD bagian 5?
3. **Uang dan stok**: semua nominal integer (`int64`), tanpa float; pembulatan sesuai PRD; harga/ongkir/diskon tidak dibaca dari client; ledger append-only; stok tidak pernah negatif; urutan lock global dipatuhi (counter, produk urut id, lot, order).
4. **Idempotensi dan konkurensi**: operasi ulang tidak menggandakan efek (compare-and-set); balapan diuji dengan request paralel dan `-race`; efek samping eksternal terjadi setelah commit.
5. **Kontrak**: perubahan `openapi.yaml` disetujui owner dan hasil generate (Go dan TS) mutakhir; semua konsumen (frontend, mock, e2e) ikut diperbarui.
6. **Penempatan**: tanggung jawab tiap package satu kalimat masih benar; `pricing` tidak mengimpor database atau HTTP; handler tidak berisi logika bisnis.
7. **Keamanan dan data pribadi**: tidak ada secret, token, atau data pribadi di kode, log, fixture, atau pesan error; IDOR pada tracking; rate limit pada endpoint publik yang mengubah data.
8. **Waktu**: aturan bisnis memakai `Clock` dan zona Asia/Jakarta; kolom `timestamptz`; tidak ada `time.Now()` langsung di logika bisnis.
9. **Sisa refactor**: nama, komentar, dan dokumen yang masih menjelaskan perilaku lama; kode mati; TODO tanpa tiket.
10. **Go modern**: idiom sesuai versi di `go.mod`; `gofmt`, `go vet`, staticcheck bersih.
11. **Kebersihan commit**: satu tujuan per commit, tidak mencampur refactor dan perubahan perilaku, tidak ada atribusi AI di pesan commit.
