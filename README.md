# Mindscape API

Mindscape API adalah layanan backend untuk **Mindscape**, platform refleksi kesejahteraan harian yang mengubah check-in mandiri dan sinyal aktivitas fokus menjadi insight yang jelas dan menjaga privasi. Layanan ini menyediakan autentikasi aman, kontrol consent per sinyal, pelacakan aktivitas/fokus, analitik baseline personal, rekomendasi adaptif, perlindungan safety, serta AI Coach yang berbasis ringkasan data agregat milik pengguna.

> Mindscape dirancang untuk refleksi dan kesadaran diri. Aplikasi ini **bukan alat diagnosis medis dan bukan layanan darurat**.

## Sorotan

- **Privasi sebagai prioritas** — consent per sinyal, konteks AI hanya berbasis agregat, serta penghapusan akun/data permanen.
- **Insight personal** — baseline personal (EWMA), skor stres/fokus, deteksi deviasi, dan kondisi harian yang bisa dijelaskan.
- **Analitik fokus** — pelacakan sesi Focus Room/waktu aktif, ritme aktivitas, dan Focus DNA (jam emas/stabil/jam lesu).
- **Panduan yang bisa ditindaklanjuti** — prakiraan risiko burnout 7 hari, Recharge Quest adaptif, laporan refleksi mingguan, dan chat AI Coach.
- **Alur aman (safety-aware)** — aturan safety deterministik diprioritaskan di atas respons AI; quest dapat dijeda saat status safety aktif.
- **Siap untuk lingkungan produksi** — error envelope terstruktur, pembatasan laju request, migration runner, graceful shutdown, dan alur inti yang teruji.

## Gambaran Arsitektur

```text
Client (Web/App)
   │  HTTPS (autentikasi berbasis cookie)
   ▼
Fiber HTTP API (routes + middlewares)
   │  auth / consent / validasi / rate limit / CORS
   ▼
Lapisan Service (aturan bisnis)
   │  check-in • activity • insight/baseline • Focus DNA
   │  forecast • quest • weekly report • safety • coach
   ▼
Lapisan Repository (query GORM/pgx)
   │
   ▼
PostgreSQL
   ├─ users, sessions, consents
   ├─ checkins, tags, activity/focus data
   ├─ daily summaries, forecasts, quests, safety events
   └─ coach messages/cache

Alur AI Coach (opsional):
Coach Service → menyusun ringkasan agregat (tanpa PII/konten mentah)
             → Gemini generateContent (API key di server)
             → validasi JSON / safety gate
             → fallback deterministik saat LLM tidak tersedia
```

### Prinsip desain

- **Consent sebelum pemrosesan**: sinyal sensitif hanya diproses jika pengguna memberi izin.
- **Input AI hanya agregat**: Coach hanya menerima ringkasan numerik (tanpa nama, email, catatan check-in, URL, atau isi ketikan).
- **Safety deterministik**: penanganan krisis/safety berbasis aturan dan tidak diserahkan ke output model bebas.
- **Graceful degradation**: respons coach tetap berjalan dengan template deterministik saat LLM tidak dikonfigurasi.

## Tumpuan Teknologi

- **Bahasa:** Go 1.26
- **Framework:** Fiber v2
- **Database:** PostgreSQL (GORM + pgx)
- **Auth:** JWT session token di cookie `httpOnly`
- **Migrasi:** SQL migration versioned (`migrations/*.sql`)
- **LLM (opsional):** Google Gemini `generateContent` (hanya di server)

## Struktur Project

```text
configs/       konfigurasi environment & validasi
databases/     koneksi database & migration runner
migrations/    file migrasi SQL
models/        model domain/data
repositories/  lapisan akses data
services/      business logic
handlers/      HTTP handler
middlewares/   auth, consent, CORS, rate limiting, request guard
routes/        wiring dependency & registrasi route
dto/           kontrak request/response
tests/         integration test (membutuhkan TEST_DATABASE_URL)
utils/         helper response/error/validasi
docs/          catatan implementasi
schema.sql     referensi skema database/manual setup
collection.json Postman collection
```

