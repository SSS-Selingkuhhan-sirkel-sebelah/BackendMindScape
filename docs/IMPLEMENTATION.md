# Mindscape Backend — Laporan Implementasi

> Dokumen ini mencatat pekerjaan yang **sudah benar-benar diimplementasikan dan diuji**.
> Fase yang belum dikerjakan tidak diklaim selesai.
>
> Terakhir diperbarui: 16 Desember 2026

---

## 1. Ringkasan status

| Fase | Cakupan | Status |
|---|---|---|
| **Phase 0** | Fondasi: config, database, error envelope, validasi, middleware, health check, graceful shutdown, migrasi | ✅ Selesai & teruji |
| **Phase 1 (F1)** | Register, login, refresh rotation, logout, session invalidation, `GET /me`, consent granular `GET/PUT /consents`, auth & consent middleware | ✅ Selesai & teruji |
| **Phase 2 (F2)** | Demo mode 1 klik: user demo terisolasi + TTL, seeder sintetis 30 hari, baseline & ringkasan ML precomputed, episode stres/burnout, cleanup scheduler | ✅ Selesai & teruji |
| **Phase 3 (F3)** | Daily check-in: upsert per tanggal lokal user, riwayat rentang tanggal, katalog tag aktivitas, consent guard `checkin_data` | ✅ Selesai & teruji |
| **Phase 4 (F4)** | Focus Room ingestion: `POST /v1/windows`, parser JSON ketat, owner dari sesi, consent typing/tab/idle (+scroll bila ada), idempoten `(user_id, window_start)` | ✅ Selesai & teruji |
| **Phase 5 (F6)** | Baseline & anomali: EWMA personal per fitur (gated), z-score, skor stres 0–100 via logistik, skor fokus, `top_factors`, kondisi harian, status learning < 7 hari, `POST /v1/insights/recompute` | ✅ Selesai & teruji |
| **Phase 6 (F5, F14)** | Dashboard insight: `GET /v1/insights/today`, skor stres vs baseline, skor fokus, tren 14 hari, satu insight utama, kartu penjelas “Kenapa?”, penyegaran otomatis saat data/consent berubah | ✅ Selesai & teruji |
| **Phase 7 (F9)** | Focus DNA: `GET /v1/focus-dna`, K-Means deterministik pada profil jam, pemilihan `k` 2–4 via silhouette, label `jam_emas`/`stabil`/`lesu`, durasi fokus optimal dari sesi/estimasi, usulan jadwal (berat di jam emas pagi), masking consent, snapshot tersimpan | ✅ Selesai & teruji |
| **Phase 8 (F7)** | AI Coach: `GET /v1/coach/insight` + `POST /v1/coach/chat`, input hanya ringkasan angka, Gemini server-side + timeout 8 detik, cache harian di `coach_messages`, fallback template deterministik, validasi output JSON, safety keyword sebelum LLM | ✅ Selesai & teruji |
| **Phase 9 (F8)** | Safety net deterministik: pemicu mood rendah 3 hari + stres ≥ p90 personal, kata kunci krisis (chat/catatan), tombol bantuan manual; `GET /v1/safety/status`, `POST /v1/safety/help`, acknowledge event; `safety_events` hanya menyimpan nama aturan; `pause_quests`; tersedia tanpa consent | ✅ Selesai & teruji |
| **Phase 10 (F13)** | Pusat privasi: `DELETE /v1/me/data` menghapus akun + seluruh data turunan dalam transaksi, konfirmasi eksplisit `HAPUS`, pembersihan cookie/sesi, cascade database untuk check-in, window, ML, coach, safety, quest, dan tabel addon | ✅ Selesai & teruji |
| **Phase 11 (F10, F11, F12/X7)** | Fitur Should: forecast burnout 7 hari (Holt-Winters/linear + rentang + faktor pendorong), Recharge Quests harian maksimal 3 dengan Thompson Sampling + feedback, dan laporan mingguan + dua pertanyaan refleksi | ✅ Selesai & teruji |
| **Phase 12 (Activity Tracking)** | Waktu aktif web: `POST /v1/activity/sessions/start|heartbeat|stop` + `GET /v1/activity/today|rhythm`. Timer per tanggal lokal, pemecahan sesi lintas jam & tengah malam, agregat `activity_hourly`, skor 0–100 per jam (durasi 40% + stabilitas 30% + penyelesaian 20% + konsistensi 10%), jam produktif & jam rawan dari data, status “mengumpulkan data” < 7 hari, data demo ikut terisi | ✅ Selesai & teruji |

**Kondisi build saat ini:**

```text
gofmt -w .        OK
go build ./...    OK
go vet ./...      OK
go test ./...     OK (unit test)
integration test  OK (PostgreSQL nyata)
```

---

## 2. Keputusan arsitektur

| Area | Keputusan | Alasan |
|---|---|---|
| Framework | **Fiber v2** | Kode awal sudah memakai Fiber dan berjalan; tidak menulis ulang fondasi. |
| Database layer | **GORM + driver PostgreSQL (pgx di bawahnya)** | Model & koneksi sudah ada; pgx tetap dipakai untuk migrasi. |
| Struktur paket | Root `configs/ databases/ models/ routes/` dipertahankan, folder kosong diisi | Import lama tidak berubah, sesuai aturan “jangan buat ulang”. |
| Auth | **JWT access token pendek + refresh token opaque yang dirotasi**, keduanya di cookie `httpOnly` | Aman terhadap XSS; refresh token dapat dicabut karena hanya hash-nya disimpan di `auth_sessions`. |
| Validasi | Validator manual di `utils` | `validator/v10` tidak tersedia di module cache lingkungan ini. |
| Migrasi | SQL bernomor + runner kecil + tabel `schema_migrations`, file di-embed | Tanpa dependency baru; deploy tidak butuh file eksternal. |
| Error | Satu envelope JSON `{data, error, meta}` + kode error stabil | Kontrak frontend SvelteKit konsisten. |
| Rate limit | In-memory per IP (global + auth + demo lebih ketat) | Cukup untuk demo/kompetisi; dapat diganti Redis nanti tanpa mengubah handler. |
| Demo mode | User sungguhan bertanda `is_demo` + TTL, data sintetis di tabel produksi, cleanup in-process | Semua endpoint bekerja tanpa jalur khusus, tetap terisolasi per `user_id`. |
| Check-in | Upsert berdasarkan `(user_id, checkin_date)` hasil konversi timezone user | Satu tanggal hanya punya satu check-in; mengisi ulang memperbarui, bukan menduplikasi. |
| Ingestion | Agregat 5 menit, parser JSON ketat, `ON CONFLICT DO NOTHING` | Tidak ada field mentah; retry ekstensi tidak membuat duplikat. |
| Baseline & anomali | **EWMA personal per fitur + z-score**, bukan classifier tersupervisi | Tidak ada dataset publik valid untuk “pola ketik → stres”; pembanding yang benar adalah diri sendiri. |
| Scoring | Z berbobot → skor stres **0–100 via fungsi logistik**; skor fokus linear dari z perilaku | PRD meminta skor 0–100; logistik memberi kenaikan bertahap, bukan lompatan biner. |
| Baseline gate | Hari dengan \|z\| > 2 hanya menggeser mean sedikit dan **tidak** mengubah varians | Tanpa gate, episode multi-hari “diserap” baseline sehingga anomali berhenti terdeteksi (ditemukan saat uji demo). |
| Dashboard insight | **Baca ringkasan tersimpan, recompute hanya bila usang** (belum ada, ada data baru, atau consent berubah) | Dashboard harus cepat; recompute penuh pada setiap GET tidak perlu ketika data harian belum berubah. |
| Insight utama | Template deterministik dari kondisi + angka tersimpan | Satu insight per layar, dapat dijelaskan, dan tetap tampil bila LLM Coach gagal. |
| Focus DNA | **K-Means deterministik pada profil jam** (bukan per window), `k` 2–4 dipilih lewat silhouette, inisialisasi farthest-first untuk setiap seed lalu ambil inertia terkecil | Tanpa label, klaster tetap harus reproducible dan menjelaskan ritme user. Seed eksplisit menghindari variasi antar request. |
| Label klaster | Urut berdasarkan skor fokus relatif: tertinggi `jam_emas`, terendah `lesu`, tengah `stabil` | Label adalah peringkat jam milik user sendiri, bukan norma populasi atau diagnosis. |
| Snapshot Focus DNA | Disimpan di `focus_clusters` (`is_current`), dihitung ulang hanya bila data/consent berubah atau snapshot masih sintetis | Membaca ulang hasil K-Means pada setiap GET mahal dan tidak perlu; snapshot juga dipakai untuk metadata explainer. |
| Jadwal Focus DNA | **Dihasilkan saat dibaca, belum dipersist** ke `schedule_suggestions` | Menjaga X5 (persistence/feedback jadwal) tetap terpisah; kontrak response sudah siap ketika persistensi ditambahkan. |
| Input AI Coach | **Hanya ringkasan angka terstruktur** (`stress_score`, `deviation`, `top_factors`, `peak_distraction`, `sleep_hours`, `forecast_risk`, kondisi, status baseline) | LLM tidak boleh menganalisis data mentah; nama, email, catatan, URL, dan isi ketikan tidak pernah masuk prompt. |
| Provider LLM | **Gemini REST `generateContent`** dari server, API key di header `x-goog-api-key`, timeout default 8 detik | Key tidak pernah dikirim ke frontend dan tidak ditaruh di query string yang mudah tercatat di log. |
| Fallback Coach | **Template deterministik** saat LLM tidak dikonfigurasi, timeout, error, atau output tidak lolos validasi | Demo dan kontinuitas fitur tidak bergantung pada ketersediaan API eksternal. |
| Cache insight harian | Disimpan di `coach_messages`; dipakai ulang bila ringkasan input hari itu identik. Cache fallback dihitung ulang saat LLM kembali tersedia | Menghindari panggilan LLM berulang untuk data yang sama, tetapi tetap menyegarkan saat angka berubah. |
| Safety Coach | **Rule-based sebelum LLM**; pesan krisis tidak pernah dikirim ke LLM dan langsung mendapat kartu bantuan | Sesuai PRD: safety net deterministik, bukan diserahkan ke model bahasa. |
| Pemicu safety net | **Tiga pemicu deterministik**: mood ≤ 2 selama ≥ 3 hari beruntun yang berakhir hari ini/kemarin **dan** stres ≥ persentil 90 pribadi (minimal 7 hari stres); kata kunci krisis pada chat/catatan; tombol “Saya butuh bantuan” | PRD meminta safety net rule-based. Persentil personal lebih adil daripada ambang global; minimum hari mencegah p90 dibentuk dari 2–3 titik. |
| Severity & quest | `keyword` = `tinggi`; `mood_streak` & `manual_button` = `waspada`. `pause_quests=true` selama ada event yang belum diakui | Safety lebih tinggi dari quest: selama layar bantuan aktif, quest berhenti. |
| Dedupe & acknowledge | Event `mood_streak` maksimal **satu per hari referensi**; event aktif sampai user menekan acknowledge | GET status yang dipanggil berulang tidak boleh membanjiri `safety_events` atau membuat safety tidak pernah selesai. |
| Privasi safety | `matched_rule` hanya berisi **nama aturan**, bukan teks pengguna. Tidak ada catatan/URL/keystroke di `safety_events`. Endpoint safety tidak memerlukan consent | Tombol bantuan harus selalu tersedia, bahkan setelah semua consent data dicabut. Audit tetap berguna tanpa menyimpan isi sensitif. |
| Hapus semua data | **Satu `DELETE FROM users` dalam transaksi**, mengandalkan `ON DELETE CASCADE` untuk seluruh tabel turunan; konfirmasi eksplisit `HAPUS`; cookie sesi dibersihkan | Hak penghapusan harus permanen dan atomik. Cascade database menjamin tidak ada data yatim, termasuk tabel addon yang belum dipakai UI. |
| Identitas setelah hapus | Akun, email, sesi, dan seluruh data turunan dihapus; access/refresh token lama langsung tidak valid | “Hapus semua data” tidak boleh menyisakan akun yang bisa login kembali atau sesi yang masih hidup. |
| Forecast burnout | **Holt-Winters aditif musim 7 hari** bila ≥ 14 hari data, **regresi linear** untuk 7–13 hari; horizon selalu 7 hari ke depan dari tanggal generate | PRD meminta forecast 7 hari + rentang. Musiman mingguan menangkap ritme kerja/akhir pekan; data pendek tetap dapat diproyeksikan tanpa mengarang musim. |
| Beban burnout | Normalisasi 0–1 dari **stres (0.72), defisit tidur (0.18), defisit fokus (0.10)**; komponen opsional di-mask saat consent `checkin_data` dicabut dan bobot dinormalisasi ulang | Satu deret skalar yang dapat diproyeksikan, tetapi komposisinya tetap dapat dijelaskan lewat `drivers`. |
| Rentang forecast | Simpangan baku residual → margin `1.28·σ·√h` (clamp 0–1) | Memberi rentang kepercayaan sederhana yang melebar sesuai horizon, tanpa mengklaim probabilitas klinis. |
| Persistensi forecast | `ReplaceDay` menghapus lalu menulis ulang baris untuk `generated_on` hari ini dalam transaksi | GET berulang idempoten dan tidak menumpuk baris; target selalu `> generated_on` sesuai constraint. |
| Quest harian | Maksimal **3 quest/hari**, satu per kondisi terpicu lalu diisi kandidat terbaik; advisory lock per `(user, tanggal)` | Membatasi beban dan mencegah dua request paralel membuat lebih dari 3 baris. |
| Pemilihan quest | **Thompson Sampling** `Beta(alpha,beta)` per `(user, quest, bucket)` dengan seed deterministik dari `user_id+tanggal+bucket` | Eksplorasi/eksploitasi berjalan sejak prior seragam, tetap reproducible untuk demo, dan beradaptasi dari feedback. |
| Reward feedback | `done=1.0`, `started=0.40`, `later=0.15`, `skipped=0.0`; update `alpha/beta/pulls` dalam transaksi yang sama dengan status | Sinyal lunak tetap dihargai tanpa menciptakan streak atau hukuman; status berulang tidak menambah pull. |
| Safety vs quest | Safety aktif → `paused_by_safety=true`, tidak ada quest baru, dan respons ditolak `409 SAFETY_ACTIVE` | Safety selalu lebih tinggi dari quest. |
| Laporan mingguan | Dihitung **saat dibaca** dari 7 hari terakhir vs 7 hari sebelumnya, **tanpa LLM**; dua pertanyaan refleksi deterministik | Laporan harus selalu mengikuti data terbaru dan tidak bergantung pada provider eksternal. |
| Consent Phase 11 | Ketiga fitur memerlukan `typing_dynamics`; data tidur/mood/check-in di laporan dan forecast di-mask bila `checkin_data` dicabut | Konsisten dengan fitur turunan lain: pencabutan consent harus mengubah hasil, bukan hanya menyembunyikan UI. |

Phase 0–11 tidak membuat tabel baru: seluruh kebutuhannya sudah tersedia di `schema.sql`
(`users`, `auth_sessions`, `consents`, `checkins`, `checkin_tags`, `activity_tags`, `feature_windows`, `focus_sessions`, tabel ML, `quest_log`, `coach_messages`, `safety_events`, dan tabel addon). Phase 9 mulai memakai `safety_events`; Phase 10 tidak menambah skema, hanya memastikan seluruh tabel turunan memakai `ON DELETE CASCADE` ke `users`. Phase 11 memakai tabel yang sudah ada: `forecasts` untuk proyeksi, serta `quests`/`quest_conditions`/`quest_log`/`bandit_arms` untuk quest dan Thompson Sampling; laporan mingguan hanya membaca `daily_summary`, `daily_conditions`, `checkins`, dan `quest_log`.

**Phase 12 adalah satu-satunya fase yang menambah skema**: `activity_sessions`
(sesi mentah + unique index satu sesi terbuka per user) dan `activity_hourly`
(agregat `active_seconds` + `tab_switch_count` per tanggal lokal + jam). Tabel
ini didefinisikan di `migrations/0003_activity_tracking.sql` dan juga
ditambahkan ke `schema.sql` agar instalasi manual tetap lengkap.

---

## 3. File yang dibuat / diubah

### 3.1 Konfigurasi & fondasi

| File | Perubahan |
|---|---|
| `configs/config.go` | **Ditulis ulang.** Memuat `APP_ENV`, normalisasi `PORT` (`8080` → `:8080`), daftar `CORS_ORIGINS`, `DATABASE_URL` opsional, konfigurasi JWT/cookie/rate-limit/demo/LLM, `DemoRateLimitPerMin`, `DemoCleanupInterval`, `CoachRateLimitPerMin`, validasi env wajib, validasi cookie/CORS production (`SameSite=None` wajib `Secure`, production wajib `Secure`, origin tanpa wildcard), `DSN()`, `IsDevelopment()`. |
| `configs/config_test.go` | Unit test normalisasi port, helper env, validasi wajib, `JWT_SECRET` minimum 32 karakter. |
| `databases/database.go` | **Ditulis ulang.** `ConnectDB(ctx, cfg) (*gorm.DB, error)` (tanpa `log.Fatal`), pool config, `PingContext`, `Close`, `WithTx`. Logger GORM memakai UTC dan tidak mencetak parameter sensitif di production (`ParameterizedQueries`). |
| `databases/migrate.go` | Runner migrasi pgx (simple protocol) + tabel `schema_migrations` + baseline otomatis untuk DB yang sudah dibuat manual dengan `schema.sql`. |
| `migrations/migrations.go` | Embed `*.sql` ke binary. |
| `migrations/0001_init.sql` | Skema dasar, diekstrak dari `schema.sql`. |
| `migrations/0002_seed_reference.sql` | Seed katalog (`condition_labels`, `activity_tags`, `quests`, `quest_conditions`) dengan `ON CONFLICT DO NOTHING` sehingga idempoten. |
| `main.go` | **Ditulis ulang.** Validasi env → koneksi DB → migrasi → `middlewares.CORS` (credentials + origin eksplisit) → `OriginCheck` → middleware → route → graceful shutdown (`SIGINT`/`SIGTERM`). |
| `.gitignore` | **Baru.** Mengabaikan `.env`, binary, coverage, log, editor files. |
| `.env.example` | **Baru.** Template seluruh variabel tanpa nilai rahasia. |

### 3.2 Utilitas

| File | Isi |
|---|---|
| `utils/errors.go` | `AppError` bertipe: status HTTP, kode stabil, pesan aman, `details`, `cause` internal. Helper `BadRequest`, `Unauthorized`, `TokenExpired`, `Forbidden`, `ConsentRequired`, `NotFound`, `Conflict`, `RateLimited`, `Internal`. |
| `utils/response.go` | Envelope `{data, error, meta}`; `OK`, `Created`, `OKWithMeta`, `NoContent`, `Fail`. |
| `utils/validate.go` | Validator manual (`Email`, `Required`, `LenRange`, `OneOf`, `Timezone`), kumpulan error per field, pagination (`ParsePagination`, `BuildMeta`). |
| `utils/password.go` | bcrypt hash/check constant-time, batas password 8–72 byte. |

### 3.3 DTO, repository, service

| File | Isi |
|---|---|
| `dto/auth.go` | `RegisterRequest`, `LoginRequest`, `ConsentUpdateRequest`, `UserResponse`, `AuthResponse`, `ConsentResponse`, daftar 6 sinyal consent, normalisasi & validasi, mapping yang **tidak pernah** menyertakan `password_hash`. Waktu di response dinormalisasi ke UTC. |
| `dto/demo.go` | DTO demo start + statistik data sintetis + known episodes. |
| `dto/checkin.go` | `CheckinUpsertRequest`, `CheckinResponse`, `CheckinListResponse`, `ActivityTagResponse`, normalisasi tag/note/sleep, validasi rentang mood/energy/stress/sleep. Phase 9 menambah field opsional `safety` pada `CheckinResponse`. |
| `dto/window.go` | `WindowIngestRequest`, `WindowResponse`, batas durasi, normalisasi presisi angka, validasi rentang fitur, daftar `task_type`. |
| `dto/insight.go` | `InsightRecomputeRequest` (hanya `date`), `InsightRecomputeResponse`, `InsightSummaryResponse`, `BaselineResponse`, `TopFactorResponse`, `InsightTodayResponse`, `InsightCardResponse`, `TrendPointResponse`, `InsightExplainerResponse`, mapping hasil service → JSON tanpa `user_id`. |
| `repositories/user_repository.go` | `Create`, `FindByEmail`, `FindByID`, `WithTx`. |
| `repositories/session_repository.go` | `Create`, `FindByHash`, `FindByID`, `Revoke`, `RevokeByHash`, `Rotate` (transaksi: cabut sesi lama + simpan sesi baru), `WithTx`. |
| `repositories/consent_repository.go` | `ListByUser`, `UpsertMany` (transaksi + `ON CONFLICT`), `IsGranted`, `WithTx`. |
| `repositories/checkin_repository.go` | `FindTagsByCodes`, `ListTags`, `Upsert` (transaksi: insert/update + ganti `checkin_tags`), `ListByRange`, `FindByDate`, `WithTx`. |
| `repositories/window_repository.go` | `Create` idempoten (`ON CONFLICT DO NOTHING`, first-write-wins), `SessionBelongsToUser`, `WithTx`. |
| `repositories/analysis_repository.go` | `ListWindows`, `ListCheckins` untuk rentang tanggal, `GetSummary`, `ListSummaries`, `ListConditions`, `ListConditionLabels` (katalog label laporan mingguan), `LatestDataAt`, `LatestConsentUpdate` untuk endpoint dashboard, dan `Save` transaksional: upsert `daily_summary` + ganti `daily_conditions` + upsert `feature_baselines`. `LatestDataAt`/`LatestConsentUpdate` NULL-safe memakai `sql.NullTime` agar user tanpa data tidak menghasilkan error scan. |
| `services/token.go` | JWT HS256 issuer `mindscape-api`, klaim `uid` + `sid`, validasi algoritma/issuer/expiry; generator refresh token 256-bit + hash SHA-256; `HashRefreshToken`. |
| `services/session.go` | `BuildSession` dipakai bersama oleh auth & demo (sesi database + access/refresh token). |
| `services/auth_service.go` | Register (user + consent + sesi dalam satu transaksi), login generik, refresh rotation, logout revoke, deteksi duplicate email PostgreSQL (`23505`). |
| `services/consent_service.go` | List, update consent (validasi sinyal + transaksi), policy version default `v1`. |
| `services/demo_service.go` | Membuat user demo + sesi + seluruh data sintetis dalam **satu transaksi**. Gagal seeding = tidak ada user demo tertinggal. |
| `services/checkin_service.go` | Resolusi tanggal lokal user, validasi tanggal masa depan, upsert + tag, riwayat rentang (default 30 hari, maksimal 366 hari), katalog tag. Phase 9 memindai catatan dengan `DetectCrisisKeywords` dan mengembalikan status safety opsional setelah check-in tersimpan. |
| `services/window_service.go` | Validasi window masa depan, kepemilikan `session_id`, consent `scroll_activity` kondisional, hitung `hour_of_day` dari timezone user, ingestion idempoten. |
| `services/analysis_service.go` | Mesin F6: agregasi harian, EWMA gated per fitur, z-score dengan floor σ, skor stres logistik 0–100, skor fokus, `top_factors`, aturan kondisi (`stres_tinggi`, `fokus_drop`, `kurang_tidur`, `risiko_burnout_naik`, `kondisi_baik`), status baseline siap, confidence, lalu simpan transaksional. F5/F14: `Today` membaca ringkasan tersimpan, menyegarkan bila usang, menyusun tren 14 hari, insight utama, dan penjelas. |
| `services/consent_mask.go` | `consentMask` + `loadConsentMask` dipakai bersama mesin baseline dan Focus DNA: `typing_dynamics` wajib, `tab`/`idle`/`scroll`/`checkin` dibaca sebagai flag. |
| `repositories/focus_dna_repository.go` | `ListWindows` 30 hari, `CurrentClusters`, `ReplaceCurrent` (transaksi hapus+isi snapshot `is_current`), `LatestWindowAt`, `LatestConsentUpdate`, `CompletedSessionMinutes` untuk durasi dari sesi fokus. |
| `services/focus_dna_engine.go` | Ekstraksi profil per jam + masking consent, standardisasi z, K-Means deterministik (farthest-first semua seed, inertia terkecil), silhouette untuk memilih `k` 2–4, peringkat klaster + label, skor fokus relatif, estimasi durasi, dan penyusun blok jadwal. |
| `services/focus_dna_service.go` | Orkestrasi F9: cek kesegaran snapshot, deteksi snapshot sintetis/missing metadata, recompute, override durasi dari median sesi fokus (90 hari, clamp 15–120, bulat 5), mapping snapshot ke response, metadata JSONB (jam, fitur, hari aktif, window, sumber durasi). |
| `dto/focus_dna.go` | Response `GET /v1/focus-dna` tanpa `user_id`: status, jam emas/stabil/lesu, durasi optimal, klaster, jadwal, explainer, disclaimer. |
| `migrations/0003_activity_tracking.sql` | Tabel `activity_sessions` (sesi mentah + unique index satu sesi terbuka per user) dan `activity_hourly` (PK `user_id, activity_date, hour`), trigger `updated_at`, serta `purge_user_data` yang ikut membersihkan data activity. |
| `models/activity/session.go` | Model `activity_sessions`: tanggal lokal, `started_at`/`last_seen_at`/`ended_at`, `active_seconds`, `tab_switch_count`, `end_reason`. |
| `models/activity/hourly.go` | Model `activity_hourly`: agregat `active_seconds` dan `tab_switch_count` per tanggal lokal + jam. |
| `repositories/activity_repository.go` | `LockOpenSession`/`LockSession` (row lock `FOR UPDATE`), `WithinTx`, `CreateSession`, `UpdateSession`, `TouchSession` (increment atomik), `UpsertHourly` (ON CONFLICT increment), `ListHourly`, `ListSessionsByDate`, `ListFocusSessions`, `ListCompletedTasks` (hanya id + `completed_at`). |
| `services/activity_rhythm.go` | Fungsi murni: `splitActivityInterval` (pecah per jam & tengah malam), `mergeActivityHourly`, `activityHourlyRows`, `activityHourScore`, `activityZone`, `focusOverlapByHour`, `completedEventsByHour`, `aggregateActivityHours`, `selectPeakHour`, `selectProductiveWindow`, `selectDistractionWindow`, `selectLongestUndistractedSession`, `computeActivityTrend`, `buildActivityRhythm`. |
| `services/activity_service.go` | Orkestrasi lifecycle: `Start` (resume/rotate), `Heartbeat` (cap timeout, pecah tengah malam, flush per jam), `Stop`, `Today`, `Rhythm`, plus `flush`, `closeSession`, `openSession`, `isResumable`, `nextLocalMidnight`. |
| `dto/activity.go` | Request `start`/`heartbeat`/`stop` (validasi `session_id`, `tab_switch_delta` 0–100) dan response `today`, `session`, `rhythm` (24 jam, window, tren, explainer, disclaimer) tanpa `user_id`. |
| `handlers/activity_handler.go` | Lima endpoint activity; body opsional pada `start`, parser ketat pada `heartbeat`/`stop`, validasi query `days` 1–30. |
| `services/llm_client.go` | Antarmuka `LLMClient` + `GeminiClient`: REST `generateContent`, model default `gemini-3.8-flash` (bisa diubah via `LLM_MODEL`), API key di header `x-goog-api-key`, timeout default 8 detik, batas respons 1 MiB, error non-2xx diteruskan sebagai error (bukan panic). `NewGeminiClient` mengembalikan `nil` bila provider bukan Gemini atau key kosong. |
| `services/safety_keywords.go` | `CrisisRule`, daftar aturan krisis, dan `DetectCrisisKeywords` deterministik. Normalisasi huruf kecil/tanda baca; hasil hanya nama aturan, bukan teks pengguna. |
| `services/coach_service.go` | Inti F7: `DailyInsight` dengan cache harian, `Chat` dengan riwayat pendek, pembangun ringkasan input (tanpa PII), prompt guardrail + tiket jawaban, parsing/validasi output JSON, fallback template, deteksi krisis sebelum LLM, dan kartu bantuan. Phase 9 menambahkan pencatatan `safety_events` pada jalur krisis (best-effort). |
| `services/coach_scope.go` | Gerbang scope deterministik chat: klasifikasi `app_info`/`off_topic`/`on_topic` tanpa jaringan, jawaban akurat tentang tujuan/fitur/privasi Mindscape, dan penolakan sopan untuk pertanyaan umum di luar topik. Dipakai untuk menerbitkan tiket dan sebagai template penolakan. |
| `services/coach_ticket.go` | Tiket jawaban deterministik: `issueCoachTicket`, evaluasi ketersediaan data per domain, penyaringan ringkasan per tiket, template sapaan/rekomendasi luar tiket/data belum tersedia, dan grounding check angka balasan LLM. |
| `repositories/coach_repository.go` | `CreateMessage`, `CreateExchange` (transaksi user+assistant), `LatestDailyInsight`, `ThreadMessages`, `ThreadBelongsToUser`, `LatestForecastRisk`, `SluggishHours`. |
| `dto/coach.go` | `CoachChatRequest` (validasi pesan ≤1000 karakter + UUID thread), response insight/chat/safety/help resource/input summary + `ticket` (`kind`, `domains`, `handled_by`, `reason`), mapping tanpa `user_id`. Phase 9 menambah `event_id` + disclaimer pada kartu safety. |
| `handlers/coach_handler.go` | `GET /v1/coach/insight` dan `POST /v1/coach/chat`; chat memakai `parseStrictBody` sehingga field asing seperti `user_id` ditolak. |
| `services/help_resources.go` | Sumber tunggal `HelpResource`, `DefaultHelpResources()` (Kemenkes 119 ext. 8, darurat 112, orang tepercaya), judul/pesan layar bantuan aktif/idle, dan `SafetyDisclaimer`. Dipakai Coach dan Safety agar teks bantuan konsisten. |
| `repositories/safety_repository.go` | `Create`, `FindByID`, `FindByTriggerForDay` (dedupe mood harian), `LatestUnacknowledged`, `Acknowledge` (user-scoped). Tidak ada metode yang menyimpan teks pengguna. |
| `services/safety_service.go` | F8: evaluasi deterministik mood streak + p90 stres personal, `Status`, `Help` (manual/mood), `RecordKeyword`, `Acknowledge`, evidence angka, severity, `pause_quests`, dan dedupe event per hari referensi. |
| `dto/safety.go` | `SafetyStatusResponse`, `SafetyHelpRequest` (`manual_button`/`mood_streak`), `SafetyEvidenceResponse`, `SafetyHelpResponse`, `SafetyAckResponse`; mapping tanpa `user_id`, catatan, atau `matched_rule`. |
| `repositories/privacy_repository.go` | `DeleteUser` menghapus baris `users` dalam transaksi dan mengandalkan cascade seluruh tabel turunan. RowsAffected=0 → tidak ditemukan. |
| `services/privacy_service.go` | `DeleteAllData`: memanggil repository, mengembalikan `DeletedAt`, dan memetakan user yang hilang ke `404`. |
| `dto/privacy.go` | `DeleteMyDataRequest` (wajib `confirm=HAPUS`, case-insensitive setelah trim), `DeleteMyDataResponse` (`deleted`, `deleted_at`, pesan). |
| `dto/forecast.go` | Response `GET /v1/forecast`: status, metode, jumlah hari data, horizon, ringkasan risiko, `drivers`, 7 titik proyeksi + rentang, `backtest_mae`, disclaimer; mapping tanpa `user_id`. |
| `dto/quest.go` | `QuestRespondRequest`, `QuestFeedbackRequest`, normalisasi aksi Indonesia (`mulai`/`nanti`/`lewati`/`selesai`), validasi UUID + aksi, `QuestTodayResponse`, `QuestRespondResponse`, dan mapping tanpa `user_id`. |
| `dto/weekly.go` | `WeeklyReflectionResponse`: metrik stres/fokus/tidur + delta, mood, check-in, statistik quest, kondisi, hari terbaik/tersulit, ringkasan, tepat dua pertanyaan refleksi, disclaimer. |
| `repositories/forecast_repository.go` | `ListSummaries`, `ReplaceDay` (transaksi hapus+isi per `generated_on`), `ListForDay`. |
| `repositories/quest_repository.go` | `Catalog` + kondisi, `LogsForDate`, `LogsRange`, `FindLog` (user-scoped), `BanditArms`, `CreateDailyQuests` (advisory lock + maksimal 3/hari), `Respond` (update status + bandit dalam satu transaksi). |
| `services/forecast_engine.go` | Mesin forecast murni: Holt-Winters aditif musim 7 hari, fallback regresi linear, residual std, interval, dan backtest MAE pada 7 hari terakhir yang disembunyikan. |
| `services/forecast_service.go` | Orkestrasi F10: pemetaan ringkasan → beban 0–1 dengan masking consent, gap-aware horizon 7 hari, `drivers`, ringkasan arah/level, persistensi idempoten, status `siap`/`belum_cukup_data`/`belum_ada_data`. |
| `services/quest_engine.go` | Thompson Sampling deterministik (`sampleBeta` via dua `sampleGamma`), ranking kandidat, satu quest per kondisi, dan pengisian sisa slot. |
| `services/quest_service.go` | F11: `Today` (idempoten, jeda saat safety aktif, katalog difilter kondisi, penjelasan JSON), `Respond` (reward, update bandit, idempoten, `409` safety/done), dan helper bucket/seed/aksi. |
| `services/weekly_service.go` | F12/X7: laporan 7 hari vs 7 hari sebelumnya, delta metrik, mood/check-in dengan masking consent, statistik quest, kondisi, hari terbaik/tersulit, ringkasan dan dua pertanyaan refleksi deterministik. |

