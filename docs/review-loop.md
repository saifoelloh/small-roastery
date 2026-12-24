# Loop review per wave

Dipakai agent utama (orkestrator) setelah semua task dalam satu wave selesai, dan sekali lagi untuk seluruh toko setelah antrean di `docs/task-board.md` habis. Loop berhenti hanya bila kondisi AMAN tercapai atau pagar di bawah kena.

Loop ini berlaku di atas aturan "satu ronde review" di `CLAUDE.md` dan "perbaikan menunggu owner" di `docs/review-checklist.md`: temuan Blocker/Major langsung diperbaiki (permintaan owner 2026-12-24). Wave yang AMAN langsung di-commit per tujuan, dan di-push bila layak (izin owner 2026-12-25). Tetap butuh owner: ubah `openapi.yaml` atau PRD, hapus atau lemahkan test, keputusan produk.

## Antrean hidup

Jumlah wave tidak dikunci. Bug yang ditemukan di jalan dan permintaan owner masuk "Antrean kerja" dengan ID, sumber, dan satu dari:

- **Sekarang**: uang, stok, atau data salah; lubang keamanan; alur beli sampai barang diterima putus. Selesaikan unit kerja yang sedang jalan, lalu kerjakan ini.
- **Wave ini**: kecil dan menyentuh area yang sama.
- **Wave nanti** (boleh wave baru) atau **backlog**.
- **Tolak**: tulis alasannya.

Permintaan owner langsung dibalas dengan posisinya di antrean. Owner boleh menggeser urutan kapan saja. Temuan baru tidak membatalkan status AMAN wave lain kecuali areanya tersentuh.

## Hemat resource (laptop 8 GB, disk hampir penuh)

- Kerjaan berat hanya lewat `scripts/dev/heavy.sh`: satu dalam satu waktu, yang lain antre. `e2e.sh` dan `gotest.sh` sudah otomatis. Selain itu panggil sendiri:
  `bash scripts/dev/heavy.sh <nama> <timeout_s> <stall_s> -- <perintah>` (lint, `npm run build`, vitest, mutation, demo stack).
- Hanya orkestrator yang menjalankan kerjaan berat. Reviewer dan agent pembantu membaca kode dan file bukti saja: tanpa browser, build, test, docker, `grep -r`.
- Maksimal 3 reviewer bersamaan. Maksimal 1 agent yang mengedit kode.
- Disk bebas di bawah 1,5 GB: `heavy.sh` menolak jalan. `go clean -cache` boleh; hapus cache lain tanya owner.

## Anti-macet

- Proses: `heavy.sh` membunuh yang lewat batas waktu atau diam (tidak menulis log) selama `stall_s`.
- Subagent: setiap dispatch, tulis path transcript-nya ke `~/.hermes/cache/scratch/loop/agents.txt` (satu per baris); hapus barisnya saat hasilnya masuk.
- Selama ada subagent berjalan, pasang pembangun (job berat sudah dijaga `heavy.sh`): `bash scripts/dev/watchdog.sh wait` sebagai proses background dengan `notify=true`. Ia keluar begitu ada masalah, sehingga orkestrator terbangun.
- Cadangan kalau sesi mati atau lupa: cron Hermes `small-roastery-watchdog` tiap 5 menit (`watchdog.sh notify`, notifikasi macOS). Cron tidak bisa menghentikan agent; hanya memberi tahu.
- Agent diam 20 menit: baca ekor transcript, `delegate_task action=stop`, kirim ulang sekali dengan brief lebih sempit. Gagal lagi: orkestrator kerjakan sendiri.
- Job dibunuh: baca log-nya, cari penyebab, baru ulang. Jangan menaikkan batas waktu sebagai perbaikan.

## Satu ronde

Ledger ronde ditulis di `docs/review/<wave>.md`; bukti di `~/.hermes/cache/scratch/loop/<wave>-r<N>/`.

1. **Gate**: `bash scripts/dev/gate.sh` (background, `notify=true`): `gen-check`, vet, lint, frontend lint/typecheck/`gen:api:check`/vitest, `gotest.sh`, `e2e.sh` penuh, `make traceability`, satu per satu. Tambah mutation bila kode uang/stok berubah. Selesai bila semua 0, kecuali traceability yang hanya boleh menyisakan requirement rilis (NFR-01/02, NTF-06). Gate merah diperbaiki dulu; reviewer tidak jalan di atas gate merah.
2. **Bukti browser**: demo stack lewat `heavy.sh demo 7200 0 -- bash ~/.hermes/skills/software-development/small-roastery-frontend-verification/scripts/demo-stack.sh` (background), tunggu `STACK READY`, jalankan `node scripts/dev/web-vitals.cjs <folder bukti>` (satu-satunya yang boleh tanpa `heavy.sh`, karena memakai stack itu), lalu matikan demo.
3. **Review**: kirim reviewer sesuai tabel. Ronde 1 semua lensa.
4. **Triage**: orkestrator membuka tiap `file:baris` sendiri. Status: diterima, ditolak (tulis alasan), duplikat, atau butuh owner. Selesai bila tidak ada temuan tanpa status.
5. **Perbaiki** semua Blocker dan Major yang diterima: test merah dulu, perbaikan akar masalah, cek pola sama di jalur lain. Minor dan scope baru masuk daftar di ledger/backlog, tidak menahan loop.
6. **Ulang** dari langkah 1 untuk: lensa yang BELUM, lensa yang areanya tersentuh perbaikan, dan L2 atas diff perbaikan. Brief berisi daftar temuan yang sudah ditolak beserta alasannya.