## Mulai Cepat

### Prasyarat

- Go (sesuai versi di `go.mod`)
- PostgreSQL
- (Opsional) Gemini API key untuk respons Coach berbasis LLM

### 1. Clone dan konfigurasi

```bash
git clone <url-repository-anda>
cd BackendMindScape
cp .env.example .env
```

Isi minimal nilai berikut di `.env`:

- Konfigurasi database: `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD` (atau `DATABASE_URL`)
- `JWT_SECRET` (minimal 32 karakter)
- `CORS_ORIGINS` (origin frontend)

Contoh membuat JWT secret yang aman:

```bash
openssl rand -base64 48
```

### 2. Siapkan database

Buat database PostgreSQL kosong (contoh: `mindscape`).

### 3. Jalankan API

```bash
go run .
```

Saat startup, service akan:

1. memuat dan memvalidasi konfigurasi environment,
2. terhubung ke PostgreSQL,
3. menjalankan migrasi SQL yang belum diterapkan,
4. menjalankan scheduler pembersihan akun demo,
5. menjalankan API pada `PORT` (default `3000`).

## Konfigurasi

Lihat [`.env.example`](.env.example) untuk daftar lengkap. Variabel penting:

| Variabel | Deskripsi |
|---|---|
| `APP_ENV` | `development` atau `production` |
| `PORT` | Port HTTP (`3000` atau `:3000`) |
| `CORS_ORIGINS` | Daftar origin frontend yang diizinkan (dipisah koma) |
| `DATABASE_URL` / `DB_*` | Pengaturan koneksi PostgreSQL |
| `JWT_SECRET` | Secret penandatangan JWT (wajib, >= 32 karakter) |
| `JWT_SESSION_TTL` | Masa berlaku sesi/JWT (default `720h`) |
| `COOKIE_SECURE` / `COOKIE_SAMESITE` | Pengaturan keamanan cookie auth |
| `GLOBAL_RATE_LIMIT_PER_MIN` | Batas laju API global (per IP) |
| `AUTH_RATE_LIMIT_PER_MIN` | Batas laju endpoint auth (per IP) |
| `COACH_RATE_LIMIT_PER_MIN` | Batas laju chat coach (per user) |
| `LLM_PROVIDER` | Provider LLM (`gemini`) |
| `GEMINI_API_KEY` | Gemini API key (hanya di server) |
| `LLM_MODEL` | Model Gemini (default `gemini-3.8-flash`) |
| `LLM_TIMEOUT` | Timeout request LLM (default `8s`) |

## Setup AI Coach (Gemini)

Coach tetap bisa berjalan tanpa LLM karena menggunakan fallback respons deterministik. Untuk mengaktifkan Gemini:

```env
LLM_PROVIDER=gemini
GEMINI_API_KEY=isi_api_key_anda
LLM_MODEL=gemini-3.8-flash
LLM_TIMEOUT=8s
```

Cek log saat startup:

- `Coach LLM aktif (provider=gemini, model=...)` — LLM aktif.
- `Coach LLM tidak aktif ...` — LLM belum dikonfigurasi; mode fallback digunakan.

Tes konektivitas Gemini secara langsung (opsional, butuh API key):

```bash
GEMINI_API_KEY=... LLM_MODEL=gemini-3.8-flash \
  go test ./services -run TestGeminiLiveAPI -v -count=1
```

## Ringkasan API

Base path: `/api/v1`

### Publik

- `GET /healthz`
- `POST /api/v1/auth/register`
- `POST /api/v1/auth/login`
- `POST /api/v1/auth/logout`
- `POST /api/v1/demo/start`

### Terproteksi (perlu autentikasi)

