-- 0004_focus_sync_and_schedule.sql — sinkronisasi Focus Tasks, Focus Notes
-- terenkripsi (dengan consent focus_notes), serta Accepted Schedule Focus DNA.

-- 1. Perluas CHECK constraint sinyal consent agar mendukung 'focus_notes'.
DO $$
DECLARE
  r RECORD;
BEGIN
  FOR r IN
    SELECT conname
    FROM pg_constraint
    WHERE conrelid = 'consents'::regclass
      AND contype = 'c'
      AND pg_get_constraintdef(oid) LIKE '%signal%'
  LOOP
    EXECUTE 'ALTER TABLE consents DROP CONSTRAINT ' || quote_ident(r.conname);
  END LOOP;
END $$;

ALTER TABLE consents
  ADD CONSTRAINT consents_signal_check
  CHECK (signal IN (
    'typing_dynamics','tab_activity','idle_activity',
    'scroll_activity','checkin_data','coach_llm','focus_notes'
  ));

-- 2. Kolom sinkronisasi lintas perangkat per tanggal pada tabel tasks.
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS for_date  DATE;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS client_id TEXT;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS position  INT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_tasks_user_for_date
  ON tasks (user_id, for_date, position);

CREATE UNIQUE INDEX IF NOT EXISTS idx_tasks_user_date_client
  ON tasks (user_id, for_date, client_id)
  WHERE for_date IS NOT NULL AND client_id IS NOT NULL;

-- 3. Tabel focus_notes: isi catatan disimpan terenkripsi (AES-256-GCM at rest)
-- dengan batas retensi (expires_at) dan terikat consent 'focus_notes'.
CREATE TABLE IF NOT EXISTS focus_notes (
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

CREATE INDEX IF NOT EXISTS idx_focus_notes_expires
  ON focus_notes (expires_at);

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_trigger WHERE tgname = 'trg_focus_notes_updated'
  ) THEN
    CREATE TRIGGER trg_focus_notes_updated
      BEFORE UPDATE ON focus_notes
      FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;
END $$;

-- 4. Accepted slots pada schedule_suggestions (Focus DNA schedule).
ALTER TABLE schedule_suggestions
  ADD COLUMN IF NOT EXISTS accepted_slots JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE schedule_suggestions
  ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_trigger WHERE tgname = 'trg_schedule_suggestions_updated'
  ) THEN
    CREATE TRIGGER trg_schedule_suggestions_updated
      BEFORE UPDATE ON schedule_suggestions
      FOR EACH ROW EXECUTE FUNCTION set_updated_at();
  END IF;
END $$;

-- 5. Perbarui purge_user_data agar focus_notes ikut dibersihkan.
CREATE OR REPLACE FUNCTION purge_user_data(p_user UUID) RETURNS void AS $$
BEGIN
  DELETE FROM focus_notes           WHERE user_id = p_user;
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
