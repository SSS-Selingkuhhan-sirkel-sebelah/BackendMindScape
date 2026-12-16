-- =====================================================================
-- Mindscape: skema PostgreSQL (Techcomfest 2027, Sub-Tema 3)
-- Butuh PostgreSQL 13+ (gen_random_uuid() bawaan) dan ekstensi citext.
-- Bagian [CORE]  = mendukung fitur utama F1-F9, F13, F14
-- Bagian [ADDON] = mendukung fitur tambahan X1-X7 (PRD bagian 18)
-- Jalankan: psql "$DATABASE_URL" -f schema.sql
-- =====================================================================

CREATE EXTENSION IF NOT EXISTS citext;

CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- =====================================================================
-- [CORE] Identitas, sesi, consent
-- =====================================================================

CREATE TABLE users (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  email           CITEXT UNIQUE,
  password_hash   TEXT,                                  -- argon2/bcrypt, NULL untuk akun demo
  display_name    TEXT NOT NULL,
  timezone        TEXT NOT NULL DEFAULT 'Asia/Jakarta',
  is_demo         BOOLEAN NOT NULL DEFAULT false,
  demo_expires_at TIMESTAMPTZ,                           -- akun demo dibersihkan setelah lewat
  onboarded_at    TIMESTAMPTZ,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT users_real_account_chk CHECK (is_demo OR (email IS NOT NULL AND password_hash IS NOT NULL)),
  CONSTRAINT users_demo_expiry_chk  CHECK (NOT is_demo OR demo_expires_at IS NOT NULL)
);

CREATE TABLE auth_sessions (
  id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  refresh_token_hash TEXT NOT NULL UNIQUE,               -- simpan hash, bukan token
  user_agent         TEXT,
  expires_at         TIMESTAMPTZ NOT NULL,
  revoked_at         TIMESTAMPTZ,
  created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_auth_sessions_user ON auth_sessions (user_id);

CREATE TABLE consents (
  user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  signal         TEXT NOT NULL CHECK (signal IN
                   ('typing_dynamics','tab_activity','idle_activity',
                    'scroll_activity','checkin_data','coach_llm','focus_notes')),
  granted        BOOLEAN NOT NULL,
  policy_version TEXT NOT NULL DEFAULT 'v1',
  granted_at     TIMESTAMPTZ,
  revoked_at     TIMESTAMPTZ,
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, signal)
);

-- =====================================================================
-- [CORE] Focus Room: tugas, sesi fokus, fitur agregat (F4)
-- Isi ketikan, URL, dan nama situs TIDAK pernah disimpan.
-- =====================================================================