- `GET /api/v1/me`
- `DELETE /api/v1/me/data`
- `GET/PUT /api/v1/consents`
- `POST/GET /api/v1/checkins`
- `GET /api/v1/activity-tags`
- `POST /api/v1/windows`
- `POST /api/v1/insights/recompute`
- `GET /api/v1/insights/today`
- `GET /api/v1/focus-dna`
- `GET/PUT /api/v1/focus-dna/schedule`
- `GET/PUT /api/v1/focus/tasks`
- `GET/PUT /api/v1/focus/notes`
- `GET /api/v1/forecast`
- `GET /api/v1/quests/today`
- `POST /api/v1/quests/:id/respond`
- `POST /api/v1/feedback`
- `GET /api/v1/reflection/weekly`
- `POST /api/v1/activity/sessions/start|heartbeat|stop`
- `GET /api/v1/activity/today`
- `GET /api/v1/activity/rhythm`
- `GET /api/v1/coach/insight`
- `POST /api/v1/coach/chat`
- `GET /api/v1/safety/status`
- `POST /api/v1/safety/help`
- `POST /api/v1/safety/events/:id/acknowledge`

Untuk detail request/response, lihat [`collection.json`](collection.json) dan [`docs/IMPLEMENTATION.md`](docs/IMPLEMENTATION.md).

## Pengujian

Jalankan unit test:

```bash
go test ./...
```

Jalankan integration test (membutuhkan PostgreSQL):

```bash
TEST_DATABASE_URL='postgres://user:pass@localhost:5432/mindscape_test?sslmode=disable' \
  go test ./tests -v
```

Jika `TEST_DATABASE_URL` tidak diset, integration test akan dilewati otomatis.

## Deployment / Penerapan

Service ini adalah Go HTTP API stateless yang bisa di-deploy ke VM, container platform, atau PaaS.

### Daftar pemeriksaan produksi yang disarankan

- Set `APP_ENV=production`.
- Gunakan `JWT_SECRET` yang kuat (>= 32 karakter).
- Gunakan HTTPS dan set `COOKIE_SECURE=true`.
- Set `CORS_ORIGINS` ke origin frontend yang eksplisit (tanpa wildcard).
- Gunakan PostgreSQL terkelola atau instance PostgreSQL yang diamankan.
- Simpan `DATABASE_URL`/credential DB melalui secret manager atau environment variable.
- Jalankan di belakang reverse proxy (TLS termination, request logging, health check).
- Pantau `GET /healthz` untuk kebutuhan readiness/liveness.

### Build dan jalankan (binary)

```bash
go build -o mindscape-api .
./mindscape-api
```

### Jalankan dengan Docker (contoh)

Contoh `Dockerfile`:

```dockerfile
FROM golang:1.26-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /mindscape-api .

FROM alpine:3.20
WORKDIR /app
COPY --from=build /mindscape-api /usr/local/bin/mindscape-api
EXPOSE 3000
CMD ["mindscape-api"]
```

Build dan jalankan:

```bash
docker build -t mindscape-api .
docker run --env-file .env -p 3000:3000 mindscape-api
```

> Pastikan container dapat mengakses instance PostgreSQL dan pengaturan cookie/CORS produksi sudah sesuai dengan penerapan frontend.

## Catatan Keamanan & Privasi

- Akses data sensitif dikontrol oleh consent per sinyal.
- AI Coach hanya menerima ringkasan numerik agregat; identitas personal, catatan check-in, URL, dan konten ketikan tidak dikirim ke LLM.
- Penanganan safety bersifat deterministik dan diprioritaskan di atas respons AI.
- `DELETE /api/v1/me/data` menghapus akun dan data turunan secara permanen.

## Dokumen Pendukung

- [`.env.example`](.env.example) — template environment
- [`docs/IMPLEMENTATION.md`](docs/IMPLEMENTATION.md) — detail/status implementasi
- [`collection.json`](collection.json) — Postman collection
- [`schema.sql`](schema.sql) — referensi skema database
