# Mindscape — User Flow Lengkap

> Dokumen ini memetakan **seluruh perjalanan pengguna** pada backend Mindscape:
> dari membuka aplikasi, memilih demo atau mendaftar, mengatur consent, check-in,
> mengirim data Focus Room, membaca dashboard, Focus DNA, AI Coach, safety net,
> forecast, quest, laporan mingguan, sampai menghapus seluruh data.
>
> Dokumen ini melengkapi `docs/IMPLEMENTATION.md`. Kontrak endpoint, rumus, dan
> bukti pengujian tetap mengacu ke dokumen tersebut.

---

## 1. Aktor dan konteks

| Aktor | Deskripsi | Cara masuk |
|---|---|---|
| **Tamu** | Belum punya sesi. Hanya bisa melihat landing, health check, dan memilih demo/register/login. | — |
| **User demo** | Akun sintetis dengan data 30 hari, TTL 24 jam, tanpa email/password. | `POST /api/v1/demo/start` |
| **User terdaftar** | Akun asli dengan email/password dan data yang tumbuh dari penggunaan. | `POST /api/v1/auth/register` atau login |
| **Ekstensi Focus Room** | Klien yang mengirim agregat 5 menit. Bukan aktor manusia, tetapi memakai sesi user. | Cookie sesi user yang sama |
| **Sistem** | Scheduler demo, mesin baseline, safety, forecast, Thompson Sampling, dan laporan. | Berjalan di server |

Prinsip yang berlaku di semua alur:

1. **Autentikasi memakai cookie** `ms_at` (access, 15 menit) dan `ms_rt` (refresh, 30 hari, dirotasi).
2. **`user_id` selalu dari sesi**, tidak pernah dari body request.
3. **Consent ditegakkan di route + service.** Pencabutan consent harus mengubah hasil, bukan hanya menyembunyikan UI.
4. **Tidak ada data mentah**: isi ketikan, URL, nama situs, kamera, dan mikrofon tidak pernah diterima/diizinkan.
5. **Waktu “hari ini” mengikuti timezone user**, bukan timezone server.
6. **Safety selalu lebih tinggi dari fitur lain**, termasuk quest.
7. **Semua fitur turunan memakai agregat**, bukan data mentah, dan tidak mengklaim diagnosis.
8. **Response konsisten** `{data, error, meta}`; error memakai kode stabil.

---

## 2. Peta layar → endpoint → consent

| Layar / aksi | Endpoint utama | Consent yang diperlukan |
|---|---|---|
| Health check | `GET /healthz` | — |
| Landing → coba demo | `POST /demo/start` | — (rate-limited) |
| Register | `POST /auth/register` | — (consent awal opsional) |
| Login | `POST /auth/login` | — |
| Pulihkan sesi | `GET /me` | access cookie |
| Refresh sesi | `POST /auth/refresh` | refresh cookie |
| Logout | `POST /auth/logout` | refresh cookie |
| Consent center | `GET /consents`, `PUT /consents` | access cookie |
| Check-in hari ini | `GET /activity-tags`, `POST /checkins` | `checkin_data` |
| Riwayat check-in | `GET /checkins` | `checkin_data` |
| Focus Room (ekstensi) | `POST /windows` | `typing_dynamics` + `tab_activity` + `idle_activity`; `scroll_activity` bila ada data scroll |
| Hitung ulang analisis | `POST /insights/recompute` | `typing_dynamics`; sinyal lain dibaca di service |
| Dashboard hari ini | `GET /insights/today` | `typing_dynamics`; `checkin_data`/tab/idle/scroll opsional untuk isi |
| Focus DNA | `GET /focus-dna` | `typing_dynamics`; sinyal tab/idle/scroll opsional |
| Waktu aktif hari ini | `POST /activity/sessions/start`, `POST /activity/sessions/heartbeat`, `POST /activity/sessions/stop`, `GET /activity/today` | `tab_activity` |
| Peta ritme (jam produktif & rawan) | `GET /activity/rhythm` | `tab_activity` |
| AI Coach insight | `GET /coach/insight` | `typing_dynamics` + `coach_llm` |
| AI Coach chat | `POST /coach/chat` | `typing_dynamics` + `coach_llm` |
| Safety screen | `GET /safety/status` | **tanpa consent** |
| Tombol “Saya butuh bantuan” | `POST /safety/help` | **tanpa consent** |
| Tutup safety screen | `POST /safety/events/:id/acknowledge` | **tanpa consent** |
| Forecast burnout | `GET /forecast` | `typing_dynamics`; `checkin_data` opsional untuk komponen tidur |
| Quest hari ini | `GET /quests/today` | `typing_dynamics` |
| Respons quest | `POST /quests/:id/respond` | `typing_dynamics` |
| Feedback quest (bentuk PRD) | `POST /feedback` | `typing_dynamics` |
| Laporan mingguan | `GET /reflection/weekly` | `typing_dynamics`; `checkin_data` opsional untuk tidur/mood/check-in |
| Pusat privasi → hapus data | `DELETE /me/data` | access cookie; **tanpa consent** |

Catatan: `:id` pada `POST /quests/:id/respond` adalah **UUID `quest_log`** yang
didapat dari `GET /quests/today`, bukan `quests.id` katalog.

---

## 3. Alur global: sesi, refresh, dan error

### 3.1 Saat aplikasi dibuka

```mermaid
flowchart TD
    A[User membuka aplikasi] --> B[GET /me]
    B -->|200| C[Sesi valid: tampilkan aplikasi]
    B -->|401 TOKEN_EXPIRED| D[POST /auth/refresh]
    D -->|200| E[Ulangi GET /me]
    E --> C
    D -->|401 UNAUTHORIZED| F[Anggap tamu: landing]
    B -->|401 UNAUTHORIZED| F
    C --> G[Tampilkan dashboard / cek safety]
```

Urutan yang disarankan:

1. `GET /api/v1/me`.
2. Bila `401 TOKEN_EXPIRED`, panggil `POST /api/v1/auth/refresh` **satu kali** (single-flight).
3. Bila refresh berhasil, ulangi request yang gagal.
4. Bila refresh gagal, bersihkan state frontend dan tampilkan landing.
5. Setelah sesi valid, panggil `GET /api/v1/safety/status` agar layar bantuan bisa muncul sebelum fitur lain dipakai.
6. Muat `GET /api/v1/insights/today` untuk dashboard.

### 3.2 Aturan cookie dan token

| Item | Nilai |
|---|---|
| Access cookie | `ms_at`, `HttpOnly`, path `/`, default 15 menit |
| Refresh cookie | `ms_rt`, `HttpOnly`, path `/api/v1/auth`, default 30 hari |
| Atribut deployment | `COOKIE_SAMESITE` (`lax`/`strict`/`none`) dan `COOKIE_SECURE`; `SameSite=None` wajib `Secure`, production wajib `Secure` |
| Rotasi | Setiap refresh, sesi lama dicabut dan sesi baru dibuat |
| Logout | Mencabut sesi refresh + menghapus cookie |
| Demo | Sesi demo memakai cookie yang sama; akun kedaluwarsa 24 jam |
| CSRF | `SameSite=Lax` (same-site/reverse proxy) atau `SameSite=None; Secure` (cross-site) + `OriginCheck` pada `POST/PUT/PATCH/DELETE` |

Token **tidak pernah** dikirim di body response.

**Dua mode frontend ↔ API:**

- **Same-origin via reverse proxy (disarankan):** frontend dan API satu origin (mis. `/api` diteruskan proxy). Gunakan `COOKIE_SAMESITE=lax`, `CORS_ORIGINS` berisi origin frontend.
- **Cross-site:** frontend dan API beda situs. Gunakan `COOKIE_SAMESITE=none`, `COOKIE_SECURE=true`, `COOKIE_DOMAIN=` kosong, `CORS_ORIGINS` eksplisit (tanpa wildcard), dan frontend memanggil API dengan `credentials: "include"`. Browser seperti Safari/ITP dapat memblokir third-party cookie.

Request yang mengubah data (`POST`, `PUT`, `PATCH`, `DELETE`) dengan `Origin`/`Referer` di luar `CORS_ORIGINS` dan host API ditolak `403 FORBIDDEN` ("Origin tidak diizinkan"). Request tanpa `Origin`/`Referer` (curl/Postman) tetap lolos; `GET` tidak diblokir oleh `OriginCheck`.

### 3.3 Error yang harus ditangani frontend

| HTTP | Kode | Aksi UI |
|---|---|---|
| 400 | `VALIDATION_ERROR` | Tampilkan `details` per field; jangan reset form |
| 400 | `INVALID_JSON` | Perbaiki payload; biasanya bug frontend |
| 401 | `TOKEN_EXPIRED` | Refresh lalu retry |
| 401 | `UNAUTHORIZED` | Login ulang |
| 403 | `CONSENT_REQUIRED` | Buka consent center, sorot `details.signal` |
| 404 | `NOT_FOUND` | Data/endpoint tidak ada; kembali ke layar sebelumnya |
| 405 | `METHOD_NOT_ALLOWED` | Bug frontend; jangan retry |
| 409 | `EMAIL_TAKEN` | Arahkan ke login |
| 409 | `SAFETY_ACTIVE` | Tampilkan layar bantuan; quest dijeda |
| 409 | `QUEST_COMPLETED` | Nonaktifkan aksi quest; tampilkan status selesai |
| 409 | `SAFETY_NOT_ACTIVE` | Jangan paksa trigger mood; kembali ke status |
| 429 | `RATE_LIMITED` | Backoff dan tampilkan pesan tenang |
| 500 | `INTERNAL_ERROR` | Tampilkan pesan umum; boleh retry sekali |
| 503 | `DATABASE_UNAVAILABLE` | Tampilkan status gangguan; retry nanti |

