# Memahami Mindscape Backend — Dari Tujuan sampai Kode

> Dokumen ini ditulis seperti guru yang menjelaskan ke murid.
> Tujuannya bukan membuat kamu hafal semua file, tetapi membuat kamu **paham
> kenapa** setiap bagian ada, **apa** yang dilakukannya, dan **bagaimana**
> semuanya tersambung.
>
> Kalau di tengah jalan kamu merasa "kok banyak sekali?", itu normal. Backend
> memang bukan satu program kecil; ia adalah kumpulan aturan yang bekerja sama.
> Kita akan membongkarnya pelan-pelan.

## Daftar isi

0. Cara membaca dokumen ini
1. Apa yang sebenarnya kita bangun? (tujuan, konteks, prinsip)
2. Model mental: backend itu seperti sebuah gedung
3. Perjalanan satu request (contoh nyata)
4. Peta folder: setiap folder punya "pekerjaan"
5. Konsep yang muncul berulang kali (envelope, auth, consent, timezone, transaksi, idempotency, rate limit, demo, masking, fallback)
6. Database dalam bahasa manusia
7. Fitur demi fitur (F1–F15, X7)
8. Bagaimana semua fitur tersambung
9. Keputusan algoritma dan alasannya
10. Keamanan dan privasi: apa yang disimpan, apa yang tidak
11. Cara menjalankan project
12. Urutan membaca kode yang disarankan
13. Glosarium
14. Pertanyaan yang sering muncul (FAQ)
15. Batasan dan etika
16. Pertanyaan cek pemahaman
17. Penutup
- Lampiran A — Ringkasan endpoint
- Lampiran B — Peta file penting
- Lampiran C — Checklist presentasi 5 menit
- Lampiran D — Kesalahan umum saat belajar project ini
- Lampiran E — Peta file per lapisan

---

## 0. Cara membaca dokumen ini

Ada tiga cara membaca, tergantung kebutuhanmu:

1. **Baru pertama kali melihat project ini** → baca dari bagian 1 sampai 5.
   Jangan langsung buka kode. Pahami dulu "ceritanya".
2. **Mau mengerjakan atau menambah fitur** → baca bagian 4 (peta folder),
   bagian 5 (konsep berulang), lalu lompat ke fitur yang relevan di bagian 7.
3. **Mau presentasi atau menjawab juri** → baca bagian 1 (tujuan), bagian 8
   (alur data), bagian 9 (keputusan algoritma), dan bagian 15 (batasan).

Di akhir ada glosarium, FAQ, dan pertanyaan cek pemahaman. Kalau kamu bisa
menjawab pertanyaan-pertanyaan itu dengan kata-katamu sendiri, artinya kamu
sudah cukup paham.

Satu pesan penting sebelum mulai:

> **Mindscape bukan alat diagnosis.** Seluruh skor, forecast, dan saran di
> project ini adalah **proyeksi statistik dari data perilaku agregat**. Ia
> membantu refleksi, bukan menggantikan dokter, psikolog, atau layanan darurat.

---

## 1. Apa yang sebenarnya kita bangun?

### 1.0 Konteks: untuk apa project ini dibuat?

Project ini disiapkan untuk **Techcomfest 2027**. Karena itu ada dua kebutuhan
yang harus berjalan bersamaan:

1. **Sebagai produk:** alur pengguna harus masuk akal, aman, dan menjaga privasi.
2. **Sebagai demo kompetisi:** juri harus bisa mencoba fitur dalam hitungan
   menit, tanpa menunggu 30 hari data.

Solusinya adalah **demo mode** dengan data sintetis 30 hari, ditambah dokumentasi
dan Postman collection agar semua endpoint bisa diuji. Tetapi demo mode tidak
boleh menjadi "jalan pintas" yang berbeda dari produksi; ia memakai jalur kode
yang sama, hanya dengan flag `is_demo` dan TTL.

### 1.1 Masalah yang mau diselesaikan

Bayangkan seorang mahasiswa atau pekerja muda. Setiap hari ia mengetik, berpindah
tab, fokus, kehilangan fokus, tidur larut, dan kadang merasa stres. Semua itu
terjadi **tanpa ia sadari polanya**.

Pertanyaan yang ingin dijawab Mindscape:

- Kapan sebenarnya jam paling fokus saya?
- Apakah stres saya hari ini benar-benar di atas kebiasaan saya, atau hanya
  perasaan sesaat?
- Apakah minggu ini lebih berat dari minggu lalu?
- Apakah 7 hari ke depan berisiko lebih berat?
- Apa langkah kecil yang bisa saya lakukan hari ini?
- Kalau saya sedang tidak baik-baik saja, apakah aplikasi ini bisa mengarahkan
  saya ke bantuan dengan aman?

Mindscape menjawab pertanyaan-pertanyaan itu dengan **data perilaku agregat**,
bukan dengan menebak isi pikiran.

### 1.2 Analogi besar: Mindscape seperti pelatih, bukan dokter

Bayangkan tiga jenis orang:

| Peran | Tugas | Analogi di Mindscape |
|---|---|---|
| Dokter | Mendiagnosis penyakit | **Tidak ada.** Mindscape tidak mendiagnosis. |
| Pelatih | Melihat pola latihan, memberi saran | **Ini Mindscape.** |
| Teman | Mendengarkan cerita | **AI Coach**, dengan batasan jelas. |

Pelatih yang baik tidak bilang "kamu sakit". Ia bilang:

> "Dalam 7 hari terakhir, waktu fokusmu turun 15 poin dan tidurmu rata-rata
> 5,8 jam. Coba geser satu sesi kerja berat ke pagi, dan tidur 20 menit lebih
> awal."

Itulah gaya seluruh sistem ini: **mengamati pola → menjelaskan dengan angka →
memberi langkah kecil → tidak menghakimi**.

### 1.3 Kenapa butuh backend?

Aplikasi yang dilihat pengguna (frontend) hanya menampilkan layar. Ia tidak
boleh dipercaya untuk menyimpan aturan penting, karena kode frontend bisa
dibaca, dimodifikasi, atau dilewati.

Backend adalah **tempat aturan ditegakkan**:

- Siapa yang boleh melihat data siapa.
- Apakah pengguna sudah memberi consent.
- Apakah data mentah boleh disimpan.
- Apakah sebuah quest boleh muncul saat safety aktif.
- Apakah penghapusan data benar-benar tuntas.

Frontend boleh "berbohong", backend tidak boleh percaya begitu saja. Karena itu
banyak aturan di project ini sengaja **diperiksa dua kali**: di route/middleware
dan di service.

### 1.4 Prinsip yang dipegang seluruh project

Ada enam prinsip yang akan kamu lihat berulang kali. Hafalkan ini, karena
hampir semua keputusan teknis berasal dari sini.

1. **Privasi dulu, bukan belakangan.**
   Data mentah seperti isi ketikan, URL, nama situs, kamera, dan mikrofon
   **tidak pernah disimpan**. Yang disimpan hanya agregat angka.

2. **Consent harus punya akibat nyata.**
   Kalau pengguna mencabut consent, hasil fitur harus berubah — bukan hanya
   tombolnya disembunyikan di UI.

3. **Safety lebih tinggi dari fitur lain.**
   Saat layar bantuan aktif, quest dijeda. Tidak ada quest yang mendorong
   pengguna "produktif" ketika ia sedang butuh bantuan.

4. **AI tidak boleh menjadi satu-satunya jalan.**
   Kalau LLM mati, lambat, atau mengembalikan jawaban aneh, fitur tetap jalan
   dengan template deterministik.

5. **Semua yang bisa dijelaskan harus dijelaskan.**
   Skor punya faktor pendorong. Quest punya alasan pemilihan. Forecast punya
   metode. Safety punya nama aturan.

6. **Jangan merusak yang sudah ada.**
   Kode awal (Fiber + GORM) dipertahankan. Tidak ada tabel, route, atau koneksi
   database yang diduplikasi.

---

## 2. Model mental: backend itu seperti sebuah gedung

Sebelum masuk ke file, bayangkan backend sebagai gedung dengan beberapa ruang.

```
Pengguna / Frontend
        │
        │  HTTP request (JSON + cookie)
        ▼
┌─────────────────────────────────────────────┐
│ 1. ROUTE        → pintu masuk & alamat       │
│ 2. MIDDLEWARE   → satpam & pemeriksa izin    │
│ 3. HANDLER      → resepsionis                │
│ 4. SERVICE      → koki / ahli yang bekerja   │
│ 5. REPOSITORY   → gudang / akses database    │
│ 6. DATABASE     → rak penyimpanan            │
└─────────────────────────────────────────────┘
        │
        │  HTTP response (envelope JSON)
        ▼
Pengguna / Frontend
```

### 2.1 Route — pintu dan alamat

Route menjawab pertanyaan: **"Request ini mau ke mana?"**

Contoh:

```go
api.Get("/insights/today", requireAuth, requireTypingConsent, insightHandler.Today)
```

Artinya:

- Metode `GET`
- Alamat `/api/v1/insights/today`
- Harus lewat `requireAuth` (harus login)
- Harus lewat `requireTypingConsent` (consent `typing_dynamics` aktif)
- Baru kemudian ditangani `insightHandler.Today`

Route **tidak berisi logika bisnis**. Ia hanya menyusun jalur.

### 2.2 Middleware — satpam

Middleware berjalan **sebelum** handler. Tugasnya memeriksa hal-hal umum:

- Apakah pengguna membawa token yang valid?
- Apakah sesinya masih hidup?
- Apakah consent untuk sinyal ini diberikan?
- Apakah request terlalu sering (rate limit)?
- Apakah ada request ID untuk pelacakan?

Kalau gagal, middleware langsung mengembalikan error. Handler tidak perlu tahu
caranya memeriksa token.

### 2.3 Handler — resepsionis

Handler adalah **lapisan tipis**. Tugasnya:

1. Membaca input dari HTTP (body, query, parameter, cookie).
2. Memanggil `Normalize()` dan `Validate()` pada DTO.
3. Mengambil `user_id` dari context (bukan dari body!).
4. Memanggil service.
5. Mengubah hasil service menjadi response DTO.
6. Mengirim envelope JSON dengan status code yang benar.

Handler **tidak boleh** berisi query database atau algoritma berat.

### 2.4 Service — koki

Service adalah tempat **logika bisnis**:

- Menghitung skor stres.
- Memilih quest dengan Thompson Sampling.
- Memanggil LLM dengan guardrail.
- Memutuskan apakah safety aktif.
- Memastikan transaksi database.

Service boleh memanggil repository, tetapi tidak boleh tahu tentang
`fiber.Ctx`. Ia menerima `context.Context` dan input biasa.

### 2.5 Repository — gudang

Repository adalah satu-satunya lapisan yang **tahu SQL/GORM**. Tugasnya:

- `FindByID`, `List`, `Create`, `Update`, `Delete`.
- Query dengan `WHERE user_id = ?` agar data tidak bocor.
- Transaksi bila beberapa operasi harus atomik.

Dengan pemisahan ini, kalau suatu hari database diganti, hanya repository yang
berubah.

### 2.6 Database — rak penyimpanan

PostgreSQL menyimpan data. Skema dijaga oleh migration SQL, bukan hanya
`AutoMigrate`. Ini penting karena constraint seperti `CHECK`, foreign key,
`ON DELETE CASCADE`, dan unique index adalah bagian dari aturan bisnis.

---

## 3. Perjalanan satu request (contoh nyata)

Mari kita ikuti satu request sederhana:

```
GET /api/v1/insights/today
Cookie: ms_at=<access token>
```

### Langkah 1 — Fiber menerima request

`main.go` sudah memasang middleware global:

- `Recover()` → kalau ada panic, server tidak mati.
- `RequestID()` → setiap request diberi ID untuk log.
- `Logger()` → mencatat metode, path, status, latency.
- `Secure()` → header keamanan.
- `CORS` → mengizinkan frontend dari origin tertentu.

### Langkah 2 — Route mencocokkan

Route `/insights/today` ditemukan. Sebelum handler, ada dua middleware:

1. `middlewares.Auth`
2. `middlewares.RequireConsent(..., typing_dynamics)`

### Langkah 3 — Auth memeriksa cookie

`Auth` mengambil token dari cookie `ms_at` (atau header `Authorization: Bearer`
untuk klien non-browser). Lalu:

1. Mem-parsing JWT dengan `JWT_SECRET`.
2. Memastikan token belum kedaluwarsa.
3. Mengambil `session_id` dari claims.
4. Mencari sesi di `auth_sessions`.
5. Memastikan sesi belum dicabut dan belum kedaluwarsa.
6. Memuat user dari database.
7. Menaruh `user_id` dan user di `Locals`.

Kalau langkah mana pun gagal, response langsung `401`.

### Langkah 4 — Consent memeriksa izin

`RequireConsent` membaca tabel `consents` untuk `(user_id, typing_dynamics)`.
Kalau belum diberikan, response:

```json
{
  "data": null,
  "error": {
    "code": "CONSENT_REQUIRED",
    "message": "Persetujuan (consent) untuk sinyal ini belum diberikan",
    "details": { "signal": "typing_dynamics" }
  }
}
```

Status HTTP: `403`.

### Langkah 5 — Handler

Handler `Today` hanya:

- Mengambil `user_id` dari `middlewares.CurrentUserID(c)`.
- Mengambil timezone user.
- Memanggil `analysisService.Today(...)`.
- Mengubah hasil menjadi `dto.InsightTodayResponse`.
- Mengirim `utils.OK(c, response)`.

### Langkah 6 — Service

`AnalysisService.Today` melakukan hal yang lebih menarik:

1. Menentukan "hari ini" menurut timezone user.
2. Membaca `daily_summary` hari ini.
3. Memutuskan apakah perlu menghitung ulang:
   - belum ada ringkasan, atau
   - ada data window/check-in baru setelah `computed_at`, atau
   - ada perubahan consent setelah `computed_at`.
4. Kalau perlu, jalankan `Recompute`.
5. Membaca tren 14 hari.
6. Menyusun satu insight utama dan faktor penjelasnya.

### Langkah 7 — Repository & database

Repository menjalankan query dengan `user_id` dari sesi. Tidak ada
`user_id` dari body. Ini mencegah pengguna melihat data pengguna lain hanya
dengan mengubah payload.

### Langkah 8 — Response

Handler mengirim:

```json
{
  "data": {
    "date": "2026-12-13",
    "summary": { "...": "..." },
    "trend": [],
    "insight": {
      "code": "kondisi_baik",
      "title": "Hari ini relatif sesuai kebiasaanmu",
      "message": "Tidak ada penyimpangan besar dari baseline...",
      "tone": "tenang"
    },
    "explainer": { "question": "Kenapa saya bilang ini?", "factors": [] },
    "disclaimer": "Bukan diagnosis medis..."
  },
  "error": null
}
```

Perhatikan: **selalu ada `data` dan `error`**. Frontend tidak perlu menebak
bentuk response.

---

## 4. Peta folder: setiap folder punya "pekerjaan"

Ini peta besarnya. Jangan hafal isinya; pahami **peran** tiap folder.