CREATE TABLE tasks (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  for_date     DATE,
  client_id    TEXT,
  title        TEXT NOT NULL,
  task_type    TEXT NOT NULL DEFAULT 'general'
               CHECK (task_type IN ('deep_work','study','creative','admin','general')),
  difficulty   TEXT NOT NULL DEFAULT 'ringan'
               CHECK (difficulty IN ('berat','sedang','ringan')),
  position     INT NOT NULL DEFAULT 0,
  est_minutes  INT CHECK (est_minutes > 0),
  due_date     DATE,
  status       TEXT NOT NULL DEFAULT 'todo' CHECK (status IN ('todo','doing','done')),
  completed_at TIMESTAMPTZ,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_tasks_user_status ON tasks (user_id, status);
CREATE INDEX idx_tasks_user_for_date ON tasks (user_id, for_date, position);
CREATE UNIQUE INDEX idx_tasks_user_date_client
  ON tasks (user_id, for_date, client_id)
  WHERE for_date IS NOT NULL AND client_id IS NOT NULL;

CREATE TABLE focus_notes (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  for_date    DATE NOT NULL,
  session_id  UUID,
  note_cipher TEXT NOT NULL,
  expires_at  TIMESTAMPTZ NOT NULL,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (user_id, for_date)
);
CREATE INDEX idx_focus_notes_expires ON focus_notes (expires_at);

CREATE TABLE focus_sessions (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  task_id         UUID REFERENCES tasks(id) ON DELETE SET NULL,
  started_at      TIMESTAMPTZ NOT NULL,
  ended_at        TIMESTAMPTZ,
  planned_minutes INT CHECK (planned_minutes > 0),
  end_reason      TEXT CHECK (end_reason IN ('completed','interrupted','abandoned')),
  self_rating     SMALLINT CHECK (self_rating BETWEEN 1 AND 5),
  CONSTRAINT focus_sessions_time_chk CHECK (ended_at IS NULL OR ended_at >= started_at)
);
CREATE INDEX idx_focus_sessions_user_time ON focus_sessions (user_id, started_at DESC);

CREATE TABLE feature_windows (
  id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  session_id       UUID REFERENCES focus_sessions(id) ON DELETE SET NULL,
  window_start     TIMESTAMPTZ NOT NULL,
  window_end       TIMESTAMPTZ NOT NULL,
  hour_of_day      SMALLINT NOT NULL CHECK (hour_of_day BETWEEN 0 AND 23), -- jam lokal pengguna
  typing_wpm       NUMERIC(6,2),
  error_rate       NUMERIC(5,4) CHECK (error_rate BETWEEN 0 AND 1),
  pause_ms_median  INT,
  tab_leave_count  INT NOT NULL DEFAULT 0,
  idle_ratio       NUMERIC(5,4) CHECK (idle_ratio BETWEEN 0 AND 1),
  scroll_velocity  NUMERIC(8,2),
  task_type        TEXT,
  UNIQUE (user_id, window_start),                         -- ingest idempoten
  CONSTRAINT feature_windows_time_chk CHECK (window_end > window_start)
);
CREATE INDEX idx_feature_windows_user_time ON feature_windows (user_id, window_start);
-- Opsional bila data besar: partisi per bulan pada window_start.

-- =====================================================================
-- [CORE] Check-in harian (F3)
-- =====================================================================

CREATE TABLE activity_tags (                              -- katalog tag aktivitas
  id       SMALLINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code     TEXT NOT NULL UNIQUE,
  label    TEXT NOT NULL,
  category TEXT NOT NULL CHECK (category IN ('gerak','sosial','tidur','layar','kerja','lainnya'))
);

CREATE TABLE checkins (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  checkin_date DATE NOT NULL,
  mood         SMALLINT NOT NULL CHECK (mood BETWEEN 1 AND 5),
  energy       SMALLINT CHECK (energy BETWEEN 1 AND 5),
  stress_self  SMALLINT CHECK (stress_self BETWEEN 1 AND 5),
  sleep_hours  NUMERIC(3,1) CHECK (sleep_hours BETWEEN 0 AND 24),
  note         TEXT,                                      -- opsional, data sensitif
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (user_id, checkin_date)                          -- isi ulang = upsert
);

CREATE TABLE checkin_tags (
  checkin_id UUID NOT NULL REFERENCES checkins(id) ON DELETE CASCADE,
  tag_id     SMALLINT NOT NULL REFERENCES activity_tags(id),
  PRIMARY KEY (checkin_id, tag_id)
);

-- Pelacakan waktu aktif web (Phase 12). Hanya durasi agregat dan jumlah pindah
-- tab; tidak ada keystroke, URL, nama situs, kamera, atau mikrofon.
CREATE TABLE activity_sessions (
  id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  session_date     DATE NOT NULL,                         -- tanggal lokal saat sesi dimulai
  started_at       TIMESTAMPTZ NOT NULL,
  last_seen_at     TIMESTAMPTZ NOT NULL,                  -- heartbeat terakhir yang tersimpan
  ended_at         TIMESTAMPTZ,
  active_seconds   INT NOT NULL DEFAULT 0 CHECK (active_seconds >= 0),
  tab_switch_count INT NOT NULL DEFAULT 0 CHECK (tab_switch_count >= 0),
  end_reason       TEXT CHECK (end_reason IN
                     ('tab_closed','heartbeat_timeout','day_changed','manual')),
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT activity_sessions_time_chk
    CHECK (last_seen_at >= started_at AND (ended_at IS NULL OR ended_at >= started_at))
);
CREATE INDEX idx_activity_sessions_user_date
  ON activity_sessions (user_id, session_date DESC);
-- Maksimal satu sesi terbuka per user.
CREATE UNIQUE INDEX idx_activity_sessions_one_open
  ON activity_sessions (user_id) WHERE ended_at IS NULL;

CREATE TABLE activity_hourly (
  user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  activity_date    DATE NOT NULL,                         -- tanggal lokal
  hour             SMALLINT NOT NULL CHECK (hour BETWEEN 0 AND 23),
  active_seconds   INT NOT NULL DEFAULT 0 CHECK (active_seconds >= 0),
  tab_switch_count INT NOT NULL DEFAULT 0 CHECK (tab_switch_count >= 0),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, activity_date, hour)
);