Envelope:

```json
{
  "data": null,
  "error": {
    "code": "CONSENT_REQUIRED",
    "message": "Consent diperlukan untuk mengakses fitur ini",
    "details": { "signal": "typing_dynamics" }
  }
}
```

---

## 4. Alur onboarding

### 4.1 Jalur A — Coba demo (paling cepat untuk juri)

```mermaid
sequenceDiagram
    participant U as User
    participant FE as Frontend
    participant API as API
    participant DB as PostgreSQL

    U->>FE: Klik "Coba Demo"
    FE->>API: POST /api/v1/demo/start {timezone}
    API->>DB: BEGIN
    API->>DB: Buat user demo + sesi + seeder 30 hari
    API->>DB: COMMIT
    API-->>FE: 201 + Set-Cookie ms_at/ms_rt + statistik demo
    FE->>API: GET /api/v1/safety/status
    API-->>FE: 200 (bantuan selalu tersedia)
    FE->>API: GET /api/v1/insights/today
    API-->>FE: 200 (ringkasan demo langsung tampil)
```

Langkah:

1. User menekan **Coba Demo**.
2. Frontend memanggil `POST /api/v1/demo/start` dengan body opsional `{"timezone":"Asia/Jakarta"}`.
3. Server membuat **satu transaksi**: user demo (`is_demo=true`), sesi, check-in, feature window, baseline, ringkasan harian, kondisi, Focus DNA, forecast, quest log, dan consent.
4. Response `201` menyetel cookie sesi dan mengembalikan statistik:
   - `synthetic=true`, `notice`, `expires_at`, `days=30`;
   - jumlah check-in, window, summary, baseline, cluster, forecast, quest log;
   - `known_episodes` (episode stres dan tren burnout sintetis).
5. Frontend langsung dapat memanggil endpoint terproteksi tanpa register.
6. Bila seeding gagal, seluruh transaksi dibatalkan; tidak ada user demo setengah jadi.
7. Scheduler server menghapus demo kedaluwarsa beserta seluruh data turunannya.

Yang perlu diketahui frontend:

- Demo **tidak punya email/password**, jadi tidak bisa login lewat form biasa.
- Data demo **deterministik** (seed `2027`) dan diberi label sintetis.
- Quest demo sudah diseed untuk 7 hari terakhir, termasuk hari ini. Karena itu `GET /quests/today` pada demo biasanya mengembalikan 3 quest yang sudah ada, bukan memilih quest baru.
- Focus DNA demo pertama kali dibaca akan mengganti snapshot sintetis dengan hasil K-Means asli dari window demo.
- Forecast demo dihitung ulang dari ringkasan demo saat `GET /forecast`.

### 4.2 Jalur B — Register akun asli

```http
POST /api/v1/auth/register
Content-Type: application/json

{
  "email": "rani@example.com",
  "password": "rahasia12345",
  "display_name": "Rani",
  "timezone": "Asia/Jakarta",
  "consents": {
    "typing_dynamics": true,
    "tab_activity": true,
    "idle_activity": true,
    "checkin_data": true
  }
}
```

Hasil:

- `201 Created`, cookie `ms_at`/`ms_rt` langsung aktif.
- Email duplikat → `409 EMAIL_TAKEN`.
- Password 8–72 byte, email valid, display name 1–100 karakter, timezone valid.
- Consent awal opsional; sinyal yang tidak dikirim dianggap belum diberikan.
- Data user baru masih kosong; UI harus siap dengan state “belum ada data”.

### 4.3 Jalur C — Login

```http
POST /api/v1/auth/login
Content-Type: application/json

{ "email": "rani@example.com", "password": "rahasia12345" }
```

- `200 OK` + cookie baru.
- Kredensial salah selalu `401 UNAUTHORIZED` dengan pesan generik.
- Login membuat sesi baru; sesi lama tidak otomatis dicabut kecuali logout/refresh.

### 4.4 Setelah masuk: checklist pertama

Urutan yang disarankan untuk user baru:

1. **Consent center** — setidaknya `typing_dynamics` dan `checkin_data` bila ingin memakai fitur utama.
2. **Check-in pertama** — mood wajib; energy/stress/tidur/tag opsional.
3. **Pasang ekstensi Focus Room** — hanya mengirim agregat.
4. **Dashboard** — akan menampilkan status “belajar baseline” sampai 7 hari data.
5. **Focus DNA** — butuh minimal 3 hari aktif.
6. **Forecast** — butuh minimal 7 hari skor harian; sebelum itu tampilkan `feedback`.
7. **Laporan mingguan** — `siap` setelah minimal 4 hari data.

### 4.5 Demo vs akun asli

| Aspek | Demo | Akun asli |
|---|---|---|
| Email/password | Tidak ada | Ada |
| Data awal | 30 hari sintetis | Kosong |
| TTL | 24 jam | Tidak ada |
| Cleanup | Scheduler | Hanya lewat `DELETE /me/data` |
| Login ulang | Tidak bisa lewat password | Bisa |
| Quest hari ini | Sudah diseed | Dipilih saat pertama kali dibuka |
| Label response | `synthetic=true` | Tidak ada label sintetis |

---

## 5. Alur consent center

### 5.1 Membuka consent center

```http
GET /api/v1/consents
```

Response memuat:

- `available_signals`: enam sinyal yang didukung;
- `consents`: baris consent yang pernah diberikan/dicabut, termasuk `granted`, `policy_version`, `granted_at`, `revoked_at`, `updated_at`.

Sinyal yang didukung:

| Sinyal | Arti | Dipakai oleh |
|---|---|---|
| `typing_dynamics` | Dinamika mengetik agregat (WPM, error rate, jeda) | Ingestion, analisis, dashboard, Focus DNA, forecast, quest, weekly, coach |
| `tab_activity` | Perpindahan tab agregat | Ingestion; opsional untuk analisis/Focus DNA |
| `idle_activity` | Rasio idle agregat | Ingestion; opsional untuk analisis/Focus DNA |
| `scroll_activity` | Kecepatan scroll agregat | Ingestion hanya bila ada data scroll; opsional untuk analisis/Focus DNA |
| `checkin_data` | Mood, energy, stres subjektif, tidur, catatan, tag | Check-in; komponen tidur/mood di dashboard, forecast, weekly |
| `coach_llm` | Mengizinkan ringkasan angka (dan pesan chat) dikirim ke LLM | AI Coach insight/chat |

### 5.2 Mengubah consent

```http
PUT /api/v1/consents
Content-Type: application/json

{
  "signals": {
    "tab_activity": false,
    "coach_llm": true
  },
  "policy_version": "v1"
}
```

Aturan:

- Body wajib memuat minimal satu sinyal.
- Hanya sinyal yang dikirim yang diubah; sinyal lain tetap.
- `policy_version` default `v1`.
- Sinyal tak dikenal → `400 VALIDATION_ERROR`.
- Response mengembalikan daftar consent terbaru + `available_signals`.

### 5.3 Efek pencabutan consent

```mermaid
flowchart TD
    A[User mencabut consent] --> B{Sinyal apa?}
    B -->|typing_dynamics| C[Ingestion/analisis/dashboard/Focus DNA/forecast/quest/weekly/coach menolak 403]
    B -->|tab/idle/scroll| D[Window baru ditolak untuk sinyal wajib; data lama tidak dipakai di perhitungan berikutnya]
    B -->|checkin_data| E[Check-in ditolak 403; tidur/mood/check-in hilang dari forecast & weekly]
    B -->|coach_llm| F[Coach insight/chat ditolak 403; safety tetap tersedia]
    C --> G[UI menampilkan consent center + details.signal]
    D --> G
    E --> G
    F --> G
```

Hal penting:

- Pencabutan **tidak** menghapus data historis secara otomatis, tetapi data turunan yang dihitung ulang akan berhenti memakai sinyal tersebut.
- Baseline untuk sinyal yang dicabut dihapus saat recompute berikutnya.
- `daily_summary` historis tetap ada; dashboard akan menghitung ulang bila consent berubah setelah `computed_at`.
- Safety net **tidak** memerlukan consent. Tombol bantuan tetap bisa dipakai meskipun semua consent data dicabut.

---

## 6. Alur check-in harian

### 6.1 Membuka form

1. `GET /api/v1/activity-tags` untuk katalog 9 tag.
2. Bila user sudah check-in hari ini, form dapat diisi dari `GET /api/v1/checkins?from=...&to=...`.
3. Tanggal default adalah **hari ini menurut timezone user**; user boleh memilih tanggal lampau, tetapi tidak boleh tanggal masa depan.

