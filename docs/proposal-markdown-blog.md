# Usulan: deskripsi Markdown dan blog (menunggu persetujuan owner)

Mengubah kontrak API. `backend/api/openapi.yaml` belum disentuh; setelah disetujui, ubah spec lalu generate ulang kode Go dan tipe TypeScript.

## Keputusan yang sudah diambil owner
- Deskripsi disimpan sebagai Markdown; editor WYSIWYG di admin (Tiptap) menyimpan Markdown.
- Blog bernama `blog`, satu bahasa per post, ditulis dengan bantuan AI, jadi harus mudah dihasilkan dan divalidasi mesin.

## Asumsi yang perlu dikonfirmasi
- URL `/{lang}/blog/{slug}` (konsisten dengan I18N-02), bukan `/blog/{slug}` tanpa bahasa.
- Tahap awal tanpa endpoint token API untuk AI; impor lewat form admin.

## Dependensi (diverifikasi 2026-12-20)
| Paket | Stars | Rilis terakhir | Lisensi | Catatan |
|---|---|---|---|---|
| yuin/goldmark v1.8.8 (Go) | 5,1k | v1.8.8, 16 Des 2026 | MIT | Render Markdown, mode aman bawaan. Dipilih v1, bukan v2.2.0: README v2 menyebut v2 masih tahap awal dan ekstensi pihak ketiga belum semuanya mendukung |
| ueberdosis/tiptap (`@tiptap/react`, `starter-kit`, `markdown`) | 39k | v3.35.3, 18 Des 2026 | MIT | `@tiptap/markdown` ~9,4 jt unduhan/minggu |
| microcosm-cc/bluemonday (Go) | 3,7k | v1.0.26, Okt 2023 (push Apr 2025) | BSD-3 | Tidak dipakai: kurang aktif untuk library keamanan; goldmark mode aman + tolak raw HTML sudah cukup |

## Perubahan kontrak API (rancangan)
- `ProductFields.description`: tetap string, kini Markdown. Respons publik produk menambah `description_html` (hasil render backend) dan `description_text` (teks polos).
- Admin blog: `GET/POST /admin/posts`, `GET/PUT /admin/posts/{id}`, `POST /admin/posts/{id}/publish`, `POST /admin/posts/import` (Markdown + front matter, selalu DRAFT). Error validasi: `{errors: [{code, field, message}]}`.
- Publik blog: `GET /posts` (paging, filter `lang`), `GET /posts/{slug}`; respons memuat `body_html`, `body_markdown`, `body_text`.
- Migrasi: tabel `posts` (goose); `products.description` tidak berubah.

## Urutan kerja (setiap langkah test merah dulu)
1. CAT-12: render Markdown di backend, field turunan, editor admin.
2. BLG-01..04, BLG-07: model, validasi, admin.
3. BLG-05..06: halaman publik, JSON-LD, sitemap, RSS, `llms.txt`, versi `.md`.
4. BLG-08: `docs/blog-authoring.md` dan test contohnya.
