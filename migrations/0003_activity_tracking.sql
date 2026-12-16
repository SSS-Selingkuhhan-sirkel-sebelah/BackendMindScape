-- 0003_activity_tracking.sql — pelacakan waktu aktif web (activity tracking).
--
-- Fokus fitur: "Waktu Aktif Hari Ini", "Jam Paling Produktif", "Jam Rawan
-- Gangguan". Hanya menyimpan durasi aktif (detik) dan jumlah pindah tab per
-- jam. TIDAK ada keystroke, URL, nama situs, kamera, atau mikrofon.
--
-- Sesi yang melewati tengah malam dipecah menjadi dua baris (tanggal lokal),
-- dan interval tiap heartbeat/stop dipecah per batas jam lokal lalu di-upsert
-- ke activity_hourly sehingga agregasi per jam selalu benar.

CREATE TABLE activity_sessions (
  id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  session_date     DATE NOT NULL,              -- tanggal lokal saat sesi dimulai
  started_at       TIMESTAMPTZ NOT NULL,
  last_seen_at     TIMESTAMPTZ NOT NULL,       -- heartbeat terakhir yang tersimpan
  ended_at         TIMESTAMPTZ,
  active_seconds   INT NOT NULL DEFAULT 0 CHECK (active_seconds >= 0), -- total detik aktif (tanpa jeda)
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
-- Maksimal satu sesi terbuka per user; mencegah dua tab membuka sesi ganda
-- sekaligus (dijaga juga di service dengan SELECT ... FOR UPDATE).
CREATE UNIQUE INDEX idx_activity_sessions_one_open
  ON activity_sessions (user_id) WHERE ended_at IS NULL;

CREATE TABLE activity_hourly (
  user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  activity_date    DATE NOT NULL,              -- tanggal lokal
  hour             SMALLINT NOT NULL CHECK (hour BETWEEN 0 AND 23),
  active_seconds   INT NOT NULL DEFAULT 0 CHECK (active_seconds >= 0),
  tab_switch_count INT NOT NULL DEFAULT 0 CHECK (tab_switch_count >= 0),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, activity_date, hour)
);

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_trigger WHERE tgname = 'trg_activity_sessions_updated'
  ) THEN
    CREATE TRIGGER trg_activity_sessions_updated
      BEFORE UPDATE ON activity_sessions
      FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;
END $$;

-- Perbarui fungsi hapus-data agar tabel baru ikut bersih (akun tetap ada,
-- data dikosongkan). Penghapusan akun penuh tetap lewat ON DELETE CASCADE.
CREATE OR REPLACE FUNCTION purge_user_data(p_user UUID) RETURNS void AS $$
BEGIN
  DELETE FROM activity_hourly       WHERE user_id = p_user;
  DELETE FROM activity_sessions     WHERE user_id = p_user;
  DELETE FROM feature_windows       WHERE user_id = p_user;
  DELETE FROM focus_sessions        WHERE user_id = p_user;
  DELETE FROM tasks                 WHERE user_id = p_user;   -- schedule_items ikut terhapus
  DELETE FROM checkins              WHERE user_id = p_user;   -- checkin_tags ikut terhapus
  DELETE FROM daily_summary         WHERE user_id = p_user;   -- daily_conditions ikut terhapus
  DELETE FROM feature_baselines     WHERE user_id = p_user;
  DELETE FROM focus_clusters        WHERE user_id = p_user;
  DELETE FROM forecasts             WHERE user_id = p_user;
  DELETE FROM quest_log             WHERE user_id = p_user;
  DELETE FROM bandit_arms           WHERE user_id = p_user;
  DELETE FROM drift_events          WHERE user_id = p_user;
  DELETE FROM pattern_insights      WHERE user_id = p_user;
  DELETE FROM schedule_suggestions  WHERE user_id = p_user;
  DELETE FROM coach_messages        WHERE user_id = p_user;
  DELETE FROM safety_events         WHERE user_id = p_user;
END;
$$ LANGUAGE plpgsql;