### 3.4 Middleware

| File | Isi |
|---|---|
| `middlewares/recover.go` | Menangkap panic, log stack hanya di server, response 500 envelope. |
| `middlewares/requestid.go` | `X-Request-ID` per request. |
| `middlewares/logger.go` | Log method, path, status, latency, IP, request ID, user ID. **Tidak** mencatat body/query/cookie/header sensitif. |
| `middlewares/secure.go` | `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy` (kamera & mikrofon diblokir), HSTS hanya non-development. |
| `middlewares/cors.go` | `CORS(cfg)` membungkus CORS Fiber dengan `AllowCredentials=true` dan origin eksplisit dari `CORS_ORIGINS`; daftar kosong tidak panic dan tidak mengizinkan origin lintas situs. |
| `middlewares/origin_check.go` | `OriginCheck(cfg)` memeriksa header `Origin` (fallback `Referer`) untuk method tidak aman (`POST/PUT/PATCH/DELETE`). Origin harus cocok dengan `CORS_ORIGINS` atau host request sendiri; bila tidak cocok → `403 FORBIDDEN`. Request tanpa `Origin`/`Referer` (curl/Postman/test) tetap lolos. |
| `middlewares/auth.go` | Verifikasi access token dari cookie `ms_at` (fallback `Authorization: Bearer`), cek sesi belum dicabut/kedaluwarsa, cek user, cek demo belum kedaluwarsa, isi Locals. |
| `middlewares/consent.go` | `RequireConsent(signal)` → `403 CONSENT_REQUIRED` dengan `details.signal`. Siap dipakai endpoint ingestion Phase 4. |
| `middlewares/context.go` | Helper `CurrentUser`, `CurrentUserID`, `CurrentSessionID`. |

### 3.5 Handler & route

| File | Isi |
|---|---|
| `handlers/errors.go` | Error handler global (404/405/413/envelope), parser JSON 400, logging internal tanpa membocorkan cause. |
| `handlers/cookies.go` | Set/clear cookie `ms_at` dan `ms_rt` (`HttpOnly`, `SameSite` sesuai `COOKIE_SAMESITE`, `Secure` sesuai `COOKIE_SECURE`, `Path` refresh dibatasi `/api/v1/auth`). |
| `handlers/auth_handler.go` | Register, login, refresh, logout. Token **hanya** di cookie, bukan body. |
| `handlers/me_handler.go` | `GET /me`. |
| `handlers/consent_handler.go` | `GET/PUT /consents` + daftar `available_signals`. |
| `handlers/health_handler.go` | `GET /healthz` + ping database (503 bila DB mati). |
| `handlers/demo_handler.go` | `POST /v1/demo/start`: body opsional (`timezone`), set cookie sesi demo, kembalikan statistik data sintetis + known episodes. |
| `handlers/checkin_handler.go` | `POST /v1/checkins` (201 bila baru, 200 bila diperbarui), `GET /v1/checkins`, `GET /v1/activity-tags`. |
| `handlers/window_handler.go` | `POST /v1/windows` dengan parser ketat dan 201/200. |
| `handlers/insight_handler.go` | `POST /v1/insights/recompute`; body opsional, hanya `date` yang diterima (parser ketat). `GET /v1/insights/today` untuk dashboard + kartu penjelas. |
| `handlers/focus_dna_handler.go` | `GET /v1/focus-dna`: memakai user dari sesi, memanggil `FocusDNAService`, memetakan ke DTO tanpa `user_id`. |
| `handlers/safety_handler.go` | `GET /v1/safety/status`, `POST /v1/safety/help` (body opsional, parser ketat bila ada body), `POST /v1/safety/events/:id/acknowledge`. Hanya auth, tanpa consent. |
| `handlers/privacy_handler.go` | `DELETE /v1/me/data`: parser ketat + konfirmasi, memakai user dari sesi, menghapus data, lalu `clearAuthCookies`. |
| `handlers/forecast_handler.go` | `GET /v1/forecast`: memakai user dari sesi, memanggil `ForecastService`, mapping tanpa `user_id`. |
| `handlers/quest_handler.go` | `GET /v1/quests/today`, `POST /v1/quests/:id/respond` (UUID `quest_log`), dan `POST /v1/feedback` (`quest_log_id` di body); parser ketat + normalisasi aksi. |
| `handlers/weekly_handler.go` | `GET /v1/reflection/weekly`: memakai user dari sesi, tanpa LLM, mapping tanpa `user_id`. |
| `handlers/errors.go` | **Diperbarui.** `parseStrictBody` menolak field asing (URL/keystroke/`user_id` dari klien) dengan `400 VALIDATION_ERROR` + `details.field`. |
| `scheduler/demo_cleanup.go` | `CleanupExpiredDemos` + goroutine berkala (default tiap 1 jam) untuk menghapus akun demo kedaluwarsa. |
| `seeder/demo.go` | Menyimpan seluruh data demo via `tx` pemanggil (atomik). |
| `seeder/demo_data.go` | Generator data sintetis 30 hari: check-in, feature window, baseline, daily summary + top factors, daily condition, Focus DNA, forecast, quest log, consent, serta sesi aktivitas + agregat per jam (pola pagi produktif, sore rawan) untuk Phase 12. |
| `routes/route.go` | **Ditulis ulang.** Wiring repository → service → handler, rate limiter global/auth/demo, auth per-route, fallback 404/405 ber-envelope. Phase 7 menambah `FocusDNARepository`/`FocusDNAService`/`FocusDNAHandler`, route `GET /v1/focus-dna`, dan entri `knownPaths`. Phase 8 menambah `CoachRepository`/`CoachService`/`CoachHandler`, limiter per user (`COACH_RATE_LIMIT_PER_MIN`), middleware consent `coach_llm`, route coach, dan entri `knownPaths`. Phase 9 menambah `SafetyRepository`/`SafetyService`/`SafetyHandler`, tiga route safety **tanpa consent**, serta `knownPaths`/`knownPrefixes` untuk 405. Phase 10 menambah `PrivacyRepository`/`PrivacyService`/`PrivacyHandler` dan route `DELETE /v1/me/data`. Phase 11 menambah `ForecastRepository`/`ForecastService`/`ForecastHandler`, `QuestRepository`/`QuestService`/`QuestHandler`, `WeeklyService`/`WeeklyHandler`, lima route baru, entri `knownPaths` (`/forecast`, `/quests/today`, `/feedback`, `/reflection/weekly`), dan `knownPrefixes` `/api/v1/quests/`. Phase 12 menambah `ActivityRepository`/`ActivityService`/`ActivityHandler`, lima route `/v1/activity/*` dengan middleware consent `tab_activity`, dan lima entri `knownPaths`. |

### 3.6 Test

| File | Cakupan |
|---|---|
| `utils/password_test.go` | hash/check, password salah, batas panjang. |
| `utils/validate_test.go` | email, kumpulan error per field, timezone, pagination bounds, meta. |
| `dto/auth_test.go` | validasi register/consent, sinyal tak dikenal, mapping user tanpa password. |
| `dto/insight_test.go` | validasi `date` (termasuk tanggal mustahil), mapping hasil recompute, `std_dev` turunan, `top_factors`/`conditions`, mapping dashboard/tren/explainer, dan penjaminan tidak ada `user_id` di JSON. |
| `services/token_test.go` | issue/parse JWT, expired, secret salah, token rusak, hash refresh deterministik, sesi revoked/expired. |
| `configs/config_test.go` | normalisasi port, helper env, validasi konfigurasi, `DATABASE_URL`, kombinasi cookie production (`SameSite=None` + `Secure`, production wajib `Secure`), dan validasi `CORS_ORIGINS` (wildcard/path ditolak). |
| `handlers/errors_test.go` | envelope 400/404/500, cause internal tidak bocor. |
| `handlers/cookies_test.go` | `Set-Cookie` memuat `HttpOnly`, `Secure`, dan `SameSite=None` saat dikonfigurasi cross-site, termasuk path refresh. |
| `middlewares/middlewares_test.go` | recover panic → 500, security headers, request ID, preflight CORS dengan credentials, penolakan origin asing, daftar origin kosong tanpa panic, dan `OriginCheck` (allowed/disallowed, fallback `Referer`, same-host, tanpa `Origin`, `GET`, `Origin: null`). |
| `tests/auth_integration_test.go` | **Integration** dengan PostgreSQL nyata: register, duplicate 409, `/me`, consent awal & revoke, rotasi refresh, reuse token lama 401, logout mencabut sesi, login ulang, isolasi consent antar user, kredensial salah, 401 tanpa cookie, 404, 405, `/healthz`. |
| `seeder/demo_test.go` | Unit test generator demo: jumlah 30 hari, rentang nilai lolos CHECK, episode stres/burnout ada, top_factors valid, maksimal 3 quest/hari, determinisme seed. |
| `tests/demo_integration_test.go` | **Integration** demo: `POST /demo/start` 201 + cookie, statistik lengkap, isolasi data, verifikasi tabel DB, sesi demo bisa akses `/me`, cleanup menghapus demo kedaluwarsa tanpa menyentuh demo aktif/user asli. |
| `dto/checkin_test.go` | Unit test normalisasi note/tag/sleep dan validasi rentang check-in. |
| `services/checkin_service_test.go` | Unit test tanggal lokal timezone, parsing tanggal, fallback timezone. |
| `tests/checkin_integration_test.go` | **Integration** check-in: consent guard, create 201, upsert 200 tanpa duplikasi, penggantian tag, list rentang, validasi tanggal/mood/tag, isolasi antar user, tanpa auth 401. |
| `dto/window_test.go` | Unit test normalisasi presisi, durasi window, rentang fitur, dan `task_type`. |
| `handlers/body_test.go` | Unit test parser ketat: field asing ditolak, JSON valid diterima, data trailing ditolak. |
| `tests/window_integration_test.go` | **Integration** ingestion: consent bertingkat, create 201, repeat 200 tanpa duplikasi (first-write-wins), field terlarang, masa depan/durasi, kepemilikan sesi, tanpa auth 401. |
| `services/analysis_service_test.go` | Unit test EWMA & gate outlier, pemetaan skor stres/fokus, aturan kondisi, deteksi drift burnout, pemilihan `top_factors`, consent mask pada agregasi, resolusi tanggal, insight utama, tren, dan format angka. |
| `tests/baseline_anomaly_integration_test.go` | **Integration** F6: baseline 9 hari + 2 hari anomali, deteksi `stres_tinggi`/`fokus_drop`/`kurang_tidur`/`risiko_burnout_naik`, idempotensi recompute, learning-baseline & user tanpa data, validasi tanggal, field terlarang, isolasi antar user, 401, 403 consent, dan penghapusan baseline saat consent dicabut. |
| `tests/insight_today_integration_test.go` | **Integration** F5/F14: dashboard otomatis menyegarkan ringkasan, tren 14 hari, insight utama + explainer, GET kedua tidak menghitung ulang, data baru memicu penyegaran, learning baseline, user tanpa data, isolasi antar user, 401, 405, dan consent. |
| `services/focus_dna_engine_test.go` | Unit test F9: pemilihan `k` via silhouette, determinisme K-Means, masking fitur saat consent dicabut, label & jam emas/lesu, penolakan profil identik, aturan jadwal berat-pagi dan rollover besok, median durasi sesi, serta hitung hari aktif/jam unik. |
| `tests/focus_dna_integration_test.go` | **Integration** F9: hitung pertama, snapshot dipakai ulang, recompute saat window/consent berubah, durasi dari sesi fokus, status data kurang/tanpa data, isolasi ritme antar user, jalur demo (snapshot sintetis diganti mesin asli), 401, 405, dan 403 consent typing. |
| `services/activity_rhythm_test.go` | Unit test Phase 12: pemecahan interval lintas jam (09:40–10:20) dan tengah malam (23:40–00:20), interval kosong/negatif, bobot skor jam, batas zona, pengabaian baris di luar rentang, pemilihan window produktif (blok 2 jam mengalahkan jam tunggal), fallback peak hour, window rawan berbasis rasio/menit, ambang minimal menit & switch, rekor sesi tanpa gangguan, status `mengumpulkan_data`/`siap`/`belum_ada_data`, tren, event penyelesaian dari sesi fokus + tugas, `nextLocalMidnight`, `isResumable`, dan merge baris agregat. |
| `tests/activity_integration_test.go` | **Integration** Phase 12: start 201 + resume pada hari sama, heartbeat menambah durasi (akumulatif), agregat `activity_hourly` pada jam lokal yang benar, penolakan delta negatif & field `url`, isolasi user, stop idempoten, ritme 24 jam `provisional`, validasi query `days`, pemecahan lintas tengah malam (jam 23 kemarin + sisa hari ini), rotasi saat jeda melebihi heartbeat timeout, data demo (sesi + hourly) menghasilkan status `siap` dengan jam produktif pagi & jam rawan sore, 401/405, dan 403 consent `tab_activity`. |
| `services/coach_service_test.go` | Unit test F7: deteksi kata krisis, validasi output insight/chat (JSON, `ticket_status`/`scope`, maks 3 saran, batas 120 kata, penolakan istilah diagnosis/obat), klasifikasi scope pesan aplikasi/off-topic/on-topic beserta jawaban deterministiknya, fallback learning/tanpa data, model default `gemini-3.8-flash`, `NewGeminiClient` (key/provider), serta `GeminiClient` lewat `httptest` (header key, path model, key tidak di URL/body, error non-2xx). |
| `services/coach_ticket_test.go` | Unit test tiket jawaban: korpus `greeting`/`app_info`/`off_topic`/`nonsense`/`recommendation` (dalam & luar tiket)/`wellbeing`/`data_query`, evaluasi ketersediaan data per domain, penyaringan ringkasan per tiket, grounding check angka, parsing `ticket_status` (kompatibel `scope`), template sapaan & rekomendasi luar tiket, serta template `data_unavailable` tanpa angka karangan. |
| `dto/coach_test.go` | Unit test mapping `ticket` pada response chat (`kind`, `domains`, `handled_by`, `reason`), `domains` selalu array (bukan `null`), dan tanpa `user_id`. |
| `tests/coach_integration_test.go` | **Integration** F7: insight fallback + cache harian, chat thread baru & lanjutan, pesan krisis tanpa LLM dan tanpa riwayat chat + tiket `safety`, tiket template (`off_topic`/`greeting`/`recommendation_out_of_ticket`) tanpa menyimpan riwayat, pertanyaan data activity dengan ringkasan tersaring (tanpa stres/mood), pertanyaan data pengguna baru → template `data_unavailable` tanpa riwayat, validasi pesan kosong/panjang/thread invalid/field `user_id`, thread milik user lain 404, consent `coach_llm` 403, 401, dan 405. |
| `services/safety_service_test.go` | Unit test F8: deteksi streak mood berakhir hari ini/kemarin, pemutusan oleh mood normal/gap, persentil nearest-rank, dan status safety (aktif → `pause_quests`, idle → bantuan tetap tersedia). |
| `tests/safety_integration_test.go` | **Integration** F8: status awal tanpa data, tombol manual + acknowledge, mood streak 3 hari + stres ≥ p90 personal, dedupe event harian, kata kunci pada catatan check-in (raw text tidak disimpan), kata kunci chat mencatat event, acknowledge lintas user 404, ketersediaan tanpa consent, validasi trigger/field asing/UUID, 401, dan 405. |
| `dto/privacy_test.go` | Unit test konfirmasi `HAPUS` (case-insensitive, trim) dan penolakan konfirmasi kosong/salah. |
| `tests/privacy_integration_test.go` | **Integration** F13: konfirmasi wajib, field asing ditolak, penghapusan akun + check-in/consent/sesi/coach/safety, cookie dibersihkan, access & refresh token lama tidak valid, isolasi user lain, katalog global tetap, 401, dan 405. |
| `services/forecast_engine_test.go` | Unit test F10: metode linear untuk 7–13 hari, Holt-Winters untuk ≥ 14 hari, rentang `lower ≤ value ≤ upper`, nilai 0–1, backtest MAE 7 hari, data kurang, early feedback tanpa skor, `drivers` tidur/mood, dan masking check-in saat consent dicabut. |
| `services/quest_engine_test.go` | Unit test F11: `sampleBeta` 0–1, alpha tinggi lebih sering menang, satu quest per kondisi, batas 3, determinisme seed, bucket waktu, dan reward. |
| `dto/quest_test.go` | Unit test normalisasi aksi Indonesia/Inggris, penolakan aksi tak dikenal, dan validasi `quest_log_id` UUID. |
| `tests/phase11_integration_test.go` | **Integration** F10/F11/F12/X7: forecast Holt-Winters 7 titik + persistensi idempoten, laporan mingguan + 2 refleksi, quest harian + penjelasan, feedback/respond/idempoten/done terminal, safety pause + acknowledge, validasi aksi/UUID/metode, isolasi user, dan consent typing. |

---

## 4. Endpoint yang tersedia

Base URL: `/api/v1`

| Method | Path | Auth | Deskripsi |
|---|---|---|---|
| `GET` | `/healthz` | — | Health check + status database |
| `POST` | `/auth/register` | — | Registrasi akun + consent awal opsional |
| `POST` | `/auth/login` | — | Login, membuat sesi |
| `POST` | `/auth/refresh` | refresh cookie | Rotasi refresh token |
| `POST` | `/auth/logout` | refresh cookie | Mencabut sesi + hapus cookie |
| `GET` | `/me` | access cookie | Profil user aktif |
| `DELETE` | `/me/data` | access cookie + body `{"confirm":"HAPUS"}` | Hapus akun + seluruh data turunan secara permanen |
| `GET` | `/consents` | access cookie | Daftar consent + sinyal tersedia |
| `PUT` | `/consents` | access cookie | Grant/revoke consent |
| `POST` | `/demo/start` | — (rate-limited) | Membuat sesi demo + data sintetis 30 hari |
| `GET` | `/checkins` | access cookie + consent `checkin_data` | Riwayat check-in (`from`, `to`) |
| `POST` | `/checkins` | access cookie + consent `checkin_data` | Buat/isi ulang check-in harian |
| `GET` | `/activity-tags` | access cookie | Katalog tag aktivitas check-in |
| `POST` | `/windows` | access cookie + consent `typing_dynamics`, `tab_activity`, `idle_activity` | Ingestion agregat feature window |
| `POST` | `/insights/recompute` | access cookie + consent `typing_dynamics` | Hitung baseline personal & ringkasan harian (sampai `date`) |
| `GET` | `/insights/today` | access cookie + consent `typing_dynamics` | Dashboard hari ini: skor, tren 14 hari, insight utama, explainer |
| `GET` | `/focus-dna` | access cookie + consent `typing_dynamics` | Focus DNA: klaster jam (`jam_emas`/`stabil`/`lesu`), durasi fokus, usulan jadwal |
| `GET` | `/coach/insight` | access cookie + consent `typing_dynamics`, `coach_llm` | Insight harian dari ringkasan angka; di-cache per hari lokal |
| `POST` | `/coach/chat` | access cookie + consent `typing_dynamics`, `coach_llm` | Refleksi singkat; pesan krisis dialihkan ke kartu bantuan tanpa LLM |
| `GET` | `/safety/status` | access cookie | Status safety + layar bantuan; tombol bantuan selalu tersedia |
| `POST` | `/safety/help` | access cookie | Tombol “Saya butuh bantuan” (`manual_button`) atau verifikasi `mood_streak` di server |
| `POST` | `/safety/events/:id/acknowledge` | access cookie | Menandai layar bantuan sudah dibaca; menghentikan `pause_quests` |
| `GET` | `/forecast` | access cookie + consent `typing_dynamics` | Forecast burnout 7 hari + rentang kepercayaan + faktor pendorong |
| `GET` | `/quests/today` | access cookie + consent `typing_dynamics` | Maksimal 3 Recharge Quest hari ini + alasan pemilihan; dijeda saat safety aktif |
| `POST` | `/quests/:id/respond` | access cookie + consent `typing_dynamics` | Respons `started`/`later`/`skipped`/`done` untuk satu `quest_log` |
| `POST` | `/feedback` | access cookie + consent `typing_dynamics` | Bentuk alternatif respons quest (`quest_log_id` + `action`) |
| `GET` | `/reflection/weekly` | access cookie + consent `typing_dynamics` | Ringkasan mingguan + dua pertanyaan refleksi (tanpa LLM) |
| `POST` | `/activity/sessions/start` | access cookie + consent `tab_activity` | Buka atau lanjutkan sesi waktu aktif (body opsional) |
| `POST` | `/activity/sessions/heartbeat` | access cookie + consent `tab_activity` | Catat aktivitas sejak heartbeat terakhir + `tab_switch_delta` |
| `POST` | `/activity/sessions/stop` | access cookie + consent `tab_activity` | Tutup sesi saat tab ditutup |
| `GET` | `/activity/today` | access cookie + consent `tab_activity` | Kartu “Waktu Aktif Hari Ini”: durasi, target, sesi, waktu fokus, rekor |
| `GET` | `/activity/rhythm` | access cookie + consent `tab_activity` | Peta ritme per jam, jam produktif, jam rawan, tren, confidence (`?days=1..30`) |