```
MindScape/
├── main.go                  → titik start aplikasi
├── configs/                 → membaca env & validasi konfigurasi
├── databases/               → koneksi PostgreSQL & migration runner
├── migrations/              → skema SQL & seed katalog
├── models/                  → bentuk tabel (GORM)
├── dto/                     → bentuk request/response API + validasi
├── repositories/            → query database
├── services/                → logika bisnis & algoritma
├── handlers/                → HTTP: baca input, panggil service, kirim JSON
├── middlewares/             → auth, consent, logger, recover, security
├── routes/                  → wiring semua dependency & daftar endpoint
├── seeder/                  → data sintetis untuk demo
├── scheduler/               → pembersihan akun demo kedaluwarsa
├── utils/                   → envelope response, error, validator, helper
├── tests/                   → integration test dengan PostgreSQL nyata
├── docs/                    → dokumentasi
└── collection.json          → Postman collection siap pakai
```

### 4.1 `main.go` — titik start

Urutannya penting:

1. Muat konfigurasi (`config.LoadEnv`).
2. Koneksi database (`database.ConnectDB`).
3. Jalankan migrasi (`database.Migrate`).
4. Jalankan scheduler pembersih demo.
5. Buat aplikasi Fiber + middleware global.
6. Daftarkan route.
7. Jalankan server.
8. Tangkap `SIGINT`/`SIGTERM` dan matikan dengan rapi.

Analogi: membuka restoran.

- Cek izin & resep dulu (config).
- Nyalakan dapur (database).
- Siapkan meja (migration).
- Pasang satpam & resepsionis (middleware).
- Buka pintu (listen).
- Saat tutup, matikan kompor pelan-pelan (graceful shutdown).

### 4.2 `configs/` — membaca lingkungan

`configs/config.go` membaca `.env` dan environment proses. Nilai penting:

- `PORT`, `DB_*`, `JWT_SECRET`
- `JWT_ACCESS_TTL` (default 15 menit)
- `JWT_REFRESH_TTL` (default 30 hari)
- `CORS_ORIGINS` (origin eksplisit, tanpa wildcard, untuk CORS credentials + `OriginCheck`)
- `COOKIE_DOMAIN`, `COOKIE_SECURE`, `COOKIE_SAMESITE` (`none` wajib `Secure`; production wajib `Secure`)
- rate limit: global, auth, demo, coach
- `DEMO_TTL` (default 24 jam)
- `LLM_PROVIDER`, `GEMINI_API_KEY`, `LLM_MODEL`, `LLM_TIMEOUT`

`Validate()` memastikan hal wajib tidak kosong. Kalau `JWT_SECRET` kurang dari
32 karakter, aplikasi **menolak start**. Ini lebih baik daripada berjalan
dengan keamanan lemah tanpa disadari.

### 4.3 `databases/` — koneksi & migrasi

`database.ConnectDB` membuat pool koneksi GORM/PostgreSQL, mengatur jumlah
koneksi maksimum, dan melakukan `Ping`.

`database.Migrate` menjalankan file SQL bernomor dari folder `migrations/`.
File di-embed ke binary, jadi saat deploy tidak perlu membawa folder SQL
terpisah. Runner mencatat migrasi yang sudah dijalankan di tabel
`schema_migrations`.

Ada **baseline detection**: kalau database sudah dibuat manual dari
`schema.sql`, runner tidak mengulang `0001_init.sql`; ia menandai baseline lalu
melanjutkan migrasi berikutnya. Ini mencegah error "table already exists".

### 4.4 `models/` — bentuk tabel

Model GORM adalah representasi tabel di Go. Contoh `users.User`:

```go
type User struct {
    ID            uuid.UUID
    Email         *string
    PasswordHash  *string
    DisplayName   string
    Timezone      string
    IsDemo        bool
    DemoExpiresAt *time.Time
    ...
}
```

Perhatikan:

- `PasswordHash` punya tag `json:"-"`, jadi **tidak pernah** ikut response.
- `Email` boleh `NULL` karena akun demo tidak punya email.
- `IsDemo` + `DemoExpiresAt` memisahkan akun demo dari akun asli.

Model **tidak** berisi logika bisnis. Ia hanya bentuk data.

### 4.5 `dto/` — bentuk API dan validasi

DTO (Data Transfer Object) adalah "kontrak" antara frontend dan backend.

Contoh `CheckinUpsertRequest`:

```go
type CheckinUpsertRequest struct {
    CheckinDate string
    Mood        int16
    Energy      *int16
    StressSelf  *int16
    SleepHours  *float64
    Note        *string
    Tags        []string
}
```

Setiap DTO punya:

- `Normalize()` → merapikan input (trim spasi, bulatkan angka, ubah alias).
- `Validate()` → memeriksa aturan (rentang, format, panjang).

Kenapa dipisah dari model? Karena **bentuk input API tidak harus sama dengan
bentuk tabel**. Contoh: API menerima `tags` sebagai daftar kode, sedangkan
database menyimpannya di tabel pivot `checkin_tags`.

### 4.6 `repositories/` — query database

Setiap repository fokus pada satu area:

- `UserRepository`
- `SessionRepository`
- `ConsentRepository`
- `CheckinRepository`
- `WindowRepository`
- `AnalysisRepository`
- `FocusDNARepository`
- `CoachRepository`
- `SafetyRepository`
- `PrivacyRepository`
- `ForecastRepository`
- `QuestRepository`

Aturan tidak tertulis yang penting:

> **Setiap query data pengguna harus menyertakan `user_id`.**

Bukan hanya karena tampilan, tetapi karena keamanan. Kalau lupa, satu pengguna
bisa membaca data pengguna lain.

### 4.7 `services/` — tempat otak bekerja

Ini folder terbesar. Beberapa file penting:

| File | Perannya |
|---|---|
| `auth_service.go` | register, login, refresh, logout, sesi |
| `token.go` | membuat & mem-parsing JWT, hash refresh token |
| `consent_service.go` | membaca & mengubah consent |
| `demo_service.go` | membuat akun demo + data sintetis |
| `checkin_service.go` | upsert check-in, validasi tanggal lokal |
| `window_service.go` | ingestion feature window |
| `analysis_service.go` | baseline EWMA, skor stres/fokus, kondisi, dashboard |
| `focus_dna_engine.go` | K-Means, silhouette, label klaster |
| `focus_dna_service.go` | orkestrasi Focus DNA |
| `coach_service.go` | AI Coach, guardrail, fallback |
| `llm_client.go` | klien Gemini |
| `safety_service.go` | aturan safety, event, acknowledge |
| `safety_keywords.go` | daftar kata kunci krisis |
| `help_resources.go` | kanal bantuan |
| `forecast_engine.go` | Holt-Winters / linear |
| `forecast_service.go` | orkestrasi forecast |
| `quest_engine.go` | Thompson Sampling |
| `quest_service.go` | quest harian & respons |
| `weekly_service.go` | laporan mingguan |
| `privacy_service.go` | hapus semua data |

### 4.8 `handlers/` — HTTP saja

Handler membaca request dan menulis response. Contoh tanggung jawabnya:

- `auth_handler.go` → set/clear cookie.
- `checkin_handler.go` → parse body, panggil service.
- `errors.go` → mengubah error menjadi envelope JSON.
- `cookies.go` → konfigurasi cookie `ms_at` dan `ms_rt`.

Handler sengaja tipis agar mudah diuji dan tidak bercampur dengan algoritma.

### 4.9 `middlewares/` — pemeriksa lintas fitur

- `auth.go` → validasi access token & sesi.
- `consent.go` → pastikan consent sinyal tertentu.
- `context.go` → helper mengambil `user_id`.
- `logger.go` → log request.
- `requestid.go` → ID unik per request.
- `recover.go` → mencegah panic mematikan server.
- `secure.go` → header keamanan.
- `cors.go` → CORS dengan credentials (`AllowCredentials: true`) dan daftar origin eksplisit.
- `origin_check.go` → validasi `Origin`/`Referer` untuk `POST/PUT/PATCH/DELETE`; origin asing ditolak `403 FORBIDDEN` (pertahanan CSRF saat `SameSite=None`).

### 4.10 `routes/` — tempat semua disambung

`routes.SetupRoutes` adalah "papan wiring". Di sini:

1. Semua repository dibuat.
2. Semua service dibuat dengan dependency-nya.
3. Semua handler dibuat.
4. Route didaftarkan.
5. Fallback 404/405 didaftarkan.

Kalau kamu ingin tahu endpoint apa saja yang ada, buka file ini. Itu adalah
daftar paling jujur.

### 4.11 `seeder/` — data demo sintetis

Demo mode butuh data yang langsung "hidup". Seeder membuat 30 hari data
sintetis:

- check-in harian,
- feature window,
- daily summary,
- baseline,
- focus cluster,
- forecast,
- quest log,
- consent.

Seed-nya tetap (`2027`), sehingga demo bisa direproduksi. Data ini **sintetis**,
bukan data orang sungguhan.

### 4.12 `scheduler/` — pekerjaan latar

`demo_cleanup.go` berjalan di goroutine dan menghapus akun demo yang sudah
kedaluwarsa. Karena semua tabel turunan memakai `ON DELETE CASCADE`, satu
`DELETE FROM users` cukup untuk membersihkan semuanya.

### 4.13 `utils/` — alat bersama

- `response.go` → envelope `{data, error, meta}`.
- `errors.go` → `AppError` dengan status HTTP & kode stabil.
- `validator.go` → validator manual (email, password, timezone, rentang, dll).
- helper lain → parsing, konversi, dll.

### 4.14 `tests/` — bukti, bukan hiasan

Integration test berjalan dengan PostgreSQL nyata (database `mindscape_test`).
Ini penting karena banyak aturan justru hidup di database: unique constraint,
cascade, transaksi, dan query.

Unit test menguji algoritma murni tanpa database, misalnya:

- pemilihan `k` pada K-Means,
- sampling Beta,
- perhitungan forecast,
- normalisasi aksi quest,
- validasi DTO.

---

## 5. Konsep yang muncul berulang kali

Bagian ini adalah "kamus kecil" yang akan membuat sisa dokumen lebih mudah
dipahami.

### 5.1 Envelope JSON: satu bentuk untuk semua response

Semua response sukses:

```json
{ "data": { ... }, "error": null }
```

Semua response gagal:

```json
{
  "data": null,
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Input tidak valid",
    "details": { "email": "format email tidak valid" }
  }
}
```

Kenapa begini?

- Frontend hanya perlu satu cara membaca response.
- `error.code` stabil, jadi frontend bisa menampilkan pesan sendiri.
- `error.message` aman untuk ditampilkan.
- Detail internal (stack trace, SQL error) **tidak pernah** dikirim ke klien.

Kode error yang sering muncul:

| Kode | HTTP | Arti |
|---|---|---|
| `VALIDATION_ERROR` | 400 | Input tidak valid |
| `INVALID_JSON` | 400 | Body bukan JSON yang valid |
| `UNAUTHORIZED` | 401 | Belum login / token tidak valid |
| `TOKEN_EXPIRED` | 401 | Access token kedaluwarsa |
| `FORBIDDEN` | 403 | Tidak punya izin |
| `CONSENT_REQUIRED` | 403 | Consent sinyal belum diberikan |
| `NOT_FOUND` | 404 | Data tidak ditemukan |
| `CONFLICT` | 409 | Bentrok dengan state saat ini |
| `RATE_LIMITED` | 429 | Terlalu banyak request |
| `INTERNAL_ERROR` | 500 | Kesalahan server |

### 5.2 `context.Context`: "bawa deadline dan pembatalan"

Hampir semua service menerima `context.Context`. Ini bukan formalitas.

Bayangkan pengguna menutup aplikasi di tengah request. Tanpa context, server
tetap menghabiskan waktu mengerjakan query yang tidak lagi dibutuhkan. Dengan
context:

- Request bisa dibatalkan.
- Query database bisa dibatalkan.
- Panggilan LLM bisa dibatasi timeout.

Contoh di health check:

```go
ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
defer cancel()
```

### 5.3 Autentikasi: dua cookie, dua peran

Mindscape memakai **dua token**:

| Token | Nama cookie | Umur | Sifat | Disimpan di DB? |
|---|---|---|---|---|
| Access token | `ms_at` | 15 menit | JWT | Tidak |
| Refresh token | `ms_rt` | 30 hari | Opaque acak | Hanya **hash**-nya |

Kenapa dua?

- Access token pendek: kalau bocor, dampaknya singkat.
- Refresh token panjang: pengguna tidak perlu login terus.
- Refresh token dirotasi setiap kali dipakai.
- Kalau refresh token dicuri dan dipakai, sesi bisa dicabut.

Kenapa hanya hash yang disimpan?

Karena database bisa bocor. Kalau yang disimpan token asli, penyerang bisa
langsung memakainya. Dengan hash SHA-256, token asli tidak bisa dipulihkan.

Cookie diset `HttpOnly`, artinya JavaScript di browser **tidak bisa** membaca
token. Ini melindungi dari XSS.

### 5.4 Consent granular: enam sinyal

Pengguna tidak memberi satu consent untuk semuanya. Ada enam sinyal:

| Sinyal | Untuk apa |
|---|---|
| `typing_dynamics` | Dinamika mengetik agregat (WPM, error rate, pause) |
| `tab_activity` | Frekuensi pindah tab |
| `idle_activity` | Rasio idle |
| `scroll_activity` | Kecepatan scroll |
| `checkin_data` | Mood, energi, stres, tidur, catatan check-in |
| `coach_llm` | Mengirim ringkasan angka ke LLM |

Aturan penting:

- `POST /windows` wajib `typing_dynamics`, `tab_activity`, `idle_activity`.
  Kalau ada `scroll_velocity`, wajib `scroll_activity`.
- Check-in wajib `checkin_data`.
- Insight, Focus DNA, forecast, quest, weekly wajib `typing_dynamics`.
- Coach wajib `typing_dynamics` **dan** `coach_llm`.
- Safety **tidak** wajib consent apa pun.

Kenapa safety tidak butuh consent? Karena tombol bantuan harus selalu bisa
dipakai, bahkan oleh pengguna yang baru saja mencabut semua consent datanya.

### 5.5 Timezone: "hari ini" milik pengguna, bukan server

Server berjalan di UTC. Pengguna bisa berada di `Asia/Jakarta`,
`Asia/Makassar`, atau `Asia/Jayapura`.

Kalau server memakai UTC mentah-mentah, check-in jam 01.00 WIB akan dianggap
"kemarin". Itu salah.

Karena itu:

- `users.timezone` menyimpan timezone pengguna.
- Tanggal check-in dihitung dari timezone pengguna.
- `window_start` dan `window_end` disimpan UTC, tetapi `hour_of_day` dihitung
  dari jam lokal pengguna.
- "Hari ini" pada insight, forecast, quest, dan weekly mengikuti timezone
  pengguna.

### 5.6 Transaksi: semua berhasil, atau tidak sama sekali

Bayangkan check-in menyimpan:

1. Baris `checkins`.
2. Beberapa baris `checkin_tags`.

Kalau langkah 1 berhasil tetapi langkah 2 gagal, data menjadi setengah jadi.
Transaksi mencegah itu: kalau ada error, semuanya dibatalkan (`ROLLBACK`).