```http
GET /api/v1/activity-tags
```

```json
{
  "data": {
    "tags": [
      { "code": "olahraga_ringan", "label": "Olahraga ringan", "category": "gerak" },
      { "code": "jalan_kaki", "label": "Jalan kaki", "category": "gerak" },
      { "code": "bersosialisasi", "label": "Bersosialisasi", "category": "sosial" }
    ]
  },
  "error": null
}
```

Katalog sebenarnya berisi 9 tag.

### 6.2 Mengirim check-in

```http
POST /api/v1/checkins
Content-Type: application/json

{
  "checkin_date": "2026-12-13",
  "mood": 4,
  "energy": 3,
  "stress_self": 2,
  "sleep_hours": 7.5,
  "note": "Hari ini cukup tenang",
  "tags": ["olahraga_ringan", "tidur_cukup"]
}
```

| Field | Aturan |
|---|---|
| `checkin_date` | Opsional, `YYYY-MM-DD`, tidak boleh masa depan |
| `mood` | Wajib, 1–5 |
| `energy` | Opsional, 1–5 |
| `stress_self` | Opsional, 1–5 |
| `sleep_hours` | Opsional, 0–24, dibulatkan 1 desimal |
| `note` | Opsional, maksimal 1000 karakter, data sensitif |
| `tags` | Opsional, maksimal 10 kode dari katalog |

Hasil:

- `201` bila check-in tanggal tersebut baru.
- `200` bila tanggal yang sama diisi ulang.
- Upsert bersifat **full replace** untuk field opsional: field yang tidak dikirim akan dikosongkan. Frontend sebaiknya mengirim seluruh state form.
- Tanpa consent `checkin_data` → `403 CONSENT_REQUIRED`.

### 6.3 Bila check-in memicu safety

Response check-in dapat menyertakan objek `safety`:

- kata kunci krisis pada `note`, atau
- mood rendah 3 hari beruntun + stres ≥ p90 personal.

Frontend **wajib** memeriksa `data.safety`:

```mermaid
flowchart TD
    A[POST /checkins] --> B{Response punya safety?}
    B -->|Tidak| C[Simpan check-in, tampilkan konfirmasi]
    B -->|Ya| D[Tampilkan layar bantuan]
    D --> E[Pause quests]
    E --> F[User membaca bantuan]
    F --> G[POST /safety/events/:id/acknowledge]
    G --> H[Kembali ke aplikasi]
```

- Teks catatan **tidak** disalin ke `safety_events`; yang disimpan hanya nama aturan.
- Jangan menampilkan “streak” atau pesan gagal.
- Bila safety aktif, jangan menampilkan quest sebagai ajakan.

### 6.4 Riwayat check-in

```http
GET /api/v1/checkins?from=2026-12-01&to=2026-12-13
```

- Default 30 hari terakhir bila `from`/`to` kosong.
- Rentang maksimal 366 hari.
- Response hanya berisi check-in milik user dari sesi.
- Check-in lama tetap dapat dibaca selama consent `checkin_data` aktif.

---

## 7. Alur Focus Room (ingestion agregat)

### 7.1 Prasyarat

- User sudah login dan cookie sesi aktif.
- Consent `typing_dynamics`, `tab_activity`, dan `idle_activity` aktif.
- Bila payload membawa `scroll_velocity`, consent `scroll_activity` juga wajib.
- Ekstensi hanya mengirim **agregat per window 5 menit**; tidak ada isi ketikan, URL, nama situs, atau screenshot.

### 7.2 Alur runtime

```mermaid
sequenceDiagram
    participant U as User
    participant Ext as Ekstensi
    participant API as API
    participant DB as PostgreSQL

    U->>Ext: Mulai Focus Room
    Ext->>API: GET /api/v1/consents
    API-->>Ext: Status consent
    loop Setiap 5 menit
        Ext->>Ext: Agregasi lokal (WPM, error rate, jeda, tab leave, idle, scroll)
        Ext->>API: POST /api/v1/windows
        alt Window baru
            API->>DB: INSERT ... ON CONFLICT DO NOTHING
            API-->>Ext: 201 + id
        else Window sudah ada
            API-->>Ext: 200 + data pertama dipertahankan
        end
    end
    U->>Ext: Stop Focus Room
```

### 7.3 Payload dan validasi

```http
POST /api/v1/windows
Content-Type: application/json

{
  "window_start": "2026-12-13T09:00:00+07:00",
  "window_end": "2026-12-13T09:05:00+07:00",
  "typing_wpm": 55.12,
  "error_rate": 0.0412,
  "pause_ms_median": 320,
  "tab_leave_count": 2,
  "idle_ratio": 0.12,
  "scroll_velocity": 150.9,
  "task_type": "deep_work"
}
```

Aturan:

- `window_end` harus setelah `window_start`, durasi 1–30 menit, tidak boleh masa depan.
- `hour_of_day` **dihitung server** dari timezone user.
- `session_id` opsional dan harus milik user yang sama (`404` bila bukan).
- Field asing seperti `url`, `keystrokes`, `site_name`, `user_id` ditolak `400 VALIDATION_ERROR` dengan `details.field`.
- Idempoten per `(user_id, window_start)`: retry mengembalikan `200` tanpa duplikasi, data pertama dipertahankan.
- Angka dibulatkan sesuai presisi kolom database.

### 7.4 Bila consent dicabut atau sesi bermasalah

| Kondisi | Response | Tindakan ekstensi |
|---|---|---|
| Consent wajib dicabut | `403 CONSENT_REQUIRED` + `details.signal` | Hentikan pengiriman, beri tahu user |
| Field mentah terkirim | `400 VALIDATION_ERROR` | Perbaiki payload; jangan retry |
| Window sudah ada | `200` | Lanjut; tidak perlu retry |
| Access token kedaluwarsa | `401 TOKEN_EXPIRED` | Refresh lalu kirim ulang window yang sama |
| Sesi dicabut/logout | `401 UNAUTHORIZED` | Hentikan, minta login |
| Server error | `500` | Retry dengan backoff dan `window_start` yang sama |

---

## 8. Alur dashboard “Mindscape”

### 8.1 Membuka dashboard

```http
GET /api/v1/insights/today
```

Response berisi:

- `summary`: stres, fokus, tidur, mood, deviasi sigma, `top_factors`, kondisi, status baseline, confidence, `computed_at`;
- `trend`: maksimal 14 hari terakhir yang punya ringkasan;
- `insight`: tepat satu pesan utama (`tenang`/`netral`/`perhatian`);
- `explainer`: kartu “Kenapa saya bilang ini?” berisi nilai, baseline, dan deviasi;
- `learning_baseline`, `data_days`, `disclaimer`.

### 8.2 State yang harus ditangani

```mermaid
stateDiagram-v2
    [*] --> TanpaData: GET /insights/today
    TanpaData --> BelajarBaseline: ada < 7 hari data
    BelajarBaseline --> Siap: data >= 7 hari
    Siap --> Siap: GET ulang (cache)
    Siap --> Siap: data/consent baru -> recompute
    Siap --> BelajarBaseline: consent berubah / data tidak cukup
    TanpaData --> Siap: data baru masuk
```

| State | Ciri response | UI |
|---|---|---|
| Belum ada data | `summary=null`, `trend=[]`, `insight.code=belum_ada_data` | Ajakan check-in / pasang ekstensi |
| Belajar baseline | `summary.baseline_ready=false`, `insight.code=belajar_baseline`, `stress_score`/`focus_score`/`deviation_sigma` null | Jangan tampilkan skor; tampilkan sisa hari, data nyata (tidur/mood), dan ajakan isi data |
| Siap | `baseline_ready=true`, insight kondisi | Tampilkan skor, tren, insight, explainer |
| Data baru | `computed_at` maju setelah GET | Tampilkan ringkasan terbaru |
| Consent berubah | Ringkasan dihitung ulang | Faktor yang dicabut hilang |

### 8.3 Kapan dashboard menghitung ulang

`GET /insights/today` membaca `daily_summary` tersimpan dan hanya menjalankan
recompute bila:

1. ringkasan belum ada;
2. ada feature window/check-in baru setelah `computed_at`;
3. consent berubah setelah `computed_at`.

Frontend **tidak perlu** memanggil `POST /insights/recompute` setiap kali membuka
dashboard. Endpoint recompute disediakan untuk:

- backfill tanggal tertentu;
- memaksa perhitungan ulang setelah perubahan data manual;
- skenario demo yang ingin menunjukkan mesin F6 secara eksplisit.

```http
POST /api/v1/insights/recompute
Content-Type: application/json

{ "date": "2026-12-13" }
```

- Body boleh kosong; default hari ini.
- Hanya `date` yang diterima; `user_id`/field asing ditolak.
- `days_processed` menunjukkan berapa hari yang dihitung.
- Recompute idempoten: tidak membuat duplikat ringkasan/kondisi.

### 8.4 Kartu “Kenapa saya bilang ini?”

Setiap faktor pada `explainer.factors` memuat:

- `code` dan `label`;
- `value` hari ini;
- `baseline` personal;
- `deviation_sigma`.

UI harus menampilkan angka dan pembandingnya, bukan hanya kalimat insight.
Ini yang membuat dashboard dapat dipertanggungjawabkan.