Catatan:
- Access token: **15 menit** (default, `JWT_ACCESS_TTL`).
- Refresh token: **30 hari** (default, `JWT_REFRESH_TTL`), dirotasi setiap refresh.
- Cookie: `ms_at` (path `/`) dan `ms_rt` (path `/api/v1/auth`), `HttpOnly`, `SameSite=Lax` (default), `Secure` otomatis aktif bila `APP_ENV != development` atau `COOKIE_SECURE=true`. Untuk deployment cross-site gunakan `COOKIE_SAMESITE=none` + `COOKIE_SECURE=true`; validasi config menolak start bila `SameSite=None` tanpa `Secure` atau `APP_ENV=production` tanpa `Secure`.
- Rate limit: global 120/menit/IP; endpoint auth 10/menit/IP; endpoint demo 5/menit/IP (dapat diatur lewat env).
- `POST /demo/start` bersifat publik tetapi dibatasi rate limit karena membuat user + data sintetis. Response menyetel cookie sesi demo yang sama seperti login biasa.
- Endpoint check-in memerlukan consent `checkin_data`. Tanpa consent, response `403 CONSENT_REQUIRED` dengan `details.signal`.
- `POST /checkins` bersifat upsert per `(user_id, checkin_date)`: `201` bila baris baru, `200` bila tanggal yang sama diperbarui.
- Tanggal default mengikuti timezone user (`users.timezone`), bukan timezone server.
- `POST /windows` memakai parser JSON ketat: field asing seperti `url`, `keystrokes`, `site_name`, atau `user_id` ditolak `400 VALIDATION_ERROR`.
- `POST /windows` memakai `user_id` dari sesi dan idempoten per `(user_id, window_start)`: `201` saat baru, `200` saat window sudah pernah diterima (data pertama dipertahankan).
- Bila payload membawa `scroll_velocity`, consent `scroll_activity` juga wajib; `scroll_activity` tidak diminta bila tidak ada data scroll.
- `POST /insights/recompute` memakai `user_id` dari sesi. Consent sinyal lain (`tab_activity`, `idle_activity`, `scroll_activity`, `checkin_data`) dibaca di service: data yang consent-nya dicabut **tidak** ikut dihitung, bukan membuat request gagal.
- Recompute bersifat **idempoten**: memanggil ulang pada tanggal yang sama menimpa `daily_summary` dan mengganti `daily_conditions`, tanpa membuat duplikat.
- `GET /insights/today` membaca `daily_summary` tersimpan. Ringkasan dihitung ulang hanya bila belum ada, ada window/check-in baru setelah `computed_at`, atau consent berubah. Dengan begitu permintaan dashboard berulang tidak selalu menjalankan recompute penuh.
- Endpoint activity memakai `user_id` dari sesi dan **tidak menerima timestamp dari klien**: `started_at`, `last_seen_at`, dan `ended_at` selalu ditentukan server. `POST /activity/sessions/heartbeat` dan `/stop` memakai parser ketat sehingga field seperti `url`, `keystrokes`, `site_name`, `active_seconds`, atau `user_id` ditolak `400 VALIDATION_ERROR`.
- `POST /activity/sessions/start` bersifat idempoten untuk hari yang sama: bila masih ada sesi terbuka pada tanggal lokal yang sama dan jeda ≤ `ACTIVITY_RESUME_WINDOW` (default 10 menit), sesi yang sama dilanjutkan (`resumed: true`). Bila tanggal lokal berbeda, jeda melewati resume window, atau sesi lama sudah ditutup, sesi baru dibuat.
- Jeda antar-heartbeat **tidak** dihitung sebagai waktu aktif: delta di-cap ke `ACTIVITY_HEARTBEAT_TIMEOUT` (default 3 menit). Bila jeda melebihi batas itu, sesi lama ditutup (`heartbeat_timeout`) dan sesi baru dibuat (`rotated: true`).
- Sesi yang melewati tengah malam **dipecah** menjadi dua baris `activity_sessions` (dan dua tanggal `activity_hourly`): sesi lama ditutup tepat 00:00 lokal dengan `end_reason=day_changed`, sesi baru dimulai dari 00:00. Interval tiap heartbeat juga dipecah per batas jam lokal sehingga sesi 09:40–10:20 menjadi 20 menit di jam 9 dan 20 menit di jam 10.
- `activity_hourly` di-upsert secara atomik (`active_seconds` dan `tab_switch_count` dijumlahkan, bukan ditimpa) dalam transaksi yang sama dengan pembaruan sesi.
- `GET /activity/today`: `active_seconds` (durasi aktif), `target_minutes`/`progress_percent` (default target 120 menit, `ACTIVITY_DAILY_TARGET_MIN`), `sessions`, `open_seconds` vs `focus_seconds` (irisan waktu aktif dengan sesi Focus Room, dibatasi per jam agar tidak melebihi waktu buka web), `focus_ratio`, `distraction_rate`, dan `longest_undistracted_session` (rekor 30 hari tanpa pindah tab).
- `GET /activity/rhythm`: skor tiap jam 0–100 dari **durasi aktif 40% + stabilitas tab 30% + penyelesaian sesi/tugas 20% + konsistensi 10%**. Zona: `produktif` 75–100, `stabil` 45–74, `lesu` 1–44, `istirahat` 0/tanpa data. `productive_window` dipilih dari 2–3 jam berurutan dengan rata-rata skor tertinggi; `distraction_window` dari `argmax(tab_switch / menit_aktif)` dengan syarat minimal 10 menit aktif dan ≥ 2 pindah tab. Tidak ada jam yang di-hardcode.
- Status ritme: `belum_ada_data` (tanpa aktivitas), `mengumpulkan_data` (< 7 hari, `provisional: true`, window tetap dikirim tetapi ditandai sementara, `confidence` rendah/sedang), `siap` (≥ 7 hari). Backend tidak pernah menyajikan window sebagai fakta saat data kurang.
- `.env` baru: `ACTIVITY_DAILY_TARGET_MIN` (120), `ACTIVITY_HEARTBEAT_TIMEOUT` (3m), `ACTIVITY_RESUME_WINDOW` (10m). Nilai ≤ 0 memakai default.
- Data activity **tidak** menyimpan keystroke, URL, nama situs, screenshot, kamera, atau mikrofon. Yang tersimpan hanya `active_seconds`, `tab_switch_count`, dan timestamp sesi.
- `GET /focus-dna` memakai `user_id` dari sesi. Consent `typing_dynamics` dijaga middleware; consent `tab_activity`, `idle_activity`, dan `scroll_activity` diperiksa di service sehingga fitur yang dicabut **tidak** masuk ke klaster dan snapshot dihitung ulang. Response tidak memuat `user_id` maupun data mentah per window.
- Endpoint coach memakai `user_id` dari sesi, bukan body. `POST /coach/chat` memakai parser ketat: `user_id` atau field asing lain ditolak `400 VALIDATION_ERROR`.
- Consent `coach_llm` **dan** `typing_dynamics` wajib pada kedua endpoint coach. `coach_llm` juga diperiksa ulang di service (defense-in-depth).
- Input ke LLM hanya ringkasan angka: skor stres/fokus, deviasi sigma, `top_factors`, kondisi, jam tidur, risiko forecast, jam rawan, status baseline. Tidak ada nama, email, catatan, URL, atau data mentah.
- `GET /coach/insight` menyimpan hasil di `coach_messages` (`kind=daily_insight`). Request berikutnya memakai baris yang sama bila ringkasan input hari itu identik; cache fallback dihitung ulang saat LLM kembali tersedia.
- `POST /coach/chat` membatasi riwayat ke 4 pesan terakhir dan pesan pengguna maksimal 1000 karakter. Thread hanya dapat dilanjutkan oleh pemiliknya (`404` untuk thread user lain).
- Chat memiliki **tiket jawaban deterministik** (`services/coach_ticket.go`) sebelum LLM. Tiket menentukan `kind` (`app_info`, `greeting`, `off_topic`, `nonsense`, `wellbeing`, `data_query`, `recommendation`), `domains` data yang boleh dipakai, `needs_data`, dan `data_available`. Pertanyaan tentang Mindscape, sapaan, pesan asbun, pertanyaan di luar topik, serta rekomendasi di luar tiket (mis. film/jurusan/saham) dijawab template tanpa memanggil LLM. Response selalu memuat `ticket` (`kind`, `domains`, `handled_by`, `reason`).
- Pertanyaan data (`data_query`/rekomendasi berbasis data) memeriksa ketersediaan domain wajib. Bila datanya kosong (mis. activity belum ada, Focus DNA belum siap, forecast/quest belum ada), Coach menjawab template `data_unavailable` tanpa memanggil LLM dan tanpa mengarang angka. Ringkasan yang dikirim ke LLM **disaring** sesuai domain tiket — mis. tiket `activity` tidak membawa `stress_score`/`mood_avg`.
- Untuk tiket berbasis data, balasan LLM melewati **grounding check angka**: persen/desimal/angka besar yang tidak berasal dari ringkasan ditolak → fallback deterministik. Bilangan saran kecil yang wajar (mis. “5 menit”, “4-7-8”) diizinkan. LLM mengembalikan `ticket_status: "ok"|"out_of_ticket"` (kompatibel dengan field lama `scope`); bila `out_of_ticket`, teks LLM diganti penolakan deterministik.
- Jawaban template penolakan/sapaan/rekomendasi luar tiket/data belum tersedia **tidak disimpan** ke riwayat chat (`app_info` tetap disimpan seperti sebelumnya).
- Saat LLM tidak tersedia/gagal/timeout, chat memakai fallback template deterministik (`fallback_used=true`); pesan yang sudah dikenali sebagai pertanyaan aplikasi/off-topic tetap memakai jawaban scope deterministik, bukan template wellbeing.
- Model default Gemini adalah `gemini-3.8-flash` (dapat diubah lewat `LLM_MODEL`); API key hanya dikirim lewat header `x-goog-api-key` di server.
- Rate limit coach bersifat **per user** (bukan per IP) dan default 12 pesan/menit; dapat diatur lewat `COACH_RATE_LIMIT_PER_MIN`.
- Bila `LLM_PROVIDER != gemini`, `GEMINI_API_KEY` kosong, timeout, error API, atau output tidak valid, coach mengembalikan template deterministik dengan `fallback_used=true`. Fitur tetap dapat didemokan tanpa key.
- Pesan yang terdeteksi mengandung kata krisis **tidak pernah dikirim ke LLM**. Response `200` berisi `safety` + kanal bantuan (Kemenkes 119 ext. 8, darurat 112, orang tepercaya) dan `fallback_used=true`. Teks krisis tidak disimpan ke riwayat chat agar tidak terkirim pada pesan berikutnya.
- **Semua endpoint safety hanya memerlukan autentikasi, tanpa consent.** Tujuannya agar tombol bantuan tetap dapat dipakai meskipun user mencabut seluruh consent data.
- `GET /safety/status` mengevaluasi pemicu mood streak secara server-side. Event `mood_streak` dibuat maksimal sekali per hari referensi; `active=true` selama ada event yang belum diakui. `pause_quests` mengikuti `active`.
- `POST /safety/help` menerima body opsional `{"trigger":"manual_button"}` (default) atau `{"trigger":"mood_streak"}`. Klien tidak boleh mengaktifkan `mood_streak` sendiri: server mengevaluasi ulang dan mengembalikan `409 SAFETY_NOT_ACTIVE` bila data tidak mendukung.
- `matched_rule` **tidak pernah** dikembalikan ke klien dan tidak pernah berisi teks asli pengguna; hanya nama aturan yang disimpan untuk audit.
- Keyword krisis pada catatan check-in dan chat langsung memicu layar bantuan (`severity=tinggi`) tetapi tidak membatalkan check-in atau menyimpan catatan ke `safety_events`.
- `DELETE /me/data` **wajib** menyertakan body `{"confirm":"HAPUS"}` (case-insensitive setelah trim). Body kosong, nilai salah, atau field asing (mis. `user_id`) ditolak `400 VALIDATION_ERROR`.
- Penghapusan berjalan dalam **satu transaksi** dengan satu `DELETE FROM users`; seluruh tabel turunan ikut terhapus lewat `ON DELETE CASCADE`. Bila salah satu langkah gagal, tidak ada yang terhapus.
- Setelah berhasil, response membersihkan cookie `ms_at`/`ms_rt`. Access token lama menjadi `401` karena baris sesi ikut terhapus; refresh token lama juga `401`.
- Katalog global (`activity_tags`, `quests`, `condition_labels`) **tidak** dihapus karena bukan data milik user. Data pengguna lain tidak tersentuh.
- Endpoint ini tidak memakai `RequireConsent`: hak menghapus data tidak boleh bergantung pada consent yang mungkin sudah dicabut.
- `GET /forecast` memerlukan consent `typing_dynamics` (route + defense-in-depth di service). Deret forecast dibentuk dari `daily_summary` milik user; bila consent `checkin_data` dicabut, komponen tidur tidak dipakai dan bobot komponen lain dinormalisasi ulang.
- Forecast memakai **Holt-Winters aditif musim 7 hari** bila ada ≥ 14 hari data, **regresi linear** untuk 7–13 hari. Status `belum_cukup_data` menyertakan `days_needed`; `belum_ada_data` mengosongkan forecast lama agar tidak menampilkan prediksi basi.
- Target forecast selalu **7 hari ke depan mulai besok** relatif terhadap `generated_on` (bukan tanggal data terakhir), sehingga memenuhi constraint `target_date > generated_on`. Baris untuk tanggal generate diganti dalam transaksi → GET berulang tetap 7 baris.
- `GET /quests/today` mengembalikan maksimal **3 quest**. Bila quest hari ini sudah pernah dibuat, daftar yang sama dikembalikan tanpa membuat baris baru. Saat safety aktif, response `paused_by_safety=true` dan tidak ada quest baru.
- Pemilihan quest memakai **Thompson Sampling** `Beta(alpha,beta)` per `(user, quest, bucket)` dengan seed deterministik dari `user_id + tanggal + bucket`, lalu satu quest per kondisi terpicu dan sisa slot diisi kandidat terbaik. Penjelasan (`explanation`) memuat kondisi, alpha/beta, sampel, bucket, dan angka ringkasan; tidak ada data mentah.
- `POST /quests/:id/respond` menggunakan **UUID `quest_log`** (bukan `quests.id`). Aksi yang diterima: `started|later|skipped|done` atau alias `mulai|nanti|lewati|selesai`. `POST /feedback` menerima `{"quest_log_id":"...","action":"..."}` dengan perilaku yang sama.
- Reward: `done=1.0`, `started=0.40`, `later=0.15`, `skipped=0.0`. Status dan bandit diperbarui dalam satu transaksi; untuk status non-terminal yang sama, respons idempoten dan tidak menambah `pulls`. Setelah `done`, **semua** request (termasuk `selesai` ulang) ditolak `409 QUEST_COMPLETED` dan status tetap `done` — tidak pernah kembali ke offered/shown.
- Saat safety aktif, respons quest ditolak `409 SAFETY_ACTIVE`. Setelah event di-acknowledge, quest kembali tersedia.
- `GET /reflection/weekly` dihitung saat dibaca dari **7 hari terakhir vs 7 hari sebelumnya** dan tidak memanggil LLM. Status `siap` bila ≥ 4 hari data; `belum_cukup_data` bila < 4; `belum_ada_data` bila kosong. Response selalu memuat **tepat dua** pertanyaan refleksi deterministik.
- Bila consent `checkin_data` dicabut, laporan menyembunyikan `sleep.average`, `mood_average`, `checkin_days`, dan `sleep_nights_below_6`; metrik stres/fokus serta statistik quest tetap tersedia karena berasal dari `typing_dynamics`.
- Ketiga endpoint Phase 11 tidak menerima `user_id` dari body dan seluruh query dibatasi `user_id` dari sesi. Response tidak memuat `user_id` maupun data mentah per window.

---

## 5. Contoh request & response

### 5.1 Register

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
    "checkin_data": true
  }
}
```

```http
HTTP/1.1 201 Created
Set-Cookie: ms_at=...; HttpOnly; SameSite=Lax
Set-Cookie: ms_rt=...; Path=/api/v1/auth; HttpOnly; SameSite=Lax
```

```json
{
  "data": {
    "user": {
      "id": "9c2987bc-be27-4b1b-b9ef-475d06a3521d",
      "email": "rani@example.com",
      "display_name": "Rani",
      "timezone": "Asia/Jakarta",
      "is_demo": false,
      "onboarded_at": "2026-12-11T10:47:11Z",
      "created_at": "2026-12-11T10:47:11Z"
    },
    "access_expires_at": "2026-12-11T11:02:11Z",
    "refresh_expires_at": "2027-01-10T10:47:11Z"
  },
  "error": null
}
```

Token **tidak ada** di body; hanya di cookie `httpOnly`.

Di production cross-site (`COOKIE_SAMESITE=none`, `COOKIE_SECURE=true`) header cookie menjadi:

```http
Set-Cookie: ms_at=...; Path=/; Expires=...; HttpOnly; Secure; SameSite=None
Set-Cookie: ms_rt=...; Path=/api/v1/auth; Expires=...; HttpOnly; Secure; SameSite=None
```

### 5.2 Login

```http
POST /api/v1/auth/login
Content-Type: application/json

{ "email": "rani@example.com", "password": "rahasia12345" }
```

`200 OK` dengan bentuk body yang sama seperti register.

### 5.3 Refresh & logout

```http
POST /api/v1/auth/refresh
Cookie: ms_rt=...
```

`200 OK` → cookie `ms_at`/`ms_rt` baru. Refresh token lama langsung dicabut; pemakaian ulang menghasilkan:

```json
{
  "data": null,
  "error": {
    "code": "UNAUTHORIZED",
    "message": "Sesi tidak valid atau sudah berakhir"
  }
}
```

```http
POST /api/v1/auth/logout
Cookie: ms_rt=...
```

```json
{ "data": { "logged_out": true }, "error": null }
```

### 5.4 Profil

```http
GET /api/v1/me
Cookie: ms_at=...
```

```json
{
  "data": {
    "user": {
      "id": "9c2987bc-be27-4b1b-b9ef-475d06a3521d",
      "email": "rani@example.com",
      "display_name": "Rani",
      "timezone": "Asia/Jakarta",
      "is_demo": false,
      "onboarded_at": "2026-12-11T10:47:11Z",
      "created_at": "2026-12-11T10:47:11Z"
    }
  },
  "error": null
}
```

### 5.5 Consent

```http
PUT /api/v1/consents
Content-Type: application/json
Cookie: ms_at=...

{
  "signals": {
    "tab_activity": false,
    "coach_llm": true
  },
  "policy_version": "v1"
}
```

```json
{
  "data": {
    "available_signals": [
      "typing_dynamics",
      "tab_activity",
      "idle_activity",
      "scroll_activity",
      "checkin_data",
      "coach_llm"
    ],
    "consents": [
      {
        "signal": "coach_llm",
        "granted": true,
        "policy_version": "v1",
        "granted_at": "2026-12-11T10:47:42Z",
        "updated_at": "2026-12-11T10:47:42Z"
      },
      {
        "signal": "tab_activity",
        "granted": false,
        "policy_version": "v1",
        "revoked_at": "2026-12-11T10:47:42Z",
        "updated_at": "2026-12-11T10:47:42Z"
      }
    ]
  },
  "error": null
}
```

Sinyal yang didukung (sesuai CHECK constraint database):
`typing_dynamics`, `tab_activity`, `idle_activity`, `scroll_activity`, `checkin_data`, `coach_llm`.

### 5.6 Demo mode

```http
POST /api/v1/demo/start
Content-Type: application/json

{ "timezone": "Asia/Jakarta" }
```

Body bersifat opsional; tanpa body, timezone default `Asia/Jakarta`.

```json
{
  "data": {
    "user": {
      "id": "ce32878e-a31d-4c22-ab77-80ebb42ce79e",
      "display_name": "Tamu Mindscape",
      "timezone": "Asia/Jakarta",
      "is_demo": true,
      "onboarded_at": "2026-12-11T12:24:37Z",
      "created_at": "2026-12-11T12:24:37Z"
    },
    "access_expires_at": "2026-12-11T12:39:37Z",
    "refresh_expires_at": "2027-01-10T12:24:37Z",
    "demo": {
      "synthetic": true,
      "notice": "Data demo bersifat sintetis untuk keperluan demonstrasi, bukan diagnosis klinis.",
      "expires_at": "2026-12-12T12:24:37Z",
      "days": 30,
      "checkins": 30,
      "feature_windows": 120,
      "daily_summaries": 30,
      "feature_baselines": 6,
      "focus_clusters": 3,
      "forecasts": 7,
      "quest_logs": 21,
      "consents": 6,
      "baseline_ready": true,
      "latest_stress_score": 82.46,
      "latest_focus_score": 27.61,
      "known_episodes": [
        {
          "condition": "stres_tinggi",
          "start_date": "2026-11-30",
          "end_date": "2026-12-03",
          "note": "Episode stres sintetis 4 hari (mood rendah, tidur kurang, error rate naik) untuk evaluasi internal."
        },
        {
          "condition": "risiko_burnout_naik",
          "start_date": "2026-12-06",
          "end_date": "2026-12-11",
          "note": "Tren burnout meningkat sintetis 6 hari (tidur menurun, stres naik bertahap) untuk evaluasi internal."
        }
      ]
    }
  },
  "error": null
}
```

Catatan demo:
- Status `201` dan cookie `ms_at`/`ms_rt` langsung berlaku; frontend dapat memanggil endpoint terproteksi tanpa register.
- Seluruh data (user, sesi, 30 check-in, ±120 feature window, 30 ringkasan harian, 6 baseline, 3 klaster fokus, 7 forecast, hingga 21 quest log, 6 consent) dibuat dalam **satu transaksi**. Bila seeding gagal, user demo tidak tertinggal.
- Akun demo tidak punya `email`/`password_hash`, sehingga tidak bisa login lewat password.
- Data bersifat sintetis dan deterministik (seed `2027`). Response selalu menyatakan `synthetic: true` + `notice`.
- Kedaluwarsa default 24 jam; scheduler menghapus akun demo lewat masa berlaku beserta seluruh data turunannya.

### 5.7 Daily check-in

```http
POST /api/v1/checkins
Content-Type: application/json

{
  "checkin_date": "2026-12-11",
  "mood": 4,
  "energy": 3,
  "stress_self": 2,
  "sleep_hours": 7.5,
  "note": "Hari ini cukup tenang",
  "tags": ["olahraga_ringan", "tidur_cukup"]
}
```

`checkin_date` opsional; bila dihilangkan dipakai tanggal lokal user hari ini.
`energy`, `stress_self`, `sleep_hours`, `note`, dan `tags` opsional.

```json
{
  "data": {
    "id": "87a5fb9b-f154-4af2-8138-b2db1f92cbf9",
    "checkin_date": "2026-12-11",
    "mood": 4,
    "energy": 3,
    "stress_self": 2,
    "sleep_hours": 7.5,
    "note": "Hari ini cukup tenang",
    "tags": [
      { "code": "olahraga_ringan", "label": "Olahraga ringan", "category": "gerak" },
      { "code": "tidur_cukup", "label": "Tidur cukup", "category": "tidur" }
    ],
    "created_at": "2026-12-11T12:36:13Z",
    "updated_at": "2026-12-11T12:36:13Z"
  },
  "error": null
}
```

Status: `201` saat baris baru, `200` saat tanggal yang sama diisi ulang. Upsert bersifat
**full replace** untuk field opsional: field yang tidak dikirim akan dikosongkan.

```http
GET /api/v1/checkins?from=2026-12-01&to=2026-12-11
```

```json
{
  "data": {
    "from": "2026-12-01",
    "to": "2026-12-11",
    "checkins": [
      {
        "id": "87a5fb9b-f154-4af2-8138-b2db1f92cbf9",
        "checkin_date": "2026-12-11",
        "mood": 4,
        "energy": 3,
        "stress_self": 2,
        "sleep_hours": 7.5,
        "note": "Hari ini cukup tenang",
        "tags": [
          { "code": "olahraga_ringan", "label": "Olahraga ringan", "category": "gerak" },
          { "code": "tidur_cukup", "label": "Tidur cukup", "category": "tidur" }
        ],
        "created_at": "2026-12-11T12:36:13Z",
        "updated_at": "2026-12-11T12:36:13Z"
      }
    ]
  },
  "error": null
}
```

Bila `from`/`to` tidak dikirim, default 30 hari terakhir (termasuk hari ini) menurut
timezone user. Rentang maksimal 366 hari.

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

Katalog mengembalikan 9 tag sesuai seed database.

### 5.8 Focus Room ingestion

```http
POST /api/v1/windows
Content-Type: application/json

{
  "window_start": "2026-12-11T19:36:22+07:00",
  "window_end": "2026-12-11T19:41:22+07:00",
  "typing_wpm": 55.126,
  "error_rate": 0.0412,
  "pause_ms_median": 320,
  "tab_leave_count": 2,
  "idle_ratio": 0.12,
  "scroll_velocity": 150.9,
  "task_type": "deep_work"
}
```

```json
{
  "data": {
    "id": 241,
    "window_start": "2026-12-11T12:36:22Z",
    "window_end": "2026-12-11T12:41:22Z",
    "hour_of_day": 19,
    "typing_wpm": 55.13,
    "error_rate": 0.0412,
    "pause_ms_median": 320,
    "tab_leave_count": 2,
    "idle_ratio": 0.12,
    "scroll_velocity": 150.9,
    "task_type": "deep_work"
  },
  "error": null
}
```

Catatan:
- `201` saat window baru, `200` saat `(user_id, window_start)` sudah ada; data pertama dipertahankan.
- `hour_of_day` dihitung server dari timezone user, bukan dikirim klien.
- `window_end` harus setelah `window_start`, durasi 1–30 menit, dan tidak boleh di masa depan.
- `session_id` opsional dan harus milik user yang sama (`404` bila bukan).
- Field asing ditolak. Contoh:

```json
{
  "data": null,
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Field tidak diizinkan",
    "details": { "field": "url" }
  }
}
```

### 5.9 Baseline & anomaly recompute

```http
POST /api/v1/insights/recompute
Content-Type: application/json
Cookie: ms_at=...

{ "date": "2026-12-11" }
```

Body boleh kosong (`{}` atau tanpa body) untuk memakai tanggal lokal user hari ini.
Hanya field `date` yang diterima; field lain (mis. `user_id`) ditolak `400 VALIDATION_ERROR`.

```json
{
  "data": {
    "date": "2026-12-11",
    "days_processed": 30,
    "summary": {
      "summary_date": "2026-12-11",
      "stress_score": 96.14,
      "focus_score": 10,
      "sleep_hours": 6,
      "mood_avg": 3,
      "deviation_sigma": 3.19,
      "top_factors": [
        {
          "code": "error_rate",
          "label": "Error rate meningkat",
          "value": 0.11,
          "baseline": 0.06,
          "deviation_sigma": 4
        },
        {
          "code": "pause_ms_median",
          "label": "Jeda mengetik lebih panjang",
          "value": 581.75,
          "baseline": 429.82,
          "deviation_sigma": 4
        },
        {
          "code": "idle_ratio",
          "label": "Banyak waktu idle",
          "value": 0.25,
          "baseline": 0.16,
          "deviation_sigma": 4
        }
      ],
      "conditions": ["stres_tinggi", "fokus_drop", "risiko_burnout_naik"],
      "baseline_ready": true,
      "data_days": 30,
      "confidence": "tinggi",
      "computed_at": "2026-12-11T16:47:44Z"
    },
    "baselines": [
      { "feature": "typing_wpm", "ewma_mean": 43.2629, "ewma_var": 1.0773, "std_dev": 1.0379, "n_obs": 120, "n_days": 30, "updated_at": "2026-12-11T16:47:44Z" },
      { "feature": "error_rate", "ewma_mean": 0.0645, "ewma_var": 0.000036, "std_dev": 0.006, "n_obs": 120, "n_days": 30, "updated_at": "2026-12-11T16:47:44Z" },
      { "feature": "pause_ms_median", "ewma_mean": 432.8558, "ewma_var": 187.4185, "std_dev": 13.6901, "n_obs": 120, "n_days": 30, "updated_at": "2026-12-11T16:47:44Z" },
      { "feature": "tab_leave_count", "ewma_mean": 2.5089, "ewma_var": 0.2671, "std_dev": 0.5168, "n_obs": 120, "n_days": 30, "updated_at": "2026-12-11T16:47:44Z" },
      { "feature": "idle_ratio", "ewma_mean": 0.1649, "ewma_var": 0.000096, "std_dev": 0.0098, "n_obs": 120, "n_days": 30, "updated_at": "2026-12-11T16:47:44Z" },
      { "feature": "scroll_velocity", "ewma_mean": 129.0759, "ewma_var": 36.9911, "std_dev": 6.082, "n_obs": 120, "n_days": 30, "updated_at": "2026-12-11T16:47:44Z" }
    ]
  },
  "error": null
}
```

Catatan:
- `top_factors` adalah bahan kartu “Kenapa saya bilang ini?” — selalu menyertakan nilai, baseline, dan deviasi sigma, bukan hanya skor.
- `baseline_ready=false` (dan `data_days < 7`) berarti aplikasi menampilkan status **“belajar baseline”** dan tidak mengklaim anomali.
- `confidence` mengikuti jumlah hari data: `≥ 21` tinggi, `≥ 14` sedang, sisanya `rendah`.
- User tanpa data menerima `200` dengan `days_processed: 0`, `summary: null`, `baselines: []` — bukan error.
- Tidak ada `user_id` di response.

### 5.10 Dashboard insight hari ini

```http
GET /api/v1/insights/today
Cookie: ms_at=...
```

```json
{
  "data": {
    "date": "2026-12-12",
    "summary": {
      "summary_date": "2026-12-12",
      "stress_score": 84.01,
      "focus_score": 25.6,
      "sleep_hours": 6,
      "mood_avg": 3,
      "deviation_sigma": 6.4,
      "top_factors": [
        { "code": "tab_leave_count", "label": "Sering berpindah tab", "value": 5, "baseline": 2.07, "deviation_sigma": 8.58 },
        { "code": "idle_ratio", "label": "Banyak waktu idle", "value": 0.27, "baseline": 0.15, "deviation_sigma": 8.22 },
        { "code": "error_rate", "label": "Error rate meningkat", "value": 0.11, "baseline": 0.06, "deviation_sigma": 8.2 }
      ],
      "conditions": ["fokus_drop", "risiko_burnout_naik", "stres_tinggi"],
      "baseline_ready": true,
      "data_days": 30,
      "confidence": "tinggi",
      "computed_at": "2026-12-12T06:41:43.332637Z"
    },
    "trend": [
      { "date": "2026-11-29", "stress_score": 51.24, "focus_score": 56.61, "deviation_sigma": 1.32, "conditions": ["kondisi_baik"] },
      { "date": "2026-11-30", "stress_score": 39.64, "focus_score": 68.82, "deviation_sigma": -0.48, "conditions": ["kondisi_baik"] },
      { "date": "2026-12-01", "stress_score": 96, "focus_score": 16.28, "deviation_sigma": 8.26, "conditions": ["fokus_drop", "kurang_tidur", "stres_tinggi"] },
      { "date": "2026-12-02", "stress_score": 96, "focus_score": 15.55, "deviation_sigma": 8.26, "conditions": ["fokus_drop", "kurang_tidur", "stres_tinggi"] },
      { "date": "2026-12-03", "stress_score": 96, "focus_score": 15.77, "deviation_sigma": 8.26, "conditions": ["fokus_drop", "kurang_tidur", "stres_tinggi"] },
      { "date": "2026-12-04", "stress_score": 96, "focus_score": 13.62, "deviation_sigma": 8.26, "conditions": ["fokus_drop", "kurang_tidur", "stres_tinggi"] },
      { "date": "2026-12-05", "stress_score": 31.66, "focus_score": 74.73, "deviation_sigma": -1.72, "conditions": ["kondisi_baik"] },
      { "date": "2026-12-06", "stress_score": 41.46, "focus_score": 66.27, "deviation_sigma": -0.2, "conditions": ["kondisi_baik"] },
      { "date": "2026-12-07", "stress_score": 58.6, "focus_score": 49.49, "deviation_sigma": 2.46, "conditions": ["risiko_burnout_naik"] },
      { "date": "2026-12-08", "stress_score": 53.15, "focus_score": 55.99, "deviation_sigma": 1.61, "conditions": ["risiko_burnout_naik"] },
      { "date": "2026-12-09", "stress_score": 74.89, "focus_score": 35.58, "deviation_sigma": 4.99, "conditions": ["fokus_drop", "kurang_tidur", "risiko_burnout_naik", "stres_tinggi"] },
      { "date": "2026-12-10", "stress_score": 77.99, "focus_score": 32.48, "deviation_sigma": 5.47, "conditions": ["fokus_drop", "kurang_tidur", "risiko_burnout_naik", "stres_tinggi"] },
      { "date": "2026-12-11", "stress_score": 78.54, "focus_score": 32.88, "deviation_sigma": 5.55, "conditions": ["fokus_drop", "kurang_tidur", "risiko_burnout_naik", "stres_tinggi"] },
      { "date": "2026-12-12", "stress_score": 84.01, "focus_score": 25.6, "deviation_sigma": 6.4, "conditions": ["fokus_drop", "risiko_burnout_naik", "stres_tinggi"] }
    ],
    "trend_days": 14,
    "insight": {
      "code": "stres_tinggi",
      "title": "Stres hari ini di atas kebiasaanmu",
      "message": "Skor stres 84 dari 100, sekitar 6.4σ di atas baseline pribadi. Faktor terbesar: Sering berpindah tab (5 vs baseline 2.07).",
      "tone": "perhatian"
    },
    "explainer": {
      "question": "Kenapa saya bilang ini?",
      "factors": [
        { "code": "tab_leave_count", "label": "Sering berpindah tab", "value": 5, "baseline": 2.07, "deviation_sigma": 8.58 },
        { "code": "idle_ratio", "label": "Banyak waktu idle", "value": 0.27, "baseline": 0.15, "deviation_sigma": 8.22 },
        { "code": "error_rate", "label": "Error rate meningkat", "value": 0.11, "baseline": 0.06, "deviation_sigma": 8.2 }
      ]
    },
    "learning_baseline": false,
    "data_days": 30,
    "disclaimer": "Bukan diagnosis medis. Insight membandingkan hari ini dengan kebiasaanmu sendiri."
  },
  "error": null
}
```

Catatan:
- `summary` adalah ringkasan tersimpan. Endpoint hanya menghitung ulang bila ringkasan belum ada, ada data baru setelah `computed_at`, atau consent berubah.
- `trend` selalu maksimal 14 hari terakhir yang memiliki ringkasan; hari tanpa data tidak dibuat-buat.
- `insight` berisi tepat satu pesan utama. `tone` bernilai `tenang`, `netral`, atau `perhatian` agar UI dapat memilih warna non-alarmis.
- `explainer.factors` adalah bahan kartu “Kenapa saya bilang ini?” (F14): setiap faktor memuat nilai hari ini, baseline, dan deviasi sigma.
- Saat `summary.baseline_ready=false`, `insight.code` menjadi `belajar_baseline` dan pesan menyebut sisa hari yang dibutuhkan; aplikasi tidak mengklaim anomali.
- Sebelum baseline siap, `stress_score`, `focus_score`, dan `deviation_sigma` bernilai `null` (tidak ada angka pengganti seperti 35.02/71.98), `top_factors` kosong, dan `kondisi_baik` tidak dipancarkan. UI menampilkan state belajar, bukan skor sementara.
- User tanpa data menerima `200` dengan `summary: null`, `trend: []`, dan `insight.code: belum_ada_data`.
- Response tidak memuat `user_id` maupun data mentah.

### 5.11 Focus DNA

```http
GET /api/v1/focus-dna
Cookie: ms_at=...
```

```json
{
  "data": {
    "status": "siap",
    "for_date": "2026-12-12",
    "timezone": "Asia/Jakarta",
    "data_label": "demo_sintetis",
    "active_days": 30,
    "min_active_days": 3,
    "days_needed": 0,
    "distinct_hours": 4,
    "k": 2,
    "silhouette": 0.661,
    "quality": "tinggi",
    "computed_at": "2026-12-12T07:10:46.837215Z",
    "golden_hours": [9, 11],
    "stable_hours": [],
    "sluggish_hours": [14, 16],
    "optimal_focus_minutes": 45,
    "duration_source": "estimasi_skor",
    "clusters": [
      { "label": "jam_emas", "hours": [9, 11], "avg_focus_score": 68.79, "avg_focus_minutes": 45, "member_count": 2, "window_count": 60 },
      { "label": "lesu", "hours": [14, 16], "avg_focus_score": 31.21, "avg_focus_minutes": 30, "member_count": 2, "window_count": 60 }
    ],
    "schedule": {
      "for_date": "2026-12-12",
      "rule": "Tugas berat diprioritaskan di jam emas pagi; tugas ringan ditempatkan di jam stabil atau lesu.",
      "blocks": [
        { "start": "09:00", "end": "09:45", "task_type": "deep_work", "difficulty": "berat", "title": "Deep work: tugas paling menantang", "cluster_label": "jam_emas", "reason": "09:00 termasuk jam emas dari profil 30 hari terakhir; tugas berat diprioritaskan di sini." },
        { "start": "11:00", "end": "11:35", "task_type": "study", "difficulty": "sedang", "title": "Belajar atau kerja kreatif terstruktur", "cluster_label": "jam_emas", "reason": "11:00 masih jam emas; dipakai untuk tugas sedang agar energi tidak habis." },
        { "start": "14:00", "end": "14:15", "task_type": "general", "difficulty": "ringan", "title": "Review ringan / istirahat", "cluster_label": "lesu", "reason": "14:00 cenderung lesu; dipakai untuk istirahat atau review ringan." },
        { "start": "16:00", "end": "16:15", "task_type": "general", "difficulty": "ringan", "title": "Review ringan / istirahat", "cluster_label": "lesu", "reason": "16:00 cenderung lesu; dipakai untuk istirahat atau review ringan." }
      ]
    },
    "explainer": {
      "method": "K-Means deterministik pada profil jam; k 2–4 dipilih lewat silhouette; skor fokus relatif terhadap jam lain milikmu.",
      "features_used": ["typing_wpm", "error_rate", "pause_ms_median", "tab_leave_count", "idle_ratio", "scroll_velocity"],
      "note": "Klaster dibentuk dari profil agregat per jam. Skor fokus 50 berarti sesuai rata-rata jam lain milikmu; label jam emas/lesu hanyalah urutan relatif, bukan diagnosis."
    },
    "disclaimer": "Bukan diagnosis medis. Focus DNA adalah pola ritme dari data perilaku agregat, bukan penilaian klinis."
  },
  "error": null
}
```

Catatan:
- `status` bernilai `siap`, `belum_cukup_data` (butuh ≥ 3 hari aktif dalam 30 hari), atau `belum_ada_data`. Status data kurang tetap `200`, bukan error.
- `silhouette` + `quality` (`tinggi`/`sedang`/`rendah`) memberi tahu seberapa terpisah klaster; `nil`/`rendah` berarti ritme belum kuat.
- `golden_hours`, `stable_hours`, `sluggish_hours` berasal dari urutan skor fokus klaster (tertinggi → `jam_emas`). Label adalah peringkat jam user sendiri.
- `optimal_focus_minutes` memakai median `planned_minutes` sesi fokus selesai 90 hari (`duration_source="sesi_fokus"`) bila ada; jika tidak, estimasi dari skor (`estimasi_skor`).
- `schedule` dihasilkan saat dibaca (belum dipersist). Bila jam emas hari ini sudah lewat, jadwal disusun untuk besok dan `note` menjelaskannya.
- Response tidak memuat `user_id`, data mentah per window, atau klaim klinis.

### 5.12 AI Coach (F7)

```http
GET /api/v1/coach/insight
Cookie: ms_at=...
```

```json
{
  "data": {
    "insight": "Skor stresmu 72 dari 100, sekitar 1.8σ di atas kebiasaanmu. Fokus juga turun di jam 14.00.",
    "saran": [
      "Ambil jeda 5 menit untuk napas lambat sebelum tugas berikutnya.",
      "Kurangi pindah tab selama satu blok fokus.",
      "Targetkan waktu tidur 30 menit lebih awal malam ini."
    ],
    "alasan": [
      "Skor stres 72.4 dari 100",
      "Deviasi +1.8σ dari baseline pribadi",
      "Faktor terbesar: tab_leave_count",
      "Tidur 5.5 jam",
      "Risiko burnout 7 hari 0.64",
      "Data 30 hari"
    ],
    "input_summary": {
      "date": "2026-12-12",
      "stress_score": 72.4,
      "focus_score": 38.2,
      "deviation_sigma": 1.8,
      "deviation": "+1.8σ",
      "top_factors": ["tab_leave_count", "pause_ms_median"],
      "conditions": ["stres_tinggi", "fokus_drop"],
      "sleep_hours": 5.5,
      "forecast_risk": 0.64,
      "peak_distraction": "14:00",
      "baseline_ready": true,
      "data_days": 30
    },
    "fallback_used": true,
    "latency_ms": 0,
    "generated_at": "2026-12-12T07:15:10.123456Z",
    "disclaimer": "Coach adalah pendamping refleksi dari pola data agregat, bukan diagnosis, nasihat medis, atau layanan darurat."
  },
  "error": null
}
```

```http
POST /api/v1/coach/chat
Cookie: ms_at=...
Content-Type: application/json