Transaksi dipakai di tempat-tempat penting:

- Check-in + tag.
- Recompute baseline + summary + conditions.
- Forecast: hapus baris lama + tulis baris baru.
- Quest: update status + update bandit.
- Hapus semua data: satu `DELETE FROM users`.

### 5.7 Idempotency: aman dipanggil berulang

Idempotent artinya "melakukan hal yang sama berkali-kali menghasilkan efek
yang sama".

Contoh:

- `POST /windows` idempoten per `(user_id, window_start)`. Kalau ekstensi
  mengirim ulang window yang sama, tidak ada duplikat.
- `POST /checkins` adalah upsert per `(user_id, checkin_date)`. Mengisi ulang
  hari yang sama akan memperbarui, bukan membuat baris kedua.
- `POST /insights/recompute` pada tanggal yang sama menimpa summary, bukan
  menambah.
- `GET /forecast` mengganti baris forecast hari ini, bukan menumpuk.
- `GET /quests/today` mengembalikan daftar yang sama bila sudah dibuat.
- `POST /quests/:id/respond` dengan status yang sama tidak menambah pull bandit.

Kenapa penting? Karena jaringan tidak sempurna. Frontend bisa retry. Tanpa
idempotency, retry bisa membuat data ganda.

### 5.8 Strict JSON: tolak field yang tidak dikenal

Endpoint tertentu memakai parser JSON ketat:

- `POST /windows`
- `POST /coach/chat`
- `DELETE /me/data`

Kalau body berisi field asing seperti `url`, `keystrokes`, `site_name`, atau
`user_id`, request ditolak `400 INVALID_JSON`/`VALIDATION_ERROR`.

Kenapa?

1. Mencegah data mentah yang tidak boleh disimpan.
2. Mencegah pengguna mencoba mengubah `user_id`.
3. Membuat kontrak API jelas.

### 5.9 Defense-in-depth: periksa dua kali

Untuk consent dan kepemilikan data, pengecekan tidak hanya di middleware.
Service juga memeriksa ulang.

Contoh:

- Route `GET /forecast` memasang `RequireConsent(typing_dynamics)`.
- `ForecastService.Get` juga memanggil `loadConsentMask` dan menolak bila
  consent tidak ada.

Ini sengaja "berlebihan". Kalau suatu hari route berubah dan middleware lupa
dipasang, service masih melindungi.

### 5.10 Rate limit: melindungi dari penyalahgunaan

Ada beberapa lapisan:

| Lingkup | Default | Tujuan |
|---|---|---|
| Global | 120/menit/IP | Mencegah banjir request |
| Auth | 10/menit/IP | Mencegah brute-force password |
| Demo | 5/menit/IP | Mencegah pembuatan akun demo berulang |
| Coach | 12/menit/user | Mencegah biaya LLM berlebihan |

Rate limit disimpan di memori proses. Untuk demo kompetisi ini cukup. Untuk
produksi nyata, bisa diganti Redis tanpa mengubah handler.

### 5.11 Demo mode: akun sungguhan dengan data sintetis

Demo bukan "jalan pintas khusus". Akun demo adalah **user sungguhan** di tabel
`users`, dengan:

- `is_demo = true`
- `demo_expires_at = now + 24 jam`
- tanpa email/password
- seluruh data sintetis 30 hari

Karena ia user sungguhan, semua endpoint bekerja normal. Tidak ada cabang kode
"kalau demo, lakukan X". Yang membedakan hanya flag dan data awal.

Scheduler menghapus akun demo kedaluwarsa setiap jam. Cascade menghapus semua
data turunannya.

### 5.12 Masking consent: data yang dicabut tidak boleh "muncul lagi"

Misalnya pengguna mencabut `checkin_data`. Maka:

- Endpoint check-in mengembalikan `403`.
- Forecast tidak memakai komponen tidur.
- Laporan mingguan menyembunyikan tidur, mood, dan jumlah check-in.
- Insight yang tersimpan dihitung ulang karena consent berubah.

Ini yang dimaksud "consent punya akibat nyata".

### 5.13 Fallback: fitur tetap hidup tanpa LLM

AI Coach memanggil Gemini. Tetapi kalau:

- `GEMINI_API_KEY` kosong,
- provider bukan Gemini,
- timeout 8 detik,
- API error,
- output tidak lolos validasi,

maka Coach mengembalikan **template deterministik** dengan
`fallback_used=true`. Sapaan, pertanyaan tentang Mindscape, topik di luar
cakupan, rekomendasi luar tiket, dan pertanyaan data yang belum tersedia
memakai template deterministik yang tidak membutuhkan LLM.

Artinya demo tidak pernah "kosong" hanya karena internet atau API key bermasalah.

---

## 6. Database dalam bahasa manusia

Kalau kamu membuka `migrations/0001_init.sql`, kamu akan melihat banyak tabel.
Jangan panik. Kita kelompokkan menjadi empat keluarga.

### 6.1 Keluarga identitas & izin

| Tabel | Isi | Analogi |
|---|---|---|
| `users` | akun, timezone, status demo | kartu identitas |
| `auth_sessions` | sesi refresh token (hash saja) | daftar perangkat yang login |
| `consents` | izin per sinyal | lembar persetujuan |

`users` punya constraint penting:

```sql
CHECK (is_demo OR (email IS NOT NULL AND password_hash IS NOT NULL))
CHECK (NOT is_demo OR demo_expires_at IS NOT NULL)
```

Artinya:

- Akun asli **wajib** punya email dan password.
- Akun demo **wajib** punya tanggal kedaluwarsa.

Database ikut menjaga aturan, bukan hanya kode Go.

### 6.2 Keluarga aktivitas

| Tabel | Isi |
|---|---|
| `tasks` | tugas pengguna (judul, tipe, kesulitan, status) |
| `focus_sessions` | sesi fokus (mulai, selesai, alasan berhenti) |
| `feature_windows` | agregat sinyal per jendela waktu |
| `activity_tags` | katalog tag check-in (global) |
| `checkins` | check-in harian |
| `checkin_tags` | pivot check-in ↔ tag |
| `activity_sessions` | satu baris per rentang buka web (mulai, heartbeat terakhir, selesai, pindah tab) |
| `activity_hourly` | agregat detik aktif + pindah tab per tanggal lokal + jam |

`feature_windows` adalah contoh paling jelas dari prinsip privasi. Kolomnya
hanya:

- `typing_wpm`
- `error_rate`
- `pause_ms_median`
- `tab_leave_count`
- `idle_ratio`
- `scroll_velocity`
- `task_type`
- `hour_of_day`

Tidak ada `keystrokes`, `url`, `site_name`, atau `content`. Memang tidak ada
kolomnya, jadi walaupun kode mencoba menyimpan, database akan menolak.

Prinsip yang sama berlaku untuk `activity_sessions` dan `activity_hourly`.
Kolomnya hanya timestamp, `active_seconds`, `tab_switch_count`, dan
`end_reason`. Tidak ada kolom untuk URL, judul halaman, nama situs, atau isi
ketikan — jadi aktivitas web bisa diukur tanpa merekam apa yang dibuka.

### 6.3 Keluarga hasil analisis

| Tabel | Isi |
|---|---|
| `feature_baselines` | rata-rata & varians EWMA per fitur |
| `daily_summary` | ringkasan harian: stres, fokus, tidur, mood, faktor |
| `daily_conditions` | kondisi yang terpicu per hari |
| `condition_labels` | katalog nama & aturan kondisi |
| `focus_clusters` | hasil K-Means Focus DNA |
| `forecasts` | proyeksi burnout 7 hari |
| `drift_events` | (skema tersedia, belum diekspos) |
| `pattern_insights` | (skema tersedia, belum diekspos) |

Tabel-tabel ini adalah "hasil olahan". Mereka tidak menyimpan data mentah.

### 6.4 Keluarga interaksi

| Tabel | Isi |
|---|---|
| `coach_messages` | pesan Coach + ringkasan input |
| `safety_events` | event safety (hanya nama aturan) |
| `quests` | katalog quest (global) |
| `quest_conditions` | quest cocok untuk kondisi apa |
| `quest_log` | quest yang ditampilkan & respons pengguna |
| `bandit_arms` | state Thompson Sampling |
| `schedule_suggestions` | (skema tersedia, belum diekspos) |
| `schedule_items` | (skema tersedia, belum diekspos) |

### 6.5 Katalog global vs data pengguna

Ini penting untuk privasi:

- **Katalog global** tidak dihapus saat pengguna menghapus akun:
  `activity_tags`, `condition_labels`, `quests`, `quest_conditions`.
- **Data pengguna** dihapus lewat cascade:
  semua yang punya `user_id`.

Kenapa katalog tidak dihapus? Karena ia bukan milik satu pengguna. Menghapusnya
akan merusak pengguna lain.

### 6.6 Cascade: satu tombol, bersih total

Hampir semua tabel turunan punya:

```sql
user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE
```

Artinya: ketika baris `users` dihapus, semua baris yang merujuk ke user itu
ikut terhapus otomatis.

Ini membuat `DELETE /me/data` bisa sesederhana satu query di dalam transaksi.
Tidak ada data yatim yang tertinggal.

### 6.7 Kenapa ada `schema_migrations`?

Karena migrasi harus tahu mana yang sudah dijalankan. Tanpa catatan, aplikasi
akan mencoba membuat tabel yang sudah ada dan gagal.

Runner migrasi:

1. Membuat tabel `schema_migrations` bila belum ada.
2. Membaca file `0001_init.sql`, `0002_seed_reference.sql`, dst.
3. Melewati yang sudah tercatat.
4. Menjalankan sisanya dalam transaksi.
5. Mencatat versi yang berhasil.

### 6.8 Unique constraint yang menyelamatkan data

Beberapa contoh:

| Constraint | Mencegah |
|---|---|
| `users.email` unique | dua akun dengan email sama |
| `auth_sessions.refresh_token_hash` unique | hash token ganda |
| `checkins (user_id, checkin_date)` unique | dua check-in di hari yang sama |
| `feature_windows (user_id, window_start)` unique | window ganda saat retry |
| `daily_summary (user_id, summary_date)` unique | summary ganda |
| `forecasts (user_id, generated_on, target_date)` unique | forecast ganda |
| `bandit_arms (user_id, quest_id, time_bucket)` unique | state bandit ganda |

Unique constraint adalah "satpam terakhir". Walaupun kode punya bug, database
tetap menjaga integritas.

---

## 7. Fitur demi fitur

Sekarang kita masuk ke bagian utama. Untuk setiap fitur, kita jawab empat hal:

1. **Masalahnya apa?**
2. **Cara kerjanya bagaimana?**
3. **Endpoint & file mana?**
4. **Apa yang sering disalahpahami?**

### Peta fitur

| Kode | Fitur | Endpoint utama |
|---|---|---|
| F1 | Autentikasi & consent | `/auth/*`, `/me`, `/consents` |
| F2 | Demo mode | `/demo/start` |
| F3 | Daily check-in | `/checkins`, `/activity-tags` |
| F4 | Focus Room ingestion | `/windows` |
| F5 | Dashboard insight | `/insights/today` |
| F6 | Baseline & anomali | `/insights/recompute` |
| F7 | AI Coach | `/coach/insight`, `/coach/chat` |
| F8 | Safety net | `/safety/*` |
| F9 | Focus DNA | `/focus-dna` |
| F10 | Forecast burnout | `/forecast` |
| F11 | Recharge Quests | `/quests/today`, `/quests/:id/respond`, `/feedback` |
| F12/X7 | Laporan mingguan | `/reflection/weekly` |
| F13 | Pusat privasi | `/me/data` |
| F14 | Penjelas "Kenapa?" | bagian dari `/insights/today` |
| F15 | Activity tracking (waktu aktif, jam produktif, jam rawan) | `/activity/sessions/*`, `/activity/today`, `/activity/rhythm` |

---

### 7.1 F1 — Autentikasi & consent

#### Masalah

Bagaimana mengenali pengguna, menjaga sesi, dan memastikan data hanya dipakai
sesuai izin?

#### Cara kerja

**Register**

```
POST /api/v1/auth/register
{
  "email": "budi@example.com",
  "password": "kata-sandi-panjang",
  "display_name": "Budi",
  "timezone": "Asia/Jakarta",
  "consents": { "typing_dynamics": true }
}
```

Yang terjadi:

1. Validasi email, password, timezone, consent.
2. Hash password dengan bcrypt (cost default 12).
3. Simpan user.
4. Simpan consent awal (bila ada).
5. Buat access token + refresh token.
6. Set cookie `ms_at` dan `ms_rt`.
7. Return profil user + waktu kedaluwarsa token.

**Login**

```
POST /api/v1/auth/login
{ "email": "...", "password": "..." }
```

Password dicocokkan dengan hash. Bila benar, sesi baru dibuat.

**Refresh**

```
POST /api/v1/auth/refresh
Cookie: ms_rt=<refresh token>
```

Refresh token lama dicari berdasarkan hash. Bila valid:

1. Token lama dicabut/diganti.
2. Token baru dibuat.
3. Cookie diperbarui.

Ini disebut **rotasi**. Tujuannya: kalau token lama bocor, ia sudah tidak
berlaku setelah dipakai sekali.

**Logout**

```
POST /api/v1/auth/logout
Cookie: ms_rt=<refresh token>
```

Sesi dicabut, cookie dihapus. Access token lama akan gagal karena middleware
memeriksa sesi di database, bukan hanya signature JWT.

**Consent**

```
GET /api/v1/consents
PUT /api/v1/consents
{ "signals": { "checkin_data": false } }
```

`PUT` bisa memberi atau mencabut. Setiap perubahan mencatat `granted_at` atau
`revoked_at`.

#### File utama

- `services/auth_service.go`
- `services/token.go`
- `services/consent_service.go`
- `handlers/auth_handler.go`
- `handlers/cookies.go`
- `handlers/consent_handler.go`
- `middlewares/auth.go`
- `middlewares/consent.go`
- `models/users/*.go`

#### Sering disalahpahami

> "Access token disimpan di localStorage saja, kan?"

Tidak. Token disimpan di cookie `HttpOnly`. Frontend tidak membacanya; browser
mengirimkannya otomatis. Ini melindungi dari XSS.

> "Logout cukup hapus cookie di frontend."

Tidak cukup. Cookie bisa disalin. Logout harus **mencabut sesi di database**
agar token yang sudah disalin tidak berlaku.

---

### 7.2 F2 — Demo mode

#### Masalah

Juri datang ke booth. Mereka tidak punya 30 hari data. Kalau harus mendaftar
dan mengisi data, demo tidak menarik.

#### Cara kerja

```
POST /api/v1/demo/start
```

Satu request menghasilkan:

- user demo baru (`is_demo=true`),
- sesi login,
- cookie,
- 30 hari data sintetis,
- baseline & summary yang sudah siap,
- episode stres/burnout yang sengaja ditanam,
- quest log beberapa hari terakhir.

Semua dalam **satu transaksi**. Kalau gagal di tengah, tidak ada data setengah
jadi.