-- =====================================================================
-- [CORE] Hasil ML: baseline, ringkasan harian, kondisi, Focus DNA, forecast
-- =====================================================================

CREATE TABLE feature_baselines (                          -- baseline personal (EWMA)
  user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  feature    TEXT NOT NULL CHECK (feature IN
               ('typing_wpm','error_rate','pause_ms_median',
                'tab_leave_count','idle_ratio','scroll_velocity')),
  ewma_mean  DOUBLE PRECISION NOT NULL,
  ewma_var   DOUBLE PRECISION NOT NULL,
  n_obs      INT NOT NULL DEFAULT 0,
  n_days     INT NOT NULL DEFAULT 0,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, feature)
);

CREATE TABLE daily_summary (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  summary_date    DATE NOT NULL,
  stress_score    NUMERIC(5,2) CHECK (stress_score BETWEEN 0 AND 100),
  focus_score     NUMERIC(5,2) CHECK (focus_score BETWEEN 0 AND 100),
  sleep_hours     NUMERIC(3,1),
  mood_avg        NUMERIC(3,2),
  deviation_sigma NUMERIC(5,2),                           -- jarak dari baseline, dalam sigma
  top_factors     JSONB NOT NULL DEFAULT '[]',            -- bahan kartu "Kenapa saya bilang ini?"
  baseline_ready  BOOLEAN NOT NULL DEFAULT false,         -- false = masih "belajar baseline"
  data_days       INT NOT NULL DEFAULT 0,
  confidence      TEXT CHECK (confidence IN ('rendah','sedang','tinggi')),  -- X6
  computed_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (user_id, summary_date)
);

CREATE TABLE condition_labels (                           -- lookup label kondisi
  code             TEXT PRIMARY KEY,
  description      TEXT NOT NULL,
  rule_description TEXT NOT NULL
);

CREATE TABLE daily_conditions (                           -- label kondisi yang terpicu per hari
  user_id        UUID NOT NULL,
  summary_date   DATE NOT NULL,
  condition_code TEXT NOT NULL REFERENCES condition_labels(code),
  PRIMARY KEY (user_id, summary_date, condition_code),
  FOREIGN KEY (user_id, summary_date)
    REFERENCES daily_summary (user_id, summary_date) ON DELETE CASCADE
);

CREATE TABLE focus_clusters (                             -- Focus DNA (K-Means)
  id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  run_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
  is_current         BOOLEAN NOT NULL DEFAULT true,
  k                  SMALLINT NOT NULL CHECK (k BETWEEN 2 AND 4),   -- level run, diulang per baris
  silhouette         NUMERIC(4,3),
  cluster_idx        SMALLINT NOT NULL,
  label              TEXT NOT NULL CHECK (label IN ('jam_emas','stabil','lesu')),
  peak_hours         SMALLINT[] NOT NULL,
  avg_focus_minutes  NUMERIC(5,1),
  avg_focus_score    NUMERIC(5,2),
  centroid           JSONB,
  UNIQUE (user_id, run_at, cluster_idx)
);
CREATE INDEX idx_focus_clusters_current ON focus_clusters (user_id) WHERE is_current;