## Lensa

Saat loop wave, scope = diff wave plus fitur yang tersentuh. Saat loop akhir, seluruh toko.

| Kode | Lensa | Bahan dan skill | Model |
|---|---|---|---|
| L1 | Bug, uang, stok, state, konkurensi | `docs/review-checklist.md` lensa 2-4 dan 8; skill `requesting-code-review` | deep |
| L2 | Adversary: anggap salah, buktikan dengan skenario gagal | diff wave; input jahat, race, refresh, klik ganda, data kosong | deep |
| L3 | Integritas test (hijau palsu) | checklist lensa 1; "Aturan kualitas" di `CLAUDE.md`; skill `test-driven-development` | deep |
| L4 | Platform web dan performa | Modern Web Guidance (`pnpx modern-web-guidance@latest`: `legacy-scan`, `search`, `retrieve`); `vitals.json`. Batas: LCP <= 2,5 s, CLS <= 0,1, blocking <= 200 ms | default |
| L5 | UX, aksesibilitas, tampilan, teks | `docs/ux.md`; screenshot; skill `ui-ux-pro-max`, `taste-copywriting` | default |
| L6 | Kesesuaian produk | tiap requirement `docs/prd.md` dibanding perilaku nyata | default |
| L7 | Keamanan dan data pribadi | guide `security`, `privacy`; checklist lensa 7 | deep |
| L8 | Kesederhanaan | skill `lean-code-generation`; potongan di dalam diff dikerjakan, di luar diff didaftar | fast |

Jawaban wajib tiap reviewer (`output_schema`):

```json
{"type":"object","required":["verdict","findings"],"properties":{
 "verdict":{"enum":["AMAN","BELUM"]},
 "findings":{"type":"array","items":{"type":"object","required":["severity","location","scenario","evidence"],"properties":{
  "severity":{"enum":["Blocker","Major","Minor"]},"location":{"type":"string"},
  "scenario":{"type":"string"},"evidence":{"type":"string"},"fix":{"type":"string"}}}}}}
```

Tingkat: Blocker = uang/stok/data salah, kontrak rusak, lubang keamanan, gate gagal. Major = pengguna gagal atau salah paham, melanggar PRD/WCAG AA, test menyesatkan, batas L4 terlewati. Minor = sisanya. Verdict AMAN = nol Blocker dan nol Major.

## Berhenti

**AMAN** bila semuanya benar:

- verdict terakhir tiap lensa AMAN, dan areanya tidak berubah sejak verdict itu;
- gate penuh hijau pada tree yang sama;
- tidak ada Blocker/Major berstatus terbuka di ledger.

**Pagar** (supaya tidak muter terus): maksimal 3 ronde perbaikan per loop. Kalau masih BELUM, atau temuan bolak-balik, atau dua reviewer bertentangan: jalankan debat. Masih buntu: tanya owner satu kali dengan rekomendasi, catat di ledger, lanjutkan yang tidak bergantung padanya.

**Debat buntu**: 3 agent read-only dengan sudut pandang berbeda (penjaga integritas test, maintainer pragmatis, reviewer keamanan/keandalan; untuk soal produk: produk, engineering, pengguna). Tiap agent wajib mengutip `file:baris`. Orkestrator memeriksa klaimnya, memutuskan, dan mencatat di "Log keputusan" task board.

## Format ledger

Sebelum AMAN, jalankan juga `docs/skenario-uji.md` di demo (bukan dari kode): skenario yang gagal sama beratnya dengan temuan Major.

```
# <wave>
Ronde N: gate <hasil>, bukti <folder>
| # | Lensa | Tingkat | Lokasi | Temuan | Status | Catatan |
Verdict: L1 AMAN, L2 BELUM, ...
```

## Melanjutkan setelah terputus

Baca "Antrean kerja" di task board, lalu ledger wave yang sedang jalan. Jalankan `bash scripts/dev/watchdog.sh check` sebelum memulai apa pun.