Statistik yang dikembalikan memberi tahu frontend bahwa data siap:

```json
{
  "days": 30,
  "checkins": 30,
  "feature_windows": 120,
  "daily_summaries": 30,
  "baseline_ready": true,
  "known_episodes": [...]
}
```

#### TTL & pembersihan

Akun demo berlaku 24 jam (`DEMO_TTL`). Scheduler berjalan setiap jam dan
menghapus akun yang sudah lewat. Cascade membersihkan seluruh data turunannya.

#### File utama

- `services/demo_service.go`
- `seeder/demo.go`
- `seeder/demo_data.go`
- `scheduler/demo_cleanup.go`
- `handlers/demo_handler.go`

#### Sering disalahpahami

> "Data demo kan palsu, jadi boleh ditaruh di tabel terpisah."

Tidak. Justru karena memakai tabel yang sama, demo menguji jalur produksi yang
sebenarnya. Yang membedakan hanya flag `is_demo` dan TTL. Tidak ada jalur kode
khusus demo.

> "Demo bisa dipakai selamanya."

Tidak. TTL dan cleanup mencegah penumpukan akun serta data sintetis.

---

### 7.3 F3 — Daily check-in

#### Masalah

Sinyal perilaku (mengetik, pindah tab) tidak menangkap perasaan dan tidur.
Check-in mengisi celah itu.

#### Cara kerja

```
POST /api/v1/checkins
{
  "mood": 3,
  "energy": 2,
  "stress_self": 4,
  "sleep_hours": 5.5,
  "note": "Hari ini banyak rapat.",
  "tags": ["begadang", "kerja_lembur"]
}
```

Aturan:

- `mood` wajib 1–5.
- `energy`, `stress_self` opsional 1–5.
- `sleep_hours` 0–24, dibulatkan 1 desimal.
- `note` maksimal 1000 karakter.
- `tags` maksimal 10, kode harus ada di katalog.
- `checkin_date` opsional; default hari ini menurut timezone user.

**Upsert**, bukan insert biasa. Kalau hari ini sudah check-in, data diperbarui.
Response `201` untuk baris baru, `200` untuk pembaruan.

Kalau catatan mengandung kata kunci krisis, safety event dibuat dan response
menyertakan `safety`. Check-in tetap tersimpan; catatan **tidak** disalin ke
`safety_events`.

#### File utama

- `services/checkin_service.go`
- `repositories/checkin_repository.go`
- `handlers/checkin_handler.go`
- `dto/checkin.go`

#### Sering disalahpahami

> "Check-in itu seperti jurnal, jadi catatannya bebas disimpan di mana saja."

Catatan adalah data sensitif. Ia disimpan di `checkins.note`, tetapi tidak
pernah dikirim ke LLM, tidak masuk `safety_events`, dan ikut terhapus saat
akun dihapus.

---

### 7.4 F4 — Focus Room ingestion

#### Masalah

Bagaimana mengukur fokus tanpa mengintip isi pekerjaan pengguna?

#### Cara kerja

Ekstensi/browser mengirim **agregat** setiap 5 menit:

```
POST /api/v1/windows
{
  "window_start": "2026-12-13T09:00:00+07:00",
  "window_end": "2026-12-13T09:05:00+07:00",
  "typing_wpm": 55.2,
  "error_rate": 0.04,
  "pause_ms_median": 320,
  "tab_leave_count": 2,
  "idle_ratio": 0.12,
  "task_type": "deep_work"
}
```

Yang **tidak** boleh ada:

- `keystrokes`
- `url`
- `site_name`
- `content`
- `user_id`

Kalau ada, parser ketat menolak.

Aturan:

- Durasi 1–30 menit.
- `typing_wpm` 0–300.
- `error_rate` 0–1.
- `pause_ms_median` 0–600000.
- `tab_leave_count` 0–1000.
- `idle_ratio` 0–1.
- `scroll_velocity` 0–20000 (opsional; butuh consent scroll).
- `task_type` salah satu: `deep_work`, `study`, `admin`, `creative`, `general`.

`hour_of_day` dihitung server dari jam lokal pengguna. `user_id` diambil dari
sesi.

Idempoten per `(user_id, window_start)`: retry tidak membuat duplikat.

#### File utama

- `services/window_service.go`
- `repositories/window_repository.go`
- `handlers/window_handler.go`
- `dto/window.go`

#### Sering disalahpahami

> "Kalau tidak menyimpan URL, bagaimana tahu pengguna terganggu?"

Yang dibutuhkan bukan URL-nya, tetapi **polanya**: berapa kali pindah tab,
berapa lama idle, seberapa sering pause. Pola itu cukup untuk menghitung
gangguan tanpa mengintip isi.

---

### 7.5 F5 — Dashboard insight

#### Masalah

Pengguna butuh satu layar yang menjawab: "Hari ini bagaimana?"

#### Cara kerja

```
GET /api/v1/insights/today
```

Response berisi:

- `summary`: skor stres, fokus, tidur, mood, deviasi sigma, faktor teratas,
  kondisi, status baseline, confidence.
- `trend`: 14 hari terakhir.
- `insight`: satu kartu utama (kode, judul, pesan, tone).
- `explainer`: daftar faktor "Kenapa saya bilang ini?".
- `learning_baseline`: true bila data masih < 7 hari; selama itu
  `stress_score`, `focus_score`, dan `deviation_sigma` bernilai `null`
  (bukan angka sementara), `top_factors` kosong, dan `kondisi_baik` tidak
  dipancarkan.
- `disclaimer`.

Dashboard **tidak selalu menghitung ulang**. Ia membaca `daily_summary`
tersimpan. Recompute hanya terjadi bila:

1. Belum ada summary hari ini.
2. Ada window/check-in baru setelah `computed_at`.
3. Ada perubahan consent setelah `computed_at`.

Ini membuat dashboard cepat, tetapi tetap segar.

#### File utama

- `services/analysis_service.go` (bagian `Today`)
- `handlers/insight_handler.go`
- `dto/insight.go`

#### Sering disalahpahami

> "Frontend harus memanggil `POST /insights/recompute` setiap kali membuka
> dashboard."

Tidak. `GET /insights/today` sudah otomatis menyegarkan bila perlu.
`POST /insights/recompute` disediakan untuk kontrol manual atau pengujian.

---

### 7.6 F6 — Baseline & anomali

Ini jantung analisis. Kalau kamu hanya memahami satu fitur, pahami yang ini.

#### Masalah

Apakah stres hari ini "tinggi"? Tinggi dibanding apa?

Membandingkan dengan rata-rata populasi tidak adil. Bisa jadi pengguna memang
punya ritme kerja berbeda. Pembanding yang benar adalah **diri sendiri di masa
lalu**.

#### Cara kerja: EWMA

EWMA (Exponentially Weighted Moving Average) adalah rata-rata yang memberi
bobot lebih besar pada data terbaru.

Rumusnya:

```
mean_baru = α × nilai_hari_ini + (1 − α) × mean_lama
```

Dengan `α = 0.15`:

- Data terbaru dapat 15%.
- Riwayat dapat 85%.

Artinya baseline bergerak pelan, tidak mudah "kaget" oleh satu hari buruk.

#### Outlier gate

Kalau nilai hari ini sangat ekstrem (`|z| > 2`), alpha diturunkan menjadi
`0.02`. Tujuannya agar episode stres multi-hari **tidak diserap** oleh baseline
terlalu cepat. Tanpa gate, baseline akan ikut naik, dan besoknya anomali tidak
terdeteksi lagi.

Ini contoh keputusan yang lahir dari pengujian, bukan dari teori kosong.

#### Z-score

```
z = (nilai_hari_ini − mean_baseline) / std_dev
```

Z-score menjawab: "berapa simpangan baku dari kebiasaan saya?"

- `z = 0` → sama dengan biasanya.
- `z = 1` → sedikit di atas biasanya.
- `z = 2` → cukup jauh.
- `z = 4` → sangat jauh (di-clamp agar tidak meledak).

#### Skor stres 0–100

Z berbobot diubah lewat fungsi logistik:

```
stress = 100 / (1 + exp(−1.2 × (z − 0.515)))
```

Kenapa logistik? Karena perubahan stres tidak linear. Naik dari z=0 ke z=1
tidak sama dampaknya dengan naik dari z=3 ke z=4. Logistik memberi kurva yang
lebih halus dan tidak melompat biner.

#### Skor fokus 0–100

Fokus dihitung linear:

```
focus = 50 + 20 × z
```

Arti: `50` berarti sesuai rata-rata jam lain milik pengguna. `70` berarti satu
sigma lebih baik. `30` berarti satu sigma lebih buruk. `90` berarti dua sigma
lebih baik, dan `10` berarti dua sigma lebih buruk.

Kalau data fokus tidak cukup, sistem memakai pendekatan konservatif dari stres:

```
focus = 100 − 0.8 × stress
```

#### Kondisi harian

Dari z dan data pendukung, sistem menentukan kondisi:

| Kondisi | Aturan |
|---|---|
| `stres_tinggi` | z stres > 1.5 dan baseline siap |
| `fokus_drop` | baseline siap dan fokus turun > 1σ pada jam yang sama, 2 hari berturut-turut |
| `kurang_tidur` | tidur < 6 jam, 2 hari berturut-turut |
| `risiko_burnout_naik` | naik ≥ 4 poin dengan skor ≥ 55, atau dua hari terakhir ≥ 55 dan rata-rata ≥ 60 |
| `kondisi_baik` | baseline siap dan tidak ada kondisi lain |

Catatan jujur: `beban_tinggi` ada di katalog `condition_labels` dan urutan
kondisi, tetapi **belum dipicu oleh mesin analisis saat ini**. Jangan
mengklaim fitur itu aktif sebelum ada aturan yang mengisinya.

#### Baseline siap

Baseline butuh minimal **7 hari** data. Sebelum itu:

- `baseline_ready = false`
- `stress_score`, `focus_score`, dan `deviation_sigma` disimpan `NULL`,
  `top_factors = []`, dan `kondisi_baik` tidak dipancarkan (kondisi berbasis
  data nyata seperti `kurang_tidur` tetap bisa muncul)
- Dashboard menampilkan "Masih belajar baseline"
- Sistem tidak mengklaim penyimpangan maupun menampilkan skor parsial
- Quest memakai katalog netral tanpa mengklaim `kondisi_baik`

Ini penting secara etika: jangan menyebut sesuatu "anomali" kalau belum punya
pembanding yang cukup.

#### File utama

- `services/analysis_service.go`
- `repositories/analysis_repository.go`
- `handlers/insight_handler.go`

#### Sering disalahpahami

> "EWMA itu machine learning."

Bukan. EWMA adalah statistik sederhana yang dapat dijelaskan. Justru itu
tujuannya: **explainable**, bukan kotak hitam.

> "Kalau z = 4, berarti pengguna pasti burnout."

Tidak. Z-score hanya mengatakan "jauh dari kebiasaan". Penyebabnya bisa macam-
macam. Karena itu response selalu menyertakan disclaimer.

---

### 7.7 F7 — AI Coach

#### Masalah

Angka bisa terasa dingin. Pengguna butuh kalimat manusiawi yang membantu
refleksi.

#### Cara kerja

Ada dua endpoint:

**Insight harian**

```
GET /api/v1/coach/insight
```

- Mengambil ringkasan angka hari ini.
- Membuat prompt dengan guardrail.
- Memanggil Gemini (timeout 8 detik).
- Memvalidasi output.
- Menyimpan hasil di `coach_messages` (`kind=daily_insight`).
- Bila ringkasan input sama, memakai cache.

**Chat**

```
POST /api/v1/coach/chat
{
  "message": "Aku merasa kewalahan minggu ini.",
  "thread_id": "opsional"
}
```

- Pesan maksimal 1000 karakter.
- Riwayat maksimal 4 pesan.
- Thread hanya bisa dilanjutkan pemiliknya.
- Rate limit per user.
- Setiap pesan diberi **tiket jawaban** deterministik yang menjadi batas
  cakupan untuk LLM. Response memuat `ticket` (`kind`, `domains`,
  `handled_by`, `reason`):
  - `app_info`: pertanyaan tentang tujuan, fitur, atau privasi Mindscape →
    dijawab fakta Mindscape tanpa LLM.
  - `greeting`: sapaan/penutup → template singkat tanpa LLM.
  - `off_topic` / `nonsense`: pertanyaan umum di luar topik atau pesan asbun →
    penolakan sopan dan pengalihan ke refleksi wellbeing tanpa LLM.
  - `recommendation`: rekomendasi wellbeing umum boleh langsung ke LLM;
    rekomendasi di luar data Mindscape (film, jurusan, saham, dll.) atau yang
    merujuk data yang belum tersedia → template deterministik.
  - `data_query`: pertanyaan metrik pengguna → cek ketersediaan domain dulu;
    bila datanya kosong, template `data_unavailable` tanpa angka karangan.
  - `wellbeing`: curhat/refleksi umum → LLM.
- Ringkasan yang dikirim ke LLM **disaring** sesuai domain tiket. Tiket
  `activity` hanya membawa metrik aktivitas, bukan skor stres/mood; tiket
  `app_info` tidak membawa data pribadi.
- LLM diminta mengisi `ticket_status: "ok"|"out_of_ticket"`. Bila
  `out_of_ticket`, teks LLM diganti penolakan deterministik. Untuk tiket
  berbasis data, angka balasan LLM dicek terhadap ringkasan (grounding):
  persen/desimal/angka besar yang tidak ada di ringkasan ditolak → fallback
  deterministik. Bilangan saran kecil yang wajar (mis. “5 menit”, “4-7-8”)
  diizinkan.
- Jawaban template penolakan/sapaan/rekomendasi luar tiket/data belum tersedia
  tidak disimpan ke riwayat chat.
- Model default Gemini: `gemini-3.8-flash` (diatur lewat `LLM_MODEL`).

#### Apa yang dikirim ke LLM?

Hanya **ringkasan angka terstruktur**, dan untuk chat hanya field yang
diizinkan tiket:

- `stress_score`
- `focus_score`
- `deviation_sigma`
- `top_factors`
- `conditions`
- `sleep_hours`
- `forecast_risk`
- `peak_distraction_hours`
- `baseline_ready`
- metrik activity (`active_minutes`, `focus_minutes`, `target_minutes`, dst.)
- quest, jam emas/lesu, dan prakiraan burnout sesuai domain tiket

Tidak ada:

- nama,
- email,
- catatan check-in,
- URL,
- isi ketikan,
- data mentah per window.

Untuk chat, pesan pengguna tentu dikirim (karena itu isi percakapan), tetapi
tetap dibatasi 1000 karakter dan tidak disertai PII.

#### Guardrail prompt

System prompt memerintahkan model:

- Bahasa Indonesia hangat dan singkat.
- Maksimal 120 kata untuk insight.
- Tidak memberi diagnosis, label gangguan, obat, atau dosis.
- Tidak menyebut data yang tidak ada di ringkasan.
- Fokus pada refleksi dan langkah kecil.

Output juga divalidasi secara programatik. Kalau tidak lolos, fallback.

#### Crisis bypass

Sebelum LLM dipanggil, teks chat diperiksa dengan aturan kata kunci. Kalau
cocok:

- LLM **tidak dipanggil**.
- Response berisi kartu bantuan.
- `fallback_used = true`.
- Teks krisis tidak disimpan ke riwayat chat, agar tidak terkirim lagi pada
  pesan berikutnya.

#### Fallback

Kalau LLM tidak tersedia, template deterministik membuat:

- ringkasan,
- 1–3 saran,
- alasan.

Pertanyaan tentang aplikasi, sapaan, topik di luar cakupan, rekomendasi di luar
tiket, atau pertanyaan data yang datanya belum tersedia tetap dijawab oleh
template deterministik, bukan template wellbeing, sehingga tidak ada jawaban
mengarang. Hasilnya tetap bisa didemokan.

#### File utama

- `services/coach_service.go`
- `services/coach_scope.go`
- `services/coach_ticket.go`
- `services/llm_client.go`
- `services/safety_keywords.go`
- `repositories/coach_repository.go`
- `handlers/coach_handler.go`
- `dto/coach.go`

#### Sering disalahpahami

> "AI Coach menganalisis data mentah."

Tidak. Ia hanya menerima angka yang sudah diringkas, dan untuk chat angkanya
disaring lagi sesuai tiket domain pertanyaan. Ini membatasi risiko kebocoran
dan membuat output lebih bisa dipertanggungjawabkan.

> "Kalau LLM mati, fitur mati."

Tidak. Fallback membuat fitur tetap berjalan.

---

### 7.8 F8 — Safety net

#### Masalah

Ada momen ketika pengguna tidak butuh quest atau skor. Ia butuh bantuan.
Sistem harus mendeteksi itu dengan aturan yang dapat dijelaskan, bukan dengan
LLM.

#### Tiga pemicu

1. **Mood rendah beruntun**
   - Mood ≤ 2 selama minimal 3 hari berturut-turut.
   - Streak harus berakhir hari ini atau kemarin.
   - **Dan** stres ≥ persentil 90 personal (minimal 7 hari data stres).

2. **Kata kunci krisis**
   - Pada chat atau catatan check-in.
   - Contoh aturan: `bunuh_diri`, `menyakiti_diri`, `overdosis`,
     `keputusasaan`.
   - Pencocokan teks dinormalisasi (huruf kecil, tanda baca → spasi).

3. **Tombol manual**
   - `POST /safety/help` dengan `trigger=manual_button`.

#### Severity

| Pemicu | Severity |
|---|---|
| `keyword` | `tinggi` |
| `mood_streak` | `waspada` |
| `manual_button` | `waspada` |

#### Efek

Selama ada event yang belum di-acknowledge:

- `active = true`
- `paused_quests = true`
- Quest tidak dibuat/direspons (`409 SAFETY_ACTIVE`).

Setelah pengguna menekan acknowledge:

- `active = false`
- Quest kembali tersedia.

#### Privasi safety

`safety_events` hanya menyimpan:

- `trigger_type`
- `matched_rule` (nama aturan, mis. `mood_streak_3d_stress_p90`)
- `severity`
- waktu

Tidak ada teks pengguna, catatan, atau URL.

Endpoint safety **tidak memerlukan consent**. Ini disengaja.

#### Dedupe

Event `mood_streak` dibuat maksimal satu per hari referensi. Jadi memanggil
`GET /safety/status` berkali-kali tidak membanjiri tabel.

#### File utama

- `services/safety_service.go`
- `services/safety_keywords.go`
- `services/help_resources.go`
- `repositories/safety_repository.go`
- `handlers/safety_handler.go`
- `dto/safety.go`

#### Sering disalahpahami

> "Safety net ini mendeteksi semua orang yang berisiko."

Tidak. Ini aturan terbatas dan konservatif. Banyak kasus tidak tertangkap.
Karena itu tombol bantuan selalu tersedia dan disclaimer selalu muncul.

> "Kata kunci krisis disimpan untuk audit."

Tidak. Hanya nama aturan yang disimpan. Teks asli tidak.

---

### 7.9 F9 — Focus DNA

#### Masalah

Setiap orang punya ritme berbeda. Kapan jam emasnya? Kapan ia cenderung lesu?

#### Cara kerja

1. Ambil data 30 hari terakhir.
2. Kelompokkan window berdasarkan jam (0–23).
3. Hitung profil rata-rata per jam dari fitur yang diizinkan consent:
   - typing WPM,
   - error rate (dibalik: makin rendah makin baik),
   - pause median (dibalik),
   - tab leave count (dibalik),
   - idle ratio (dibalik),
   - scroll velocity (dibalik).
4. Jalankan K-Means pada profil jam.
5. Coba `k = 2, 3, 4`; pilih yang silhouette-nya terbaik.
6. Beri label berdasarkan skor fokus relatif:
   - tertinggi → `jam_emas`
   - tengah → `stabil`
   - terendah → `lesu`
7. Simpan snapshot di `focus_clusters` (`is_current`).
8. Susun usulan jadwal saat dibaca.

#### Kenapa K-Means deterministik?

Karena hasil harus bisa direproduksi. Inisialisasi farthest-first dengan seed
eksplisit membuat request yang sama menghasilkan klaster yang sama.

#### Minimal data

- 30 hari window.
- Minimal 3 hari aktif.
- Minimal 2 jam berbeda (`focusDNAMinK`), agar K-Means punya bahan.

Kalau kurang, response `belum_cukup_data` dengan `days_needed`.

#### Masking consent

Kalau `tab_activity` dicabut, fitur tab tidak dipakai. Kalau `idle_activity`
dicabut, idle tidak dipakai. Snapshot dihitung ulang karena input berubah.

#### Jadwal

Response menyertakan blok jadwal:

- tugas berat di `jam_emas` pagi,
- tugas sedang di `stabil`,
- admin/istirahat di `lesu`.

Jadwal **belum dipersist** dan belum menerima feedback. Tabel
`schedule_suggestions`/`schedule_items` sudah ada, tetapi endpoint X5 belum
diekspos. Ini batasan yang harus disebutkan jujur.

#### File utama

- `services/focus_dna_engine.go`
- `services/focus_dna_service.go`
- `repositories/focus_dna_repository.go`
- `handlers/focus_dna_handler.go`
- `dto/focus_dna.go`

#### Sering disalahpahami

> "Label `lesu` berarti pengguna depresi."

Tidak. Itu hanya jam dengan skor fokus relatif paling rendah **dibanding jam
lain milik pengguna sendiri**. Bukan diagnosis, bukan norma populasi.

---

### 7.10 F10 — Forecast burnout 7 hari

#### Masalah

Dashboard melihat hari ini. Pengguna juga ingin tahu arah 7 hari ke depan.

#### Cara kerja

Forecast membaca ringkasan harian dari **35 hari terakhir** (`forecastWindowDays`).
Dari situ ia membentuk deret beban 0–1.

**Langkah 1 — ubah ringkasan harian menjadi beban 0–1**

```
beban = 0.72 × stres
      + 0.18 × defisit_tidur
      + 0.10 × defisit_fokus
```

- `stres` = `stress_score / 100`.
- `defisit_tidur` = `(7.5 − sleep_hours) / 4.5`, dijepit 0–1.
- `defisit_fokus` = `(60 − focus_score) / 100`, dijepit 0–1.

Kalau `checkin_data` dicabut, komponen tidur tidak dipakai dan bobot
dinormalisasi ulang.

**Langkah 2 — pilih metode**

| Jumlah hari skor harian | Metode |
|---|---|
| 0 (tanpa data sama sekali) | `belum_ada_data` + `feedback` |
| 1–6 | `belum_cukup_data` + `days_needed` + `feedback` early |
| 7–13 | regresi linear |
| ≥ 14 | Holt-Winters aditif musim 7 hari |

Karena skor stres/fokus baru tersedia setelah baseline siap, proyeksi linear
baru bisa terbentuk setelah terkumpul 7 hari skor harian. Sebelum itu response
tidak membuat proyeksi sementara; `feedback` menjelaskan data yang sudah ada
(jumlah hari, rata-rata tidur/mood sesuai consent) dan `drivers` diisi dari
metrik yang tersedia.

Holt-Winters dipakai karena ritme kerja biasanya berbeda antara hari kerja dan
akhir pekan. Musim 7 hari menangkap pola itu.

**Langkah 3 — proyeksi 7 titik**

Target selalu **besok sampai +7** relatif terhadap `generated_on`. Kalau data
terakhir bukan hari ini, sistem menghitung melewati jeda agar target tetap
benar.

**Langkah 4 — rentang kepercayaan**

Dari simpangan baku residual:

```
margin = 1.28 × σ × √h
```

Semakin jauh horizon, semakin lebar rentang. Ini bukan probabilitas klinis,
hanya rentang statistik sederhana.

**Langkah 5 — backtest**

Tujuh hari terakhir "disembunyikan", model dilatih pada sisanya, lalu dihitung
MAE (Mean Absolute Error). Ini memberi gambaran seberapa jauh prediksi historis
dari kenyataan.

**Langkah 6 — drivers**

Response menyertakan faktor pendorong:

- stres rata-rata 7 hari vs 7 hari sebelumnya,
- tidur rata-rata (bila consent),
- mood rata-rata (bila consent),
- fokus rata-rata.

`drivers` juga diisi saat early feedback, hanya dari metrik yang benar-benar
tersedia.

**Langkah 7 — persistensi**

Baris forecast untuk `generated_on` hari ini diganti dalam transaksi. Jadi
`GET /forecast` berulang tetap menghasilkan 7 baris, tidak menumpuk.

#### File utama

- `services/forecast_engine.go`
- `services/forecast_service.go`
- `repositories/forecast_repository.go`
- `handlers/forecast_handler.go`
- `dto/forecast.go`

#### Sering disalahpahami

> "Forecast ini prediksi pasti."

Tidak. Ini proyeksi statistik dengan rentang. Response selalu menyertakan
disclaimer.

> "Kalau data 3 hari, sistem mengarang forecast."

Tidak. Status `belum_cukup_data` dan `days_needed` dikembalikan bersama
`feedback` dari data yang tersedia; `forecast=[]` dan tidak ada proyeksi
sementara. Forecast lama dihapus agar tidak menampilkan prediksi basi.

---

### 7.11 F11 — Recharge Quests

#### Masalah

Setelah tahu kondisinya, pengguna butuh **langkah kecil** yang bisa dilakukan
sekarang.

#### Cara kerja

```
GET /api/v1/quests/today
```

1. Tentukan tanggal lokal & bucket waktu:
   - `pagi` 05.00–11.59
   - `siang` 12.00–17.59
   - `malam` 18.00–04.59
2. Cek safety. Kalau aktif → `paused_by_safety=true`, tidak ada quest baru.
3. Kalau quest hari ini sudah ada → kembalikan daftar yang sama (idempoten).
4. Ambil kondisi hari ini dari `AnalysisService.Today`.
5. Filter katalog quest yang cocok dengan kondisi.
6. Untuk setiap kandidat, ambil state bandit `(alpha, beta)`.
7. Sample `Beta(alpha, beta)` dengan seed deterministik
   `user_id + tanggal + bucket`.
8. Pilih satu quest per kondisi, lalu isi sisa slot sampai maksimal 3.
9. Simpan `quest_log` + `bandit_arms` baru dalam transaksi.
10. Sertakan `explanation` (kondisi, alpha, beta, sampel, bucket, angka
    ringkasan).

#### Thompson Sampling dalam bahasa sederhana

Bayangkan dua mesin slot:

- Mesin A sudah sering dicoba dan sering berhasil → `alpha` tinggi.
- Mesin B jarang dicoba → distribusinya lebar.

Thompson Sampling mengambil **satu sampel acak** dari keyakinan setiap mesin,
lalu memilih sampel tertinggi. Artinya:

- Quest yang terbukti membantu lebih sering dipilih.
- Quest yang belum dicoba tetap punya kesempatan.
- Eksplorasi dan eksploitasi berjalan seimbang.

Ini bukan AI berat; ini statistika yang dapat dijelaskan.

#### Reward

| Aksi | Reward | Arti |
|---|---|---|
| `done` / `selesai` | 1.00 | benar-benar dilakukan |
| `started` / `mulai` | 0.40 | sudah dimulai |
| `later` / `nanti` | 0.15 | ditunda, bukan ditolak |
| `skipped` / `lewati` | 0.00 | dilewati |

Alpha ditambah reward, beta ditambah `(1 − reward)`. Pull bertambah.

#### Idempotency & terminal state

- Status **non-terminal** yang sama berulang → tidak menambah pull.
- `done` bersifat terminal: request pertama `selesai` mengembalikan
  `status=done`; request `selesai` berikutnya ditolak `409 QUEST_COMPLETED`
  (tidak pernah reset ke offered/shown), dan `GET /quests/today` tetap
  mengembalikan `status=done`.
- Setelah `done`, aksi lain (`mulai`/`nanti`/`lewati`) juga →
  `409 QUEST_COMPLETED`.
- Saat safety aktif → `409 SAFETY_ACTIVE`.

#### Dua bentuk endpoint respons

```
POST /api/v1/quests/:id/respond
{ "action": "mulai" }
```

`:id` adalah **UUID `quest_log`**, bukan `quests.id` katalog.

```
POST /api/v1/feedback
{ "quest_log_id": "<uuid>", "action": "selesai" }
```

Keduanya memanggil logika yang sama.

#### File utama

- `services/quest_engine.go`
- `services/quest_service.go`
- `repositories/quest_repository.go`
- `handlers/quest_handler.go`
- `dto/quest.go`

#### Sering disalahpahami

> "Quest dipilih acak."

Bukan acak biasa. Ada filter kondisi, lalu sampling probabilistik yang
beradaptasi dengan feedback.

> "Kalau user melewati quest, dia dihukum."

Tidak. `skipped` hanya reward 0. Tidak ada streak negatif, tidak ada penalti.

---

### 7.12 F12 / X7 — Laporan mingguan

#### Masalah

Dashboard harian berguna, tetapi pengguna perlu melihat pola yang lebih besar:
"minggu ini dibanding minggu lalu bagaimana?"

#### Cara kerja

```
GET /api/v1/reflection/weekly
```

Dihitung **saat dibaca**, tanpa LLM.

Periode:

- 7 hari terakhir.
- Dibandingkan dengan 7 hari sebelumnya.

Isi response:

- status `siap` / `belum_cukup_data` / `belum_ada_data`,
- rata-rata stres, fokus, tidur + delta,
- mood average, check-in days, short-sleep nights,
- statistik quest (issued, done, started, later, skipped, completion %),
- jumlah kondisi,
- hari terbaik & tersulit,
- ringkasan kalimat,
- **tepat dua** pertanyaan refleksi.

Pertanyaan dipilih dari kandidat deterministik:

- Jika stres naik ≥ 3 poin → tanya apa yang menguras energi.
- Jika tidur < 6.5 jam → tanya apa yang bisa digeser 20 menit.
- Jika ada hari terbaik → tanya apa yang berbeda hari itu.
- Jika ada quest selesai → tanya mana yang paling membantu.
- Sisanya diisi pertanyaan default.

Kalau `checkin_data` dicabut:

- `sleep.average` disembunyikan,
- `mood_average` disembunyikan,
- `checkin_days` disembunyikan,
- `sleep_nights_below_6` disembunyikan.

Metrik stres/fokus dan quest tetap ada karena berasal dari `typing_dynamics`.

#### File utama

- `services/weekly_service.go`
- `handlers/weekly_handler.go`
- `dto/weekly.go`

#### Sering disalahpahami

> "Laporan mingguan dibuat oleh AI."

Tidak. Sepenuhnya deterministik. Tidak ada panggilan LLM.

> "PDF dibuat oleh backend."

Tidak. Response berupa JSON. PDF (kalau ada) dibuat lewat print stylesheet di
frontend.

---

### 7.13 F13 — Pusat privasi

#### Masalah

Pengguna harus bisa menghapus datanya sendiri, permanen, tanpa menunggu admin.

#### Cara kerja

```
DELETE /api/v1/me/data
{ "confirm": "HAPUS" }
```

Langkah:

1. Wajib login.
2. Wajib body `confirm` = `HAPUS` (case-insensitive, trim).
3. Field asing ditolak.
4. Service menjalankan satu transaksi:
   ```sql
   DELETE FROM users WHERE id = $1
   ```
5. Cascade menghapus seluruh data turunan.
6. Handler menghapus cookie `ms_at` dan `ms_rt`.
7. Response:
   ```json
   {
     "deleted": true,
     "deleted_at": "...",
     "message": "Akun dan seluruh data terkait telah dihapus permanen."
   }
   ```

Setelah itu:

- Access token lama → `401` karena sesi ikut terhapus.
- Refresh token lama → `401`.
- Tidak ada akun yang bisa login kembali.

Katalog global tidak dihapus. Data pengguna lain tidak tersentuh.

Endpoint ini **tidak** memakai `RequireConsent`. Hak menghapus data tidak boleh
bergantung pada consent yang mungkin sudah dicabut.

#### File utama

- `services/privacy_service.go`
- `repositories/privacy_repository.go`
- `handlers/privacy_handler.go`
- `dto/privacy.go`

#### Sering disalahpahami

> "Hapus data cukup menandai `deleted_at`."

Tidak. Ini penghapusan permanen, bukan soft delete.

> "Cukup hapus user, data lain dibiarkan."

Tidak. Cascade memastikan semua turunan ikut terhapus.

---

### 7.14 F14 — "Kenapa saya bilang ini?"

#### Masalah

Skor tanpa penjelasan mudah disalahpahami.

#### Cara kerja

`summary.top_factors` menyimpan maksimal tiga faktor:

- kode fitur,
- label,
- nilai hari ini,
- baseline,
- deviasi sigma.

Dashboard menampilkannya di kartu "Kenapa saya bilang ini?".

Contoh:

```json
{
  "question": "Kenapa saya bilang ini?",
  "factors": [
    {
      "code": "error_rate",
      "label": "Error rate meningkat",
      "value": 0.11,
      "baseline": 0.06,
      "deviation_sigma": 4.0
    }
  ]
}
```

Ini bukan LLM. Ini data tersimpan yang dipetakan ke response.

---

### 7.15 F15 — Activity tracking: waktu aktif, jam produktif, jam rawan

#### Masalah

Tiga pertanyaan ini sering tercampur, padahal jawabannya berbeda:

1. **Berapa lama saya aktif hari ini?** → ini soal *durasi*.
2. **Jam berapa saya paling produktif?** → ini soal *waktu dalam sehari*.
3. **Jam berapa saya paling sering terganggu?** → ini soal *rasio gangguan*.

Menjawab "jam produktif" dengan angka durasi adalah kesalahan logika yang
paling umum. Karena itu backend memisahkan dua endpoint: `GET /activity/today`
untuk durasi, `GET /activity/rhythm` untuk pola per jam.

#### Cara kerja

**Siklus hidup sesi.** Frontend memanggil `start` saat halaman dibuka,
`heartbeat` tiap 30–60 detik selama tab terlihat, dan `stop` saat tab ditutup.
Server yang memegang waktu: klien tidak pernah mengirim `started_at` atau
`ended_at`, hanya `session_id` dan `tab_switch_delta`.

Empat aturan yang membuat angka tetap jujur:

- **Jeda tidak dihitung.** Jarak antar-heartbeat di-cap ke
  `ACTIVITY_HEARTBEAT_TIMEOUT` (default 3 menit). Tab yang ditinggal dalam
  keadaan terbuka tidak menambah waktu aktif tanpa batas.
- **Hari yang sama → lanjut.** `start` lagi dalam 10 menit terakhir
  mengembalikan sesi yang sama (`resumed: true`), jadi refresh halaman tidak
  memecah sesi.
- **Hari berbeda → sesi baru.** Data kemarin tidak pernah digabung ke hari ini.
- **Lintas tengah malam → dipecah.** Sesi 23:40–00:20 menjadi 20 menit di
  tanggal kemarin jam 23 dan 20 menit di hari ini jam 0.

**Dua tabel, dua peran.**

| Tabel | Isi | Kenapa dipisah |
|---|---|---|
| `activity_sessions` | satu baris per rentang buka web | untuk menghitung rekor sesi tanpa gangguan dan audit |
| `activity_hourly` | agregat `active_seconds` + `tab_switch_count` per tanggal lokal + jam | agar peta ritme tidak perlu memindai sesi mentah tiap request |

`activity_hourly` di-upsert secara atomik (`ON CONFLICT ... active_seconds +
excluded.active_seconds`), bukan ditimpa. Semua penulisan terjadi dalam satu
transaksi bersama pembaruan sesi, sehingga tidak ada agregat "setengah jadi".

**Skor per jam (0–100).**

| Komponen | Bobot | Cara hitung |
|---|---|---|
| Durasi aktif | 40 | `40 × min(1, rata-rata menit aktif / 45)` |
| Stabilitas tab | 30 | `clamp(30 − 5 × (pindah tab per hari aktif − 1), 0, 30)` |
| Penyelesaian | 20 | `min(20, 10 × event selesai per hari aktif)` |
| Konsistensi | 10 | `10 × min(1, hari aktif di jam itu / 7)` |

Event penyelesaian berasal dari sesi Focus Room yang berakhir `completed` dan
tugas berstatus `done`. Tidak ada jam yang di-hardcode: "jam produktif" adalah
jam dengan skor tertinggi pada data pengguna sendiri.

**Zona.**

| Skor | Zona |
|---|---|
| 75–100 | `produktif` |
| 45–74 | `stabil` |
| 1–44 | `lesu` |
| 0 / tanpa data | `istirahat` |

**Window.**

- `productive_window` — 2–3 jam berurutan dengan rata-rata skor tertinggi.
- `distraction_window` — `argmax(tab_switch / menit_aktif)` dengan syarat
  minimal 10 menit aktif dan ≥ 2 pindah tab, agar satu kali pindah tab pada
  sesi 30 detik tidak langsung dilabeli "rawan".
- `peak_hour` — satu jam terbaik.
- `longest_undistracted_session` — sesi tanpa pindah tab terlama (rekor 30
  hari), memakai `active_seconds` bukan durasi kalender.

**Kejujuran data.** Di bawah 7 hari data, status adalah `mengumpulkan_data`
dengan `provisional: true` dan `days_needed` > 0. Window tetap dikirim supaya
UI bisa menampilkan grafik, tetapi ditandai sementara — backend tidak
menyajikannya sebagai fakta.

#### Endpoint & file

- `POST /v1/activity/sessions/start` — buka atau lanjutkan sesi
- `POST /v1/activity/sessions/heartbeat` — catat aktivitas + pindah tab
- `POST /v1/activity/sessions/stop` — tutup sesi
- `GET /v1/activity/today` — kartu "Waktu Aktif Hari Ini"
- `GET /v1/activity/rhythm?days=7` — peta ritme, jam produktif, jam rawan

File: `migrations/0003_activity_tracking.sql`, `models/activity/`,
`repositories/activity_repository.go`, `services/activity_service.go`,
`services/activity_rhythm.go`, `dto/activity.go`,
`handlers/activity_handler.go`, `services/activity_rhythm_test.go`,
`tests/activity_integration_test.go`.

#### Sering disalahpahami

> "Jam produktif bisa diambil dari durasi terlama."

Tidak. Durasi panjang bisa terjadi justru saat banyak gangguan. Skor
memisahkan durasi (40%) dari stabilitas (30%).

> "Klien boleh mengirim `started_at` sendiri supaya lebih akurat."

Tidak. Klien bisa saja salah jam atau sengaja memalsukan. Server memakai
waktunya sendiri, dan parser ketat menolak field seperti `url`,
`site_name`, `keystrokes`, `active_seconds`, atau `user_id` dengan
`400 VALIDATION_ERROR`.

> "Waktu aktif = waktu tab terbuka."

Bukan. Tab yang ditinggal tidak mengirim heartbeat, jadi setelah batas timeout
waktu tidak bertambah dan sesi dianggap berakhir.

---

### 7.16 Fitur add-on yang skemanya sudah ada

Skema database sudah menyiapkan beberapa tabel add-on:

| Tabel | Rencana fitur | Status |
|---|---|---|
| `drift_events` | deteksi drift stres/fokus (X3) | skema ada, endpoint belum |
| `pattern_insights` | pola faktor → hasil (X4) | skema ada, endpoint belum |
| `schedule_suggestions` | jadwal yang bisa diterima/ditolak (X5) | skema ada, endpoint belum |
| `schedule_items` | slot jadwal | skema ada, endpoint belum |

Jangan mengklaim fitur ini selesai. Yang benar: **fondasi datanya sudah
disiapkan**, tetapi belum diekspos sebagai endpoint.

---

## 8. Bagaimana semua fitur tersambung

Ini bagian yang sering terlewat. Fitur-fitur di atas bukan pulau-pulau terpisah.
Mereka berbagi data yang sama.

### 8.1 Alur data harian

```
Check-in ─────────────┐
                      ├──> daily_summary ──> dashboard (F5/F14)
Feature windows ──────┤         │
                      │         ├──> forecast (F10)
Focus sessions ───────┘         ├──> quests (F11)
                                ├──> weekly report (F12/X7)
                                └──> coach insight (F7)

feature_windows + focus_sessions ──> focus DNA (F9)

quest_log + bandit_arms ──> feedback ──> pemilihan quest berikutnya

safety_events ──> pause_quests ──> quests berhenti sementara
```

Penjelasan sederhana:

1. **Bahan mentah** masuk dari check-in dan Focus Room.
2. **Dapur analisis** mengubahnya menjadi `daily_summary` dan `daily_conditions`.
3. **Hidangan** disajikan oleh dashboard, forecast, quest, weekly, dan coach.
4. **Safety** bisa menghentikan quest kapan saja.
5. **Feedback quest** memengaruhi pemilihan berikutnya.

### 8.2 Contoh satu hari pengguna

**Pagi**

- Pengguna membuka aplikasi.
- `GET /safety/status` → tidak aktif.
- `GET /insights/today` → summary kemarin + kondisi.
- `GET /quests/today` → 3 quest pagi.

**Siang**

- Pengguna check-in: mood 3, tidur 5.5 jam.
- `POST /checkins` → tersimpan, mungkin memicu safety bila pola mendukung.
- Focus Room mengirim window setiap 5 menit.
- `GET /insights/today` → summary disegarkan karena ada data baru.

**Sore**

- `GET /forecast` → 7 titik proyeksi.
- `GET /focus-dna` → jam emas hari ini.
- `POST /quests/:id/respond` → `selesai`.
- Bandit arm diperbarui.

**Malam**

- `GET /coach/insight` → refleksi dari angka.
- `POST /coach/chat` → percakapan singkat.
- `GET /reflection/weekly` → laporan mingguan.

### 8.3 Matriks consent

| Fitur | typing | tab | idle | scroll | checkin | coach_llm |
|---|---|---|---|---|---|---|
| Check-in | — | — | — | — | wajib | — |
| Windows | wajib | wajib | wajib | bila ada | — | — |
| Insight | wajib | dicek di service | dicek | dicek | dicek | — |
| Focus DNA | wajib | dicek | dicek | dicek | — | — |
| Forecast | wajib | — | — | — | dicek untuk tidur | — |
| Quest | wajib | — | — | — | — | — |
| Weekly | wajib | — | — | — | dicek untuk tidur/mood | — |
| Activity tracking | — | wajib | — | — | — | — |
| Coach insight | wajib | — | — | — | — | wajib |
| Coach chat | wajib | — | — | — | — | wajib |
| Safety | — | — | — | — | — | — |
| Hapus data | — | — | — | — | — | — |

Catatan: "dicek di service" berarti data yang consent-nya dicabut tidak ikut
dihitung, bukan membuat request gagal.

---

## 9. Keputusan algoritma dan alasannya

Bagian ini menjawab pertanyaan juri: "Kenapa memakai metode ini, bukan yang
lain?"

### 9.1 Kenapa EWMA, bukan machine learning tersupervisi?

Karena tidak ada dataset publik yang valid untuk memetakan "pola ketik → stres".
Kalau memaksakan model tersupervisi, kita akan butuh label klinis yang tidak
kita miliki. Itu tidak etis dan tidak jujur.

EWMA hanya menjawab: "apakah hari ini berbeda dari kebiasaan **orang ini**?"
Itu pertanyaan yang datanya benar-benar kita punya.

### 9.2 Kenapa logistik untuk skor stres?

Karena hubungan z-score dan beban tidak linear. Logistik memberi:

- perubahan halus di sekitar rata-rata,
- tidak melompat dari 0 ke 100,
- hasil selalu 0–100.

Parameter `center=0.515`, `slope=1.2` adalah pilihan rekayasa, bukan ambang
klinis. Bisa dikalibrasi.

### 9.3 Kenapa K-Means untuk Focus DNA?

Karena kita ingin mengelompokkan jam berdasarkan **kemiripan profil**, tanpa
label. K-Means sederhana, cepat, dan bisa dijelaskan.

Silhouette dipakai untuk memilih `k` 2–4, agar jumlah klaster tidak asal.
Farthest-first + seed eksplisit membuat hasil deterministik.

### 9.4 Kenapa Holt-Winters?

Karena data harian sering punya musim mingguan: Senin–Jumat berbeda dari
Sabtu–Minggu. Holt-Winters aditif menangkap level, tren, dan musim sekaligus.

Kalau data hanya 7–13 hari, musim belum bisa dipercaya. Regresi linear lebih
jujur.

### 9.5 Kenapa Thompson Sampling?

Karena kita ingin **belajar sambil berjalan**:

- Quest yang terbukti membantu lebih sering muncul.
- Quest baru tetap punya kesempatan.
- Tidak perlu epoch training.

Seed deterministik membuat demo bisa direproduksi, tetapi state bandit tetap
berubah setelah feedback.

### 9.6 Kenapa safety rule-based?

Karena safety tidak boleh bergantung pada model bahasa yang bisa halusinasi.
Aturan harus:

- deterministik,
- dapat diuji,
- dapat dijelaskan,
- tidak menyimpan teks sensitif.