---

## 9. Alur Focus DNA

### 9.1 Kapan dibuka

Focus DNA cocok dibuka setelah user punya beberapa hari data Focus Room.
Endpoint memerlukan `typing_dynamics`; sinyal tab/idle/scroll dibaca di service.

```http
GET /api/v1/focus-dna
```

### 9.2 State

| Status | Syarat | Tampilan |
|---|---|---|
| `belum_ada_data` | Tidak ada window | Ajakan mulai Focus Room |
| `belum_cukup_data` | < 3 hari aktif dalam 30 hari | Progress + `days_needed` |
| `siap` | ≥ 3 hari aktif | Klaster, jam emas/stabil/lesu, durasi, jadwal |

### 9.3 Isi response yang dipakai UI

- `golden_hours`, `stable_hours`, `sluggish_hours`;
- `clusters`: label, jam, skor fokus rata-rata, durasi, jumlah window;
- `optimal_focus_minutes` + `duration_source` (`sesi_fokus` atau `estimasi_skor`);
- `schedule.blocks`: blok tugas berat/ringan beserta alasan;
- `silhouette` + `quality` untuk menunjukkan seberapa jelas pola;
- `explainer.features_used` untuk transparansi fitur;
- `disclaimer`.

### 9.4 Alur baca dan penyegaran

```mermaid
flowchart TD
    A[GET /focus-dna] --> B{Snapshot ada & segar?}
    B -->|Ya| C[Kembalikan snapshot]
    B -->|Tidak| D[Hitung K-Means dari window 30 hari]
    D --> E[Pilih k 2-4 via silhouette]
    E --> F[Label klaster: jam_emas/stabil/lesu]
    F --> G[Simpan snapshot is_current]
    G --> H[Kembalikan hasil + jadwal]
    C --> H
    H --> I{Data/consent berubah?}
    I -->|Ya| D
    I -->|Tidak| C
```

Catatan:

- Snapshot disimpan di `focus_clusters`; GET berulang tidak selalu menjalankan K-Means.
- Data/consent baru atau snapshot sintetis demo memicu perhitungan ulang.
- Fitur yang consent-nya dicabut di-mask sebelum standardisasi/K-Means.
- Jadwal dihasilkan saat dibaca dan belum dipersist. Bila jam emas hari ini sudah lewat, jadwal disusun untuk besok.
- Label “jam emas/lesu” adalah **urutan relatif jam milik user**, bukan norma populasi.

---

## 9A. Alur waktu aktif web (Activity Tracking)

Fitur ini menjawab tiga pertanyaan yang berbeda dan **tidak boleh dicampur**:

| Pertanyaan | Metrik | Endpoint |
|---|---|---|
| Berapa lama saya aktif hari ini? | durasi (`active_seconds`) | `GET /activity/today` |
| Jam berapa saya paling produktif? | jam dalam sehari (`productive_window`) | `GET /activity/rhythm` |
| Jam berapa saya paling sering terganggu? | rasio pindah tab (`distraction_window`) | `GET /activity/rhythm` |

### 9A.1 Siklus hidup sesi

```mermaid
sequenceDiagram
    participant FE as Frontend
    participant BE as Backend
    FE->>BE: POST /activity/sessions/start
    BE-->>FE: session_id, resumed=false
    loop tiap 30–60 detik selama tab terlihat
        FE->>BE: POST /activity/sessions/heartbeat (tab_switch_delta)
        BE-->>FE: active_seconds hari ini
    end
    FE->>BE: POST /activity/sessions/stop (saat tab ditutup)
    BE-->>FE: running=false
```

Aturan yang perlu dipahami frontend:

- **Server yang memegang waktu.** Frontend tidak mengirim `started_at`/`ended_at`; hanya `session_id` dan `tab_switch_delta`.
- **Hari yang sama → lanjut.** `start` lagi pada hari lokal yang sama dalam 10 menit terakhir mengembalikan sesi yang sama (`resumed: true`). Refresh halaman tidak memecah sesi.
- **Hari berbeda → sesi baru.** Data kemarin tidak pernah digabung ke hari ini.
- **Jeda tidak dihitung.** Jarak antar-heartbeat di-cap 3 menit. Bila jeda lebih panjang (tab ditutup, laptop sleep), backend menutup sesi lama dan mengembalikan `rotated: true` dengan `session_id` baru — pakai ID baru itu untuk heartbeat berikutnya.
- **Lintas tengah malam → dipecah.** Sesi 23:40–00:20 menjadi 20 menit di tanggal kemarin jam 23 dan 20 menit di hari ini jam 0, sehingga agregasi per jam tetap benar.

### 9A.2 State kartu “Waktu Aktif Hari Ini”

| Kondisi | Tampilan |
|---|---|
| `active_seconds = 0` | “Belum ada aktivitas hari ini”, timer 00:00 |
| `0 < progress_percent < 100` | Timer + progress bar terhadap `target_minutes` (default 120) |
| `target_reached = true` | Timer + badge target tercapai |
| `running_session_id` terisi | Timer berjalan (hitung dari `running_since`) |

Angka pendukung: `open_seconds` (waktu buka web), `focus_seconds` (irisan dengan sesi Focus Room), `focus_ratio`, `distraction_rate`, dan `longest_undistracted_session`.

### 9A.3 State peta ritme

| Status | Syarat | Tampilan |
|---|---|---|
| `belum_ada_data` | Tidak ada aktivitas pada rentang | Empty state, ajakan membuka web |
| `mengumpulkan_data` | 1–6 hari data | “Lagi ngumpulin data (hari ke-N dari 7)”; window tetap dikirim tetapi `provisional: true` |
| `siap` | ≥ 7 hari data | Heatmap + jam produktif + jam rawan sebagai fakta |

`confidence` mengikuti jumlah hari: `rendah` (< 3), `sedang` (3–13), `tinggi` (≥ 14). Selama `provisional: true`, frontend sebaiknya menampilkan badge dan tidak menyajikan window sebagai kesimpulan final.

### 9A.4 Cara membaca `hours`

`hours` selalu berisi 24 entri. Tiap entri:

- `score` 0–100 dan `zone`: `produktif` (75–100), `stabil` (45–74), `lesu` (1–44), `istirahat` (0/tanpa data);
- `active_minutes`, `avg_tab_switch`, `completed_events`, `focus_minutes`, `active_days` untuk tooltip;
- `has_data: false` berarti jam itu memang tidak ada aktivitas — bedakan dari skor rendah karena banyak distraksi.

### 9A.5 Batasan yang harus disampaikan ke user

- Waktu aktif hanya dihitung saat heartbeat terkirim (tab terlihat). Tab yang ditinggal dalam keadaan terbuka tidak menambah waktu aktif setelah batas timeout.
- Sensitivitas keyboard/mouse tidak dibaca; tidak ada keystroke, URL, nama situs, kamera, atau mikrofon yang disimpan.
- Skor adalah **pola relatif milik user**, bukan diagnosis atau perbandingan dengan orang lain.

---

## 10. Alur AI Coach

### 10.1 Insight harian

```http
GET /api/v1/coach/insight
```

Alur:

1. Cek consent `typing_dynamics` + `coach_llm`.
2. Bangun ringkasan angka dari `daily_summary`, kondisi, forecast, dan Focus DNA.
3. Cari cache harian di `coach_messages`.
4. Bila cache valid, kembalikan tanpa memanggil LLM.
5. Bila belum ada, panggil Gemini (timeout 8 detik) atau fallback template.
6. Validasi output: JSON, maksimal 3 saran, ±120 kata, tanpa istilah diagnosis/obat.
7. Simpan hasil + `input_summary`, kembalikan ke frontend.

Response memuat `input_summary` agar insight dapat dijelaskan. Untuk **insight**,
data yang dikirim ke LLM hanya ringkasan angka: skor, deviasi, faktor, kondisi,
tidur, forecast risk, jam rawan, status baseline. Untuk **chat**, LLM menerima
ringkasan angka yang sama ditambah pesan chat yang diketik user (maksimal 1000
karakter) dan riwayat pendek. Tidak ada nama, email, catatan check-in, URL, atau
data mentah per window.

### 10.2 Chat refleksi

```http
POST /api/v1/coach/chat
Content-Type: application/json

{ "message": "Aku merasa fokusku menurun akhir-akhir ini." }
```

- `thread_id` opsional; tanpa itu server membuat thread baru.
- Pesan maksimal 1000 karakter; riwayat yang dikirim ke LLM maksimal 4 pesan terakhir.
- Thread hanya bisa dilanjutkan pemiliknya (`404` untuk user lain).
- Rate limit **per user** default 12 pesan/menit.
- Setiap pesan diberi **tiket jawaban** deterministik sebelum LLM. Response memuat field `ticket`:
  ```json
  {
    "kind": "data_query",
    "domains": ["activity"],
    "handled_by": "template",
    "reason": "data_unavailable"
  }
  ```
  `kind` ∈ `app_info`, `greeting`, `wellbeing`, `data_query`, `recommendation`, `off_topic`, `nonsense`; `domains` ⊆ `app`, `focus`, `checkin`, `activity`, `focus_dna`, `forecast`, `quest`, `safety`; `handled_by` ∈ `llm`/`template`; `reason` menjelaskan keputusan (`in_scope`, `fallback`, `app_info`, `greeting`, `off_topic`, `nonsense`, `recommendation_out_of_ticket`, `data_unavailable`, `llm_out_of_ticket`, `ungrounded`, `crisis`).