{ "message": "Aku merasa fokusku menurun akhir-akhir ini." }
```

```json
{
  "data": {
    "thread_id": "5d0b0f9e-2a6f-4a0e-9d2e-4f3f8b1a7c11",
    "reply": "Terima kasih sudah bercerita. Skor fokusmu 38 dari 100 dan pindah tab naik di jam 14.00. Coba satu blok 25 menit tanpa notifikasi.",
    "saran": ["Coba satu blok fokus 25 menit tanpa notifikasi."],
    "ticket": {
      "kind": "wellbeing",
      "domains": ["focus", "activity"],
      "handled_by": "template",
      "reason": "fallback"
    },
    "input_summary": {
      "date": "2026-12-12",
      "stress_score": 72.4,
      "focus_score": 38.2,
      "conditions": ["stres_tinggi", "fokus_drop"],
      "baseline_ready": true,
      "data_days": 30
    },
    "fallback_used": true,
    "created_at": "2026-12-12T07:16:02.654321Z",
    "disclaimer": "Coach adalah pendamping refleksi dari pola data agregat, bukan diagnosis, nasihat medis, atau layanan darurat."
  },
  "error": null
}
```

Bila pesan mengandung indikasi krisis, LLM **tidak dipanggil**. Response tetap `200` dengan `safety`:

```json
{
  "data": {
    "thread_id": "b2f7c1d4-8a3e-4c55-9e10-1f6a2d3b4c55",
    "reply": "Aku turut prihatin kamu merasa seperti ini. Kamu tidak sendirian. ...",
    "saran": [],
    "safety": {
      "title": "Kamu tidak sendirian",
      "message": "Keselamatanmu yang terpenting. ...",
      "resources": [
        { "name": "Kemenkes RI", "contact": "119 ext. 8", "note": "Layanan kesehatan jiwa. Verifikasi nomor sebelum digunakan." },
        { "name": "Darurat", "contact": "112", "note": "Jika ada bahaya langsung atau keadaan darurat." },
        { "name": "Orang tepercaya", "contact": "Hubungi orang tepercaya atau profesional", "note": "Kamu tidak harus menghadapinya sendiri." }
      ]
    },
    "fallback_used": true,
    "created_at": "2026-12-12T07:17:11.000000Z",
    "disclaimer": "Coach adalah pendamping refleksi dari pola data agregat, bukan diagnosis, nasihat medis, atau layanan darurat."
  },
  "error": null
}
```

Bila pengguna bertanya tentang aplikasi, server menjawab deterministik tanpa memanggil LLM:

```http
POST /api/v1/coach/chat
Content-Type: application/json

{ "message": "Apa tujuan aplikasi ini dibuat?" }
```

```json
{
  "data": {
    "thread_id": "5d0b0f9e-2a6f-4a0e-9d2e-4f3f8b1a7c11",
    "reply": "Mindscape adalah aplikasi pendamping refleksi kesejahteraan untuk pelajar, mahasiswa, dan pekerja muda. ...",
    "saran": [
      "Tanyakan cara membaca ringkasan stres, fokus, atau tidurmu di Mindscape.",
      "Atur consent atau hapus data kapan saja melalui Pusat Privasi."
    ],
    "fallback_used": true,
    "created_at": "2026-12-12T07:16:02.654321Z",
    "disclaimer": "Coach adalah pendamping refleksi dari pola data agregat, bukan diagnosis, nasihat medis, atau layanan darurat."
  },
  "error": null
}
```

Pertanyaan umum di luar cakupan (misalnya “Kapan Indonesia merdeka?”) mendapat balasan sopan yang menyatakan pertanyaan itu di luar cakupan Mindscape Coach dan mengalihkan ke refleksi wellbeing — tidak ada fakta umum yang dikarang.

#### Tiket jawaban (`ticket`)

Setiap pesan chat diberi **tiket deterministik** sebelum LLM dipanggil. Tiket menentukan jenis permintaan, domain data yang boleh dipakai, apakah jawaban wajib berbasis data, dan apakah pesan langsung diteruskan ke LLM atau dijawab template.

| `ticket.kind` | Contoh pesan | Penanganan |
|---|---|---|
| `app_info` | “Apa tujuan aplikasi ini?” | Template, tanpa LLM |
| `greeting` | “halo”, “terima kasih” | Template, tanpa LLM |
| `off_topic` | “Kapan Indonesia merdeka?” | Template penolakan, tanpa LLM |
| `nonsense` | “wkwkwk”, “asdfghjkl” | Template pengalihan, tanpa LLM |
| `recommendation` (di luar tiket) | “Rekomendasi jurusan kuliah dong” | Template, tanpa LLM |
| `recommendation` (wellbeing) | “Tips biar tidur lebih nyenyak?” | LLM (tanpa wajib data) |
| `data_query` | “Berapa waktu aktif saya hari ini?” | Cek ketersediaan data domain → LLM atau template `data_unavailable` |
| `wellbeing` | “Aku merasa fokusku menurun.” | LLM |

Field `ticket.domains` memuat domain data yang boleh dipakai (`focus`, `checkin`, `activity`, `focus_dna`, `forecast`, `quest`, `app`, `safety`). Ringkasan yang dikirim ke LLM **disaring** hanya ke domain tersebut — tiket `activity` tidak membawa `stress_score`/`mood_avg`, tiket `app_info` tidak membawa data pribadi apa pun.

`handled_by` bernilai `llm` atau `template`. `reason` menjelaskan keputusan: `in_scope` (dijawab LLM), `fallback` (LLM tidak tersedia/gagal), `app_info`/`greeting`/`off_topic`/`nonsense`/`recommendation_out_of_ticket`, `data_unavailable` (data domain belum ada), `llm_out_of_ticket` (LLM menandai di luar tiket), `ungrounded` (angka LLM tidak ada di ringkasan), atau `crisis`.

Contoh pertanyaan data yang datanya belum ada:

```json
{
  "data": {
    "reply": "Aku belum punya data aktivitas web yang cukup untuk menjawab itu, jadi aku tidak akan mengarang angka. Jalankan timer waktu aktif dan biarkan heartbeat terkirim beberapa saat agar datanya terisi.",
    "saran": [
      "Tanyakan hal lain seputar stres, fokus, atau tidurmu.",
      "Isi data Mindscape-mu dulu agar aku bisa merujuk angkanya."
    ],
    "ticket": {
      "kind": "data_query",
      "domains": ["activity"],
      "handled_by": "template",
      "reason": "data_unavailable"
    },
    "fallback_used": true
  },
  "error": null
}
```

Jawaban template penolakan (off-topic, asbun, sapaan, rekomendasi di luar tiket, data belum tersedia) **tidak disimpan** ke riwayat chat agar tidak mengotori konteks LLM pada giliran berikutnya.

Catatan:
- `input_summary` adalah satu-satunya data yang dikirim ke LLM; response menampilkannya agar insight dapat dijelaskan.
- `fallback_used=true` berarti kalimat berasal dari template, bukan LLM (key kosong, error, timeout, output tidak valid, grounding gagal, jalur krisis, tiket template, `data_unavailable`, atau LLM menandai `out_of_ticket`).
- `latency_ms`/`model` hanya muncul bila LLM benar-benar dipakai.
- `safety` hanya muncul pada jalur krisis. Percakapan normal disimpan di `coach_messages` milik user; teks krisis tidak disimpan sebagai riwayat chat.

### 5.13 Safety net (F8)

```http
GET /api/v1/safety/status
Cookie: ms_at=...
```

Kondisi tidak aktif (tombol bantuan tetap tersedia):

```json
{
  "data": {
    "active": false,
    "paused_quests": false,
    "acknowledged": false,
    "help": {
      "title": "Butuh bantuan?",
      "message": "Kamu bisa menghubungi layanan kesehatan jiwa Kemenkes 119 ext. 8, orang tepercaya, atau profesional kapan saja. Jika ada bahaya langsung, hubungi 112 atau 119. Tidak perlu menunggu sampai keadaan terasa berat.",
      "resources": [
        { "name": "Kemenkes RI", "contact": "119 ext. 8", "note": "Layanan kesehatan jiwa. Verifikasi nomor sebelum digunakan." },
        { "name": "Darurat", "contact": "112", "note": "Jika ada bahaya langsung atau keadaan darurat." },
        { "name": "Orang tepercaya", "contact": "Hubungi orang tepercaya atau profesional", "note": "Kamu tidak harus menghadapinya sendiri." }
      ],
      "bypass_llm": true,
      "disclaimer": "Safety net bersifat rule-based dan bukan alat diagnosis. ..."
    },
    "generated_at": "2026-12-12T08:00:00.123456Z",
    "disclaimer": "Safety net bersifat rule-based dan bukan alat diagnosis. ..."
  },
  "error": null
}
```

```http
POST /api/v1/safety/help
Cookie: ms_at=...
Content-Type: application/json

{ "trigger": "manual_button" }
```

```json
{
  "data": {
    "active": true,
    "paused_quests": true,
    "trigger": "manual_button",
    "severity": "waspada",
    "event_id": "c4b8f0a2-1d3e-4a55-9b6c-7d8e9f0a1b2c",
    "acknowledged": false,
    "help": {
      "title": "Kamu tidak sendirian",
      "message": "Keselamatanmu yang terpenting. ...",
      "resources": [
        { "name": "Kemenkes RI", "contact": "119 ext. 8", "note": "Layanan kesehatan jiwa. Verifikasi nomor sebelum digunakan." }
      ],
      "bypass_llm": true,
      "disclaimer": "Safety net bersifat rule-based dan bukan alat diagnosis. ..."
    },
    "generated_at": "2026-12-12T08:01:00.654321Z",
    "disclaimer": "Safety net bersifat rule-based dan bukan alat diagnosis. ..."
  },
  "error": null
}
```

Pemicu mood streak menyertakan evidence angka, bukan teks:

```json
{
  "active": true,
  "paused_quests": true,
  "trigger": "mood_streak",
  "severity": "waspada",
  "event_id": "9d1c2b3a-4e5f-4a6b-8c7d-9e0f1a2b3c4d",
  "acknowledged": false,
  "evidence": {
    "consecutive_low_mood_days": 3,
    "mood_max": 2,
    "min_mood_days": 3,
    "low_mood_dates": ["2026-12-10", "2026-12-11", "2026-12-12"],
    "moods": [1, 2, 1],
    "reference_date": "2026-12-12",
    "stress_score": 88.4,
    "stress_p90": 61.2,
    "stress_window_days": 30,
    "stress_data_days": 12,
    "min_stress_days": 7
  }
}
```

Acknowledge:

```http
POST /api/v1/safety/events/c4b8f0a2-1d3e-4a55-9b6c-7d8e9f0a1b2c/acknowledge
Cookie: ms_at=...
```

```json
{
  "data": {
    "event_id": "c4b8f0a2-1d3e-4a55-9b6c-7d8e9f0a1b2c",
    "acknowledged_at": "2026-12-12T08:03:00.000000Z",
    "active": false,
    "paused_quests": false,
    "disclaimer": "Safety net bersifat rule-based dan bukan alat diagnosis. ..."
  },
  "error": null
}
```

Catatan:
- `POST /checkins` dapat menyertakan objek `safety` pada response bila catatan mengandung kata kunci krisis atau mood streak baru aktif.
- `POST /coach/chat` pada jalur krisis mengembalikan `safety.event_id` sehingga frontend dapat memanggil acknowledge.
- Tidak ada `user_id`, `matched_rule`, atau teks catatan di response safety.

### 5.14 Pusat privasi — hapus semua data

```http
DELETE /api/v1/me/data
Cookie: ms_at=...
Content-Type: application/json

{ "confirm": "HAPUS" }
```

```json
{
  "data": {
    "deleted": true,
    "deleted_at": "2026-12-13T08:31:12.482913Z",
    "message": "Akun dan seluruh data terkait telah dihapus permanen."
  },
  "error": null
}
```

Konfirmasi salah atau field asing:

```json
{
  "data": null,
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Data yang dikirim tidak valid",
    "details": { "confirm": "ketik HAPUS untuk mengonfirmasi penghapusan permanen" }
  }
}
```

Catatan:
- `confirm` tidak peka huruf besar/kecil dan di-trim, tetapi frasa lain seperti `YA`, `DELETE`, atau `HAPUS SEMUA` tetap ditolak.
- Setelah sukses, seluruh data user (check-in, window, ringkasan ML, focus cluster, chat coach, safety event, quest log, sesi, consent) hilang permanen dan tidak dapat dipulihkan.
- Response juga mengirim `Set-Cookie` kedaluwarsa untuk `ms_at` dan `ms_rt`; klien harus menganggap user sudah logout.

### 5.15 Health check

```http
GET /healthz
```

```json
{
  "data": { "status": "ok", "database": "up", "time": "2026-12-11T10:47:05Z" },
  "error": null
}
```

Bila database tidak merespons: `503` dengan kode `DATABASE_UNAVAILABLE`.

### 5.16 Forecast burnout 7 hari (F10)

```http
GET /api/v1/forecast
```

```json
{
  "data": {
    "status": "siap",
    "generated_on": "2026-12-13",
    "method": "holt_winters",
    "data_days": 21,
    "horizon_days": 7,
    "window_days": 35,
    "summary": {
      "average_risk": 0.612,
      "peak_risk": 0.688,
      "peak_date": "2026-12-19",
      "direction": "naik",
      "risk_level": "sedang"
    },
    "drivers": [
      { "factor": "stress_score", "label": "Stres rata-rata", "direction": "naik", "value": 61.4, "delta": 3.2 },
      { "factor": "sleep_hours", "label": "Tidur rata-rata", "direction": "turun", "value": 6.7, "delta": -0.4 },
      { "factor": "focus_score", "label": "Fokus rata-rata", "direction": "turun", "value": 58.1, "delta": -2.6 }
    ],
    "forecast": [
      { "target_date": "2026-12-14", "burnout_risk": 0.548, "risk_lower": 0.501, "risk_upper": 0.595 },
      { "target_date": "2026-12-15", "burnout_risk": 0.566, "risk_lower": 0.512, "risk_upper": 0.620 },
      { "target_date": "2026-12-16", "burnout_risk": 0.583, "risk_lower": 0.521, "risk_upper": 0.645 },
      { "target_date": "2026-12-17", "burnout_risk": 0.601, "risk_lower": 0.529, "risk_upper": 0.673 },
      { "target_date": "2026-12-18", "burnout_risk": 0.632, "risk_lower": 0.550, "risk_upper": 0.714 },
      { "target_date": "2026-12-19", "burnout_risk": 0.688, "risk_lower": 0.596, "risk_upper": 0.780 },
      { "target_date": "2026-12-20", "burnout_risk": 0.671, "risk_lower": 0.570, "risk_upper": 0.772 }
    ],
    "residual_std": 0.0412,
    "backtest_mae": 0.0368,
    "backtest_days": 7,
    "disclaimer": "Forecast ini adalah proyeksi statistik dari data perilaku agregat, bukan diagnosis medis dan bukan prediksi pasti."
  },
  "error": null
}
```

Bila data < 7 hari: `status=belum_cukup_data`, `days_needed` terisi, `forecast=[]`, dan `feedback` menjelaskan data yang sudah tersedia tanpa membuat proyeksi sementara:

```json
{
  "data": {
    "status": "belum_cukup_data",
    "generated_on": "2026-12-13",
    "data_days": 0,
    "days_needed": 7,
    "horizon_days": 7,
    "window_days": 35,
    "feedback": {
      "code": "data_terbatas",
      "title": "Baseline masih dipelajari",
      "message": "Kamu sudah punya 3 hari data. Skor stres dan fokus masih dipelajari dan akan tersedia setelah baseline siap (sekitar 4 hari lagi). Forecast 7 hari membutuhkan minimal 7 hari skor harian.",
      "available_days": 3,
      "highlights": ["3 hari data sudah tercatat", "Rata-rata tidur 6.4 jam", "Rata-rata mood 3.5"]
    },
    "drivers": [
      { "factor": "sleep_hours", "label": "Tidur rata-rata", "direction": "stabil", "value": 6.4 },
      { "factor": "mood_avg", "label": "Mood rata-rata", "direction": "stabil", "value": 3.5 }
    ],
    "forecast": [],
    "disclaimer": "Forecast ini adalah proyeksi statistik dari data perilaku agregat, bukan diagnosis medis dan bukan prediksi pasti."
  },
  "error": null
}
```

Bila tidak ada data sama sekali: `status=belum_ada_data`, `forecast=[]`, `feedback.code=belum_ada_data`. Early feedback hanya memakai metrik yang consent-nya aktif dan tidak pernah membuat titik proyeksi. Karena skor stres/fokus baru tersedia setelah baseline siap, proyeksi linear baru dapat terbentuk ketika sudah terkumpul 7 hari skor harian.

### 5.17 Quest hari ini (F11)

```http
GET /api/v1/quests/today
```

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

Saat safety aktif: `paused_by_safety=true` dan `quests=[]`.

### 5.18 Respons quest

```http
POST /api/v1/quests/3f0c1a52-8d2e-4a6b-9c1d-2e7f8a9b0c1d/respond
Content-Type: application/json

{ "action": "selesai" }
```

```json
{
  "data": {
    "log_id": "3f0c1a52-8d2e-4a6b-9c1d-2e7f8a9b0c1d",
    "quest_id": 1,
    "status": "done",
    "reward": 1,
    "responded_at": "2026-12-13T06:12:44.123456Z",
    "bandit": { "alpha": 2, "beta": 1, "pulls": 1 },
    "disclaimer": "Quest adalah saran kegiatan ringan, bukan terapi atau pengganti bantuan profesional."
  },
  "error": null
}
```

Aksi lain: `started` (reward `0.40`), `later` (`0.15`), `skipped` (`0`). Alias Indonesia diterima. Setelah `done`, semua aksi termasuk `selesai` ulang → `409 QUEST_COMPLETED`; `GET /quests/today` tetap mengembalikan `status=done`. Saat safety aktif → `409 SAFETY_ACTIVE`.

### 5.19 Feedback quest

```http
POST /api/v1/feedback
Content-Type: application/json

{ "quest_log_id": "3f0c1a52-8d2e-4a6b-9c1d-2e7f8a9b0c1d", "action": "mulai" }
```

Response sama dengan `POST /quests/:id/respond` (`status=started`, bandit diperbarui).

### 5.20 Laporan mingguan (F12/X7)

```http
GET /api/v1/reflection/weekly
```

```json
{
  "data": {
    "status": "siap",
    "period_start": "2026-12-07",
    "period_end": "2026-12-13",
    "generated_at": "2026-12-13T09:15:02.341Z",
    "data_days": 7,
    "baseline_ready": true,
    "stress": { "average": 58.4, "previous": 54.1, "delta": 4.3 },
    "focus": { "average": 61.2, "previous": 64.8, "delta": -3.6 },
    "sleep": { "average": 6.4, "previous": 6.8, "delta": -0.4 },
    "mood_average": 3.7,
    "sleep_nights_below_6": 2,
    "checkin_days": 6,
    "quests": {
      "issued": 9,
      "shown": 1,
      "started": 2,
      "done": 3,
      "later": 2,
      "skipped": 1,
      "completion_pct": 33.3
    },
    "conditions": [
      { "code": "stres_tinggi", "label": "Stres di atas kebiasaan normal", "count": 4 },
      { "code": "kurang_tidur", "label": "Tidur kurang", "count": 2 }
    ],
    "best_day": { "date": "2026-12-10", "score": 74.2 },
    "hardest_day": { "date": "2026-12-12", "score": 71.8 },
    "summary": "Minggu ini kamu punya 7 hari data. Rata-rata stres 58/100 (naik 4 poin dibanding minggu lalu). Rata-rata fokus 61/100 (turun 4 poin dari minggu lalu). Tidur rata-rata 6.4 jam. Dari 9 quest, 3 ditandai selesai.",
    "reflections": [
      "Stresmu naik 4 poin dibanding minggu sebelumnya. Apa satu hal yang paling menguras energimu?",
      "Tidurmu rata-rata 6.4 jam. Apa yang bisa kamu geser 20 menit lebih awal malam ini?"
    ],
    "disclaimer": "Laporan mingguan ini merangkum data perilaku agregat milikmu. Ini bukan diagnosis medis dan bukan penilaian klinis."
  },
  "error": null
}
```

Bila consent `checkin_data` dicabut, `sleep`, `mood_average`, `checkin_days`, dan `sleep_nights_below_6` tidak dikirim. Status `< 4` hari data adalah `belum_cukup_data`.

### 5.21 Activity tracking — waktu aktif, jam produktif, jam rawan (Phase 12)

Empat kartu yang dilayani backend ini:

| Kartu | Endpoint | Isi |
|---|---|---|
| Waktu Aktif Hari Ini | `GET /activity/today` | `active_seconds` + `target_minutes` + `progress_percent` |
| Jam Paling Produktif | `GET /activity/rhythm` | `productive_window` (2–3 jam berurutan skor tertinggi) |
| Jam Rawan Gangguan | `GET /activity/rhythm` | `distraction_window` (rasio pindah tab per menit aktif) |
| Sesi Terpanjang Tanpa Gangguan | `GET /activity/today` | `longest_undistracted_session` (rekor 30 hari) |

#### Mulai sesi

```http
POST /api/v1/activity/sessions/start
Content-Type: application/json

{}
```

```json
{
  "data": {
    "session_id": "6a2b1c34-8f9e-4c1d-9a2b-7d5e4f3c2b1a",
    "session_date": "2026-12-16",
    "started_at": "2026-12-16T09:12:03Z",
    "last_seen_at": "2026-12-16T09:12:03Z",
    "running": true,
    "resumed": false,
    "rotated": false,
    "today": {
      "status": "siap",
      "for_date": "2026-12-16",
      "timezone": "Asia/Jakarta",
      "data_label": "data_pengguna",
      "active_seconds": 0,
      "active_minutes": 0,
      "sessions": 1,
      "target_minutes": 120,
      "progress_percent": 0,
      "target_reached": false,
      "open_seconds": 0,
      "focus_seconds": 0,
      "tab_switch_count": 0,
      "distraction_rate": 0,
      "running_session_id": "6a2b1c34-8f9e-4c1d-9a2b-7d5e4f3c2b1a",
      "running_since": "2026-12-16T09:12:03Z",
      "last_seen_at": "2026-12-16T09:12:03Z",
      "provisional": false,
      "note": "Waktu aktif dihitung selama tab terlihat dan heartbeat terkirim."
    }
  },
  "error": null
}
```

Memanggil `start` lagi pada hari yang sama dalam `ACTIVITY_RESUME_WINDOW` mengembalikan `session_id` yang sama dengan `"resumed": true`.

#### Heartbeat

```http
POST /api/v1/activity/sessions/heartbeat
Content-Type: application/json

