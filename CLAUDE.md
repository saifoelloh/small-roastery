# small-roastery

E-commerce roastery solo: guest checkout, transfer manual dengan nominal unik, stok green -> roasted dalam gram, ongkir via Biteship. Satu VPS + Postgres.

## Dokumen sumber

- `docs/brd.md`, `docs/prd.md` adalah spesifikasi. Kode mengikuti PRD, bukan sebaliknya.
- `Blueprint E-Commerce Roastery.pdf` hanya bahan mentah (hasil Gemini); jika bertentangan dengan PRD, PRD menang.
- Aturan visual storefront (tipografi 3 peran, anti card-itis, ikon, grid) ada di `docs/ux.md` bagian "Aturan visual & UI"; ikuti saat membuat atau mengubah halaman storefront.
- `docs/trd.md` adalah desain teknis (stack, ERD, state machine, API, test). Kontrak API ada di `backend/api/openapi.yaml`; mengubahnya butuh persetujuan owner, lalu generate ulang kode Go dan tipe TypeScript.

## Aturan kerja

- Balas dalam Bahasa Indonesia informal. JSDoc dan komentar kode dalam bahasa Inggris, seminimal mungkin.
- Jangan commit atau push tanpa izin eksplisit. Jangan baca atau cetak isi `.env`.
- Permintaan "cek/status/evaluasi" bersifat read-only. Jalankan langkah berikutnya hanya setelah owner bilang "gas/kerjakan".
- Keputusan terbuka di BRD/PRD harus dijawab owner sebelum bagian yang bergantung padanya dikodekan.
- Diff kecil. Satu tujuan per commit; jangan campur refactor dengan perubahan behavior.

## Stack dan aturan Go

- Backend Go (net/http, oapi-codegen, pgx + sqlc, goose), frontend Next.js + Tailwind. Semua logika bisnis di backend.
- Versi Go dipin di `go.mod`. Gunakan idiom modern untuk versi itu (model cenderung menulis gaya lama). Wajib hijau: `gofmt`, `go vet`, linter proyek, `go test -race`.
- Uang `int64` rupiah. `context.Context` sebagai parameter pertama. Error dibungkus dengan konteks; jangan `panic` untuk alur biasa.
- `internal/pricing` tidak boleh meng-import database atau HTTP.
- Pihak ketiga (Biteship, email, Telegram, Turnstile) memakai `PROVIDER_MODE=fake` secara default; jangan meminta atau menyimpan kredensial asli. Implementasi live ditambahkan belakangan (LIVE-01..03 di `docs/implementation-plan.md`).
- Frontend: Next.js di `frontend/` punya perubahan besar dari versi yang dikenal model; baca `frontend/node_modules/next/dist/docs/` sebelum menulis kode Next.

## Aturan kualitas (anti test hijau palsu)

- Setiap requirement di PRD punya ID (mis. PAY-02). Setiap test memakai tag ID-nya.
- Test ditulis dan dibuktikan merah sebelum implementasi. Jangan ubah, hapus, atau lemahkan test untuk membuatnya hijau; jika test salah, laporkan ke owner.
- Untuk tiap kondisi, tulis kasus positif dan negatif. Untuk tiap test tanyakan: bisa lolos karena alasan lain?
- Modul uang dan stok (harga, diskon, kode unik, ledger stok, kuota harian): integration test dengan Postgres asli, tes concurrency, dan mutation testing.
- Dilarang `.skip`, `.only`, dan test tanpa assertion.
- Pihak ketiga (Biteship, email) diuji lewat fake berbasis contoh response resmi; sandbox sistem memblokir akses jaringan ke domain tersebut.
- Kode uang: integer rupiah, tidak ada floating point. Waktu bisnis: Asia/Jakarta.
- Status adalah kontrak: sebelum mengubah status/kolom, daftar semua pembaca dan penulisnya; setiap state non-terminal harus punya jalur pemulihan.

## Alur review

ubah -> self-review diff -> satu kali review (reviewer terpisah, read-only) -> test. Test terarah saat iterasi, suite penuh sekali sebelum commit.

Akhir tiap wave: loop di `docs/review-loop.md`. Kerjaan berat (browser, build, go test, mutation) satu per satu lewat `scripts/dev/heavy.sh`.