- Jalur template (tanpa LLM, `fallback_used=true`):
  - **Sapaan** (“halo”, “terima kasih”) → template singkat.
  - **Informasi aplikasi** (“apa tujuan aplikasi ini?”, “apakah data saya aman?”) → fakta tujuan, fitur, batas, dan privasi Mindscape.
  - **Di luar topik / asbun** (“kapan Indonesia merdeka?”, resep, terjemahan, matematika, teks acak) → penolakan sopan dan pengalihan ke refleksi wellbeing; tidak ada fakta umum yang dikarang.
  - **Rekomendasi di luar tiket** (mis. “rekomendasi jurusan kuliah dong”, rekomendasi film/saham) → template yang menyatakan rekomendasi itu di luar data Mindscape.
  - **Pertanyaan data yang datanya belum ada** → template `data_unavailable` yang jujur menyebut domain belum tersedia tanpa mengarang angka.
- **Ringkasan data disaring sesuai tiket.** Tiket `activity` hanya membawa metrik aktivitas (tanpa skor stres/mood); tiket `app_info` tidak membawa angka pribadi. Rekomendasi wellbeing umum (mis. “tips tidur lebih nyenyak”) boleh langsung ke LLM tanpa wajib data; rekomendasi yang merujuk data (“menurut data saya…”) wajib cek ketersediaan data.
- LLM diminta mengisi `ticket_status: "ok"|"out_of_ticket"`. Bila menandai `out_of_ticket`, teks LLM dibuang dan diganti penolakan deterministik. Untuk tiket berbasis data, angka balasan LLM dicek terhadap ringkasan (grounding): persen/desimal/angka besar yang tidak ada di ringkasan ditolak → fallback deterministik.
- Jawaban template penolakan/sapaan/rekomendasi luar tiket/data belum tersedia **tidak disimpan** ke riwayat chat; `app_info` tetap disimpan.
- Bila LLM gagal/timeout/output invalid/grounding gagal, response tetap `200` dengan `fallback_used=true`; tiket template tetap memakai jawaban deterministiknya, bukan template wellbeing.
- Model default Gemini: `gemini-3.8-flash` (diatur lewat `LLM_MODEL`). Bila `GEMINI_API_KEY` kosong, provider bukan Gemini, atau API gagal, Coach tetap menjawab dengan template deterministik.

### 10.3 Jalur krisis

```mermaid
sequenceDiagram
    participant U as User
    participant FE as Frontend
    participant API as API
    participant Safety as SafetyService
    participant LLM as Gemini

    U->>FE: Kirim pesan
    FE->>API: POST /coach/chat
    API->>Safety: Deteksi kata krisis (rule-based)
    alt Krisis terdeteksi
        Safety-->>API: Aktif + kanal bantuan
        API-->>FE: 200 + safety, tanpa LLM
        FE->>FE: Tampilkan layar bantuan
    else Normal
        API->>LLM: Ringkasan angka + pesan
        LLM-->>API: Balasan
        API-->>FE: 200 + reply + saran
    end
```

- Pesan krisis **tidak pernah** dikirim ke LLM.
- Teks krisis **tidak disimpan** sebagai riwayat chat.
- Response menyertakan `safety.event_id`; frontend dapat memanggil acknowledge.
- Bila `coach_llm` dicabut, endpoint coach menolak `403`; safety tetap bisa diakses lewat endpoint safety.

### 10.4 Fallback yang harus dipahami frontend

`fallback_used=true` bukan error. Artinya:

- LLM tidak dikonfigurasi;
- timeout/error API;
- output tidak lolos validasi atau grounding angka;
- jalur krisis;
- tiket template (`app_info`, `greeting`, `off_topic`, `nonsense`, rekomendasi luar tiket);
- data tiket belum tersedia (`data_unavailable`);
- atau LLM menandai `out_of_ticket`.

UI tetap menampilkan insight/balasan dan saran. Jangan menampilkan pesan
“AI gagal” yang membuat fitur terlihat rusak.

---

## 11. Alur safety net

### 11.1 Tiga pemicu

| Pemicu | Cara terdeteksi | Sumber |
|---|---|---|
| `mood_streak` | Mood ≤ 2 selama ≥ 3 hari beruntun yang berakhir hari ini/kemarin **dan** stres ≥ p90 personal (minimal 7 hari stres) | `GET /safety/status`, response check-in |
| `keyword` | Kata kunci krisis pada catatan check-in atau chat | `POST /checkins`, `POST /coach/chat` |
| `manual_button` | User menekan “Saya butuh bantuan” | `POST /safety/help` |

Semua pemicu **rule-based**, bukan LLM. Safety selalu tersedia tanpa consent.

### 11.2 Saat aplikasi dibuka / dashboard

```http
GET /api/v1/safety/status
```

Bila aktif:

- `active=true`;
- `paused_quests=true`;
- `trigger`, `severity`, `event_id`;
- `help` berisi judul, pesan, kanal bantuan (Kemenkes 119 ext. 8, darurat 112, orang tepercaya), `bypass_llm=true`, disclaimer;
- evidence angka untuk mood streak (tanpa teks catatan).

UI harus menampilkan layar bantuan **sebelum** menampilkan quest atau ajakan
produktivitas.

### 11.3 Tombol manual

```http
POST /api/v1/safety/help
Content-Type: application/json

{ "trigger": "manual_button" }
```

- Body opsional; default `manual_button`.
- `mood_streak` hanya boleh diminta bila server menemukan data pendukung; bila tidak, `409 SAFETY_NOT_ACTIVE`.
- Response `active=true`, `paused_quests=true`, `event_id`.

### 11.4 Acknowledge

```http
POST /api/v1/safety/events/:id/acknowledge
```

- Hanya pemilik event (`404` untuk user lain).
- Menghentikan `pause_quests`.
- Response `active=false`, `paused_quests=false`, `acknowledged_at`.
- Event yang sudah diakui tidak diakui ulang.

### 11.5 State safety dan dampaknya

```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Active: mood_streak / keyword / manual
    Active --> Active: GET status berulang (dedupe harian)
    Active --> Idle: acknowledge
    Active --> Active: quest diminta -> paused_by_safety
    Idle --> Active: check-in/chat memicu keyword
```

| State | Quest | UI |
|---|---|---|
| Idle | Tersedia | Tombol bantuan tetap terlihat |
| Active | Dijeda (`paused_by_safety=true`, respons `409 SAFETY_ACTIVE`) | Layar bantuan dominan |
| Setelah acknowledge | Tersedia kembali | Kembali ke alur normal |

Batasan yang harus disampaikan:

- Deteksi kata kunci tidak menangkap semua kasus.
- Safety net bukan alat diagnosis dan bukan pengganti layanan darurat.
- Bila ada bahaya langsung, arahkan ke 112/119.

---

## 12. Alur forecast burnout 7 hari

### 12.1 Membuka forecast

```http
GET /api/v1/forecast
```

Alur:

1. Cek consent `typing_dynamics`; baca status `checkin_data`.
2. Ambil `daily_summary` 35 hari terakhir.
3. Petakan setiap hari menjadi beban burnout 0–1 (butuh `stress_score` non-null):
   - stres 0.72;
   - defisit tidur 0.18 (hanya bila `checkin_data`);
   - defisit fokus 0.10.
4. Pilih metode:
   - < 7 hari skor → `belum_cukup_data` + `feedback` early (data tersedia, tanpa proyeksi);
   - 7–13 hari → regresi linear;
   - ≥ 14 hari → Holt-Winters aditif musim 7 hari.
5. Hasilkan 7 titik mulai **besok** relatif `generated_on`.
6. Hitung rentang dari residual (`1.28 · σ · √h`, maksimal 0.35).
7. Hitung `drivers` (stres/tidur/mood/fokus 7 hari terakhir vs 7 hari sebelumnya) dan backtest MAE 7 hari.
8. Ganti baris forecast untuk tanggal generate dalam satu transaksi.

Saat data belum cukup, `drivers` dan `feedback.highlights` tetap diisi dari metrik yang tersedia (mis. rata-rata tidur/mood, dengan masking `checkin_data`) dan `feedback.message` menjelaskan tahap baseline. Tidak ada titik proyeksi sementara.

### 12.2 State dan tampilan

| Status | Arti | UI |
|---|---|---|
| `belum_ada_data` | Belum ada ringkasan | Ajakan check-in/Focus Room + `feedback.message` |
| `belum_cukup_data` | < 7 hari skor | Progress + `days_needed` + `feedback` (judul, pesan, `available_days`, `highlights`); jangan gambar grafik kosong |
| `siap` | 7 titik tersedia | Grafik + rentang + faktor + disclaimer |

Elemen yang ditampilkan:

- `summary.average_risk`, `peak_risk`, `peak_date`, `direction`, `risk_level`;
- `forecast[].target_date`, `burnout_risk`, `risk_lower`, `risk_upper`;
- `feedback` saat belum siap: `code`, `title`, `message`, `available_days`, `highlights`;
- `drivers` dengan arah `naik`/`turun`/`stabil` (tersedia juga saat early feedback);
- `backtest_mae` (opsional, untuk transparansi);
- `disclaimer`.

### 12.3 Alur penyegaran

```mermaid
flowchart TD
    A[GET /forecast] --> B{Data >= 7 hari?}
    B -->|Tidak| C[Status belum_cukup_data / belum_ada_data]
    B -->|Ya| D[Pilih Holt-Winters atau linear]
    D --> E[Proyeksi 7 hari + rentang]
    E --> F[Drivers + backtest]
    F --> G[ReplaceDay transaksi]
    G --> H[Response siap]
    C --> I[Hapus forecast lama hari ini]
```

Catatan:

- GET bersifat idempoten: tetap 7 baris untuk `generated_on` hari ini.
- Bila data terakhir lebih lama dari hari ini, horizon internal diperpanjang (maksimal 14 hari) lalu dipotong 7 titik terakhir.
- Bila `checkin_data` dicabut, komponen tidur tidak dipakai dan bobot komponen lain dinormalisasi ulang.
- Forecast adalah proyeksi statistik, bukan diagnosis dan bukan prediksi pasti.

---

## 13. Alur Recharge Quest

### 13.1 Membuka quest hari ini

```http
GET /api/v1/quests/today
```

Alur:

1. Cek consent `typing_dynamics`.
2. Evaluasi safety. Bila `pause_quests=true`:
   - response `paused_by_safety=true`;
   - `quests=[]`;
   - tidak ada quest baru.
3. Bila sudah ada `quest_log` untuk hari ini, kembalikan daftar yang sama (idempoten).
4. Bila belum ada:
   - ambil kondisi hari ini dari `AnalysisService.Today`;
   - filter katalog `quests`/`quest_conditions` yang cocok;
   - baca `bandit_arms` per bucket waktu;
   - ranking dengan Thompson Sampling `Beta(alpha,beta)` dan seed deterministik;
   - pilih satu quest per kondisi, lalu isi sisa slot sampai maksimal 3;
   - simpan log + arm prior dalam satu transaksi dengan advisory lock.
5. `explanation` per kartu memuat kondisi, alpha/beta, sampel, bucket, dan angka ringkasan.
6. `coach_text` memakai `fallback_text` katalog.

Response:

```json
{
  "data": {
    "date": "2026-12-13",
    "time_bucket": "siang",
    "paused_by_safety": false,
    "conditions": ["stres_tinggi", "kurang_tidur"],
    "quests": [
      {
        "log_id": "3f0c1a52-8d2e-4a6b-9c1d-2e7f8a9b0c1d",
        "quest_id": 1,
        "code": "napas_1mnt",
        "title": "Napas pelan 1 menit",
        "description": "Tarik napas 4 detik, tahan 4 detik, buang 6 detik.",
        "category": "napas",
        "duration_min": 1,
        "status": "shown",
        "coach_text": "Coba satu menit napas pelan sebelum lanjut.",
        "explanation": {
          "method": "thompson_sampling",
          "condition": "stres_tinggi",
          "conditions": ["stres_tinggi", "kurang_tidur"],
          "alpha": 1,
          "beta": 1,
          "sampled_probability": 0.7341,
          "time_bucket": "siang",
          "stress_score": 72.5,
          "focus_score": 54.1,
          "sleep_hours": 5.8,
          "note": "Dipilih dengan Thompson Sampling dari katalog yang cocok dengan kondisi hari ini."
        }
      }
    ],
    "limit": 3,
    "disclaimer": "Quest adalah saran kegiatan ringan, bukan terapi atau pengganti bantuan profesional. Kamu selalu boleh melewatinya tanpa penalti."
  },
  "error": null
}
```

Catatan untuk frontend:

- `conditions` hanya diisi saat pemilihan baru. Saat daftar lama dikembalikan, gunakan `explanation.condition`/`condition_code` per kartu.
- Jangan membuat streak, papan peringkat, atau pesan kegagalan.
- Maksimal 3 quest per hari.

### 13.2 Merespons quest

Dua bentuk yang setara:

```http
POST /api/v1/quests/3f0c1a52-8d2e-4a6b-9c1d-2e7f8a9b0c1d/respond
Content-Type: application/json

{ "action": "selesai" }
```

```http
POST /api/v1/feedback
Content-Type: application/json

{ "quest_log_id": "3f0c1a52-8d2e-4a6b-9c1d-2e7f8a9b0c1d", "action": "selesai" }
```

Aksi yang diterima:

| Aksi | Alias Indonesia | Status | Reward |
|---|---|---|---|
| `started` | `mulai` | `started` | 0.40 |
| `later` | `nanti` | `later` | 0.15 |
| `skipped` | `lewati` | `skipped` | 0.00 |
| `done` | `selesai` | `done` | 1.00 |

Aturan:

- `:id` adalah UUID `quest_log`; bukan `quests.id`.
- Log harus milik user (`404` bila bukan).
- Safety aktif → `409 SAFETY_ACTIVE`.
- `done` bersifat terminal. Request pertama `selesai` mengembalikan `status=done`; request `selesai` berikutnya → `409 QUEST_COMPLETED` (bukan reset ke offered/shown), dan `GET /quests/today` tetap mengembalikan `status=done`.
- Setelah `done`, aksi lain (`mulai`/`nanti`/`lewati`) juga → `409 QUEST_COMPLETED`.
- Status **non-terminal** yang sama berulang → idempoten, `pulls` tidak bertambah.
- Status dan bandit diperbarui dalam satu transaksi.

### 13.3 State quest

```mermaid
stateDiagram-v2
    [*] --> Terbuka: GET /quests/today
    Terbuka --> Terbuka: mulai/nanti/lewati (status berubah)
    Terbuka --> Selesai: selesai/done
    Selesai --> Selesai: selesai/done ulang → 409 QUEST_COMPLETED
    Selesai --> [*]
```

Saat safety aktif, seluruh transisi ditolak `409 SAFETY_ACTIVE` sampai event
di-acknowledge.

### 13.4 Quest pada akun demo

Seeder demo membuat quest log untuk 7 hari terakhir, termasuk 3 bucket hari ini.
Karena itu:

- `GET /quests/today` demo mengembalikan log yang sudah ada;
- frontend tetap bisa memperagakan `started`/`done` pada `log_id` tersebut;
- bandit demo bergerak setelah respons pertama.

---

## 14. Alur laporan mingguan

### 14.1 Membuka laporan

```http
GET /api/v1/reflection/weekly
```

Periode:

- **7 hari terakhir** termasuk hari ini (tanggal lokal user);
- pembanding **7 hari sebelumnya**.

Isi response:

- `stress`, `focus`, `sleep` (average, previous, delta);
- `mood_average`, `checkin_days`, `sleep_nights_below_6` bila consent `checkin_data`;
- `quests`: issued/shown/started/done/later/skipped/completion_pct;
- `conditions`: kode, label, jumlah;
- `best_day` (fokus tertinggi), `hardest_day` (stres tertinggi);
- `summary` deterministik;
- `reflections`: **tepat dua** pertanyaan;
- `status`, `data_days`, `baseline_ready`, `disclaimer`.

### 14.2 State

| Status | Syarat | UI |
|---|---|---|
| `belum_ada_data` | 0 hari data | Ajakan mengisi data |
| `belum_cukup_data` | < 4 hari data | Progress; tetap tampilkan yang ada |
| `siap` | ≥ 4 hari data | Laporan penuh + tombol cetak |

### 14.3 Print/PDF

Backend mengembalikan JSON; **tidak ada endpoint PDF**. Frontend menyediakan
tampilan laporan + print stylesheet, lalu user memakai `Ctrl/Cmd+P` atau
“Simpan sebagai PDF” dari browser.

### 14.4 Consent `checkin_data` dicabut

Bila consent dicabut:

- `sleep` tidak dikirim;
- `mood_average` tidak dikirim;
- `checkin_days` dan `sleep_nights_below_6` tidak dikirim;
- metrik stres/fokus dan statistik quest tetap tersedia.

### 14.5 Pertanyaan refleksi

Pertanyaan dibangun dari pola minggu itu, misalnya:

- kenaikan stres dibanding minggu lalu;
- tidur rata-rata < 6.5 jam;
- hari dengan fokus tertinggi;
- jumlah quest yang selesai.

Bila pola tidak tersedia, dipakai pertanyaan default. Jumlahnya selalu dua.
Tidak ada LLM pada jalur ini.

---

## 15. Alur pusat privasi

### 15.1 Membuka pusat privasi

Pusat privasi adalah halaman frontend yang memanggil:

- `GET /me` untuk identitas;
- `GET /consents` untuk status consent;
- `DELETE /me/data` untuk penghapusan permanen.

Halaman harus menjelaskan:

**Data yang dikumpulkan**

- akun: email (non-demo), display name, timezone, password hash, timestamp;
- consent;
- check-in: mood, energy, stres subjektif, tidur, catatan, tag;
- agregat Focus Room: WPM, error rate, jeda, tab leave, idle ratio, scroll velocity, task type, jam;
- turunan ML: baseline, ringkasan harian, kondisi, klaster Focus DNA, forecast, quest log, chat coach, safety event.