Kata kunci memang tidak menangkap semua kasus. Karena itu tombol bantuan selalu
tersedia dan disclaimer selalu muncul.

### 9.7 Kenapa forecast memakai komponen berbobot?

Karena burnout bukan satu angka tunggal. Stres adalah sinyal utama (0.72),
tidur dan fokus adalah pendukung. Bobot ini transparan dan bisa diubah.

Yang penting: **komposisinya dijelaskan** lewat `drivers`, bukan disembunyikan.

---

## 10. Keamanan dan privasi: apa yang disimpan, apa yang tidak

### 10.1 Yang disimpan

- Email & hash password (akun asli).
- Timezone & display name.
- Consent per sinyal.
- Hash refresh token.
- Check-in: mood, energi, stres, tidur, catatan (bila diisi), tag.
- Feature window: agregat angka.
- Daily summary & kondisi.
- Baseline EWMA.
- Focus cluster.
- Forecast.
- Quest log & bandit state.
- Coach messages (tanpa PII di input summary).
- Safety event (hanya nama aturan).
- Sesi aktivitas web: timestamp mulai/selesai, detik aktif, jumlah pindah tab.
- Agregat aktivitas per jam: detik aktif + jumlah pindah tab.

### 10.2 Yang tidak pernah disimpan

- Isi ketikan.
- URL.
- Nama situs.
- Isi halaman.
- Kamera.
- Mikrofon.
- Password mentah.
- Refresh token mentah.
- Teks krisis di `safety_events`.

Catatan check-in **memang disimpan** di `checkins.note` karena pengguna
menuliskannya sendiri. Yang tidak terjadi: catatan itu tidak disalin ke
`safety_events` dan tidak dikirim ke LLM.

### 10.3 Yang tidak pernah dikirim ke frontend

- `password_hash`.
- `refresh_token_hash`.
- `user_id` di response data (kecuali endpoint yang memang perlu, seperti
  profil sendiri).
- Detail error internal.
- API key LLM.

### 10.4 Yang tidak pernah dikirim ke LLM

- Nama.
- Email.
- Catatan check-in.
- URL.
- Isi ketikan.
- Data mentah per window.
- Riwayat check-in mentah.

Yang dikirim hanya ringkasan angka dan (untuk chat) pesan yang ditulis
pengguna, maksimal 1000 karakter.

### 10.5 Yang dilakukan saat consent dicabut

| Consent dicabut | Akibat |
|---|---|
| `typing_dynamics` | Insight, Focus DNA, forecast, quest, weekly, coach → `403` |
| `tab_activity` | Fitur tab tidak dipakai dalam analisis |
| `idle_activity` | Fitur idle tidak dipakai |
| `scroll_activity` | `scroll_velocity` tidak dipakai |
| `checkin_data` | Check-in `403`; tidur/mood disembunyikan di forecast & weekly |
| `coach_llm` | Endpoint coach `403`; safety tetap tersedia |

### 10.6 Yang dilakukan saat hapus data

- Satu transaksi `DELETE FROM users`.
- Cascade ke semua tabel turunan.
- Cookie dihapus.
- Sesi tidak valid.
- Katalog global tetap.
- Data pengguna lain tidak tersentuh.

---

## 11. Cara menjalankan project

### 11.1 Prasyarat

- Go 1.26+ (sesuai `go.mod`).
- PostgreSQL 13+.
- Ekstensi `citext` (dibuat otomatis oleh migration).
- (Opsional) Gemini API key untuk AI Coach.
- (Opsional) Newman untuk menjalankan Postman collection.

### 11.2 Konfigurasi

Salin `.env.example` menjadi `.env`, lalu isi:

```env
APP_ENV=development
PORT=3000

DB_HOST=localhost
DB_PORT=5432
DB_NAME=mindscape
DB_USER=postgres
DB_PASSWORD=...

JWT_SECRET=minimal-32-karakter-acak

# Opsional
GEMINI_API_KEY=...
LLM_PROVIDER=gemini
LLM_MODEL=gemini-3.8-flash
DEMO_TTL=24h
```

Jangan pernah commit `.env`. File itu berisi rahasia.

Untuk production, pilih mode cookie/CORS:

```env
# Mode 1 (disarankan): same-origin lewat reverse proxy
APP_ENV=production
COOKIE_SECURE=true
COOKIE_SAMESITE=lax
COOKIE_DOMAIN=
CORS_ORIGINS=https://app.example.com

# Mode 2: frontend & API beda situs
# COOKIE_SAMESITE=none
# COOKIE_SECURE=true
# COOKIE_DOMAIN=
# CORS_ORIGINS=https://frontend.example.com
```

`SameSite=None` tanpa `Secure`, `APP_ENV=production` dengan `COOKIE_SECURE=false`, dan `CORS_ORIGINS` berisi wildcard akan ditolak saat startup. Di mode cross-site, browser seperti Safari/ITP dapat memblokir third-party cookie; mode 1 lebih andal.

### 11.3 Menjalankan

```bash
go run .
```

Atau:

```bash
go build -o mindscape_api .
./mindscape_api
```

Cek kesehatan:

```bash
curl http://localhost:3000/healthz
```

Response:

```json
{
  "data": { "status": "ok", "database": "up", "time": "..." },
  "error": null
}
```

### 11.4 Menjalankan test

Unit test saja:

```bash
go test ./...
```

Semua test (termasuk integration, butuh PostgreSQL):

```bash
export TEST_DATABASE_URL="postgres://user:pass@localhost:5432/mindscape_test?sslmode=disable"
go test ./... -count=1
```

Integration test akan membuat/menghapus data di database test. **Jangan**
mengarahkan `TEST_DATABASE_URL` ke database produksi.

Pemeriksaan format & statis:

```bash
gofmt -l .
go vet ./...
```

`gofmt -l .` harus kosong. Kalau ada output, berarti ada file yang belum
diformat.

### 11.5 Menjalankan Postman collection

Collection ada di root: `collection.json`.

Dua mode:

**Mode demo (paling cepat)**

```bash
newman run collection.json
```

- Memanggil `POST /demo/start`.
- Melewati register/login.
- Cocok untuk juri.

**Mode akun asli**

```bash
newman run collection.json --env-var use_demo=false
```

- Melewati demo.
- Menjalankan register, login, refresh.
- Menguji alur akun asli.

**Mengaktifkan aksi berbahaya (opsional)**

```bash
newman run collection.json \
  --env-var allow_delete=true \
  --env-var allow_logout=true \
  --env-var allow_crisis_test=true
```

Tanpa flag ini, request hapus data, logout, dan uji krisis dilewati agar
collection aman dijalankan berurutan.

Collection memakai cookie jar otomatis. Kamu tidak perlu menyalin token manual.

---

## 12. Urutan membaca kode yang disarankan

Kalau kamu membuka project ini dan bingung harus mulai dari mana, ikuti urutan
ini. Ini seperti membaca buku dari bab yang paling mudah.

### Hari 1 — Fondasi

1. `main.go` → pahami urutan startup.
2. `configs/config.go` → pahami env.
3. `utils/response.go` & `utils/errors.go` → pahami envelope.
4. `routes/route.go` → lihat semua endpoint.

Tujuan: tahu bagaimana aplikasi hidup dan bagaimana response dibuat.

### Hari 2 — Autentikasi

1. `models/users/user.go`
2. `models/users/auth_session.go`
3. `models/users/consent.go`
4. `services/token.go`
5. `services/auth_service.go`
6. `middlewares/auth.go`
7. `handlers/auth_handler.go`
8. `handlers/cookies.go`

Tujuan: paham alur login dan kenapa hanya hash yang disimpan.

### Hari 3 — Consent & check-in

1. `middlewares/consent.go`
2. `repositories/consent_repository.go`
3. `dto/checkin.go`
4. `services/checkin_service.go`
5. `handlers/checkin_handler.go`

Tujuan: paham bagaimana consent ditegakkan dan bagaimana upsert bekerja.

### Hari 4 — Ingestion & analisis

1. `dto/window.go`
2. `services/window_service.go`
3. `services/analysis_service.go` (baca dari atas, jangan langsung ke rumus)
4. `repositories/analysis_repository.go`

Tujuan: paham dari window mentah → baseline → skor → kondisi.

### Hari 5 — Fitur turunan

1. `services/focus_dna_engine.go`
2. `services/forecast_engine.go`
3. `services/quest_engine.go`
4. `services/weekly_service.go`

Tujuan: paham algoritma yang dipakai dan kenapa.

### Hari 6 — Coach, safety, privasi

1. `services/coach_service.go`
2. `services/llm_client.go`
3. `services/safety_service.go`
4. `services/safety_keywords.go`
5. `services/privacy_service.go`

Tujuan: paham guardrail, fallback, dan penghapusan data.

### Hari 7 — Pengujian

1. `tests/*_integration_test.go`
2. `collection.json`
3. `docs/IMPLEMENTATION.md`

Tujuan: melihat bukti bahwa semua klaim benar.

---

## 13. Glosarium

| Istilah | Arti sederhana |
|---|---|
| **API** | Cara frontend berbicara dengan backend |
| **Endpoint** | Alamat + metode untuk satu operasi |
| **JSON** | Format data `{ "key": "value" }` |
| **Envelope** | Bungkus response `{data, error}` |
| **Middleware** | Pemeriksa yang berjalan sebelum handler |
| **Handler** | Penerima request HTTP |
| **Service** | Tempat logika bisnis |
| **Repository** | Tempat query database |
| **DTO** | Bentuk data untuk request/response |
| **JWT** | Token bertanda tangan untuk access |
| **Opaque token** | Token acak tanpa isi yang bisa dibaca |
| **Hash** | Sidik jari satu arah dari sebuah nilai |
| **Cookie HttpOnly** | Cookie yang tidak bisa dibaca JavaScript |
| **Consent** | Izin pengguna untuk satu jenis data |
| **Cascade** | Hapus induk → anak ikut terhapus |
| **Migrasi** | Perubahan skema database yang tercatat |
| **Idempotent** | Dipanggil berulang, efeknya sama |
| **Rate limit** | Batas jumlah request |
| **EWMA** | Rata-rata bergerak berbobot |
| **Baseline** | Kebiasaan pribadi sebagai pembanding |
| **Z-score** | Jarak dari rata-rata dalam satuan simpangan baku |
| **Sigma (σ)** | Simpangan baku |
| **K-Means** | Algoritma pengelompokan |
| **Silhouette** | Skor kualitas pengelompokan |
| **Holt-Winters** | Metode forecast dengan tren + musim |
| **MAE** | Rata-rata kesalahan absolut |
| **Thompson Sampling** | Pemilihan probabilistik yang belajar |
| **Bandit arm** | State `alpha/beta` untuk satu pilihan |
| **Fallback** | Rencana cadangan saat layanan utama gagal |
| **PII** | Informasi yang bisa mengidentifikasi orang |
| **Masking** | Menyembunyikan data yang consent-nya dicabut |

---

## 14. Pertanyaan yang sering muncul (FAQ)

### "Apakah ini aplikasi medis?"

Bukan. Ini alat refleksi berbasis data perilaku. Tidak ada diagnosis, tidak ada
klaim klinis. Disclaimer ada di response insight, forecast, coach, safety, dan
weekly.

### "Apakah data saya dijual atau dibagikan?"

Tidak. Tidak ada integrasi pihak ketiga selain LLM (dan hanya ringkasan angka).
API key tidak pernah dikirim ke frontend.

### "Apakah Mindscape merekam layar atau kamera?"

Tidak. Tidak ada kamera, mikrofon, screenshot, atau isi halaman. Hanya agregat
perilaku.

### "Kenapa butuh 7 hari sebelum insight muncul?"

Karena membandingkan dengan diri sendiri butuh data pembanding. Menyebut
sesuatu "anomali" tanpa baseline adalah klaim yang tidak jujur.

### "Kenapa forecast saya `belum_cukup_data`?"

Karena minimal 7 hari data diperlukan untuk regresi linear, dan 14 hari untuk
Holt-Winters. Response memberi `days_needed`.

### "Kenapa quest saya kosong?"

Kemungkinan:

- Safety sedang aktif (`paused_by_safety=true`).
- Belum ada katalog yang cocok dengan kondisi.
- Consent `typing_dynamics` belum diberikan.

### "Kenapa saya tidak bisa check-in?"

Consent `checkin_data` mungkin dicabut. Cek `GET /consents`.

### "Kenapa AI Coach menjawab dengan template?"

LLM mungkin tidak dikonfigurasi, timeout, error, atau output tidak lolos
validasi. Lihat `fallback_used=true`.

### "Apakah chat saya dikirim ke LLM?"

Ya, pesan chat dikirim (karena itu percakapan), tetapi tanpa nama, email,
catatan check-in, URL, atau data mentah. Maksimal 1000 karakter. Pesan krisis
tidak dikirim.

### "Apakah menghapus akun bisa dibatalkan?"

Tidak. Penghapusan permanen. Itu sebabnya ada konfirmasi `HAPUS`.

### "Kenapa `POST /windows` menolak field `url`?"

Karena field itu tidak boleh ada. Parser ketat melindungi privasi dan mencegah
data mentah masuk.

### "Apakah semua endpoint butuh consent?"

Tidak. Auth, profil, consent, safety, dan hapus data tidak butuh consent data.
Endpoint yang mengolah sinyal perilaku/check-in yang butuh.

### "Apakah rate limit sudah cocok untuk produksi?"

Untuk demo kompetisi, in-memory cukup. Untuk produksi, sebaiknya pindah ke
Redis agar konsisten antar instance.

---

## 15. Batasan dan etika

Bagian ini wajib disampaikan saat presentasi. Jangan menyembunyikan batasan.

### 15.1 Batasan teknis

1. **Bukan diagnosis klinis.** Semua skor adalah heuristik statistik.
2. **Kata kunci krisis tidak menangkap semua kasus.** Bisa salah negatif dan
   salah positif.
3. **Data demo sintetis.** Bukan bukti efektivitas pada populasi nyata.
4. **Baseline butuh waktu.** Tujuh hari minimal; semakin lama semakin stabil.
5. **Rate limit in-memory.** Tidak cocok untuk multi-instance tanpa Redis.
6. **Jadwal Focus DNA belum persisten.** Dihitung saat dibaca; belum ada
   feedback jadwal (X5).
7. **Laporan mingguan berupa JSON.** PDF adalah urusan frontend.
8. **LLM bisa salah.** Guardrail dan validasi mengurangi risiko, tetapi tidak
   menghilangkannya.
9. **Tidak ada streaming real-time.** Ingestion berupa window periodik.
10. **Tabel add-on X3/X4/X5 sudah ada, endpoint belum.**

### 15.2 Etika

1. **Jangan menakut-nakuti pengguna.** Tone response `tenang`/`netral`/
   `perhatian`, bukan alarm.
2. **Jangan menghukum.** Quest yang dilewati tidak mengurangi apa pun.
3. **Jangan memaksa consent.** Semua sinyal opsional; fitur menyesuaikan.
4. **Jangan menyimpan lebih dari yang dibutuhkan.** Agregat, bukan mentah.
5. **Jangan mengklaim validitas klinis.** Selalu sertakan disclaimer.
6. **Jangan memakai data pengguna untuk demo.** Demo memakai data sintetis.
7. **Jangan mengirim PII ke LLM.** Hanya ringkasan angka.