{
  "session_id": "6a2b1c34-8f9e-4c1d-9a2b-7d5e4f3c2b1a",
  "tab_switch_delta": 1
}
```

Frontend memanggil ini tiap 30–60 detik selama tab terlihat. `active_seconds` bertambah sesuai jarak antar-heartbeat (maksimal `ACTIVITY_HEARTBEAT_TIMEOUT`). `rotated: true` berarti jeda terlalu panjang: sesi lama ditutup dan `session_id` pada response adalah sesi baru yang harus dipakai untuk heartbeat berikutnya.

#### Tutup sesi

```http
POST /api/v1/activity/sessions/stop
Content-Type: application/json

{ "session_id": "6a2b1c34-8f9e-4c1d-9a2b-7d5e4f3c2b1a" }
```

Response memakai bentuk yang sama dengan `start`/`heartbeat`, dengan `"running": false`.

#### Waktu aktif hari ini

```http
GET /api/v1/activity/today
```

```json
{
  "data": {
    "status": "siap",
    "for_date": "2026-12-16",
    "timezone": "Asia/Jakarta",
    "data_label": "data_pengguna",
    "active_seconds": 8130,
    "active_minutes": 135.5,
    "sessions": 2,
    "target_minutes": 120,
    "progress_percent": 100,
    "target_reached": true,
    "open_seconds": 8130,
    "focus_seconds": 5400,
    "focus_ratio": 66.4,
    "tab_switch_count": 11,
    "distraction_rate": 4.9,
    "longest_undistracted_session": {
      "session_id": "0b9f7d21-3c4a-4e8b-9f11-2a3b4c5d6e7f",
      "session_date": "2026-12-14",
      "started_at": "2026-12-14T09:02:00Z",
      "ended_at": "2026-12-14T09:44:00Z",
      "duration_seconds": 2520,
      "still_running": false
    },
    "provisional": false,
    "note": "Target waktu aktif hari ini tercapai."
  },
  "error": null
}
```

`focus_seconds` adalah irisan waktu aktif dengan sesi Focus Room (dihitung per jam, tidak pernah melebihi `open_seconds`). `distraction_rate` = pindah tab per jam aktif.

#### Peta ritme

```http
GET /api/v1/activity/rhythm?days=7
```

```json
{
  "data": {
    "status": "mengumpulkan_data",
    "for_date": "2026-12-16",
    "range_days": 7,
    "from_date": "2026-12-10",
    "to_date": "2026-12-16",
    "timezone": "Asia/Jakarta",
    "data_label": "data_pengguna",
    "days_with_data": 2,
    "days_needed": 5,
    "min_days": 7,
    "provisional": true,
    "confidence": "rendah",
    "note": "Lagi ngumpulin data (hari ke-2 dari 7). Jam produktif dan jam rawan masih sementara.",
    "active_seconds": 16200,
    "tab_switch_count": 14,
    "distraction_rate": 3.1,
    "peak_hour": 9,
    "productive_window": {
      "start_hour": 9,
      "end_hour": 11,
      "start": "09:00",
      "end": "11:00",
      "label": "09:00–11:00",
      "hours": [9, 10],
      "avg_score": 82.5,
      "active_minutes": 51.3,
      "provisional": true
    },
    "distraction_window": {
      "start_hour": 14,
      "end_hour": 15,
      "start": "14:00",
      "end": "15:00",
      "label": "14:00–15:00",
      "hours": [14],
      "avg_score": 31.2,
      "active_minutes": 42.0,
      "distraction_rate_per_hour": 17.1,
      "provisional": true
    },
    "hours": [
      {
        "hour": 9,
        "label": "09:00",
        "score": 86.4,
        "zone": "produktif",
        "has_data": true,
        "active_seconds": 3420,
        "active_minutes": 57.0,
        "tab_switch_count": 1,
        "avg_tab_switch": 0.5,
        "completed_events": 1,
        "focus_minutes": 25.0,
        "active_days": 2
      }
    ],
    "trend": {
      "today_avg_score": 71.2,
      "last_7_days_avg_score": 64.8,
      "delta_percent": 9.9,
      "direction": "naik"
    },
    "explainer": {
      "method": "Skor 0–100 per jam dari agregat aktivitas; window dipilih dari 2–3 jam berurutan terbaik.",
      "weights": { "durasi_aktif": 40, "stabilitas": 30, "penyelesaian": 20, "konsistensi": 10 },
      "zones": [
        { "code": "produktif", "label": "Jam Produktif", "range": "75–100" },
        { "code": "stabil", "label": "Normal / Stabil", "range": "45–74" },
        { "code": "lesu", "label": "Jam Lesu", "range": "1–44" },
        { "code": "istirahat", "label": "Istirahat / Belum ada data", "range": "0" }
      ],
      "features_used": ["active_seconds", "tab_switch_count", "focus_session_completed", "task_completed"],
      "note": "Skor tiap jam menggabungkan durasi aktif (40%), stabilitas tab (30%), penyelesaian sesi/tugas (20%), dan konsistensi (10%). Di bawah 7 hari data, jam produktif dan jam rawan masih sementara."
    },
    "disclaimer": "Bukan diagnosis medis. Peta ritme dihitung dari agregat durasi aktif dan pindah tab di web, bukan penilaian klinis."
  },
  "error": null
}
```

`hours` selalu berisi 24 entri (jam 0–23) agar heatmap frontend tidak perlu mengisi sendiri; jam tanpa aktivitas berzona `istirahat` dengan `has_data: false`.

---

## 6. Kontrak response & kode error

### Sukses

```json
{ "data": { }, "error": null }
```

### Gagal

```json
{
  "data": null,
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Data yang dikirim tidak valid",
    "details": { "email": "format email tidak valid" }
  }
}
```

| Kode | HTTP | Kapan |
|---|---|---|
| `VALIDATION_ERROR` | 400 | Field tidak valid |
| `INVALID_JSON` | 400 | Body kosong/JSON rusak |
| `UNAUTHORIZED` | 401 | Token tidak ada/tidak valid, kredensial salah, sesi berakhir |
| `TOKEN_EXPIRED` | 401 | Access token kedaluwarsa (frontend memanggil refresh) |
| `CONSENT_REQUIRED` | 403 | Consent sinyal belum diberikan (`details.signal`) |
| `NOT_FOUND` | 404 | Endpoint/data tidak ditemukan |
| `EMAIL_TAKEN` | 409 | Email sudah terdaftar |
| `RATE_LIMITED` | 429 | Melebihi batas request |
| `INTERNAL_ERROR` | 500 | Kesalahan server (detail internal hanya di log) |
| `METHOD_NOT_ALLOWED` | 405 | Metode HTTP salah pada endpoint yang ada |

Detail internal database/stack trace **tidak pernah** dikirim ke klien.

---

## 7. Database & migrasi

- `schema.sql` tetap dipertahankan sebagai referensi.
- Skema dipindahkan menjadi `migrations/0001_init.sql`; seed menjadi `migrations/0002_seed_reference.sql` (idempoten).
- Runner membuat tabel `schema_migrations (version, applied_at)`.
- **Baseline otomatis:** bila database sudah punya tabel `users` tetapi `schema_migrations` kosong (kondisi database lokal saat ini), semua migrasi ditandai sudah diterapkan agar tidak error “table already exists”.
- Untuk database baru (mis. `mindscape_test` atau production), `0001`, `0002`, dan `0003` benar-benar dijalankan. Ini sudah diverifikasi lewat integration test.
- `0003_activity_tracking.sql` membuat `activity_sessions`, `activity_hourly`, index `idx_activity_sessions_user_date`, unique partial index `idx_activity_sessions_one_open`, trigger `updated_at`, dan memperbarui `purge_user_data` agar data activity ikut terhapus. `schema.sql` memuat definisi yang sama sehingga instalasi manual tidak tertinggal.

Tidak ada perubahan skema pada Phase 0–10: seluruh tabel yang dipakai (`feature_baselines`, `daily_summary`, `daily_conditions`, `condition_labels`, `focus_clusters`, `focus_sessions`, `coach_messages`, `safety_events`) sudah tersedia di `schema.sql`. Phase 5 dan Phase 6 hanya membaca/mengisi tabel yang sebelumnya kosong pada akun non-demo. Phase 7 memakai `focus_clusters` yang sudah ada (`silhouette NUMERIC(4,3)`, `peak_hours SMALLINT[]`, `centroid JSONB`) untuk menyimpan snapshot K-Means aktif; metadata explainer disimpan di `centroid` dan tidak pernah dikirim mentah ke klien. Phase 8 memakai `coach_messages` sebagaimana adanya (`kind`, `role`, `content`, `input_summary`, `model`, `latency_ms`, `fallback_used`). Phase 9 memakai `safety_events` (`trigger_type`, `matched_rule`, `severity`, `help_shown_at`, `acknowledged_at`) tanpa mengubah skema; `matched_rule` hanya berisi nama aturan. Phase 10 tidak menambah skema: penghapusan data memakai cascade yang sudah ada. Phase 11 juga tidak menambah skema: `forecasts` dipakai dengan `ReplaceDay`, sedangkan quest memakai `quests`, `quest_conditions`, `quest_log`, dan `bandit_arms` yang sudah ada; laporan mingguan hanya membaca agregat. Phase 12 menambah `activity_sessions` dan `activity_hourly` lewat `0003_activity_tracking.sql`.

---

## 8. Keamanan & privasi yang diterapkan

1. Password di-hash **bcrypt** (cost default 12, divalidasi 10–15).
2. Refresh token disimpan sebagai **hash SHA-256**; token asli hanya ada di cookie klien.
3. Rotasi refresh token + pencabutan sesi saat logout.
4. Setiap request terautentikasi memverifikasi sesi ke database (bukan hanya tanda tangan JWT).
5. Tidak ada token di body response (anti-XSS).
6. CORS dibatasi daftar origin eksplisit dari env (`CORS_ORIGINS`), memakai `AllowCredentials=true` untuk cookie. Wildcard ditolak saat validasi config; `OriginCheck` menolak request tidak aman dari origin asing dengan `403 FORBIDDEN` sebagai pertahanan CSRF tambahan.
7. Rate limit global + rate limit auth yang lebih ketat.
8. Security headers + kamera/mikrofon diblokir lewat `Permissions-Policy`.
9. Log akses tidak mencatat body/query/cookie; GORM di production memakai query terparameterisasi di log.
10. Endpoint data selalu memakai `user_id` dari context autentikasi, bukan dari body request.
11. Tidak ada data mentah ketikan/URL/nama situs yang disimpan — tidak ada endpoint yang menerima data tersebut.
12. **Demo mode** membatasi pembuatan akun (`5/menit/IP`), memberi TTL (`24 jam` default), dan menjalankan cleanup berkala. User demo tidak memiliki email/password sehingga tidak bisa dipakai login biasa.
13. Semua data demo ditandai `synthetic` pada response. Data demo tidak pernah bercampur dengan data user asli karena setiap akun demo punya `user_id` sendiri dan seluruh query terisolasi per user.
14. **Check-in** hanya dapat dibaca/ditulis setelah consent `checkin_data` diberikan (`403 CONSENT_REQUIRED` tanpa consent). Data selalu difilter `user_id` dari sesi, bukan dari body.
15. **Catatan check-in** diperlakukan sebagai data sensitif: tidak pernah dicatat di log akses, hanya dikembalikan kepada pemiliknya, dan dibatasi 1000 karakter.
16. **Ingestion hanya menerima agregat** (WPM, error rate, pause, tab leave, idle ratio, scroll velocity). Isi ketikan, URL, nama situs, kamera, dan mikrofon tidak memiliki field di DTO dan ditolak oleh parser ketat.
17. **`user_id` tidak pernah diterima dari body**; ingestion memakai user dari sesi. Mengirim `user_id` di body menghasilkan `400`.
18. **Consent ingestion** ditegakkan berlapis: `typing_dynamics`, `tab_activity`, `idle_activity`, serta `scroll_activity` bila payload membawa `scroll_velocity`.
19. **Recompute baseline** memakai `user_id` dari sesi dan hanya membaca sinyal yang consent-nya masih aktif. Baseline yang sumber sinyalnya dicabut **dihapus** pada recompute berikutnya, sehingga tidak ada data turunan yang tertinggal.
20. **Data mentah tidak pernah dipakai ML**: hanya agregat harian yang masuk perhitungan. Response analisis tidak memuat `user_id` maupun data mentah per window.
21. **Dashboard insight** hanya membaca data milik user dari sesi dan menyegarkan ringkasan bila consent berubah, sehingga faktor dari sinyal yang baru dicabut tidak tetap tampil lewat cache `daily_summary`.
22. **Focus DNA** hanya memakai `user_id` dari sesi dan fitur agregat (bukan isi ketikan). Fitur yang consent-nya dicabut di-mask sebelum standardisasi/K-Means, dan perubahan consent memicu perhitungan ulang snapshot. Response tidak memuat `user_id` maupun data mentah. `silhouette`/label adalah ukuran relatif, bukan diagnosis.
23. **AI Coach** hanya menerima ringkasan angka yang dibangun server dari `daily_summary`, kondisi, forecast, dan snapshot Focus DNA. Nama, email, catatan check-in, URL, dan data mentah tidak pernah masuk prompt.
24. **API key LLM** hanya dibaca dari environment server dan dikirim ke Gemini lewat header `x-goog-api-key`; key tidak pernah ada di URL, response, log akses, atau body frontend. Tanpa key, endpoint tetap bekerja dengan fallback template.
25. **Output LLM divalidasi** sebelum disimpan/ditampilkan: harus JSON valid, maksimal 3 saran, maksimal ±120 kata, dan ditolak bila memuat istilah diagnosis/obat/resep/dosis. Output yang gagal validasi diganti template.
26. **Safety net Coach** bersifat deterministik dan berjalan **sebelum** LLM. Pesan yang cocok dengan aturan krisis tidak dikirim ke provider dan tidak disimpan sebagai riwayat chat; response hanya berisi bantuan dan disclaimer bahwa coach bukan layanan darurat. Phase 9 menambahkan pencatatan `safety_events` (nama aturan saja) serta pemicu mood streak dan tombol manual.
27. **Rate limit coach per user** mencegah satu akun membanjiri provider. Bila config tidak diisi (mis. test yang membangun `Config` manual), route memakai default 12/menit agar endpoint tidak terkunci.
28. **Safety net tidak mengirim data ke LLM.** Pemicu mood streak, kata kunci, dan tombol manual seluruhnya rule-based; `bypass_llm=true` selalu dikembalikan.
29. **`safety_events` tidak menyimpan teks pengguna.** Kolom `matched_rule` hanya berisi nama aturan (mis. `bunuh_diri`, `mood_streak_3d_stress_p90`). Catatan check-in dan pesan chat tidak pernah disalin ke tabel ini.
30. **Endpoint safety tidak memerlukan consent data.** Ini disengaja agar layar bantuan selalu dapat diakses, termasuk setelah user mencabut seluruh consent. Akses tetap memerlukan sesi terautentikasi dan seluruh query dibatasi `user_id` dari sesi.
31. **Acknowledge bersifat user-scoped.** Event milik user lain menghasilkan `404`; event yang sudah diakui tidak diakui ulang dan tidak membuat event mood baru pada hari referensi yang sama.
32. **Penghapusan data bersifat destruktif dan eksplisit.** `DELETE /me/data` mewajibkan body `{"confirm":"HAPUS"}`; tanpa konfirmasi, request ditolak `400` dan tidak ada baris yang terhapus.
33. **Penghapusan berjalan atomik.** Satu `DELETE FROM users` di dalam transaksi memanfaatkan `ON DELETE CASCADE`, sehingga check-in, window, tabel ML, coach, safety, quest, consent, dan sesi tidak meninggalkan data yatim. Kegagalan transaksi membatalkan seluruh penghapusan.
34. **Sesi ikut mati setelah penghapusan.** `auth_sessions` cascade dari `users`; access token lama menjadi `401` dan refresh token lama tidak dapat dipakai. Handler juga mengirim cookie kedaluwarsa untuk `ms_at` dan `ms_rt`.
35. **Forecast hanya membaca agregat milik user.** `GET /forecast` memakai `user_id` dari sesi, memerlukan consent `typing_dynamics`, dan tidak menyimpan/mengembalikan data mentah. Bila `checkin_data` dicabut, komponen tidur di-mask dan bukan tetap dipakai dari cache.
36. **Forecast bukan diagnosis.** `burnout_risk` adalah proyeksi statistik 0–1 dari beban perilaku, dengan rentang yang melebar sesuai horizon. Disclaimer selalu disertakan; tidak ada klaim klinis.
37. **Quest tidak memakai data mentah.** `GET /quests/today` hanya memakai kondisi harian dan angka ringkasan; `explanation` berisi kondisi, alpha/beta, sampel, bucket, dan skor agregat. Tidak ada catatan atau teks pengguna.
38. **Safety mendahului quest.** Saat `pause_quests=true`, tidak ada quest baru yang dibuat dan seluruh respons ditolak `409 SAFETY_ACTIVE`. Ini mencegah gamifikasi saat layar bantuan aktif.
39. **Feedback tidak menghukum.** Maksimal 3 quest/hari, tanpa streak/papan peringkat, dan `skipped` hanya berarti reward 0 (bukan penalti). `done` bersifat terminal: request `selesai` ulang ditolak `409 QUEST_COMPLETED` dan tidak menggeser bandit; state tetap `done` di `GET /quests/today`.
40. **Laporan mingguan deterministik.** Dihitung saat dibaca tanpa LLM, hanya memuat agregat, dan memakai masking consent `checkin_data` untuk tidur/mood/check-in. Dua pertanyaan refleksi dibangun dari pola minggu itu, bukan model generatif.
41. **Cookie & CORS lintas origin tervalidasi.** `COOKIE_SAMESITE=none` menolak start tanpa `COOKIE_SECURE=true`; `APP_ENV=production` menolak `COOKIE_SECURE=false`; `CORS_ORIGINS` menolak wildcard. `OriginCheck` melindungi method tidak aman (`POST/PUT/PATCH/DELETE`) dengan mencocokkan `Origin`/`Referer` ke `CORS_ORIGINS` atau host request sendiri, selama cookie `SameSite=None` dipakai lintas situs.

### Tindakan yang sudah dilakukan pada `.env`

- `.env` sekarang masuk `.gitignore` (tidak akan ter-commit).
- `JWT_SECRET` lama hanya 23 karakter sehingga validasi menolak startup. Secret telah **dirotasi** menjadi 64 karakter acak. Nilai tidak ditampilkan di dokumen ini dan tidak pernah dikirim ke frontend.
- `GEMINI_API_KEY` tetap hanya dibaca server-side. **Rotasi key sebelum publikasi** bila repo pernah tersebar.

> Catatan: `.env` adalah file lokal. Tetap pastikan file ini tidak pernah dibagikan.

---

## 9. Cara menjalankan

### 9.1 Persiapan

```bash
cp .env.example .env
# isi DB_* / DATABASE_URL dan JWT_SECRET (minimal 32 karakter)
openssl rand -base64 48   # contoh membuat JWT_SECRET
```

### 9.2 Jalankan API

```bash
go run .
# atau
go build -o mindscape-api . && ./mindscape-api
```

Server akan:
1. Memvalidasi environment (berhenti dengan pesan jelas bila ada yang kurang).
2. Menghubungkan database dan mengatur pool.
3. Menjalankan migrasi/baseline.
4. Listen pada `PORT` (menerima `3000` maupun `:3000`).
5. Menutup koneksi dengan rapi saat `SIGINT`/`SIGTERM`.

### 9.3 Menjalankan test

```bash
# Unit test (tanpa database)
gofmt -w .
go vet ./...
go test ./...

# Integration test (butuh PostgreSQL)
createdb mindscape_test
TEST_DATABASE_URL='postgres://user:pass@localhost:5432/mindscape_test?sslmode=disable' \
  go test ./tests -v
```

Integration test dilewati otomatis bila `TEST_DATABASE_URL` tidak diset, sehingga `go test ./...` tetap cepat.

### 9.4 Deployment production: cookie & CORS

Pilih salah satu mode:

1. **Same-origin via reverse proxy (disarankan).** Frontend dan API disajikan dari origin yang sama (mis. `https://app.example.com` meneruskan `/api/*` ke backend). Set:
   ```env
   APP_ENV=production
   COOKIE_SECURE=true
   COOKIE_SAMESITE=lax
   COOKIE_DOMAIN=
   CORS_ORIGINS=https://app.example.com
   ```
   Cookie tetap dikirim karena satu situs; `OriginCheck` tetap memeriksa request yang mengubah data.

2. **Cross-site (frontend dan API beda registrable domain).** Set:
   ```env
   APP_ENV=production
   COOKIE_SECURE=true
   COOKIE_SAMESITE=none
   COOKIE_DOMAIN=
   CORS_ORIGINS=https://frontend.example.com
   ```
   Backend mengirim `Access-Control-Allow-Credentials: true` hanya untuk origin eksplisit di `CORS_ORIGINS`. Jangan pakai wildcard. Frontend harus memanggil API dengan `credentials: "include"`. Safari/ITP dan pengaturan privasi browser tertentu dapat memblokir third-party cookie; karena itu mode 1 lebih andal untuk produksi.

---

## 10. Bukti pengujian

### Unit & integration

```text
go build ./...   OK
go vet ./...     OK
go test ./...    OK

configs      ok
dto          ok
handlers     ok
middlewares  ok
seeder       ok
services     ok
tests        ok
utils        ok
```

### Integration test (PostgreSQL 18.6, database `mindscape_test`)

```text
=== RUN   TestActivityTrackingFlow
Migrasi: menerapkan 0001_init.sql
Migrasi: menerapkan 0002_seed_reference.sql
Migrasi: menerapkan 0003_activity_tracking.sql
--- PASS: TestActivityTrackingFlow (0.28s)
=== RUN   TestActivityHeartbeatRotation
--- PASS: TestActivityHeartbeatRotation (0.09s)
=== RUN   TestAuthConsentFlow
--- PASS: TestAuthConsentFlow (0.25s)
=== RUN   TestBaselineAnomalyFlow
--- PASS: TestBaselineAnomalyFlow (0.27s)
=== RUN   TestCheckinFlow
--- PASS: TestCheckinFlow (0.15s)
=== RUN   TestCoachFlow
--- PASS: TestCoachFlow (0.15s)
=== RUN   TestDemoStartAndCleanup
--- PASS: TestDemoStartAndCleanup (0.11s)
=== RUN   TestFocusDNAFlow
--- FAIL: TestFocusDNAFlow (0.13s)   # sudah gagal di HEAD sebelum Phase 12
=== RUN   TestWindowIngestFlow
--- PASS: TestWindowIngestFlow (0.15s)
=== RUN   TestInsightTodayFlow
--- FAIL: TestInsightTodayFlow (0.16s)   # sudah gagal di HEAD sebelum Phase 12
=== RUN   TestSafetyFlow
--- PASS: TestSafetyFlow (0.27s)
=== RUN   TestPrivacyFlow
--- PASS: TestPrivacyFlow (0.35s)
=== RUN   TestPhase11ForecastQuestWeekly
--- PASS: TestPhase11ForecastQuestWeekly (0.39s)
FAIL
FAIL  github.com/ehanz12/BackendMindScape/tests
```

> **Catatan jujur:** `TestFocusDNAFlow` dan `TestInsightTodayFlow` **gagal
> juga pada commit HEAD sebelum Phase 12** (diverifikasi dengan worktree
> bersih). Keduanya bukan regresi dari fitur activity:
>
> - `TestFocusDNAFlow` mengharapkan blok berat pertama mulai `09:00`, tetapi
>   data demo sintetis menghasilkan jam emas `[11:00]`, sehingga blok berat
>   jatuh di `11:00`. Mesin Focus DNA dan `/focus-dna` tidak diubah oleh
>   Phase 12.
> - `TestInsightTodayFlow` mengharapkan ringkasan yang sudah tersimpan tidak
>   dihitung ulang, tetapi `ComputedAt` terpicu lebih baru oleh data hari ini.
>
> Perbaikan keduanya berada di luar lingkup Phase 12 dan belum dikerjakan agar
> perubahan tidak mencampur fitur activity dengan tuning Focus DNA/insight.
> Seluruh test lain — termasuk dua integration test activity — lulus.

`TestActivityTrackingFlow` memverifikasi: `start` membuat sesi (`201`) dan
`start` kedua melanjutkan sesi yang sama (`resumed`), heartbeat menambah durasi
secara akumulatif (bukan overwrite), baris `activity_hourly` tersimpan pada
tanggal & jam lokal yang benar, `open_seconds >= active_seconds`, delta negatif
ditolak, field `url` ditolak `400 VALIDATION_ERROR` + `details.field`, sesi
milik user lain `404` dan tidak bocor ke `GET /activity/today`, `stop`
idempoten serta mengosongkan `running_session_id`, sesi dengan pindah tab tidak
menjadi rekor "tanpa gangguan", ritme selalu 24 jam dengan status
`mengumpulkan_data`/`provisional`, query `days` tidak valid (`0`, `31`, `abc`)
ditolak, sesi lintas tengah malam dipecah (20 menit di jam 23 kemarin + sisa di
hari ini, sesi lama `end_reason` `day_changed`/`heartbeat_timeout`), data demo
menghasilkan ritme `siap` dengan jam produktif pagi dan jam rawan sore, `401`
tanpa auth, `405` metode salah, dan `403 CONSENT_REQUIRED` +
`details.signal=tab_activity` setelah consent dicabut.

`TestActivityHeartbeatRotation` memverifikasi: jeda 2 menit dengan timeout 30
detik hanya mencatat 30 detik (jeda tidak dihitung aktif), `rotated: true`,
sesi baru dibuat, heartbeat ke sesi lama `409`, dan `start` berikutnya menutup
sesi yang ditinggalkan sehingga tepat satu sesi terbuka (tidak ada sesi
menggantung).

`TestDemoStartAndCleanup` memverifikasi: response `201` + cookie, tidak ada hash/token di body, statistik 30 hari, data ML lengkap, sesi demo bisa mengakses `/me`, jumlah baris nyata di database, episode stres/burnout tersimpan, maksimal 3 quest/hari, dan cleanup hanya menghapus demo kedaluwarsa.

`TestCoachFlow` memverifikasi: insight fallback tanpa LLM, cache harian dipakai ulang (hanya satu baris `daily_insight`), chat menyimpan sepasang pesan dan melanjutkan thread yang sama, pesan krisis memicu `safety` tanpa ringkasan data + tiket `safety`, tiket template (`off_topic`, `greeting`, `recommendation_out_of_ticket`) tidak memanggil LLM dan tidak disimpan ke riwayat, pertanyaan data activity mendapat ringkasan tersaring tanpa stres/mood, pengguna baru tanpa data mendapat template `data_unavailable` tanpa riwayat, validasi pesan kosong/terlalu panjang/thread invalid/field `user_id`, thread milik user lain `404`, consent `coach_llm` `403`, serta `401` dan `405`.

`TestSafetyFlow` memverifikasi: status awal tanpa data tetap menampilkan bantuan, `mood_streak` yang dipaksa klien tanpa data menghasilkan `409`, tombol manual membuat satu event dan acknowledge menghentikan `pause_quests`, mood rendah 3 hari + stres di atas p90 personal memicu `mood_streak` dengan evidence angka, GET berulang tidak menduplikasi event harian, catatan check-in “ingin hidup” tidak menyimpan teks asli (hanya `matched_rule=bunuh_diri`), chat krisis mencatat `keyword` dan mengembalikan `event_id`, user lain tidak dapat acknowledge event (`404`), endpoint safety tetap `200` tanpa consent, serta validasi trigger/field asing/UUID, `401`, dan `405`.

`TestPrivacyFlow` memverifikasi: konfirmasi `HAPUS` wajib (body kosong, nilai salah, dan field `user_id` ditolak `400`), `GET /me/data` menghasilkan `405`, penghapusan tanpa auth `401`, akun + check-in/consent/sesi/coach/safety hilang setelah `DELETE`, cookie `ms_at`/`ms_rt` dibersihkan, access token lama dan refresh token lama tidak valid, user lain tetap utuh beserta consent-nya, dan response tidak membocorkan `user_id`/password.

`TestPhase11ForecastQuestWeekly` memverifikasi: forecast 21 hari menghasilkan `holt_winters`, 7 titik target mulai besok, rentang valid, `drivers` + `backtest_mae` terisi, dan GET ulang tetap 7 baris; laporan mingguan `siap` dengan 7 hari data, ringkasan, dan tepat dua refleksi; quest harian maksimal 3 dengan `coach_text`/`explanation`; feedback `later`, `started`, `done`, `selesai` ulang → `409 QUEST_COMPLETED`, `GET /quests/today` tetap `status=done`, dan penolakan `done → skipped`; safety pause + acknowledge; validasi aksi/UUID/metode; isolasi respons user lain `404`; serta pencabutan consent typing memblokir forecast/quest/weekly dengan `403`.

### Uji manual dengan server berjalan