**Data yang tidak dikumpulkan**

- isi ketikan/keystroke;
- URL, nama situs, isi halaman;
- kamera, mikrofon, screenshot, clipboard;
- isi file;
- data mentah per window di response.

**Data yang dikirim ke LLM**

- untuk AI Coach **insight**: hanya ringkasan angka, dan hanya bila `coach_llm` aktif;
- untuk AI Coach **chat**: ringkasan angka + pesan yang diketik user (maksimal 1000 karakter) + riwayat pendek;
- tidak ada nama, email, catatan check-in, URL, atau data mentah per window;
- pesan krisis tidak pernah dikirim ke LLM.

### 15.2 Mencabut consent

User dapat mematikan sinyal satu per satu. Efeknya langsung terlihat pada
fitur berikutnya:

- check-in berhenti bila `checkin_data` dicabut;
- dashboard/Focus DNA/forecast/quest/weekly berhenti bila `typing_dynamics` dicabut;
- coach berhenti bila `coach_llm` dicabut;
- safety tetap tersedia.

### 15.3 Menghapus seluruh data

```http
DELETE /api/v1/me/data
Content-Type: application/json

{ "confirm": "HAPUS" }
```

Alur:

```mermaid
sequenceDiagram
    participant U as User
    participant FE as Frontend
    participant API as API
    participant DB as PostgreSQL

    U->>FE: Buka pusat privasi
    FE->>FE: Tampilkan penjelasan data
    U->>FE: Ketik HAPUS + konfirmasi
    FE->>API: DELETE /me/data {"confirm":"HAPUS"}
    API->>DB: BEGIN
    API->>DB: DELETE FROM users WHERE id = ?
    DB-->>API: Cascade seluruh tabel turunan
    API->>DB: COMMIT
    API-->>FE: 200 + deleted/deleted_at
    API-->>FE: Set-Cookie kedaluwarsa ms_at/ms_rt
    FE->>FE: Hapus state lokal + arahkan ke landing
```

Aturan:

- `confirm` wajib; `HAPUS`/`hapus`/` Hapus ` diterima, frasa lain ditolak.
- Body kosong, nilai salah, atau field asing (`user_id`) → `400`, tidak ada yang terhapus.
- Penghapusan berjalan dalam **satu transaksi**; gagal di tengah = tidak ada yang terhapus.
- Cascade menghapus sesi, consent, check-in, window, ringkasan ML, Focus DNA, forecast, quest, coach, safety, dan data turunan lain.
- Setelah sukses, access/refresh token lama tidak valid.
- Katalog global (`activity_tags`, `quests`, `condition_labels`) tidak dihapus.
- Data user lain tidak tersentuh.

### 15.4 Setelah penghapusan

Frontend harus:

1. menganggap user logout;
2. membersihkan cache/state;
3. mengarahkan ke landing;
4. tidak mencoba refresh token lama.

---

## 16. Alur harian yang disarankan (cross-feature)

```mermaid
sequenceDiagram
    participant U as User
    participant FE as Frontend
    participant API as API

    U->>FE: Buka aplikasi
    FE->>API: GET /me
    FE->>API: GET /safety/status
    FE->>API: GET /insights/today
    API-->>FE: Ringkasan + insight + explainer
    U->>FE: Isi check-in
    FE->>API: POST /checkins
    API-->>FE: 201/200 (+ safety bila ada)
    U->>FE: Mulai Focus Room
    FE->>API: POST /windows (berkala)
    U->>FE: Lihat Focus DNA
    FE->>API: GET /focus-dna
    U->>FE: Lihat forecast
    FE->>API: GET /forecast
    U->>FE: Lihat quest
    FE->>API: GET /quests/today
    U->>FE: Selesaikan quest
    FE->>API: POST /quests/:id/respond
    U->>FE: Buka Coach
    FE->>API: GET /coach/insight
    U->>FE: Buka laporan mingguan
    FE->>API: GET /reflection/weekly
```

Urutan ini tidak wajib, tetapi memastikan dashboard dan forecast memakai data
terbaru. Ingat:

- dashboard menyegarkan sendiri bila ada data/consent baru;
- forecast menyegarkan sendiri setiap GET;
- quest memilih sekali per hari;
- weekly dihitung saat dibaca.

---

## 17. Skenario demo untuk juri (± 5–7 menit)

| # | Aksi | Endpoint | Hasil yang diharapkan |
|---|---|---|---|
| 1 | Mulai demo | `POST /demo/start` | `201`, cookie, statistik 30 hari, `synthetic=true` |
| 2 | Cek sesi | `GET /me` | `200`, `is_demo=true` |
| 3 | Cek safety | `GET /safety/status` | `200`, bantuan tersedia, `active=false` |
| 4 | Dashboard | `GET /insights/today` | Skor stres/fokus, tren 14 hari, insight, explainer |
| 5 | Focus DNA | `GET /focus-dna` | `siap`, jam emas/lesu, durasi, jadwal |
| 6 | Coach insight | `GET /coach/insight` | Insight + saran + `input_summary`, fallback bila tanpa key |
| 7 | Forecast | `GET /forecast` | `siap`, 7 titik + rentang, drivers, backtest |
| 8 | Quest hari ini | `GET /quests/today` | Maksimal 3 quest demo + penjelasan |
| 9 | Selesaikan quest | `POST /quests/:id/respond` `{"action":"selesai"}` | `status=done`, reward 1, bandit berubah |
| 10 | Waktu aktif hari ini | `GET /activity/today` | Detik aktif, target & progres, waktu buka vs waktu fokus, rekor sesi tanpa gangguan |
| 11 | Peta ritme | `GET /activity/rhythm?days=7` | `siap`, 24 jam, jam produktif di pagi, jam rawan di sore |
| 12 | Laporan mingguan | `GET /reflection/weekly` | Metrik + delta + tepat dua refleksi |
| 13 | Tunjukkan safety | `POST /safety/help` lalu `GET /quests/today` | Layar bantuan aktif, quest `paused_by_safety=true` |
| 14 | Tutup safety | `POST /safety/events/:id/acknowledge` | `active=false`, quest kembali |

Catatan demo:

- Jangan menghapus data demo di tengah presentasi. Simpan `DELETE /me/data` untuk sesi terpisah.
- Quest demo sudah diseed; tidak perlu menunggu pemilihan baru.
- Bila `GEMINI_API_KEY` kosong, coach tetap tampil dengan `fallback_used=true`; ini jalur produksi yang diuji, bukan mock.
- Semua angka demo adalah sintetis dan tidak boleh diklaim sebagai validasi klinis.
- Data activity demo sudah 30 hari, jadi `GET /activity/rhythm` langsung
  `siap` (bukan `mengumpulkan_data`). Untuk mendemokan timer hidup, panggil
  `POST /activity/sessions/start` lalu `GET /activity/today` lagi; `stop`
  menutup sesi bila diperlukan.

---

## 18. Matriks consent dan data

### 18.1 Consent × fitur

| Fitur | `typing_dynamics` | `tab_activity` | `idle_activity` | `scroll_activity` | `checkin_data` | `coach_llm` |
|---|---|---|---|---|---|---|
| `POST /windows` | Wajib | Wajib | Wajib | Kondisional | — | — |
| `POST /insights/recompute` | Wajib | Opsional | Opsional | Opsional | Opsional | — |
| `GET /insights/today` | Wajib | Opsional | Opsional | Opsional | Opsional | — |
| `GET /focus-dna` | Wajib | Opsional | Opsional | Opsional | — | — |
| `GET /forecast` | Wajib | — | — | — | Opsional (tidur) | — |
| `GET /quests/today` | Wajib | — | — | — | — | — |
| `POST /quests/:id/respond` | Wajib | — | — | — | — | — |
| `POST /feedback` | Wajib | — | — | — | — | — |
| `GET /reflection/weekly` | Wajib | — | — | — | Opsional (tidur/mood/check-in) | — |
| `GET /coach/insight` | Wajib | — | — | — | — | Wajib |
| `POST /coach/chat` | Wajib | — | — | — | — | Wajib |
| `POST/GET /checkins` | — | — | — | — | Wajib | — |
| `POST /activity/sessions/*`, `GET /activity/today`, `GET /activity/rhythm` | — | Wajib | — | — | — | — |
| Safety | — | — | — | — | — | — |

Keterangan “Opsional”: fitur tetap berjalan, tetapi sinyal yang dicabut tidak
dipakai dalam perhitungan. “Wajib” berarti request ditolak `403 CONSENT_REQUIRED`
dengan `details.signal`.

### 18.2 Data yang disimpan

| Kategori | Contoh | sensitif? |
|---|---|---|
| Akun | email, display name, timezone, password hash | ya |
| Consent | sinyal, granted, policy version, timestamp | ya |
| Check-in | mood, energy, stres subjektif, tidur, catatan, tag | ya (catatan paling sensitif) |
| Window agregat | WPM, error rate, jeda, tab leave, idle, scroll | turunan |
| ML | baseline, ringkasan, kondisi, klaster, forecast | turunan |
| Quest | log, status, reward, penjelasan | turunan |
| Coach | pesan chat, insight, input summary | ya |
| Safety | trigger type, nama aturan, severity, timestamp | ya (tanpa teks) |
| Activity | tanggal lokal, timestamp sesi, detik aktif, jumlah pindah tab | turunan (tanpa konten) |