### 15.3 Kalimat yang aman untuk presentasi

> "Mindscape membantu pengguna melihat pola perilaku dan mengambil langkah
> kecil. Ia tidak mendiagnosis. Safety net bersifat rule-based dan selalu
> menyediakan jalan ke bantuan profesional."

Hindari kalimat seperti:

> "Mindscape bisa mendeteksi depresi."
> "Forecast ini akurat 90%."
> "AI Coach tahu apa yang kamu rasakan."

---

## 16. Pertanyaan cek pemahaman

Coba jawab sendiri sebelum melihat jawaban.

### 1. Kenapa access token dan refresh token dipisah?

**Jawaban:** Access token pendek mengurangi dampak kebocoran. Refresh token
panjang menjaga pengguna tetap login, tetapi hanya hash-nya yang disimpan dan
dirotasi. Kombinasi ini menyeimbangkan keamanan dan kenyamanan.

### 2. Kenapa `user_id` tidak boleh diambil dari body?

**Jawaban:** Karena body bisa dimodifikasi. Kalau `user_id` diambil dari body,
pengguna bisa mengakses data orang lain. `user_id` harus berasal dari sesi yang
sudah diverifikasi.

### 3. Apa yang terjadi kalau consent `checkin_data` dicabut?

**Jawaban:** Endpoint check-in menolak `403`. Forecast tidak memakai komponen
tidur. Laporan mingguan menyembunyikan tidur, mood, dan check-in days. Insight
dihitung ulang karena consent berubah.

### 4. Kenapa baseline memakai EWMA dengan outlier gate?

**Jawaban:** EWMA mengikuti kebiasaan terbaru tanpa mudah kaget. Gate menurunkan
alpha saat nilai ekstrem agar episode stres multi-hari tidak "diserap" baseline
dan anomali tetap terdeteksi.

### 5. Kenapa safety tidak memerlukan consent?

**Jawaban:** Karena tombol bantuan harus selalu tersedia, bahkan setelah
pengguna mencabut semua consent data. Safety adalah hak, bukan fitur data.

### 6. Kenapa LLM hanya menerima ringkasan angka?

**Jawaban:** Untuk membatasi kebocoran PII, mengurangi risiko halusinasi, dan
membuat output lebih dapat dipertanggungjawabkan. LLM tidak perlu data mentah
untuk memberi refleksi.

### 7. Apa arti `paused_by_safety=true`?

**Jawaban:** Safety sedang aktif dan belum di-acknowledge. Quest tidak dibuat
atau tidak bisa direspons sampai pengguna menekan acknowledge.

### 8. Kenapa `POST /quests/:id/respond` memakai UUID `quest_log`, bukan
`quests.id`?

**Jawaban:** Karena yang direspons adalah **kejadian quest hari itu**, bukan
katalog. Satu quest katalog bisa muncul di beberapa hari/bucket, dan setiap
kemunculan punya state sendiri.

### 9. Kenapa forecast menghapus baris lama sebelum menulis baru?

**Jawaban:** Agar `GET /forecast` idempoten. Tanpa itu, setiap panggilan akan
menambah 7 baris dan tabel membengkak. Transaksi memastikan tidak ada momen
data kosong di tengah proses.

### 10. Kenapa hapus data cukup satu `DELETE FROM users`?

**Jawaban:** Karena semua tabel turunan memakai `ON DELETE CASCADE`. Database
menjamin tidak ada data yatim, tanpa perlu menghapus tabel satu per satu.

### 11. Apa bedanya `403 FORBIDDEN` dan `403 CONSENT_REQUIRED`?

**Jawaban:** Keduanya 403, tetapi kodenya berbeda. `CONSENT_REQUIRED` spesifik
berarti izin sinyal belum diberikan dan menyertakan `details.signal`. Frontend
bisa mengarahkan pengguna ke consent center.

### 12. Kenapa laporan mingguan tidak memakai LLM?

**Jawaban:** Karena laporan harus selalu tersedia, deterministik, dan tidak
bergantung pada provider eksternal. Dua pertanyaan refleksi dipilih dengan
aturan yang bisa diuji.

---

## 17. Penutup: bagaimana cara benar-benar paham

Kalau kamu membaca dokumen ini sekali lalu merasa belum paham, itu normal.
Cara memahami backend bukan dengan menghafal, tetapi dengan **mengikuti alur**.

Coba lakukan ini:

1. Jalankan server.
2. Buka `collection.json` di Postman.
3. Jalankan folder `01 — Demo`.
4. Buka folder `06 — Insights`, jalankan `GET /insights/today`.
5. Baca response-nya pelan-pelan.
6. Buka `services/analysis_service.go`, cari fungsi `Today`.
7. Ikuti dari handler → service → repository.
8. Ubah satu hal kecil (misalnya tambah log), lalu jalankan lagi.
9. Lihat apa yang berubah.

Setelah kamu bisa menjelaskan **satu request** dari awal sampai akhir, sisanya
akan terasa jauh lebih mudah. Semua fitur mengikuti pola yang sama:

```
route → middleware → handler → service → repository → database → envelope
```

Yang berbeda hanya isi "dapur"-nya.

### Satu kalimat untuk diingat

> **Mindscape mengubah data perilaku agregat menjadi penjelasan yang jujur,
> langkah kecil yang tidak menghakimi, dan jalan ke bantuan yang selalu
> tersedia — tanpa pernah mengklaim lebih dari yang datanya mampu buktikan.**

---

## Lampiran A — Ringkasan endpoint

Base URL: `/api/v1`

### Publik

| Method | Path | Keterangan |
|---|---|---|
| `GET` | `/healthz` | health check + status DB |
| `POST` | `/auth/register` | registrasi |
| `POST` | `/auth/login` | login |
| `POST` | `/auth/refresh` | rotasi refresh token |
| `POST` | `/auth/logout` | logout |
| `POST` | `/demo/start` | mulai sesi demo |

### Terautentikasi

| Method | Path | Consent tambahan |
|---|---|---|
| `GET` | `/me` | — |
| `DELETE` | `/me/data` | — (body `HAPUS`) |
| `GET` | `/consents` | — |
| `PUT` | `/consents` | — |
| `GET` | `/activity-tags` | — |
| `GET` | `/checkins` | `checkin_data` |
| `POST` | `/checkins` | `checkin_data` |
| `POST` | `/windows` | `typing_dynamics`, `tab_activity`, `idle_activity` |
| `POST` | `/insights/recompute` | `typing_dynamics` |
| `GET` | `/insights/today` | `typing_dynamics` |
| `GET` | `/focus-dna` | `typing_dynamics` |
| `GET` | `/forecast` | `typing_dynamics` |
| `GET` | `/quests/today` | `typing_dynamics` |
| `POST` | `/quests/:id/respond` | `typing_dynamics` |
| `POST` | `/feedback` | `typing_dynamics` |
| `GET` | `/reflection/weekly` | `typing_dynamics` |
| `POST` | `/activity/sessions/start` | `tab_activity` |
| `POST` | `/activity/sessions/heartbeat` | `tab_activity` |
| `POST` | `/activity/sessions/stop` | `tab_activity` |
| `GET` | `/activity/today` | `tab_activity` |
| `GET` | `/activity/rhythm` | `tab_activity` |
| `GET` | `/coach/insight` | `typing_dynamics`, `coach_llm` |
| `POST` | `/coach/chat` | `typing_dynamics`, `coach_llm` |
| `GET` | `/safety/status` | — |
| `POST` | `/safety/help` | — |
| `POST` | `/safety/events/:id/acknowledge` | — |

---

## Lampiran B — Peta file penting

| Kalau kamu ingin tahu... | Buka... |
|---|---|
| cara aplikasi start | `main.go` |
| semua endpoint | `routes/route.go` |
| bentuk response | `utils/response.go` |
| kode error | `utils/errors.go` |
| cara login | `services/auth_service.go` |
| cara consent dicek | `middlewares/consent.go` |
| cara check-in | `services/checkin_service.go` |
| cara window divalidasi | `dto/window.go` |
| cara skor dihitung | `services/analysis_service.go` |
| cara Focus DNA | `services/focus_dna_engine.go` |
| cara forecast | `services/forecast_engine.go` |
| cara quest dipilih | `services/quest_engine.go` |
| cara weekly | `services/weekly_service.go` |
| cara coach | `services/coach_service.go` |
| cara safety | `services/safety_service.go` |
| cara hapus data | `services/privacy_service.go` |
| cara sesi aktivitas dikelola | `services/activity_service.go` |
| cara skor ritme & window dipilih | `services/activity_rhythm.go` |
| skema database | `migrations/0001_init.sql` (activity: `migrations/0003_activity_tracking.sql`) |
| data katalog | `migrations/0002_seed_reference.sql` |
| data demo | `seeder/demo_data.go` |
| contoh lengkap API | `docs/IMPLEMENTATION.md` |
| alur pengguna | `docs/user_flow.md` |
| uji coba Postman | `collection.json` |

---

## Lampiran C — Checklist presentasi 5 menit

1. **Masalah (30 detik):** pengguna tidak sadar polanya.
2. **Solusi (45 detik):** agregat perilaku → baseline → insight → langkah kecil.
3. **Demo (2 menit):**
   - `POST /demo/start`
   - `GET /insights/today`
   - `GET /focus-dna`
   - `GET /forecast`
   - `GET /quests/today` → respons
   - `GET /reflection/weekly`
4. **Safety (45 detik):** `POST /safety/help`, tunjukkan quest dijeda.
5. **Privasi (45 detik):** tunjukkan tidak ada field mentah, jelaskan hapus data.
6. **Penutup (30 detik):** batasan + etika + disclaimer.

Kalimat pembuka yang aman:

> "Kami membangun backend yang membantu pengguna melihat pola perilakunya
> sendiri, bukan mendiagnosisnya. Semua data yang kami simpan adalah agregat,
> dan pengguna bisa menghapus semuanya kapan saja."

---

## Lampiran D — Kesalahan umum saat belajar project ini

| Kesalahan | Koreksi |
|---|---|
| Mengira `models` berisi logika | Logika ada di `services` |
| Menaruh query di handler | Query harus di `repositories` |
| Mengambil `user_id` dari body | Ambil dari context sesi |
| Mengira consent hanya UI | Consent ditegakkan di server |
| Mengira demo punya jalur khusus | Demo memakai jalur yang sama |
| Mengira LLM menerima semua data | Hanya ringkasan angka |
| Mengira safety memakai LLM | Safety rule-based |
| Mengira `:id` quest = `quests.id` | Itu UUID `quest_log` |
| Mengira hapus data = soft delete | Permanen + cascade |
| Mengira semua endpoint butuh consent | Auth, safety, privacy tidak |

---

## Lampiran E — Peta file per lapisan

Bagian ini melengkapi peta folder. Gunanya: kalau kamu mencari "file ini untuk
apa?", kamu bisa mencarinya di sini.

### E.1 Handler

| File | Tanggung jawab |
|---|---|
| `auth_handler.go` | register, login, refresh, logout |
| `checkin_handler.go` | buat/isi ulang check-in, riwayat, katalog tag |
| `coach_handler.go` | insight harian, chat |
| `consent_handler.go` | daftar & ubah consent |
| `cookies.go` | set/clear cookie `ms_at` & `ms_rt` |
| `demo_handler.go` | mulai sesi demo |
| `errors.go` | global error handler, parser body ketat, `respondError` |
| `focus_dna_handler.go` | ambil Focus DNA |
| `forecast_handler.go` | ambil forecast 7 hari |
| `health_handler.go` | health check + ping database |
| `insight_handler.go` | recompute & dashboard hari ini |
| `me_handler.go` | profil pengguna aktif |
| `privacy_handler.go` | hapus semua data |
| `quest_handler.go` | quest hari ini, respons, feedback |
| `safety_handler.go` | status, tombol bantuan, acknowledge |
| `weekly_handler.go` | laporan mingguan |
| `window_handler.go` | ingestion feature window |

### E.2 DTO

| File | Isi |
|---|---|
| `auth.go` | register/login/consent/user/auth response |
| `checkin.go` | request check-in, response, tag |
| `coach.go` | request chat, response insight/chat, input summary |
| `demo.go` | response demo |
| `focus_dna.go` | response Focus DNA & jadwal |
| `forecast.go` | response forecast |
| `insight.go` | response recompute & dashboard |
| `privacy.go` | request/response hapus data |
| `quest.go` | request/response quest |
| `safety.go` | request/response safety |
| `weekly.go` | response laporan mingguan |
| `window.go` | request/response feature window |

### E.3 Repository

| File | Tanggung jawab |
|---|---|
| `analysis_repository.go` | summary, kondisi, baseline, window/check-in untuk analisis |
| `checkin_repository.go` | check-in + tag |
| `coach_repository.go` | pesan coach |
| `consent_repository.go` | baris consent |
| `focus_dna_repository.go` | snapshot klaster + window |
| `forecast_repository.go` | baris forecast |
| `privacy_repository.go` | hapus user dalam transaksi |
| `quest_repository.go` | katalog, log, bandit |
| `safety_repository.go` | event safety |
| `session_repository.go` | sesi refresh token |
| `user_repository.go` | user |
| `window_repository.go` | feature window |

### E.4 Middleware & utils

| File | Tanggung jawab |
|---|---|
| `middlewares/auth.go` | validasi access token & sesi |
| `middlewares/consent.go` | penegakan consent per sinyal |
| `middlewares/context.go` | helper `user_id` dari Locals |
| `middlewares/logger.go` | log request |
| `middlewares/recover.go` | menangkap panic |
| `middlewares/requestid.go` | ID unik request |
| `middlewares/secure.go` | header keamanan |
| `utils/response.go` | envelope sukses/gagal |
| `utils/errors.go` | `AppError`, kode error, status HTTP |
| `utils/validate.go` | validator manual |
| `utils/password.go` | hash & cek password bcrypt |

### E.5 Model

| Folder | Model |
|---|---|
| `models/users` | `User`, `AuthSession`, `Consent` |
| `models/tasks` | `Task` |
| `models/focus` | `FocusSession`, `FeatureWindow` |
| `models/checkins` | `Checkin`, `ActivityTag`, `CheckinTag` |
| `models/ml` | `FeatureBaseline`, `DailySummary`, `DailyCondition`, `ConditionLabel`, `FocusCluster`, `Forecast`, `Int16Array` |
| `models/quests` | `Quest`, `QuestCondition`, `QuestLog`, `BanditArm` |
| `models/coach` | `CoachMessage`, `SafetyEvent` |
| `models/insights` | `DriftEvent`, `PatternInsight`, `ScheduleSuggestion`, `ScheduleItem` (skema add-on, endpoint belum) |

---

Semoga dokumen ini membuat project ini terasa seperti sesuatu yang **bisa
dipahami**, bukan kotak hitam. Kalau kamu bisa menjelaskan alur satu request
dan alasan di balik satu keputusan algoritma, kamu sudah jauh lebih paham
daripada sekadar "tahu file-nya di mana".