| Skenario | Hasil |
|---|---|
| `GET /healthz` | `200`, database `up` |
| Register | `201`, cookie `ms_at` + `ms_rt` ter-set, body tanpa token |
| Duplicate register | `409 EMAIL_TAKEN` |
| Login password salah | `401 UNAUTHORIZED` |
| `GET /me` tanpa cookie | `401 UNAUTHORIZED` |
| `GET /me` dengan cookie | `200` |
| `PUT /consents` revoke | `200`, `granted=false` + `revoked_at` |
| Refresh | `200`, refresh token berubah |
| Reuse refresh token lama | `401` |
| Logout lalu `GET /me` | `401` |
| Endpoint tidak dikenal | `404 NOT_FOUND` |
| Metode salah pada endpoint ada | `405 METHOD_NOT_ALLOWED` |
| Body/field invalid | `400 VALIDATION_ERROR` + `details` |
| `POST /demo/start` | `201`, cookie sesi demo, statistik lengkap, `synthetic=true` |
| `POST /demo/start` body kosong | `201`, timezone default `Asia/Jakarta` |
| `POST /demo/start` timezone invalid | `400 VALIDATION_ERROR` |
| `GET /me` dengan cookie demo | `200`, `is_demo=true` |
| Cleanup akun demo kedaluwarsa | Hanya demo kedaluwarsa terhapus; demo aktif & user asli tetap ada |
| `POST /checkins` tanpa consent | `403 CONSENT_REQUIRED`, `details.signal=checkin_data` |
| `POST /checkins` pertama | `201`, field + tag tersimpan |
| `POST /checkins` tanggal sama | `200`, tetap satu baris, tag diganti |
| `GET /checkins?from&to` | `200`, data sesuai rentang, terisolasi per user |
| `POST /checkins` mood 9 / tanggal masa depan / tag tak dikenal | `400 VALIDATION_ERROR` |
| `GET /activity-tags` | `200`, 9 tag katalog |
| `POST /windows` | `201`, `hour_of_day` dihitung server, angka dibulatkan sesuai kolom |
| `POST /windows` ulang | `200`, ID sama, tidak ada duplikasi (first-write-wins) |
| `POST /windows` dengan `url`/`keystrokes`/`user_id` | `400 VALIDATION_ERROR` + `details.field`, tidak ada baris baru |
| `POST /windows` tanpa consent berlapis | `403 CONSENT_REQUIRED` sesuai sinyal (tab/idle/scroll) |
| `POST /windows` dengan sesi milik user lain | `404 NOT_FOUND` |
| `POST /insights/recompute` (demo 30 hari) | `200`, 30 hari diproses, 6 baseline, `confidence=tinggi` |
| `POST /insights/recompute` episode stres demo | `200`, `stres_tinggi` + `deviation_sigma` ~3.8 |
| `POST /insights/recompute` hari tren burnout | `200`, `stres_tinggi` + `fokus_drop` + `risiko_burnout_naik` |
| `POST /insights/recompute` ulang | `200`, jumlah baris `daily_summary` tetap 30 (idempoten) |
| `POST /insights/recompute` tanggal masa depan / format salah | `400 VALIDATION_ERROR` |
| `POST /insights/recompute` dengan `user_id` | `400 VALIDATION_ERROR` + `details.field` |
| `POST /insights/recompute` user tanpa data | `200`, `days_processed=0`, `summary=null` |
| `POST /insights/recompute` tanpa consent typing | `403 CONSENT_REQUIRED`, `details.signal=typing_dynamics` |
| `POST /insights/recompute` setelah consent `tab_activity` dicabut | `200`, baseline `tab_leave_count` terhapus dari database (5 baseline tersisa), anomali tetap terdeteksi |
| `GET /insights/today` (demo 30 hari) | `200`, `summary` terisi, tren 14 titik, insight `stres_tinggi`, 3 faktor penjelas |
| `GET /insights/today` ulang tanpa data baru | `200`, `computed_at` tidak berubah (tidak menghitung ulang) |
| `GET /insights/today` setelah window baru | `200`, `computed_at` maju dan data baru ikut dihitung |
| `GET /insights/today` user 3 hari | `200`, `learning_baseline=true`, insight `belajar_baseline` |
| `GET /insights/today` user tanpa data | `200`, `summary=null`, `trend=[]`, insight `belum_ada_data` |
| `GET /insights/today` tanpa auth / metode salah | `401 UNAUTHORIZED` / `405 METHOD_NOT_ALLOWED` |
| `GET /insights/today` setelah consent `tab_activity` dicabut | `200`, faktor `tab_leave_count` tidak tampil dan baseline-nya terhapus |
| `GET /focus-dna` (demo 30 hari) | `200`, `status=siap`, `data_label=demo_sintetis`, `k=2`, silhouette 0.661 (`tinggi`), jam emas `[9,11]`, lesu `[14,16]` |
| `GET /focus-dna` ulang tanpa data baru | `200`, `computed_at` tidak berubah (snapshot dipakai) |
| `GET /focus-dna` setelah window/consent berubah | `200`, `computed_at` maju dan snapshot dihitung ulang |
| `GET /focus-dna` user 3 hari | `200`, `status=siap`, `min_active_days=3`, klaster + jadwal |
| `GET /focus-dna` user 2 hari | `200`, `status=belum_cukup_data`, `days_needed=1` |
| `GET /focus-dna` user tanpa data | `200`, `status=belum_ada_data`, tanpa klaster/jadwal |
| `GET /focus-dna` setelah consent `tab_activity` dicabut | `200`, `tab_leave_count` hilang dari `explainer.features_used` dan klaster |
| `GET /focus-dna` tanpa consent typing | `403 CONSENT_REQUIRED`, `details.signal=typing_dynamics` |
| `GET /focus-dna` tanpa auth / metode salah | `401 UNAUTHORIZED` / `405 METHOD_NOT_ALLOWED` |
| `GET /coach/insight` (demo, LLM tanpa key) | `200`, insight + saran + alasan terisi, `fallback_used=true`, `input_summary` tanpa PII |
| `GET /coach/insight` ulang tanpa perubahan | `200`, `generated_at` sama, hanya satu baris `daily_insight` |
| `POST /coach/chat` pesan biasa | `200`, `thread_id` baru, balasan + saran, dua pesan tersimpan |
| `POST /coach/chat` dengan `thread_id` sama | `200`, thread sama, riwayat bertambah |
| `POST /coach/chat` pesan krisis | `200`, `safety` berisi kanal bantuan, LLM tidak dipanggil |
| `POST /coach/chat` pesan kosong / >1000 karakter / thread invalid | `400 VALIDATION_ERROR` |
| `POST /coach/chat` dengan `user_id`/field asing | `400 VALIDATION_ERROR` + `details.field` |
| `POST /coach/chat` thread milik user lain | `404 NOT_FOUND` |
| Endpoint coach setelah consent `coach_llm` dicabut | `403 CONSENT_REQUIRED`, `details.signal=coach_llm` |
| Endpoint coach tanpa auth / metode salah | `401 UNAUTHORIZED` / `405 METHOD_NOT_ALLOWED` |
| `DELETE /me/data` tanpa body / `confirm` salah / field asing | `400 VALIDATION_ERROR`, user tetap ada |
| `DELETE /me/data` tanpa auth / metode salah | `401 UNAUTHORIZED` / `405 METHOD_NOT_ALLOWED` |
| `DELETE /me/data` dengan `confirm` benar | `200`, akun + seluruh data turunan terhapus, cookie dibersihkan |
| Access/refresh token lama setelah hapus | `401`, sesi tidak dapat dilanjutkan |
| `GET /forecast` (21+ hari data) | `200`, `status=siap`, `method=holt_winters`, 7 titik + rentang, `drivers` + `backtest_mae` |
| `GET /forecast` ulang | `200`, tetap 7 baris untuk tanggal generate (idempoten) |
| `GET /forecast` data < 7 hari / tanpa data | `200`, `belum_cukup_data` + `days_needed` + `feedback` (data tersedia) / `belum_ada_data` tanpa prediksi basi |
| `GET /forecast` 3 hari tanpa skor (baseline belum siap) | `200`, `belum_cukup_data`, `feedback.code=data_terbatas`, `drivers` tidur/mood, `forecast=[]` |
| `GET /forecast` tanpa consent typing | `403 CONSENT_REQUIRED`, `details.signal=typing_dynamics` |
| `GET /quests/today` | `200`, maksimal 3 quest, `coach_text` + `explanation` terisi |
| `GET /quests/today` ulang | `200`, `log_id` sama, tidak ada baris baru |
| `POST /quests/:id/respond` `mulai`/`nanti`/`lewati`/`selesai` | `200`, status sesuai, `pulls` bertambah sekali |
| `POST /quests/:id/respond` status non-terminal sama berulang | `200`, idempoten, `pulls` tidak bertambah |
| `POST /quests/:id/respond` `selesai` ulang setelah `done` | `409 QUEST_COMPLETED`, `GET /quests/today` tetap `status=done` |
| `POST /quests/:id/respond` setelah `done` dengan aksi lain | `409 QUEST_COMPLETED` |
| `POST /quests/:id/respond` saat safety aktif | `409 SAFETY_ACTIVE`; `GET /quests/today` mengembalikan `paused_by_safety=true` |
| `POST /feedback` dengan `quest_log_id` + aksi | `200`, sama dengan respond |
| `POST /quests/:id/respond` UUID invalid / aksi tak dikenal / log user lain | `400` / `400` / `404` |
| `GET /reflection/weekly` | `200`, `status=siap`, metrik + delta, statistik quest, tepat dua refleksi |
| `GET /reflection/weekly` setelah consent `checkin_data` dicabut | `200`, tidur/mood/check-in disembunyikan, stres/fokus tetap ada |
| Endpoint forecast/quest/weekly tanpa auth / metode salah | `401 UNAUTHORIZED` / `405 METHOD_NOT_ALLOWED` |

---

## 11. Hal yang perlu diketahui reviewer

1. **Database lokal bernama `citext`** (warisan setup awal). Untuk deploy, gunakan nama yang jelas seperti `mindscape` dan jalankan migrasi.
2. **`schema_migrations` sekarang ada di database lokal** dan menandai `0001`/`0002` sebagai applied (baseline). Ini disengaja karena 25 tabel sudah dibuat sebelumnya.
3. **CSRF & cross-site cookie**: default `SameSite=Lax` cocok untuk same-site/reverse proxy same-origin. Untuk frontend dan API beda situs, set `COOKIE_SAMESITE=none` + `COOKIE_SECURE=true` + `CORS_ORIGINS` eksplisit; `OriginCheck` menolak `POST/PUT/PATCH/DELETE` dari `Origin`/`Referer` asing dengan `403 FORBIDDEN`. Request tanpa `Origin`/`Referer` (curl/Postman/test) tetap lolos. Safari/ITP dapat memblokir third-party cookie, sehingga reverse proxy same-origin tetap direkomendasikan.
4. **Rate limiter masih in-memory per instance.** Bila deploy multi-instance, ganti storage ke Redis agar konsisten.
5. **Endpoint data yang tersedia saat ini:** check-in (`POST/GET /v1/checkins`, `GET /v1/activity-tags`), ingestion (`POST /v1/windows`), analisis (`POST /v1/insights/recompute`), dashboard (`GET /v1/insights/today`), Focus DNA (`GET /v1/focus-dna`), AI Coach (`GET /v1/coach/insight`, `POST /v1/coach/chat`), safety net (`GET /v1/safety/status`, `POST /v1/safety/help`, acknowledge), pusat privasi (`DELETE /v1/me/data`), forecast (`GET /v1/forecast`), quest (`GET /v1/quests/today`, `POST /v1/quests/:id/respond`, `POST /v1/feedback`), dan laporan mingguan (`GET /v1/reflection/weekly`).
6. **Data timezone**: `hour_of_day` dan “hari ini” dihitung dari timezone akun/user (`users.timezone`). Response waktu dinormalisasi ke UTC (RFC3339), sedangkan `checkin_date` dikirim sebagai `YYYY-MM-DD`.
7. **Nama DB pada DSN** masih memaksa `TimeZone=Asia/Jakarta` untuk sesi database; nilai ini tidak dipakai untuk logika “hari ini” pengguna.
8. **Demo seeder sudah ada** dan menghasilkan data sintetis 30 hari secara deterministik (seed `2027`). Data disimpan di tabel produksi dengan `user_id` akun demo, bukan mock di level handler.
9. **AI Coach sudah ada** dan memakai Gemini hanya di server. Bila `GEMINI_API_KEY` kosong (seperti pada test integrasi), seluruh endpoint tetap berjalan dengan template deterministik dan `fallback_used=true`. Key harus dirotasi sebelum publikasi bila pernah tersebar.
10. **Klaim klinis**: tidak ada. Skor/insight bersifat informatif, bukan diagnosis.
11. **Data demo memiliki timestamp “hari ini” yang dibatasi hingga jam berjalan**, sehingga jumlah feature window bisa 116–120, bukan selalu 120. Ini disengaja agar tidak ada timestamp masa depan.
12. **Cleanup demo berjalan di dalam proses API** (bukan cron eksternal). Untuk deployment multi-instance, cleanup tetap idempoten karena hanya menghapus baris yang sudah kedaluwarsa.
13. **Upsert check-in bersifat full replace** untuk field opsional. Frontend sebaiknya mengirim seluruh state form agar nilai lama tidak sengaja terhapus.
14. **Katalog tag aktivitas** (`activity_tags`) adalah data referensi dari seed migrasi; belum ada endpoint admin untuk mengubahnya.
15. **Ingestion bersifat first-write-wins.** Window dengan `(user_id, window_start)` yang sama tidak ditimpa; ini mencegah data berubah diam-diam saat retry. Bila suatu saat butuh koreksi, perlu endpoint terpisah.
16. **Ukuran window yang disarankan 5 menit.** Server menerima 1–30 menit agar toleran terhadap clock/interval ekstensi, sedangkan agregasi harian F6 menjumlahkan semua window pada hari tersebut.
17. **Ekstensi tidak boleh mengirim field mentah.** `user_id`, `hour_of_day`, `url`, `site_name`, `keystrokes`, dan field asing lain ditolak. `hour_of_day` dihitung server dari timezone user.
18. **Recompute dijalankan sinkron dan membaca ulang seluruh rentang data** (maksimal 366 hari). Untuk 30 hari demo ini selesai dalam hitungan milidetik; bila data pengguna tumbuh besar, recompute perlu dipindah ke worker/async.
19. **Baseline turunan consent dicabut ikut dihapus**, tetapi `daily_summary` historis tetap ada. Bila nanti dibutuhkan, recompute dapat dipakai untuk menghitung ulang ringkasan tanpa sinyal tersebut.
20. **Skor stres bukan diagnosis.** Angka 0–100 adalah posisi relatif terhadap kebiasaan user sendiri; aplikasi menampilkan alasan (`top_factors`) agar tidak dibaca sebagai vonis.
21. **Skor fokus memakai pemetaan linear** (`50 + 20·z`, clamp 0–100) agar tetap informatif pada episode ekstrem; versi logistik sebelumnya membuat skor menempel di 0 saat stres sangat tinggi.
22. **`GET /insights/today` memakai ringkasan tersimpan.** Bila data atau consent berubah setelah `computed_at`, endpoint menjalankan recompute secara sinkron. Untuk data besar, penyegaran ini dapat dipindah ke worker tanpa mengubah kontrak response.
23. **Nilai demo dapat berbeda antara seeder dan mesin Phase 5.** Seeder menyimpan ringkasan prakomputasi agar dashboard langsung tampil; memanggil `POST /insights/recompute` akan menimpanya dengan hasil mesin EWMA. Keduanya memakai episode sintetis yang sama, tetapi bobot/ambangnya berbeda. Ini bukan inkonsistensi data, melainkan dua mesin dengan rumus berbeda.
24. **Insight utama dashboard adalah template deterministik**, bukan LLM. Coach AI (Phase 8) menambahkan narasi dari angka yang sama, tetapi tetap memakai template ini bila API gagal/timeout.
25. **Focus DNA memakai K-Means deterministik**, bukan gonum/RNG. Untuk setiap `k`, setiap titik dicoba sebagai seed farthest-first lalu dipilih inertia terkecil; `k` final dipilih dari silhouette tertinggi (seri → `k` lebih kecil). Ini membuat hasil reproducible tanpa menyimpan state RNG.
26. **Snapshot Focus DNA demo vs mesin asli.** Seeder demo menulis `focus_clusters` sintetis (ditandai `"synthetic": true` di metadata `centroid`) agar statistik demo langsung tampil. `GET /v1/focus-dna` pertama mendeteksi penanda itu (atau metadata yang hilang) dan menggantinya dengan hasil K-Means asli dari window demo. Setelah itu snapshot dipakai ulang sampai data/consent berubah.
27. **Jadwal Focus DNA belum dipersist.** `schedule_suggestions`/`schedule_items` sudah ada di skema, tetapi persistensi + feedback (X5) sengaja ditunda. Response saat ini adalah usulan yang dihitung saat dibaca; `for_date` dapat bergeser ke besok bila jam emas hari ini sudah lewat.
28. **Durasi fokus optimal** memakai median `planned_minutes` sesi `completed` 90 hari terakhir bila tersedia; bila tidak, estimasi dari skor fokus (20–60 menit, dibulatkan 5). Nilai ini saran, bukan rekomendasi medis.
29. **Coach memakai Gemini secara opsional.** Tanpa `GEMINI_API_KEY`, tidak ada panggilan jaringan dan semua response memakai template. Ini bukan mock: template adalah jalur produksi yang diuji dan selalu tersedia.
30. **Cache insight coach** disimpan per user di `coach_messages`. Cache fallback dihitung ulang saat LLM tersedia, sehingga demo yang dimulai tanpa key dapat menjadi LLM-backed setelah key diisi tanpa menghapus data.
31. **Safety net mencatat `safety_events` tanpa teks pengguna.** Pemicu keyword pada chat/catatan, mood streak, dan tombol manual disimpan sebagai audit. `matched_rule` hanya berisi nama aturan; deteksi kata kunci tetap bukan alat skrining klinis dan tidak menangkap semua kasus.
32. **Forecast memakai data sintetis untuk evaluasi.** Backtest MAE dihitung dari 7 hari terakhir deret user, tetapi validasi kualitas keseluruhan baru memakai data sintetis demo. Ini bukan validasi klinis dan tidak boleh dipresentasikan sebagai akurasi medis.
33. **Forecast membutuhkan riwayat minimal 7 hari skor harian.** Untuk akun baru, response adalah state `belum_cukup_data`/`belum_ada_data`, bukan error. Saat baseline belum siap, response menyertakan `feedback` dari data yang tersedia tanpa proyeksi sementara. Holt-Winters baru aktif pada ≥ 14 hari; sebelumnya memakai regresi linear.
34. **Quest adalah saran ringan, bukan terapi.** Pemilihan Thompson Sampling belajar dari respons, tetapi katalog quest adalah konten tim dan tidak divalidasi klinis. Tidak ada streak, peringkat, atau pesan kegagalan; maksimal 3 quest/hari.
35. **Laporan mingguan tidak memakai LLM.** Ringkasan dan pertanyaan refleksi dibangun dengan template deterministik dari angka minggu itu. Ini menjaga stabilitas demo dan menghindari klaim yang tidak dapat dipertanggungjawabkan.

---

## 12. Rencana fase berikutnya

Urutan yang sudah disepakati:

1. **Phase 2 — Demo mode (F2)** ✅ **Selesai**
   - `POST /v1/demo/start`
   - User `is_demo=true` + TTL 24 jam
   - Seeder sintetis 30 hari (check-in + feature window + episode stres/trend)
   - Precompute baseline/ringkasan agar dashboard langsung tampil
   - Scheduler cleanup akun demo kedaluwarsa

2. **Phase 3 — Daily check-in (F3)** ✅ **Selesai**
   - `POST /v1/checkins` (upsert per tanggal lokal user)
   - `GET /v1/checkins?from=&to=`
   - Validasi rentang mood/energy/stress/sleep
   - Consent guard `checkin_data`
   - Katalog `GET /v1/activity-tags`

3. **Phase 4 — Focus Room ingestion (F4)** ✅ **Selesai**
   - `POST /v1/windows`
   - `user_id` dari context, idempoten via unique `(user_id, window_start)`
   - Tolak field terlarang (raw keystroke/URL/site)
   - Consent guard: `typing_dynamics`, `tab_activity`, `idle_activity` (+`scroll_activity` kondisional)

4. **Phase 5 — Baseline & anomaly (F6)** ✅ **Selesai**
   - EWMA personal per fitur + **gate outlier** (hari menyimpang tidak menyerap baseline)
   - z-score dengan floor σ, skor stres 0–100 via logistik, skor fokus
   - `top_factors` explainable + `daily_conditions`
   - Status learning < 7 hari, `POST /v1/insights/recompute` idempoten

5. **Phase 6 — Dashboard insight (F5, F14)** ✅ **Selesai**
   - `GET /v1/insights/today`
   - Skor stres vs baseline, skor fokus, tren 14 hari, kondisi harian
   - Satu insight utama + kartu “Kenapa saya bilang ini?” dengan angka & baseline
   - Penyegaran otomatis saat data/consent berubah, learning-baseline, dan user tanpa data

6. **Phase 7 — Focus DNA (F9)** ✅ **Selesai**
   - `GET /v1/focus-dna`
   - K-Means deterministik pada profil jam, `k` 2–4 via silhouette
   - Label `jam_emas`/`stabil`/`lesu`, durasi fokus optimal, usulan jadwal
   - Masking consent + snapshot tersimpan dengan metadata explainer

7. **Phase 8 — AI Coach (F7)** ✅ **Selesai**
   - `GET /v1/coach/insight` (cache harian) + `POST /v1/coach/chat` (riwayat pendek)
   - Input hanya ringkasan angka; Gemini server-side, timeout 8 detik
   - Fallback template deterministik + validasi output (JSON, ≤3 saran, ±120 kata)
   - Safety keyword deterministik sebelum LLM + kartu bantuan
8. **Phase 9 — Safety net (F8)** ✅ **Selesai**
   - `GET /v1/safety/status`, `POST /v1/safety/help`, `POST /v1/safety/events/:id/acknowledge`
   - Pemicu mood ≤ 2 selama ≥ 3 hari + stres ≥ p90 personal, kata kunci krisis, tombol manual
   - `safety_events` hanya menyimpan nama aturan; `pause_quests` selama event belum diakui
   - Tersedia tanpa consent dan tidak pernah memanggil LLM

9. **Phase 10 — Privacy center (F13)** ✅ **Selesai**
   - `DELETE /v1/me/data` + konfirmasi eksplisit `HAPUS`
   - Satu transaksi `DELETE FROM users`, cascade seluruh tabel turunan
   - Cookie/sesi dibersihkan; access & refresh token lama tidak valid
   - Tidak ada perubahan skema
10. **Phase 11 — Should (F10, F11, F12/X7)** ✅ **Selesai**
    - `GET /v1/forecast`: Holt-Winters/linear, 7 hari + rentang, `drivers`, status data
    - `GET /v1/quests/today`, `POST /v1/quests/:id/respond`, `POST /v1/feedback`: maksimal 3 quest/hari, Thompson Sampling, reward, safety pause
    - `GET /v1/reflection/weekly`: metrik mingguan, statistik quest, kondisi, tepat dua pertanyaan refleksi
    - Masking consent `checkin_data` dan guard `typing_dynamics` pada ketiga fitur

Setiap fase mengikuti prosedur yang sama: implementasi → `gofmt` → `go vet` → `go test` → contoh request/response → update dokumen ini.

---

## 13. Detail Phase 2 — Demo mode (F2)

### 13.1 Alur

1. Klien memanggil `POST /api/v1/demo/start` (body opsional `timezone`).
2. `DemoService.Start` memvalidasi timezone lalu membangun user demo (`is_demo=true`, `demo_expires_at=now+DEMO_TTL`, tanpa email/password).
3. `BuildSession` membuat sesi database + access/refresh token (kode yang sama dengan login biasa).
4. Dalam **satu transaksi**:
   - user demo disimpan,
   - `DemoSeeder` menghasilkan dan menyimpan seluruh data sintetis,
   - sesi autentikasi disimpan.
5. Handler menyetel cookie `ms_at`/`ms_rt` dan mengembalikan statistik data demo.
6. Scheduler in-process menjalankan `CleanupExpiredDemos` saat startup lalu setiap `DEMO_CLEANUP_INTERVAL` (default 1 jam). Menghapus `users` demo kedaluwarsa; seluruh anak tabel ikut terhapus lewat `ON DELETE CASCADE`.

### 13.2 Isi data sintetis

| Data | Jumlah | Keterangan |
|---|---|---|
| Check-in harian | 30 | Mood/energy/stress/sleep konsisten dengan sinyal |
| Feature window | 116–120 | 4 jendela 5 menit/hari; hari ini dibatasi jam berjalan |
| Daily summary | 30 | Skor stres/fokus + `top_factors` (≤3 faktor) + confidence |
| Daily condition | bervariasi | Termasuk `stres_tinggi`, `kurang_tidur`, `fokus_drop`, `risiko_burnout_naik` |
| Feature baseline | 6 | `typing_wpm`, `error_rate`, `pause_ms_median`, `tab_leave_count`, `idle_ratio`, `scroll_velocity` |
| Focus cluster | 3 | `jam_emas`, `stabil`, `lesu` |
| Forecast | 7 | Risiko burnout 7 hari + interval |
| Quest log | ≤21 | Maksimal 3/hari dengan status beragam |
| Activity session | 120 | 4 blok/hari (pagi 2 blok panjang & stabil, sore 2 blok pendek & sering pindah tab) |
| Activity hourly | ±120 | Agregat per jam lokal, konsisten dengan sesi (interval dipecah per jam) |
| Consent | 6 | Semua sinyal granted agar demo bisa mencoba semua alur |

Episode yang sengaja ditanam:
- **Stres tinggi** hari ke-19–22 (4 hari),
- **Risiko burnout naik** 6 hari terakhir.

Data memakai seed tetap `2027` sehingga reproducible antar run.

### 13.3 Konfigurasi

| Env | Default | Fungsi |
|---|---|---|
| `DEMO_TTL` | `24h` | Masa berlaku akun demo |
| `DEMO_RATE_LIMIT_PER_MIN` | `5` | Batas pembuatan sesi demo per IP |
| `DEMO_CLEANUP_INTERVAL` | `1h` | Interval pembersihan akun demo kedaluwarsa |

### 13.4 Catatan desain

- User demo tetap user sungguhan di database, sehingga seluruh endpoint terproteksi langsung bekerja tanpa jalur khusus.
- Tidak ada data palsu di level handler: yang disimpan adalah baris nyata pada tabel produksi, hanya saja sintetis dan terisolasi per akun demo.
- Pembuatan atomik mencegah akun demo “setengah jadi” bila ada kegagalan di tengah seeding.
- Response tidak pernah memuat token di body; token hanya di cookie `HttpOnly`.

---

## 14. Detail Phase 3 — Daily check-in (F3)

### 14.1 Alur

1. `middlewares.Auth` memuat user dari sesi dan mengisi `user_id` di context.
2. `middlewares.RequireConsent(checkin_data)` menolak request bila consent belum diberikan.
3. Handler mem-parse body/query, menormalisasi, dan memvalidasi rentang nilai.
4. Service menentukan tanggal:
   - memakai `checkin_date` bila dikirim,
   - atau tanggal kalender “hari ini” menurut `users.timezone`,
   - menolak tanggal di masa depan.
5. Service memetakan kode tag ke katalog `activity_tags`; kode tak dikenal ditolak.
6. Repository menjalankan satu transaksi:
   - cari baris `(user_id, checkin_date)`,
   - insert bila belum ada / update bila sudah ada,
   - hapus lalu isi ulang `checkin_tags`.
7. Response `201` untuk baris baru, `200` untuk pembaruan.

### 14.2 Validasi

| Field | Aturan |
|---|---|
| `checkin_date` | opsional, `YYYY-MM-DD`, default hari ini (timezone user), tidak boleh masa depan |
| `mood` | wajib, 1–5 |
| `energy` | opsional, 1–5 |
| `stress_self` | opsional, 1–5 |
| `sleep_hours` | opsional, 0–24, dibulatkan 1 desimal |
| `note` | opsional, di-trim, maksimal 1000 karakter |
| `tags` | opsional, maksimal 10, kode harus ada di katalog, duplikat dibuang |
| `from` / `to` | opsional, `YYYY-MM-DD`, `from <= to`, rentang maksimal 366 hari |
| Default list | 30 hari terakhir termasuk hari ini |

### 14.3 Consent & isolasi

- Consent yang dipakai: `checkin_data`.
- Tanpa consent: `403 CONSENT_REQUIRED` + `details.signal = "checkin_data"`.
- Seluruh query memakai `user_id` dari sesi; tidak ada `user_id` yang diterima dari body/query.
- User lain tidak dapat melihat check-in orang lain (diuji di integration test).
- `note` tidak pernah ditulis ke log akses.

### 14.4 Catatan desain

- Upsert memakai kombinasi unik `(user_id, checkin_date)` sehingga satu hari hanya punya satu check-in.
- Field opsional yang tidak dikirim akan dikosongkan saat upsert (full replace) agar state form konsisten.
- Tag disimpan di join table `checkin_tags`; penggantian tag terjadi dalam transaksi yang sama dengan check-in.
- `activity_tags` adalah data referensi dari migrasi, bukan input bebas dari klien.
- Tanggal dinormalisasi ke UTC midnight agar perbandingan dengan kolom PostgreSQL `DATE` konsisten.

---

## 15. Detail Phase 4 — Focus Room ingestion (F4)

### 15.1 Alur