CREATE TABLE forecasts (                                  -- forecast burnout 7 hari
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  generated_on DATE NOT NULL,
  target_date  DATE NOT NULL,
  burnout_risk NUMERIC(4,3) NOT NULL CHECK (burnout_risk BETWEEN 0 AND 1),
  risk_lower   NUMERIC(4,3) CHECK (risk_lower BETWEEN 0 AND 1),
  risk_upper   NUMERIC(4,3) CHECK (risk_upper BETWEEN 0 AND 1),
  method       TEXT NOT NULL CHECK (method IN ('holt_winters','linear')),
  drivers      JSONB NOT NULL DEFAULT '[]',
  UNIQUE (user_id, generated_on, target_date),
  CONSTRAINT forecasts_date_chk CHECK (target_date > generated_on)
);

-- =====================================================================
-- [CORE] AI Coach dan safety net (F7, F8)
-- =====================================================================

CREATE TABLE coach_messages (
  id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  thread_id     UUID NOT NULL DEFAULT gen_random_uuid(),
  kind          TEXT NOT NULL CHECK (kind IN
                  ('daily_insight','chat','weekly_reflection','quest_text')),
  role          TEXT NOT NULL CHECK (role IN ('user','assistant')),
  content       TEXT NOT NULL,
  input_summary JSONB,                                    -- angka yang dikirim ke LLM (explainability)
  model         TEXT,
  latency_ms    INT,
  fallback_used BOOLEAN NOT NULL DEFAULT false,           -- true = kalimat template, LLM gagal
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_coach_messages_user_time ON coach_messages (user_id, created_at DESC);

CREATE TABLE safety_events (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  trigger_type    TEXT NOT NULL CHECK (trigger_type IN
                    ('mood_streak','keyword','manual_button')),
  matched_rule    TEXT,                                   -- nama aturan, BUKAN teks asli pengguna
  severity        TEXT NOT NULL CHECK (severity IN ('waspada','tinggi')),
  help_shown_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  acknowledged_at TIMESTAMPTZ
);
CREATE INDEX idx_safety_events_user ON safety_events (user_id, help_shown_at DESC);

-- =====================================================================
-- [ADDON] Recharge Quests (X1, juga mencakup saran istirahat X2)
-- Tabel "interventions" pada PRD awal digabung ke quest_log (kolom source).
-- =====================================================================

CREATE TABLE quests (                                     -- katalog quest buatan tim
  id            SMALLINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code          TEXT NOT NULL UNIQUE,
  title         TEXT NOT NULL,
  description   TEXT NOT NULL,
  category      TEXT NOT NULL CHECK (category IN
                  ('napas','gerak','istirahat_mata','refleksi',
                   'perencanaan','tidur','sosial','pemeliharaan')),
  duration_min  SMALLINT NOT NULL CHECK (duration_min > 0),
  fallback_text TEXT NOT NULL,                            -- kalimat template bila LLM gagal
  is_active     BOOLEAN NOT NULL DEFAULT true,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE quest_conditions (                           -- quest cocok untuk kondisi apa
  quest_id       SMALLINT NOT NULL REFERENCES quests(id) ON DELETE CASCADE,
  condition_code TEXT NOT NULL REFERENCES condition_labels(code),
  PRIMARY KEY (quest_id, condition_code)
);

CREATE TABLE quest_log (
  id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  quest_id       SMALLINT NOT NULL REFERENCES quests(id),
  condition_code TEXT REFERENCES condition_labels(code),
  source         TEXT NOT NULL DEFAULT 'daily' CHECK (source IN ('daily','in_session')),
  session_id     UUID REFERENCES focus_sessions(id) ON DELETE SET NULL,
  trigger_type   TEXT CHECK (trigger_type IN ('daily_plan','fatigue_index','manual')),
  issued_date    DATE NOT NULL,
  time_bucket    TEXT NOT NULL CHECK (time_bucket IN ('pagi','siang','malam')),
  status         TEXT NOT NULL DEFAULT 'shown'
                 CHECK (status IN ('shown','started','done','later','skipped')),
  shown_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  responded_at   TIMESTAMPTZ,
  stress_before  NUMERIC(5,2),
  stress_after   NUMERIC(5,2),
  reward         NUMERIC(4,3) CHECK (reward BETWEEN 0 AND 1),  -- dipakai update alpha/beta
  coach_text     TEXT,
  explanation    JSONB                                    -- isi kartu "Kenapa quest ini?"
);
CREATE INDEX idx_quest_log_user_date ON quest_log (user_id, issued_date);
CREATE INDEX idx_quest_log_user_quest ON quest_log (user_id, quest_id);
-- Batas maksimal 3 quest per hari ditegakkan di aplikasi (Go).

CREATE TABLE bandit_arms (                                -- state Thompson Sampling
  user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  quest_id    SMALLINT NOT NULL REFERENCES quests(id) ON DELETE CASCADE,
  time_bucket TEXT NOT NULL CHECK (time_bucket IN ('pagi','siang','malam')),
  alpha       NUMERIC(8,3) NOT NULL DEFAULT 1 CHECK (alpha > 0),
  beta        NUMERIC(8,3) NOT NULL DEFAULT 1 CHECK (beta > 0),
  pulls       INT NOT NULL DEFAULT 0,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, quest_id, time_bucket)
);

-- =====================================================================
-- [ADDON] Drift (X3), pola pribadi (X4), jadwal pintar (X5)
-- =====================================================================

CREATE TABLE drift_events (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  metric          TEXT NOT NULL CHECK (metric IN ('stress','focus')),
  direction       TEXT NOT NULL CHECK (direction IN ('memburuk','membaik')),
  started_on      DATE NOT NULL,
  detected_on     DATE NOT NULL,
  duration_days   INT,
  cusum_value     NUMERIC(8,3),
  severity        TEXT CHECK (severity IN ('ringan','sedang','tinggi')),
  acknowledged_at TIMESTAMPTZ,
  UNIQUE (user_id, metric, started_on)
);

CREATE TABLE pattern_insights (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  factor      TEXT NOT NULL,                              -- mis. 'sleep_hours', 'tag:olahraga_ringan'
  outcome     TEXT NOT NULL CHECK (outcome IN ('focus_next_day','mood_next_day')),
  method      TEXT NOT NULL CHECK (method IN ('spearman','linear_regression')),
  coefficient NUMERIC(6,3),
  effect_size NUMERIC(8,3),
  n_pairs     INT NOT NULL CHECK (n_pairs >= 8),          -- minimal 8 pasang data
  confidence  TEXT CHECK (confidence IN ('rendah','sedang','tinggi')),
  summary     JSONB,
  is_current  BOOLEAN NOT NULL DEFAULT true,
  computed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_pattern_insights_current ON pattern_insights (user_id) WHERE is_current;

CREATE TABLE schedule_suggestions (
  id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  for_date       DATE NOT NULL,
  status         TEXT NOT NULL DEFAULT 'suggested'
                 CHECK (status IN ('suggested','accepted','modified','dismissed')),
  accepted_slots JSONB NOT NULL DEFAULT '[]'::jsonb,
  generated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  responded_at   TIMESTAMPTZ,
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (user_id, for_date)                              -- regenerasi = upsert
);

CREATE TABLE schedule_items (
  id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  suggestion_id UUID NOT NULL REFERENCES schedule_suggestions(id) ON DELETE CASCADE,
  task_id       UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  slot_start    TIMESTAMPTZ NOT NULL,
  slot_end      TIMESTAMPTZ NOT NULL,
  cluster_label TEXT CHECK (cluster_label IN ('jam_emas','stabil','lesu')),
  position      SMALLINT NOT NULL DEFAULT 0,
  CONSTRAINT schedule_items_time_chk CHECK (slot_end > slot_start)
);
CREATE INDEX idx_schedule_items_suggestion ON schedule_items (suggestion_id);

-- =====================================================================
-- Trigger updated_at
-- =====================================================================

DO $$
DECLARE t TEXT;
BEGIN
  FOREACH t IN ARRAY ARRAY['users','tasks','focus_notes','schedule_suggestions','checkins','consents','bandit_arms','activity_sessions'] LOOP
    EXECUTE format(
      'CREATE TRIGGER trg_%1$s_updated BEFORE UPDATE ON %1$s
         FOR EACH ROW EXECUTE FUNCTION set_updated_at()', t);
  END LOOP;
END $$;

-- =====================================================================
-- Seed data referensi
-- =====================================================================

INSERT INTO condition_labels (code, description, rule_description) VALUES
  ('stres_tinggi',        'Stres di atas kebiasaan normal',  'skor stres > 1,5 sigma di atas baseline'),
  ('fokus_drop',          'Fokus turun pada jam tertentu',   'skor fokus turun > 1 sigma pada jam yang sama 2 hari berturut-turut'),
  ('kurang_tidur',        'Tidur kurang',                    'tidur < 6 jam selama 2 hari berturut-turut'),
  ('beban_tinggi',        'Beban tugas melebihi kapasitas',  'beban tugas berat melebihi kapasitas jam emas'),
  ('risiko_burnout_naik', 'Risiko burnout meningkat',        'forecast naik atau drift terdeteksi'),
  ('kondisi_baik',        'Tidak ada pemicu',                'tidak ada kondisi lain yang terpicu');

INSERT INTO activity_tags (code, label, category) VALUES
  ('olahraga_ringan',   'Olahraga ringan',        'gerak'),
  ('jalan_kaki',        'Jalan kaki',             'gerak'),
  ('bersosialisasi',    'Bersosialisasi',         'sosial'),
  ('tidur_cukup',       'Tidur cukup',            'tidur'),
  ('begadang',          'Begadang',               'tidur'),
  ('banyak_meeting',    'Banyak meeting',         'kerja'),
  ('lembur',            'Lembur',                 'kerja'),
  ('media_sosial_lama', 'Lama di media sosial',   'layar'),
  ('me_time',           'Waktu untuk diri sendiri','lainnya');

INSERT INTO quests (code, title, description, category, duration_min, fallback_text) VALUES
  ('napas_1mnt',        'Napas pelan 1 menit',
   'Tarik napas pelan lewat hidung, lalu buang perlahan lewat mulut selama 1 menit.',
   'napas', 1, 'Coba napas pelan selama 1 menit untuk meredakan tegang.'),
  ('jalan_5mnt',        'Jalan 5 menit tanpa HP',
   'Berjalan santai 5 menit tanpa memegang ponsel.',
   'gerak', 5, 'Fokusmu sedang turun. Jalan 5 menit tanpa HP bisa membantu.'),
  ('mata_20_20',        'Istirahat mata 20-20-20',
   'Setiap 20 menit bekerja, lihat objek jauh selama 20 detik.',
   'istirahat_mata', 1, 'Beri matamu jeda: lihat objek jauh selama 20 detik.'),
  ('tulis_3_beban',     'Tulis 3 hal yang bikin kewalahan',
   'Tulis 3 hal yang paling membebani hari ini, tanpa perlu menyelesaikannya.',
   'refleksi', 5, 'Tulis 3 hal yang membebani hari ini agar kepala terasa lebih ringan.'),
  ('geser_tugas_berat', 'Geser 1 tugas berat ke jam emas',
   'Pindahkan satu tugas berat ke jam emasmu besok.',
   'perencanaan', 2, 'Bebanmu sedang tinggi. Coba geser 1 tugas berat ke jam emasmu besok.'),
  ('layar_off_30',      'Matikan layar 30 menit sebelum tidur',
   'Jauhkan layar 30 menit sebelum tidur malam ini.',
   'tidur', 30, 'Tidurmu kurang belakangan ini. Coba matikan layar 30 menit sebelum tidur.'),
  ('chat_orang_nyaman', 'Kirim pesan ke 1 orang yang bikin nyaman',
   'Kirim kabar singkat ke seseorang yang membuatmu merasa nyaman.',
   'sosial', 3, 'Kirim pesan singkat ke 1 orang yang bikin kamu nyaman.'),
  ('syukur_1_hal',      'Catat 1 hal kecil yang berjalan baik',
   'Tulis satu hal kecil yang berjalan baik hari ini.',
   'pemeliharaan', 1, 'Kondisimu stabil. Catat 1 hal kecil yang berjalan baik hari ini.');

INSERT INTO quest_conditions (quest_id, condition_code)
SELECT q.id, v.cond
FROM (VALUES
  ('napas_1mnt',        'stres_tinggi'),
  ('jalan_5mnt',        'fokus_drop'),
  ('mata_20_20',        'fokus_drop'),
  ('mata_20_20',        'beban_tinggi'),
  ('tulis_3_beban',     'stres_tinggi'),
  ('tulis_3_beban',     'risiko_burnout_naik'),
  ('geser_tugas_berat', 'beban_tinggi'),
  ('layar_off_30',      'kurang_tidur'),
  ('chat_orang_nyaman', 'risiko_burnout_naik'),
  ('syukur_1_hal',      'kondisi_baik')
) AS v(code, cond)
JOIN quests q ON q.code = v.code;

-- =====================================================================
-- Hapus data pengguna (F1: "Hapus semua data saya")
-- Opsi 1: hapus akun penuh  -> DELETE FROM users WHERE id = $1;  (semua turunan ikut terhapus)
-- Opsi 2: kosongkan data tapi akun tetap -> SELECT purge_user_data($1);
-- Pembersihan akun demo kedaluwarsa:
--   DELETE FROM users WHERE is_demo AND demo_expires_at < now();
-- =====================================================================

CREATE OR REPLACE FUNCTION purge_user_data(p_user UUID) RETURNS void AS $$
BEGIN
  DELETE FROM focus_notes          WHERE user_id = p_user;
  DELETE FROM activity_hourly      WHERE user_id = p_user;
  DELETE FROM activity_sessions    WHERE user_id = p_user;
  DELETE FROM feature_windows      WHERE user_id = p_user;
  DELETE FROM focus_sessions       WHERE user_id = p_user;
  DELETE FROM tasks                WHERE user_id = p_user;   -- schedule_items ikut terhapus
  DELETE FROM checkins             WHERE user_id = p_user;   -- checkin_tags ikut terhapus
  DELETE FROM daily_summary        WHERE user_id = p_user;   -- daily_conditions ikut terhapus
  DELETE FROM feature_baselines    WHERE user_id = p_user;
  DELETE FROM focus_clusters       WHERE user_id = p_user;
  DELETE FROM forecasts            WHERE user_id = p_user;
  DELETE FROM quest_log            WHERE user_id = p_user;
  DELETE FROM bandit_arms          WHERE user_id = p_user;
  DELETE FROM drift_events         WHERE user_id = p_user;
  DELETE FROM pattern_insights     WHERE user_id = p_user;
  DELETE FROM schedule_suggestions WHERE user_id = p_user;
  DELETE FROM coach_messages       WHERE user_id = p_user;
  DELETE FROM safety_events        WHERE user_id = p_user;
END;
$$ LANGUAGE plpgsql;