### 18.3 Data yang tidak pernah disimpan/dikirim

- isi ketikan atau keystroke;
- URL, nama situs, judul halaman, isi halaman;
- kamera, mikrofon, screenshot, clipboard;
- isi file;
- `user_id` dari body request;
- API key LLM ke frontend;
- catatan/teks pengguna di `safety_events`;
- data mentah per window di response analisis.

---

## 19. Playbook error per alur

| Alur | Error | Tindakan |
|---|---|---|
| Login/register | `401`/`409 EMAIL_TAKEN` | Tampilkan pesan generik; arahkan login |
| Refresh | `401 UNAUTHORIZED` | Logout lokal, landing |
| Consent | `403 CONSENT_REQUIRED` | Buka consent center + sorot sinyal |
| Check-in | `400` | Tampilkan `details` per field |
| Check-in | `403` | Minta consent `checkin_data` |
| Window | `400` field asing | Perbaiki ekstensi; jangan retry |
| Window | `403` | Hentikan pengiriman; beri tahu user |
| Window | `401 TOKEN_EXPIRED` | Refresh, kirim ulang window yang sama |
| Dashboard | `403` | Minta `typing_dynamics` |
| Focus DNA | `200` status data kurang | Tampilkan progress, bukan error |
| Coach | `429` | Backoff, tampilkan pesan tenang |
| Coach | `fallback_used=true` | Tetap tampilkan hasil |
| Safety | `409 SAFETY_NOT_ACTIVE` | Jangan paksa mood trigger |
| Quest | `409 SAFETY_ACTIVE` | Tampilkan bantuan, jangan retry |
| Quest | `409 QUEST_COMPLETED` | Nonaktifkan aksi, tampilkan selesai |
| Forecast | `200` data kurang | Tampilkan progress |
| Weekly | `200` data kurang | Tampilkan apa adanya |
| Privacy | `400` konfirmasi | Jelaskan format `HAPUS` |
| Semua | `429` | Backoff + pesan |
| Semua | `500` | Pesan umum, retry sekali |
| Semua | `503` | Status gangguan, retry nanti |

---

## 20. Edge case dan invariant

1. **User baru tanpa data**: dashboard `summary=null`, forecast `belum_ada_data` dengan `feedback`, Focus DNA `belum_ada_data`, weekly `belum_ada_data`, quest memakai katalog netral tanpa kondisi `kondisi_baik`. Semua `200`, bukan error.
2. **Belajar baseline**: < 7 hari data; dashboard menampilkan `belajar_baseline`, skor `null`, tidak mengklaim anomali maupun `kondisi_baik`.
3. **Focus DNA**: butuh ≥ 3 hari aktif dalam 30 hari (dan ≥ 2 jam berbeda); snapshot dihitung ulang saat data/consent berubah.
4. **Forecast**: < 7 hari skor `belum_cukup_data` + `feedback`; 7–13 linear; ≥ 14 Holt-Winters. Target selalu 7 hari ke depan dari `generated_on`.
5. **Weekly**: < 4 hari `belum_cukup_data`; 0 hari `belum_ada_data`.
6. **Quest**: maksimal 3/hari; `done` terminal (`selesai` ulang → `409 QUEST_COMPLETED`, state tetap `done`); status non-terminal yang sama tidak menambah pull.
7. **Safety**: aktif sampai di-acknowledge; `mood_streak` didedupe per hari referensi.
8. **Timezone**: tanggal lokal user menentukan “hari ini”, `checkin_date`, `issued_date`, periode weekly, dan target forecast.
9. **Access token expired**: refresh sekali, retry; jangan loop refresh.
10. **Demo expired**: `401`; mulai demo baru. Scheduler menghapus data lama.
11. **Consent berubah**: dashboard/Focus DNA/forecast/weekly menghitung ulang pada request berikutnya.
12. **Data user lain**: selalu `404` untuk resource user-scoped (thread coach, safety event, quest log).
13. **Body asing**: parser ketat menolak `user_id`, `url`, `keystrokes`, dan field tak dikenal.
14. **Rate limit**: global 120/menit/IP; auth 10/menit/IP; demo 5/menit/IP; coach 12/menit/user (dapat dikonfigurasi).
15. **Penghapusan data**: atomik, permanen, cascade; token lama langsung tidak valid.
16. **Activity — tab ditutup tanpa stop**: sesi tetap tertutup pada `start` berikutnya (sisa waktu di-cap timeout), sehingga tidak pernah ada dua sesi terbuka.
17. **Activity — jam mundur / dua tab**: interval negatif diabaikan dan agregat tidak pernah berkurang; dua `start` bersamaan menghasilkan satu sesi (unique index + retry).
18. **Activity — lintas tengah malam**: sesi dipecah di 00:00 lokal dengan `end_reason=day_changed`, sehingga total tiap tanggal benar.
19. **Activity — data < 7 hari**: `status=mengumpulkan_data`, `provisional=true`; window dikirim tetapi bukan kesimpulan final.

---

## 21. Batasan yang harus disampaikan

- Semua scoring/forecast/quest adalah **alat refleksi**, bukan diagnosis atau terapi.
- Evaluasi ML memakai data sintetis; **bukan validasi klinis**.
- Deteksi kata kunci krisis tidak menangkap semua kasus; tombol bantuan manual selalu tersedia.
- Forecast memakai rentang kepercayaan statistik sederhana, bukan probabilitas klinis.
- Thompson Sampling belajar dari respons user, bukan label klinis.
- Laporan mingguan memakai template deterministik, bukan LLM.
- Jadwal Focus DNA adalah usulan yang dihitung saat dibaca, belum dipersist.
- Belum ada endpoint PDF; cetak memakai print stylesheet browser.
- Waktu aktif hanya dihitung saat heartbeat terkirim (tab terlihat); tab yang ditinggal tidak menambah waktu aktif setelah batas timeout.
- Jam produktif/rawan adalah pola relatif milik user (butuh ≥ 7 hari), bukan norma populasi atau diagnosis.
- Belum ada verifikasi email, reset password, atau ekspor data JSON pada iterasi ini.
- Rate limiter masih in-memory; deploy multi-instance perlu Redis.
- CSRF bergantung pada `SameSite` (default `Lax`) + validasi `Origin`/`Referer` (`OriginCheck`). Untuk cross-site wajib `SameSite=None; Secure` dan `CORS_ORIGINS` eksplisit; cookie pihak ketiga dapat diblokir Safari/ITP sehingga reverse proxy same-origin lebih andal.

---

## 22. Ringkasan endpoint

### Publik

| Method | Path |
|---|---|
| `GET` | `/healthz` |
| `POST` | `/api/v1/auth/register` |
| `POST` | `/api/v1/auth/login` |
| `POST` | `/api/v1/auth/refresh` |
| `POST` | `/api/v1/auth/logout` |
| `POST` | `/api/v1/demo/start` |

### Terautentikasi

| Method | Path | Consent |
|---|---|---|
| `GET` | `/api/v1/me` | — |
| `DELETE` | `/api/v1/me/data` | — |
| `GET` | `/api/v1/consents` | — |
| `PUT` | `/api/v1/consents` | — |
| `GET` | `/api/v1/activity-tags` | — |
| `GET` | `/api/v1/checkins` | `checkin_data` |
| `POST` | `/api/v1/checkins` | `checkin_data` |
| `POST` | `/api/v1/windows` | `typing_dynamics` + `tab_activity` + `idle_activity` (+ `scroll_activity` kondisional) |
| `POST` | `/api/v1/insights/recompute` | `typing_dynamics` |
| `GET` | `/api/v1/insights/today` | `typing_dynamics` |
| `GET` | `/api/v1/focus-dna` | `typing_dynamics` |
| `GET` | `/api/v1/forecast` | `typing_dynamics` |
| `GET` | `/api/v1/quests/today` | `typing_dynamics` |
| `POST` | `/api/v1/quests/:id/respond` | `typing_dynamics` |
| `POST` | `/api/v1/feedback` | `typing_dynamics` |
| `GET` | `/api/v1/reflection/weekly` | `typing_dynamics` |
| `POST` | `/api/v1/activity/sessions/start` | `tab_activity` |
| `POST` | `/api/v1/activity/sessions/heartbeat` | `tab_activity` |
| `POST` | `/api/v1/activity/sessions/stop` | `tab_activity` |
| `GET` | `/api/v1/activity/today` | `tab_activity` |
| `GET` | `/api/v1/activity/rhythm` | `tab_activity` |
| `GET` | `/api/v1/coach/insight` | `typing_dynamics` + `coach_llm` |
| `POST` | `/api/v1/coach/chat` | `typing_dynamics` + `coach_llm` |
| `GET` | `/api/v1/safety/status` | — |
| `POST` | `/api/v1/safety/help` | — |
| `POST` | `/api/v1/safety/events/:id/acknowledge` | — |