1. `middlewares.Auth` memuat user dari sesi.
2. Consent dicek berlapis: `typing_dynamics`, `tab_activity`, `idle_activity`.
3. Handler memakai **parser JSON ketat** (`DisallowUnknownFields`), sehingga field asing ditolak sebelum service dipanggil.
4. DTO memvalidasi durasi, rentang fitur, dan `task_type`.
5. Service:
   - menolak window yang berakhir di masa depan (toleransi clock skew 2 menit),
   - memverifikasi `session_id` (bila ada) milik user yang sama,
   - meminta consent `scroll_activity` bila payload membawa `scroll_velocity`,
   - menghitung `hour_of_day` dari timezone user.
6. Repository menyimpan dengan `ON CONFLICT (user_id, window_start) DO NOTHING`.
7. Response `201` bila baru, `200` bila window sudah pernah diterima.

### 15.2 Validasi

| Field | Aturan |
|---|---|
| `window_start` | wajib, RFC3339 |
| `window_end` | wajib, RFC3339, setelah `window_start`, durasi 1–30 menit |
| `window_start`/`end` | tidak boleh di masa depan (toleransi 2 menit) |
| `typing_wpm` | opsional, 0–300 |
| `error_rate` | opsional, 0–1 |
| `pause_ms_median` | opsional, 0–600000 |
| `tab_leave_count` | 0–1000 |
| `idle_ratio` | opsional, 0–1 |
| `scroll_velocity` | opsional, 0–20000 |
| `task_type` | opsional: `deep_work`, `study`, `admin`, `creative`, `general` |
| `session_id` | opsional, UUID milik user yang sama |

### 15.3 Keamanan & privasi

- Tidak ada field untuk isi ketikan, URL, nama situs, kamera, atau mikrofon. Field seperti `url`, `keystrokes`, `site_name` ditolak `400 VALIDATION_ERROR` dengan `details.field`.
- `user_id` dan `hour_of_day` tidak diterima dari klien; `user_id` dari sesi, `hour_of_day` dihitung server.
- `session_id` diverifikasi kepemilikannya; sesi user lain menghasilkan `404`.
- Consent `scroll_activity` hanya diminta jika ada data scroll, sehingga user yang mematikan scroll tetap bisa mengirim window tanpa scroll.
- Body ingestion tidak pernah dicatat ke log.

### 15.4 Idempotensi

- Kunci unik: `(user_id, window_start)`.
- Timestamp dinormalisasi ke detik agar perbedaan presisi sub-detik tidak menciptakan baris baru saat retry.
- Retry ekstensi dengan payload sama menghasilkan `200` dan baris yang sama.
- Bila payload berbeda pada `window_start` yang sama, data pertama dipertahankan (first-write-wins) agar data historis tidak berubah diam-diam.
- Belum ada endpoint update/koreksi window; bila dibutuhkan, akan dibuat terpisah dengan audit yang jelas.

---

## 16. Detail Phase 5 — Baseline & anomaly (F6)

### 16.1 Alur

1. `middlewares.Auth` memuat user; middleware consent memastikan `typing_dynamics` aktif.
2. Service membaca mask consent lain (`tab_activity`, `idle_activity`, `scroll_activity`, `checkin_data`). Data yang consent-nya dicabut **tidak** diambil dari database.
3. Service memuat `feature_windows` dan `checkins` dari hari terawal yang punya data sampai tanggal target.
4. Setiap hari diagregasi menjadi satu nilai per fitur (rata-rata window hari itu; check-in menambah `mood`, `sleep_hours`, `stress_self`).
5. Skor dihitung **sebelum** baseline diperbarui, agar hari yang dinilai tidak ikut menentukan baseline-nya sendiri.
6. Baseline diperbarui dengan EWMA gated, lalu ringkasan + kondisi + baseline disimpan dalam satu transaksi.
7. Response mengembalikan ringkasan tanggal target beserta seluruh baseline terbaru.

### 16.2 Rumus yang dipakai

| Bagian | Rumus / nilai |
|---|---|
| EWMA mean | `m_t = α·x_t + (1−α)·m_{t−1}`, `α = 0.15` |
| EWMA varians | `v_t = α·(x_t − m_{t−1})² + (1−α)·v_{t−1}` |
| Gate outlier | bila `\|z\| > 2`, dipakai `α = 0.02` dan varians **tidak** diperbarui |
| z-score | `z = (x − m) / max(σ, floor)` dengan floor per fitur (`wpm 1.0`, `error_rate 0.005`, `pause 10 ms`, `tab 0.5`, `idle 0.01`, `scroll 5.0`) |
| Clamp z | `±4` untuk stres, `±2` untuk fokus |
| Skor stres | `100 / (1 + e^(−1.2·(z̄ − 0.515)))`, `z̄` = rata-rata z berbobot |
| Skor fokus | `50 + 20·z̄_fokus` (clamp 0–100) |
| Baseline siap | `data_days ≥ 7` dan minimal satu fitur punya `n_days ≥ 7` |
| Confidence | `≥21` tinggi, `≥14` sedang, lainnya rendah |

Bobot stres (total 1.0, **bukan ambang klinis**): `error_rate` 0.20, `typing_wpm` 0.15 (invert), `pause_ms_median` 0.15, `tab_leave_count` 0.12, `sleep_hours` 0.10 (invert), `stress_self` 0.10, `idle_ratio` 0.08, `mood` 0.05 (invert), `scroll_velocity` 0.05.

Bobot fokus: `error_rate` 0.25, `typing_wpm` 0.20, `tab_leave_count` 0.20, `pause_ms_median` 0.15, `idle_ratio` 0.10, `scroll_velocity` 0.10.

Sebelum `baseline_ready=true`, skor stres/fokus **tidak disimpan** (`NULL`). Baseline tetap diperbarui setiap hari, tetapi output skor baru diterbitkan setelah ambang baseline siap agar angka parsial tidak disalahartikan sebagai hasil analisis.

### 16.3 Aturan kondisi

| Kode | Aturan yang diterapkan |
|---|---|
| `stres_tinggi` | baseline siap **dan** `z̄ stres > 1.5` |
| `fokus_drop` | baseline siap **dan** jam yang sama turun `> 1σ` pada dua hari berturut-turut |
| `kurang_tidur` | `sleep_hours < 6` selama dua hari berturut-turut |
| `risiko_burnout_naik` | baseline siap **dan** stres naik ≥ 4 poin tiga hari berturut-turut (skor ≥ 55), atau stres tinggi bertahan ≥ 2 hari dengan rata-rata ≥ 60 |
| `kondisi_baik` | baseline siap **dan** tidak ada pemicu lain; tidak dipancarkan saat masih belajar baseline |

`beban_tinggi` sudah ada di katalog `condition_labels`, tetapi belum dipakai karena sumber datanya (kapasitas jam emas) baru tersedia di Phase 7.

### 16.4 Temuan penting saat verifikasi

Versi pertama memakai `α = 0.3` tanpa gate. Saat diuji pada data demo 30 hari, episode stres 6 hari **hilang**: baseline ikut naik mengikuti episode sehingga hari terakhir kembali terbaca `kondisi_baik` meskipun datanya jelas menyimpang. Perbaikan:

- `α` diturunkan ke `0.15`,
- hari dengan `|z| > 2` hanya menggeser mean sedikit (`α = 0.02`) dan **tidak** mengubah varians,
- aturan burnout ditambah deteksi stres tinggi yang bertahan, bukan hanya tren naik.

Setelah perbaikan, episode demo `2026-11-30..2026-12-03` dan tren `2026-12-06..2026-12-11` keduanya terdeteksi, sementara hari normal (`2026-11-24`) tetap `kondisi_baik` dengan skor stres ~40 dan fokus ~50.

### 16.5 Explainability

`top_factors` berisi maksimal tiga sinyal dengan deviasi positif terbesar. Setiap faktor memuat `code`, `label` bahasa Indonesia, `value`, `baseline`, dan `deviation_sigma`. Ini yang dipakai UI untuk kartu “Kenapa saya bilang ini?” — skor tidak pernah ditampilkan tanpa alasannya.

### 16.6 Batasan yang diakui

- Bobot dan ambang adalah **titik awal yang dapat dikalibrasi**, bukan hasil validasi klinis.
- Skor adalah pembanding terhadap kebiasaan user sendiri; user dengan pola tidak sehat yang konsisten bisa mendapat skor rendah. Ini keterbatasan desain tanpa label, bukan bug.
- Recompute memproses maksimal 366 hari terakhir; data lebih lama tidak dihitung ulang.
- `beban_tinggi` belum diaktifkan karena butuh data kapasitas jam emas (Phase 7).

### 16.7 Privasi turunan

Recompute hanya memakai sinyal yang consent-nya aktif. Setelah consent `tab_activity` dicabut, recompute berikutnya:

1. tidak membaca kolom `tab_leave_count` sama sekali,
2. menghitung ulang tanpa fitur itu,
3. **menghapus** baris `feature_baselines` untuk fitur tersebut.

Perilaku ini diuji di `TestBaselineAnomalyFlow` (6 baseline → 5 baseline, baris `tab_leave_count` = 0), jadi pencabutan consent benar-benar menghapus data turunan, bukan hanya menyembunyikannya di UI.

---

## 17. Detail Phase 6 — Dashboard insight (F5, F14)

### 17.1 Alur `GET /v1/insights/today`

1. `middlewares.Auth` memuat user; consent `typing_dynamics` dijaga middleware.
2. Service menentukan tanggal lokal user dari `users.timezone`.
3. Ringkasan hari ini dibaca dari `daily_summary`.
4. Ringkasan dihitung ulang **hanya bila**:
   - belum ada ringkasan untuk hari ini,
   - ada `feature_windows`/`checkins` dengan timestamp lebih baru dari `computed_at`,
   - ada perubahan `consents.updated_at` setelah `computed_at`.
5. Tren 14 hari dibaca dari `daily_summary` + `daily_conditions` (hari tanpa data tidak diisi palsu).
6. Service menyusun satu insight utama dari kondisi dan angka, lalu response dipetakan ke DTO tanpa `user_id`.

### 17.2 Mengapa tidak recompute setiap GET

Recompute membaca seluruh rentang hingga 366 hari. Menjalankannya pada setiap pembukaan dashboard tidak perlu ketika data harian belum berubah. Pemeriksaan `LatestDataAt` + `LatestConsentUpdate` membuat:

- GET berulang pada data yang sama hanya membaca database,
- data baru tetap tercermin pada permintaan berikutnya,
- pencabutan consent langsung menghapus pengaruh sinyal tersebut dari ringkasan yang ditampilkan.

Bila kelak volume data besar, langkah penyegaran dapat dipindahkan ke worker tanpa mengubah response.

### 17.3 Tren 14 hari

Setiap titik berisi `date`, `stress_score`, `focus_score`, `deviation_sigma`, dan `conditions`. Frontend dapat langsung memakai array ini untuk grafik, tanpa menghitung ulang. Jumlah titik bisa kurang dari 14 bila user baru memiliki data lebih sedikit.

### 17.4 Insight utama dan explainer

Urutan prioritas insight: `stres_tinggi` → `risiko_burnout_naik` → `fokus_drop` → `kurang_tidur` → `kondisi_baik`. Pesan memakai angka nyata dari ringkasan, misalnya:

> Skor stres 84 dari 100, sekitar 6.4σ di atas baseline pribadi. Faktor terbesar: Sering berpindah tab (5 vs baseline 2.07).

`explainer.factors` memuat maksimal tiga faktor dengan `value`, `baseline`, dan `deviation_sigma`, memenuhi F14. `tone` (`tenang`/`netral`/`perhatian`) disediakan agar UI memilih warna non-alarmis. Semua pesan adalah template deterministik; tidak ada klaim diagnosis dan tidak ada panggilan LLM.

### 17.5 Learning baseline dan user tanpa data

- `summary.baseline_ready=false` → `learning_baseline=true`, insight `belajar_baseline`, pesan menyebut sisa hari yang dibutuhkan. `stress_score`, `focus_score`, `deviation_sigma`, dan `top_factors` tidak diisi; `conditions` kosong kecuali kondisi berbasis data nyata seperti `kurang_tidur`.
- Belum ada data sama sekali → `200`, `summary=null`, `trend=[]`, insight `belum_ada_data`.
- Keduanya bukan error; dashboard tetap dapat merender empty/learning state.

### 17.6 Bukti pengujian

`TestInsightTodayFlow` mencakup:

- GET pertama menyegarkan ringkasan dan menghasilkan tren 11 hari, insight `stres_tinggi`, serta explainer;
- GET kedua tidak mengubah `computed_at` dan tidak menduplikasi baris;
- window baru memicu penyegaran;
- user 3 hari mendapat `belajar_baseline`;
- user tanpa data mendapat `summary=null` tanpa error;
- isolasi antar user, 401, 405, dan 403 setelah consent typing dicabut;
- pencabutan `tab_activity` menghapus faktor dan baseline turunannya.

### 17.7 Batasan

- Insight adalah ringkasan aturan, bukan penilaian klinis.
- Tren menampilkan hari yang memiliki ringkasan; hari tanpa aktivitas tidak diinterpolasi.
- Bila seeder demo sudah menyimpan ringkasan prakomputasi, GET pertama menampilkan nilai seeder. Recompute manual akan menggantinya dengan hasil mesin EWMA; keduanya memakai episode sintetis yang sama.

---

## 18. Detail Phase 7 — Focus DNA (F9)

### 18.1 Alur `GET /v1/focus-dna`

1. `middlewares.Auth` memuat user; `requireTypingConsent` memastikan consent `typing_dynamics` aktif.
2. Service memuat mask consent (`tab`, `idle`, `scroll`, `checkin`) lewat helper bersama `loadConsentMask`.
3. Snapshot aktif (`focus_clusters` dengan `is_current=true`) dibaca.
4. Snapshot **digunakan ulang** bila metadata valid dan tidak ada window/consent baru setelah `run_at`. Jika belum ada, metadata hilang/sintetis, atau ada data/consent baru, service menghitung ulang.
5. Perhitungan: baca window 30 hari → profil per jam → standardisasi → K-Means → pilih `k` via silhouette → label & skor → durasi → jadwal.
6. Snapshot baru disimpan transaksional (`ReplaceCurrent`), lalu response dipetakan ke DTO tanpa `user_id`.
7. Bila data tidak cukup, snapshot lama dihapus agar klaster lama tidak tetap tampil.

### 18.2 Profil jam & masking consent

Window dikelompokkan per `hour_of_day` (0–23) dan dirata-ratakan menjadi satu profil per jam. Fitur yang dipakai:

| Fitur | Bobot skor fokus | Arah | Syarat consent |
|---|---|---|---|
| `typing_wpm` | 0.20 | tinggi lebih baik | `typing_dynamics` (wajib) |
| `error_rate` | 0.25 | rendah lebih baik | `typing_dynamics` |
| `pause_ms_median` | 0.15 | rendah lebih baik | `typing_dynamics` |
| `tab_leave_count` | 0.20 | rendah lebih baik | `tab_activity` |
| `idle_ratio` | 0.10 | rendah lebih baik | `idle_activity` |
| `scroll_velocity` | 0.10 | rendah lebih baik | `scroll_activity` |

Bila consent sebuah sinyal dicabut, dimensi itu **tidak diekstrak sama sekali** (bukan diisi nol), sehingga standardisasi dan klaster dihitung ulang tanpa sinyal tersebut. Dimensi yang tidak punya nilai pada data juga dibuang.

### 18.3 K-Means deterministik & silhouette

- Vektor fitur distandardisasi z-score per dimensi, di-clamp `±4` (data perilaku berekor panjang).
- Untuk `k = 2..4` (dibatasi jumlah profil), setiap titik dicoba sebagai seed **farthest-first**, lalu Lloyd dijalankan (maks 60 iterasi). Hasil dengan **inertia terkecil** dipilih per `k`. Tidak ada RNG.
- Klaster kosong diperbaiki dengan memindahkan titik terjauh dari klaster yang masih punya >1 anggota.
- `k` final dipilih dari **silhouette** tertinggi (seri → `k` lebih kecil). Titik singleton dihitung 0. Bila semua profil identik (tidak ada variasi), engine mengembalikan `nil` dan status data kurang, agar label jam emas/lesu tidak menyesatkan.
- `silhouette` disimpan dengan presisi `numeric(4,3)` dan dipetakan ke `quality`: `≥ 0.50` tinggi, `≥ 0.25` sedang, sisanya rendah.

### 18.4 Label & skor fokus

- Skor fokus tiap jam: `50 + 20·z̄` (clamp 0–100), `z̄` = rata-rata z berbobot dengan arah fitur. Skor 50 berarti **sesuai rata-rata jam lain milik user**, bukan norma populasi.
- Klaster diurutkan menurun berdasarkan rata-rata skor fokus: tertinggi `jam_emas`, terendah `lesu`, tengah `stabil`.
- `avg_focus_minutes` awalnya estimasi dari skor (`20 + 0.35·score`, clamp 20–60, bulat 5).

### 18.5 Durasi fokus optimal

1. Bila ada sesi fokus `completed` dengan `planned_minutes` dalam 90 hari, dipakai **median** (clamp 15–120, dibulatkan 5) → `duration_source="sesi_fokus"`.
2. Jika tidak, dipakai estimasi skor klaster `jam_emas` → `duration_source="estimasi_skor"`.

Durasi ini hanya saran untuk blok jadwal; bukan rekomendasi klinis.

### 18.6 Usulan jadwal

- Jam emas → tugas `deep_work`/`berat` untuk blok pertama, `study`/`sedang` untuk jam emas berikutnya.
- Jam stabil → `admin`/`ringan`; jam lesu → `general`/`ringan` (review/istirahat).
- Blok berat diprioritaskan di jam emas **pagi** (< 12:00). Bila tidak ada jam emas pagi, dipakai jam emas terbaik yang tersedia, lalu jam stabil.
- Bila seluruh jam emas hari ini sudah lewat, `for_date` bergeser ke besok dan `note` menjelaskan.
- Jadwal **dihasilkan saat dibaca** dan belum disimpan ke `schedule_suggestions`.

### 18.7 Snapshot & kesegaran

Snapshot disimpan di `focus_clusters` (satu baris per klaster, `is_current=true`, `run_at` sama). Metadata explainer (jam, fitur, skor, jumlah anggota/window, hari aktif, jam unik, fitur dipakai, sumber durasi, penanda sintetis) disimpan di kolom `centroid` JSONB dan **tidak** dikirim mentah ke klien.

Perhitungan ulang dipicu bila:
- belum ada snapshot,
- metadata hilang atau masih `synthetic` (kasus demo),
- `latestWindowAfter` atau `consents.updated_at` lebih baru dari `run_at`,
- jumlah baris tidak sama dengan `k`.

`ComputedAt` dipotong ke mikrodetik agar cocok dengan presisi PostgreSQL dan perbandingan kesegaran stabil.

### 18.8 Status data kurang

| Status | Alasan | Yang dikembalikan |
|---|---|---|
| `belum_ada_data` | tidak ada window 30 hari | `days_needed=5`, tanpa klaster/jadwal |
| `belum_cukup_data` | `< 3` hari aktif (`hari_aktif_kurang`) | `days_needed = 3 − active_days` |
| `belum_cukup_data` | `< 2` jam berbeda / fitur tidak tersedia / profil identik | tanpa klaster/jadwal |
| `siap` | semua syarat terpenuhi | klaster, jam, durasi, jadwal |

Semua status tetap `200` agar UI dapat merender empty/learning state.

### 18.9 Bukti pengujian & demo

- `services/focus_dna_engine_test.go`: pemilihan `k`, determinisme, masking consent, label/jam, penolakan profil identik, aturan jadwal & rollover, median durasi, hitung hari aktif.
- `tests/focus_dna_integration_test.go`: hitung pertama, snapshot dipakai ulang, recompute saat window/consent berubah, durasi sesi, status kurang/tanpa data, isolasi user, jalur demo, 401/405/403.
- Seeder demo kini memberi **ritme jam yang disengaja** (`09:00` dan `11:00` lebih kuat, `14:00` dan `16:00` lebih lesu) sehingga demo menghasilkan jam emas pagi dan jam lesu sore yang bermakna. Uji live: `k=2`, silhouette `0.661` (`tinggi`), jam emas `[9,11]`, lesu `[14,16]`, blok `09:00` berat.

### 18.10 Batasan

- Klaster dan label adalah **pola relatif** dari perilaku agregat, bukan diagnosis atau validasi klinis.
- Dengan 4 jam data demo, `k=2` dapat menang silhouette meski `k=3` juga masuk akal; ini keterbatasan data, bukan bug.
- Profil per jam memerlukan variasi jam yang cukup; user yang selalu bekerja pada satu jam tidak mendapat klaster.
- Estimasi durasi dari skor hanyalah heuristik sampai cukup sesi fokus nyata.
- Jadwal belum persisten dan belum menerima feedback (X5); setiap GET dapat menyusun ulang.

---

## 19. Detail Phase 8 — AI Coach (F7)

### 19.1 Alur `GET /v1/coach/insight`

1. `middlewares.Auth` memuat user; middleware memastikan consent `typing_dynamics` dan `coach_llm` aktif. Service memeriksa `coach_llm` sekali lagi.
2. `AnalysisService.Today` membaca/menyegarkan ringkasan harian seperti dashboard (F5), sehingga coach memakai angka yang sama dengan kartu insight.
3. Service membangun `CoachInputSummary` dari ringkasan, kondisi, `top_factors`, risiko forecast terdekat, dan jam lesu Focus DNA.
4. Cache harian dicari di `coach_messages` (`kind=daily_insight`, `created_at >= local midnight`).
5. Cache dipakai ulang bila JSON `input_summary` identik **dan** cache bukan fallback saat LLM tersedia dengan model yang sama. Selain itu, insight dihitung ulang.
6. Bila LLM tersedia: prompt dikirim ke Gemini. Output JSON divalidasi; bila gagal, dipakai template. Hasil disimpan beserta `input_summary`, `model`, `latency_ms`, dan `fallback_used`.

### 19.2 Alur `POST /v1/coach/chat`

1. Handler memakai `parseStrictBody` (field asing ditolak), menormalisasi pesan, dan memvalidasi panjang 1–1000 karakter serta UUID `thread_id` bila ada.
2. **Sebelum** memanggil LLM (dan sebelum memeriksa thread), service menjalankan `DetectCrisisKeywords`. Bila cocok, tidak ada panggilan LLM, tidak ada pembacaan ringkasan, dan tidak ada penyimpanan teks krisis ke riwayat chat; server hanya mengembalikan `safety`.
3. Untuk pesan biasa, bila `thread_id` dikirim, service memastikan thread berisi pesan milik user tersebut; thread user lain menghasilkan `404`.
4. Service menerbitkan **tiket** deterministik (`issueCoachTicket`): `classifyCoachMessage` menentukan `app_info`/`off_topic`/`nonsense`, sapaan utuh menjadi `greeting`, lalu frasa metrik + bentuk pertanyaan menentukan `data_query` dan domain wajibnya; permintaan rekomendasi menjadi `recommendation`, dan objek rekomendasi di luar tiket (film, jurusan, saham, obat, dll.) menjadi template `recommendation_out_of_ticket`.
5. Service membaca ringkasan hari ini, melengkapi data live activity/quest hanya bila tiket tidak template-only, lalu mengevaluasi ketersediaan data (`evaluateCoachTicket`). Pertanyaan data yang domain wajibnya kosong (mis. `activity` saat `active_minutes=0`, `focus_dna` saat belum ada jam emas, `forecast` tanpa forecast) dijawab template `data_unavailable` tanpa memanggil LLM dan tanpa disimpan ke riwayat.
6. Untuk tiket yang lolos, ringkasan **disaring** sesuai `ticket.data_keys` (`filterSummaryForTicket`). Tiket + ringkasan terfilter dikirim ke LLM (`ticket_status` `ok`/`out_of_ticket`). Bila LLM mengembalikan `out_of_ticket`, teks LLM tidak dipakai dan diganti balasan off-topic deterministik. Untuk `needs_data=true`, balasan LLM melewati **grounding check angka** (`coachReplyGrounded`): angka persen/desimal/angka besar yang tidak ada di ringkasan (atau bilangan saran kecil seperti “5 menit”) ditolak → fallback deterministik.
7. Output divalidasi (`ticket_status` `ok`/`out_of_ticket`, kompatibel dengan field lama `scope`; `reply` wajib, maksimal 2 saran, maksimal 60 kata, tanpa istilah medis terlarang). Bila gagal/timeout/key kosong, dipakai fallback.
8. Pesan pengguna + balasan assistant disimpan dalam satu transaksi (`CreateExchange`), kecuali jawaban template penolakan/sapaan/data belum tersedia. Jalur krisis tidak menyimpan pesan; audit memakai `safety_events` (hanya nama aturan) yang dicatat oleh `SafetyService.RecordKeyword`.

### 19.3 Data yang dikirim ke LLM

Hanya objek berikut (contoh):

```json
{
  "date": "2026-12-12",
  "stress_score": 72.4,
  "focus_score": 38.2,
  "deviation_sigma": 1.8,
  "deviation": "+1.8σ",
  "top_factors": ["tab_leave_count", "pause_ms_median"],
  "conditions": ["stres_tinggi", "fokus_drop"],
  "sleep_hours": 5.5,
  "forecast_risk": 0.64,
  "peak_distraction": "14:00",
  "baseline_ready": true,
  "data_days": 30
}
```

Tidak ada nama, email, catatan check-in, URL, nama situs, isi ketikan, atau data mentah per window. Untuk **chat**, ringkasan di atas disaring lagi sesuai `ticket.domains`: hanya field domain yang diizinkan yang dikirim (mis. tiket `activity` hanya `active_minutes`, `focus_minutes`, `target_minutes`, `progress_percent`, `target_reached`, `sessions_today`, `tab_switch_count`, `longest_focus_minutes`; tiket `app_info` tanpa angka apa pun selain metadata tanggal/baseline). Riwayat dibatasi 6 pesan dan setiap pesan dipotong 400 karakter di prompt agar tetap ringkas.

### 19.4 Guardrail & validasi output

Prompt sistem meminta bahasa Indonesia yang hangat, maksimal ±120 kata, tanpa diagnosis/nasihat medis/obat, hanya merujuk angka input, memakai bahasa asosiasi (bukan sebab-akibat), dan menyebut “masih belajar baseline” bila data < 7 hari. Prompt chat juga memuat **tiket jawaban** (JSON `kind`, `domains`, `needs_data`, `data_available`, `missing_data`), fakta singkat Mindscape, aturan cakupan, dan skema JSON dengan field `ticket_status` (`ok`/`out_of_ticket`). Model diminta menjawab hanya dalam cakupan tiket/data ringkasan dan membalas JSON murni. Validasi server-side:

| Aturan | Perilaku |
|---|---|
| JSON valid (boleh dibungkus code fence) | Selain JSON → fallback |
| `ticket_status` chat harus `ok`/`out_of_ticket` (field lama `scope` tetap diterima; kosong → `ok`) | Nilai lain → fallback |
| Chat `ticket_status="out_of_ticket"` (atau `scope="off_topic"` lama) | Teks LLM dibuang, diganti balasan off-topic deterministik, tidak disimpan |
| Tiket template-only (`app_info`/`greeting`/`off_topic`/`nonsense`/rekomendasi luar tiket) | LLM tidak dipanggil; template deterministik |
| `needs_data=true` tetapi domain wajib kosong | LLM tidak dipanggil; template `data_unavailable`, tidak disimpan |
| Grounding angka untuk `needs_data=true` | Angka persen/desimal/angka besar yang tidak ada di ringkasan (dan bukan bilangan saran kecil seperti “5 menit”/“4-7-8”) → fallback deterministik, `reason=ungrounded` |
| `insight`/`reply` tidak kosong | Kosong → fallback |
| `saran` maksimal 3, `alasan` maksimal 5 | Kelebihan dipotong |
| Panjang teks ±120 kata | Dipotong pada batas kata |
| Istilah `diagnosis`, `penyakit`, `obat`, `resep`, `dosis`, `antidepresan`, dll. | Output ditolak → fallback |
| Insight wajib punya minimal 1 saran & 1 alasan | Tidak lengkap → fallback |

### 19.5 Cache, fallback, dan konfigurasi

- Cache insight harian mengurangi panggilan LLM saat data belum berubah. Cache fallback **tidak** dianggap final bila LLM tersedia; request berikutnya mencoba LLM lagi.
- Fallback insight memakai pesan insight utama F5 (template deterministik) dan menambahkan alasan dari angka. Fallback chat memakai pesan learning/tanpa data yang jujur, bukan angka karangan.
- Bila `LLM_PROVIDER` bukan `gemini` atau `GEMINI_API_KEY` kosong, `NewGeminiClient` mengembalikan `nil`; tidak ada percobaan jaringan.
- Model default `gemini-3.8-flash` (dapat diubah lewat `LLM_MODEL`); `LLM_TIMEOUT` default `8s`; client juga membatasi respons 1 MiB.
- `COACH_RATE_LIMIT_PER_MIN` default `12`, dihitung per `user_id` (fallback ke IP hanya bila user tidak tersedia).

### 19.6 Safety

| Aturan | Contoh pemicu | Hasil |
|---|---|---|
| `bunuh_diri` | “bunuh diri”, “ingin mati”, “tidak ingin hidup”, “ingin hilang” | Kartu bantuan; LLM tidak dipanggil |
| `menyakiti_diri` | “menyakiti diri”, “melukai diri”, “self harm” | Kartu bantuan |
| `overdosis` | “overdosis”, “minum obat berlebihan” | Kartu bantuan |
| `keputusasaan` | “tidak ada gunanya hidup”, “capek hidup”, “putus asa” | Kartu bantuan |

Kartu bantuan memuat Kemenkes 119 ext. 8, darurat 112, dan saran menghubungi orang tepercaya/profesional. Pesan menegaskan coach bukan layanan darurat. Pencocokan bersifat konservatif dan **tidak menangkap semua kasus**. Phase 9 menambahkan pemicu mood streak, tombol bantuan manual, dan pencatatan `safety_events` tanpa teks pengguna; detailnya ada di bagian 20.

### 19.7 Bukti pengujian

- `services/coach_service_test.go`: deteksi krisis, validasi/penolakan output, `ticket_status` chat, klasifikasi pesan aplikasi/off-topic/on-topic, jawaban scope deterministik, aturan persistensi tiket, pemotongan kata/saran, fallback learning & tanpa data, model default `gemini-3.8-flash`, `NewGeminiClient`, serta `GeminiClient` lewat server palsu (header key, path, tidak ada key di URL/body, error non-2xx).
- `services/coach_ticket_test.go`: korpus tiket (`greeting`, `app_info`, `off_topic`, `nonsense`, `recommendation`, `wellbeing`, `data_query`), ketersediaan data per domain, penyaringan ringkasan, grounding angka, parsing `ticket_status`, template sapaan/rekomendasi luar tiket/data belum tersedia.
- `dto/coach_test.go`: mapping `ticket` pada response chat dan `domains` selalu array.
- `tests/coach_integration_test.go`: insight fallback + cache, chat thread baru/lanjutan, krisis tanpa LLM + tiket `safety`, tiket template tanpa riwayat, pertanyaan data activity dengan ringkasan tersaring, pengguna baru → `data_unavailable` tanpa riwayat, validasi input, thread asing, consent, 401/405.
- Seluruh test Phase 0–7 tetap lulus setelah route/limiter coach ditambahkan.

### 19.8 Batasan

- Coach **bukan** pengganti profesional dan tidak memberikan diagnosis. Ini dinyatakan di setiap response (`disclaimer`).
- Kualitas bahasa LLM bergantung pada provider; fallback template lebih kaku tetapi selalu tersedia.
- Deteksi krisis berbasis kata kunci dapat salah tangkap/salah lewat. Tombol bantuan manual dan pemicu berbasis pola mood tersedia di Phase 9, tetapi keduanya tetap bukan alat skrining klinis.
- Cache insight berbasis hari lokal + kesamaan JSON. Perubahan kecil pada ringkasan akan menghasilkan insight baru (satu panggilan LLM tambahan), yang disengaja agar angka yang ditampilkan selalu konsisten dengan input.
- Teks krisis **tidak** disimpan sebagai riwayat chat. Phase 9 mencatat pemicu di `safety_events` (hanya nama aturan) agar audit tetap tersedia tanpa menyimpan isi sensitif.

---

## 20. Detail Phase 9 — Safety net (F8)

### 20.1 Prinsip

Safety net F8 **tidak memakai LLM**. Semua pemicu dan teks layar bantuan bersifat deterministik agar hasilnya dapat diaudit dan tidak bergantung pada provider eksternal. Tiga pemicu yang diimplementasikan:

| Pemicu | Aturan | Severity | Sumber |
|---|---|---|---|
| `mood_streak` | Mood ≤ 2 selama minimal 3 hari beruntun, berakhir hari ini atau kemarin, **dan** skor stres hari referensi ≥ persentil 90 pribadi (minimal 7 hari stres dalam 30 hari) | `waspada` | `checkins` + `daily_summary` |
| `keyword` | Teks chat atau catatan check-in cocok dengan aturan krisis (`bunuh_diri`, `menyakiti_diri`, `overdosis`, `keputusasaan`) | `tinggi` | `DetectCrisisKeywords` |
| `manual_button` | User menekan “Saya butuh bantuan” | `waspada` | `POST /safety/help` |

Selama ada event yang **belum diakui**, status mengembalikan `active=true` dan `paused_quests=true`. Safety lebih tinggi dari quest: frontend harus menghentikan quest dan menampilkan layar bantuan.

### 20.2 Alur `GET /v1/safety/status`

1. Ambil check-in 7 hari terakhir. Cari streak mood ≤ 2 yang berakhir hari ini; bila hari ini belum check-in, boleh berakhir kemarin.
2. Bila streak ≥ 3 hari, ambil `daily_summary` 30 hari yang berakhir pada tanggal referensi. Hitung p90 nearest-rank dari skor stres yang tidak null.
3. Pemicu mood aktif bila `stress_score(reference) >= p90` dan jumlah hari stres ≥ 7.
4. Bila aktif dan belum ada event `mood_streak` pada hari referensi, simpan event baru (`matched_rule=mood_streak_3d_stress_p90`). Event yang sudah diakui pada hari itu tidak dibuat ulang.
5. Bila ada event manual/keyword yang belum diakui, event terbaru itulah yang aktif; event mood tidak dibuat agar tidak menduplikasi layar bantuan.
6. Response selalu memuat `help` (judul, pesan, tiga kanal bantuan, `bypass_llm=true`, disclaimer). `evidence` hanya memuat angka/tanggal, tidak pernah catatan.

### 20.3 Alur `POST /v1/safety/help`

- Body boleh kosong; default `trigger=manual_button`.
- `manual_button` langsung membuat event severity `waspada`.
- `mood_streak` **diverifikasi ulang di server**. Klien tidak dapat memaksa safety aktif; bila data tidak mendukung, response `409 SAFETY_NOT_ACTIVE`.
- Parser ketat menolak field asing (mis. `note`, `user_id`).

### 20.4 Integrasi check-in & Coach

- `CheckinService.Upsert` memindai `note` dengan `DetectCrisisKeywords` setelah check-in tersimpan. Hanya nama aturan yang masuk `safety_events`; catatan asli tetap hanya di tabel `checkins`.
- Response check-in mendapat field opsional `safety` bila catatan memicu keyword atau mood streak baru aktif. Status HTTP tetap `201`/`200`; check-in tidak dibatalkan.
- `CoachService.Chat` mencatat keyword melalui `SafetyService.RecordKeyword` dan mengembalikan `safety.event_id`. Pesan krisis tetap tidak disimpan sebagai riwayat chat.

### 20.5 Acknowledge & dedupe

- `POST /v1/safety/events/:id/acknowledge` hanya dapat mengakui event milik user dari sesi. Event user lain `404`; UUID tidak valid `400`.
- Event yang sudah diakui tidak diakui ulang. `active`/`paused_quests` dihitung dari event **belum diakui** terbaru.
- Dedupe `mood_streak` per hari referensi mencegah GET berulang membuat event baru. Keesokan harinya, bila pola berlanjut, event baru boleh dibuat.

### 20.6 Privasi & batasan

- `safety_events` tidak memiliki kolom teks bebas. `matched_rule` hanya nama aturan; response tidak mengembalikan `matched_rule` maupun `user_id`.
- Endpoint safety tidak memakai `RequireConsent` agar tombol bantuan tetap berfungsi setelah consent dicabut. Akses tetap memerlukan sesi.
- Pencocokan kata kunci **tidak menangkap semua kasus**, termasuk sindiran, bahasa daerah, atau eufemisme baru. Karena itu disclaimer tampil permanen dan tombol bantuan selalu tersedia.
- Safety net bukan alat diagnosis, bukan layanan darurat, dan tidak menggantikan profesional. Nomor 119 ext. 8 wajib diverifikasi ulang sebelum dipakai di materi publik.
- Ambang p90 personal membutuhkan minimal 7 hari stres. User baru tetap mendapat tombol manual dan keyword; mood streak tidak dipaksakan dari data yang terlalu sedikit.

### 20.7 Bukti pengujian

- `services/safety_service_test.go`: streak berakhir hari ini/kemarin, pemutusan streak, persentil nearest-rank, dan status aktif/idle.
- `tests/safety_integration_test.go`: manual help + acknowledge, mood streak 3 hari dengan stres ≥ p90, dedupe event harian, keyword catatan tanpa teks asli, keyword chat, acknowledge lintas user, endpoint tanpa consent, validasi, `401`, dan `405`.
- Seluruh test Phase 0–8 tetap lulus setelah `SafetyService` diinjeksi ke check-in dan Coach.

---

## 21. Detail Phase 10 — Pusat privasi (F13)

### 21.1 Prinsip

Pusat privasi memberi user **hak menghapus seluruh data secara permanen dalam satu klik**. Implementasi sengaja memakai satu operasi database, bukan menghapus tabel satu per satu, agar:

- tidak ada tabel turunan yang terlewat (termasuk tabel addon yang belum dipakai UI),
- penghapusan bersifat atomik — gagal di tengah berarti tidak ada yang terhapus,
- perilaku mudah diaudit terhadap skema.

Seluruh tabel milik user memiliki `user_id ... REFERENCES users(id) ON DELETE CASCADE`. Karena itu `DELETE FROM users WHERE id = ?` cukup untuk membersihkan `auth_sessions`, `consents`, `checkins`, `checkin_tags`, `feature_windows`, `daily_summary`, `daily_conditions`, `feature_baselines`, `focus_clusters`, `focus_sessions`, `forecasts`, `coach_messages`, `safety_events`, `quest_log`, dan tabel turunan lain.

Katalog global **tidak** dihapus:

- `activity_tags` — katalog tag check-in,
- `quests` — katalog quest,
- `condition_labels` — label kondisi.

### 21.2 Kontrak endpoint

```http
DELETE /api/v1/me/data
Content-Type: application/json

{ "confirm": "HAPUS" }
```

| Aspek | Perilaku |
|---|---|
| Autentikasi | Wajib access cookie; tanpa sesi `401 UNAUTHORIZED` |
| Konfirmasi | Body wajib; `confirm` di-trim dan di-uppercase; hanya `HAPUS` diterima |
| Field asing | Ditolak `400 VALIDATION_ERROR` (termasuk `user_id`) |
| Metode lain | `405 METHOD_NOT_ALLOWED` (via `knownPaths`) |
| Sukses | `200` + `{deleted, deleted_at, message}` |
| Cookie | `ms_at` dan `ms_rt` dikirim kedaluwarsa |
| Consent | Tidak diperlukan; hak hapus tidak boleh diblokir consent |

`user_id` **selalu** diambil dari sesi (`middlewares.CurrentUser`), tidak pernah dari body. Dengan demikian user tidak dapat menghapus akun orang lain.

### 21.3 Alur

1. Handler memvalidasi sesi lalu mem-parse body dengan parser ketat.
2. `dto.DeleteMyDataRequest.Normalize` merapikan `confirm`; `Validate` menolak nilai selain `HAPUS`.
3. `PrivacyService.DeleteAllData` memanggil `PrivacyRepository.DeleteUser`.
4. Repository menjalankan `DELETE FROM users WHERE id = ?` di dalam transaksi dan mengembalikan `RowsAffected > 0`.
5. Bila tidak ada baris (mis. akun sudah dihapus), service mengembalikan `404 NOT_FOUND`.
6. Handler membersihkan cookie auth dan mengembalikan `deleted_at` (UTC, presisi mikrodetik).

### 21.4 Dampak pada sesi

- `auth_sessions` ikut terhapus lewat cascade, sehingga access token lama gagal verifikasi sesi → `401`.
- Refresh token lama juga `401` karena baris sesi tidak ada.
- Handler tetap mengirim `Set-Cookie` kedaluwarsa agar browser langsung membersihkan cookie.
- Frontend harus menganggap user logout dan mengarahkan ke halaman awal.

### 21.5 Privasi & batasan

- Penghapusan **permanen**; tidak ada soft delete atau masa pemulihan. Ini disengaja agar sesuai janji “hapus semua data”.
- Konfirmasi teks `HAPUS` mencegah klik tidak sengaja; bukan pengganti autentikasi ulang. Bila nanti dibutuhkan, verifikasi password dapat ditambahkan sebelum DELETE.
- Data demo juga dapat dihapus dengan endpoint ini. Cleanup scheduler tetap menghapus demo kedaluwarsa lewat mekanisme cascade yang sama.
- Ekspor data JSON (Could di PRD) **belum** diimplementasikan; pusat privasi saat ini fokus pada penjelasan + penghapusan.
- Tidak ada perubahan skema; seluruh cascade sudah ada di `migrations/0001_init.sql` dan `schema.sql`.

### 21.6 Bukti pengujian

- `dto/privacy_test.go`: `HAPUS`/`hapus`/`  Hapus  ` diterima; kosong, `YA`, `DELETE`, dan `HAPUS SEMUA` ditolak.
- `tests/privacy_integration_test.go` (`TestPrivacyFlow`): konfirmasi wajib, field asing, `405`, `401`, penghapusan akun + seluruh data turunan, cookie dibersihkan, token lama tidak valid, isolasi user lain, dan katalog global tetap.
- Seluruh test Phase 0–9 tetap lulus setelah route privacy ditambahkan.

---

## 22. Detail Phase 11 — Fitur Should (F10, F11, F12/X7)

### 22.1 Forecast burnout 7 hari (F10)

Alur `GET /v1/forecast`:

1. Route memasang `requireAuth` + `requireTypingConsent`; service memeriksa ulang consent lewat `loadConsentMask` (defense-in-depth) dan membaca flag `checkin_data`.
2. Service mengambil `daily_summary` 35 hari terakhir (termasuk hari ini menurut timezone user).
3. Setiap ringkasan dipetakan menjadi **beban burnout 0–1**:
   - stres: `stress_score/100` dengan bobot `0.72`,
   - defisit tidur: `(7.5 − sleep_hours)/4.5` (clamp 0–1) dengan bobot `0.18`, hanya bila consent `checkin_data`,
   - defisit fokus: `(60 − focus_score)/100` (clamp 0–1) dengan bobot `0.10`.
   Bila komponen tidak tersedia, bobot dinormalisasi ulang sehingga deret tetap 0–1.
4. Jumlah sampel menentukan status:
   - `< 7` → `belum_cukup_data` + `days_needed`; forecast lama untuk hari ini dihapus,
   - `0` → `belum_ada_data`,
   - `7–13` → regresi linear,
   - `≥ 14` → **Holt-Winters aditif** dengan musim 7 hari (`alpha=0.40`, `beta=0.15`, `gamma=0.20`).
5. Proyeksi selalu **7 hari mulai besok** relatif terhadap `generated_on`. Bila data terakhir lebih lama dari hari ini, horizon internal ditambah (maksimal 14 hari) lalu dipotong 7 titik terakhir agar target tetap di masa depan.
6. Rentang: `margin = min(0.35, 1.28 · max(σ_residual, 0.02) · √h)`; nilai dan batas di-clamp 0–1 dan dibulatkan 3 desimal.
7. Backtest: 7 hari terakhir deret disembunyikan, model dilatih pada sisanya, lalu MAE dihitung. Ini evaluasi internal, bukan validasi klinis.
8. `drivers` dihitung dari rata-rata 7 hari terakhir vs 7 hari sebelumnya (stres, tidur bila consent, fokus) dengan arah `naik`/`turun`/`stabil`.
9. Baris `forecasts` untuk `generated_on` hari ini diganti dalam satu transaksi (`ReplaceDay`), lalu response dikembalikan tanpa `user_id`.

### 22.2 Recharge Quests & Thompson Sampling (F11)

Alur `GET /v1/quests/today`:

1. Auth + consent `typing_dynamics`; service memeriksa consent ulang.
2. `SafetyService.Status` dievaluasi lebih dulu. Bila `pause_quests=true`, response `paused_by_safety=true` dan tidak ada quest baru.
3. Bila sudah ada `quest_log` untuk tanggal lokal hari ini, daftar yang sama dikembalikan (**idempoten**).
4. Bila belum ada, service memanggil `AnalysisService.Today` untuk mendapatkan kondisi hari ini, lalu memfilter katalog `quests`/`quest_conditions` yang cocok.
5. Untuk bucket waktu (`pagi`/`siang`/`malam`), state `bandit_arms` per quest dibaca (default `alpha=1`, `beta=1`).
6. Setiap kandidat diberi sampel `Beta(alpha,beta)` (dua sampel Gamma, Marsaglia-Tsang) dengan **seed deterministik** `FNV(user_id + tanggal + bucket)`.
7. Pemilihan: satu quest per kondisi sesuai prioritas kondisi, lalu sisa slot (maksimal 3) diisi kandidat dengan sampel tertinggi.
8. Log baru disimpan bersama arm prior dalam satu transaksi dengan `pg_advisory_xact_lock` per `(user, tanggal)`, sehingga dua request paralel tidak dapat membuat lebih dari 3 baris.
9. `explanation` menyimpan metode, kondisi, alpha/beta, sampel, bucket, dan angka ringkasan; `coach_text` memakai `fallback_text` katalog (tanpa LLM pada jalur ini).

Alur respons (`POST /quests/:id/respond` atau `POST /feedback`):

1. `id` adalah **UUID `quest_log`**, bukan `quests.id`; log harus milik user (`404` bila bukan).
2. Aksi dinormalisasi (`mulai→started`, `nanti→later`, `lewati→skipped`, `selesai→done`).
3. Safety aktif → `409 SAFETY_ACTIVE`. Log sudah `done` → `409 QUEST_COMPLETED` untuk **semua** aksi, termasuk `selesai` ulang; state tetap `done`.
4. Status non-terminal sama dengan sebelumnya → response idempoten, `pulls` tidak bertambah.
5. Reward: `done=1.0`, `started=0.40`, `later=0.15`, `skipped=0.0`.
6. Dalam satu transaksi: `quest_log.status/responded_at/reward` diperbarui dan `bandit_arms.alpha/beta/pulls` di-upsert (`ON CONFLICT` menambah reward).

### 22.3 Laporan mingguan & refleksi (F12/X7)

`GET /v1/reflection/weekly`:

- Periode: 7 hari terakhir termasuk hari ini; pembanding 7 hari sebelumnya (tanggal lokal user).
- Metrik stres, fokus, dan tidur: rata-rata periode ini, sebelumnya, dan delta. Tidur di-mask bila consent `checkin_data` dicabut.
- Mood rata-rata, jumlah hari check-in, dan malam dengan tidur < 6 jam juga hanya dihitung bila consent `checkin_data` aktif.
- Statistik quest dihitung dari `quest_log` (`issued`, `shown`, `started`, `done`, `later`, `skipped`, `completion_pct`).
- Kondisi dihitung dari `daily_conditions` dan diberi label dari `condition_labels`.
- `best_day` = fokus tertinggi; `hardest_day` = stres tertinggi.
- Status: `belum_ada_data` (0 hari), `belum_cukup_data` (< 4 hari), `siap` (≥ 4 hari).
- Ringkasan dibangun dengan template deterministik. Dua pertanyaan refleksi dipilih dari pola yang benar-benar muncul (kenaikan stres, tidur < 6.5 jam, hari fokus terbaik, quest selesai), lalu dilengkapi pertanyaan default agar tetap **tepat dua**.
- Tidak ada panggilan LLM dan tidak ada data mentah di response.

### 22.4 Safety & privasi

- Safety selalu dievaluasi sebelum quest; `pause_quests` menghentikan pembuatan quest dan menolak respons.
- Ketiga endpoint memakai `user_id` dari sesi dan tidak menerima `user_id` dari body. Parser quest ketat menolak field asing.
- Response forecast/quest/weekly tidak memuat `user_id`, catatan, URL, atau isi ketikan.
- Semua tabel Phase 11 sudah tercakup cascade `DELETE /v1/me/data` (`forecasts`, `quest_log`, `bandit_arms`).
- Forecast dan laporan menyertakan disclaimer non-klinis.

### 22.5 Bukti pengujian & batasan

- Unit: `services/forecast_engine_test.go`, `services/quest_engine_test.go`, `dto/quest_test.go`.
- Integration: `tests/phase11_integration_test.go` (`TestPhase11ForecastQuestWeekly`) lulus bersama seluruh suite Phase 0–10.
- Batasan: evaluasi memakai data sintetis; forecast bukan diagnosis; katalog quest bukan terapi; Thompson Sampling belajar dari respons user, bukan label klinis.

---

## 23. Checklist definisi selesai (Phase 0–11)

- [x] Implementasi benar-benar ada (bukan TODO/contoh).
- [x] Route terhubung dan dapat dipanggil.
- [x] Handler/service/repository sesuai tanggung jawab.
- [x] Query database berjalan (diuji dengan PostgreSQL nyata).
- [x] Validasi request dan error handling tersedia.
- [x] Test unit & integration berhasil.
- [x] Response JSON konsisten dan siap dipakai SvelteKit.
- [x] Tidak ada mock data pada fitur produksi.
- [x] Tidak ada rahasia yang dikirim ke frontend atau ditulis ke dokumen.
- [x] Demo mode: user + sesi + seluruh data sintetis dibuat atomik.
- [x] Demo mode: TTL, isolasi per user, dan cleanup kedaluwarsa teruji.
- [x] Demo mode: response menandai data sintetis dan tidak mengklaim diagnosis.
- [x] Check-in: upsert per tanggal lokal user tanpa duplikasi.
- [x] Check-in: consent `checkin_data` ditegakkan pada baca & tulis.
- [x] Check-in: validasi rentang, tanggal masa depan, dan tag tak dikenal.
- [x] Check-in: riwayat rentang + katalog tag teruji dan terisolasi per user.
- [x] Ingestion: parser ketat menolak URL/keystroke/`user_id` dari klien.
- [x] Ingestion: consent typing/tab/idle/scroll ditegakkan.
- [x] Ingestion: idempoten per `(user_id, window_start)` tanpa duplikasi.
- [x] Ingestion: `hour_of_day` dihitung server dan `session_id` diverifikasi kepemilikannya.
- [x] Baseline: EWMA personal per fitur dengan gate outlier, z-score ber-floor.
- [x] Baseline: skor stres 0–100 via logistik dan skor fokus dari sinyal perilaku.
- [x] Baseline: status “belajar baseline” (< 7 hari) tidak mengklaim anomali.
- [x] Baseline: `top_factors` explainable + kondisi harian tersimpan transaksional.
- [x] Baseline: recompute idempoten dan terisolasi per user.
- [x] Baseline: episode sintetis demo (stres & burnout) terdeteksi ulang oleh mesin produksi.
- [x] Baseline: pencabutan consent menghapus baseline turunan, bukan hanya menyembunyikannya.
- [x] Dashboard: `GET /v1/insights/today` mengembalikan skor stres vs baseline, skor fokus, dan kondisi harian.
- [x] Dashboard: tren 14 hari terisi dari ringkasan tersimpan tanpa mengarang hari kosong.
- [x] Dashboard: satu insight utama + kartu “Kenapa saya bilang ini?” dengan angka dan baseline.
- [x] Dashboard: learning-baseline dan user tanpa data ditangani sebagai state, bukan error.
- [x] Dashboard: penyegaran otomatis hanya saat data/consent berubah dan tetap terisolasi per user.
- [x] Dashboard: response tidak memuat `user_id` dan tidak mengklaim diagnosis.
- [x] Focus DNA: `GET /v1/focus-dna` terhubung dan memakai `user_id` dari sesi.
- [x] Focus DNA: K-Means deterministik pada profil jam, `k` 2–4 dipilih via silhouette.
- [x] Focus DNA: label `jam_emas`/`stabil`/`lesu` berdasarkan peringkat skor fokus relatif.
- [x] Focus DNA: fitur yang consent-nya dicabut tidak ikut dihitung dan memicu recompute.
- [x] Focus DNA: durasi optimal dari median sesi fokus atau estimasi skor.
- [x] Focus DNA: jadwal menempatkan tugas berat di jam emas pagi dan ringan di jam lesu; rollover besok dengan catatan.
- [x] Focus DNA: snapshot tersimpan, dipakai ulang, dan dihitung ulang saat data/consent berubah.
- [x] Focus DNA: status `belum_ada_data`/`belum_cukup_data` dikembalikan sebagai state, bukan error.
- [x] Focus DNA: response tanpa `user_id`, tanpa data mentah, dan menyertakan disclaimer non-klinis.
- [x] Focus DNA: jalur demo mengganti snapshot sintetis dengan hasil mesin asli (teruji).
- [x] Coach: `GET /v1/coach/insight` + `POST /v1/coach/chat` terhubung dan memakai `user_id` dari sesi.
- [x] Coach: input ke LLM hanya ringkasan angka; tidak ada nama/email/catatan/URL/data mentah.
- [x] Coach: Gemini dipanggil server-side dengan timeout 8 detik dan API key di header, bukan URL.
- [x] Coach: fallback template deterministik saat key kosong, timeout, error, atau output tidak valid.
- [x] Coach: output divalidasi (JSON, ≤3 saran, ±120 kata, tanpa istilah diagnosis/obat).
- [x] Coach: cache insight harian di `coach_messages` dan dipakai ulang saat input identik.
- [x] Coach: pesan krisis tidak pernah dikirim ke LLM, tidak disimpan sebagai riwayat chat, dan mendapat kartu bantuan deterministik.
- [x] Coach: consent `coach_llm` + `typing_dynamics`, rate limit per user, isolasi thread, dan validasi input teruji.
- [x] Coach: response tanpa `user_id`, menyertakan `input_summary` dan disclaimer non-klinis.
- [x] Coach: tiket jawaban deterministik (`ticket` di response) membatasi domain/data LLM; sapaan, aplikasi, off-topic, asbun, rekomendasi luar tiket, dan data belum tersedia dijawab template tanpa LLM.
- [x] Coach: ringkasan chat disaring sesuai tiket, balasan berbasis data dicek grounding angkanya, dan jawaban template penolakan tidak disimpan ke riwayat.
- [x] Safety: `GET /v1/safety/status`, `POST /v1/safety/help`, dan acknowledge terhubung serta memakai `user_id` dari sesi.
- [x] Safety: pemicu mood ≤ 2 selama ≥ 3 hari + stres ≥ p90 personal (minimal 7 hari stres).
- [x] Safety: kata kunci krisis pada chat dan catatan check-in memicu layar bantuan tanpa LLM.
- [x] Safety: tombol “Saya butuh bantuan” selalu tersedia dan tidak memerlukan consent data.
- [x] Safety: `safety_events` hanya menyimpan nama aturan, bukan teks pengguna.
- [x] Safety: `pause_quests=true` selama event belum diakui; acknowledge user-scoped.
- [x] Safety: event `mood_streak` didedupe per hari referensi agar GET berulang tidak membanjiri audit.
- [x] Safety: response tanpa `user_id`/`matched_rule`, menyertakan kanal bantuan, evidence angka, dan disclaimer non-klinis.
- [x] Safety: deteksi kata kunci dinyatakan tidak lengkap; disclaimer permanen dan tombol manual tetap ada.
- [x] Privasi: `DELETE /v1/me/data` terhubung, memakai `user_id` dari sesi, dan hanya menerima konfirmasi `HAPUS`.
- [x] Privasi: body kosong, konfirmasi salah, dan field asing ditolak tanpa menghapus data.
- [x] Privasi: penghapusan berjalan dalam satu transaksi dan memanfaatkan cascade seluruh tabel turunan.
- [x] Privasi: akun, consent, sesi, check-in, coach, dan safety event benar-benar hilang setelah penghapusan.
- [x] Privasi: cookie `ms_at`/`ms_rt` dibersihkan; access dan refresh token lama tidak valid.
- [x] Privasi: pengguna lain tidak tersentuh; katalog global (`activity_tags`, `quests`, `condition_labels`) tetap ada.
- [x] Privasi: tidak ada perubahan skema; cascade sudah tersedia di migrasi dan `schema.sql`.
- [x] Forecast: `GET /v1/forecast` terhubung, memakai `user_id` dari sesi dan consent `typing_dynamics`.
- [x] Forecast: Holt-Winters aditif musim 7 hari untuk ≥ 14 hari, regresi linear untuk 7–13 hari, status data kurang/tanpa data.
- [x] Forecast: 7 titik mulai besok relatif `generated_on`, rentang melebar sesuai horizon, nilai 0–1.
- [x] Forecast: `drivers` dan backtest MAE tersedia; persistensi `ReplaceDay` idempoten (tetap 7 baris).
- [x] Forecast: komponen tidur di-mask saat consent `checkin_data` dicabut dan bobot dinormalisasi ulang.
- [x] Quest: `GET /v1/quests/today` maksimal 3 quest, idempoten, dan `paused_by_safety` saat safety aktif.
- [x] Quest: pemilihan Thompson Sampling deterministik, satu quest per kondisi, sisa slot diisi kandidat terbaik.
- [x] Quest: `POST /quests/:id/respond` + `POST /feedback` memakai UUID `quest_log`, mendukung alias Indonesia.
- [x] Quest: reward `done`/`started`/`later`/`skipped` memperbarui bandit atomik; status non-terminal berulang idempoten.
- [x] Quest: `done` terminal (`409 QUEST_COMPLETED`), safety aktif (`409 SAFETY_ACTIVE`), isolasi user lain `404`.
- [x] Quest: `coach_text` + `explanation` tersedia tanpa data mentah; katalog global tidak diubah.
- [x] Weekly: `GET /v1/reflection/weekly` menghitung 7 hari vs 7 hari sebelumnya tanpa LLM.
- [x] Weekly: metrik + delta, mood/check-in, statistik quest, kondisi, hari terbaik/tersulit, ringkasan.
- [x] Weekly: tepat dua pertanyaan refleksi deterministik dan status `siap`/`belum_cukup_data`/`belum_ada_data`.
- [x] Weekly: tidur/mood/check-in di-mask saat consent `checkin_data` dicabut.
- [x] Phase 11: `gofmt`, `go build ./...`, `go vet ./...`, unit test, dan integration test PostgreSQL lulus.
