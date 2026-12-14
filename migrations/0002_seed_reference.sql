-- 0002_seed_reference.sql — data referensi (katalog label, tag, quest).
-- Idempoten: aman dijalankan ulang berkat ON CONFLICT DO NOTHING.

INSERT INTO condition_labels (code, description, rule_description) VALUES
  ('stres_tinggi',        'Stres di atas kebiasaan normal',  'skor stres > 1,5 sigma di atas baseline'),
  ('fokus_drop',          'Fokus turun pada jam tertentu',   'skor fokus turun > 1 sigma pada jam yang sama 2 hari berturut-turut'),
  ('kurang_tidur',        'Tidur kurang',                    'tidur < 6 jam selama 2 hari berturut-turut'),
  ('beban_tinggi',        'Beban tugas melebihi kapasitas',  'beban tugas berat melebihi kapasitas jam emas'),
  ('risiko_burnout_naik', 'Risiko burnout meningkat',        'forecast naik atau drift terdeteksi'),
  ('kondisi_baik',        'Tidak ada pemicu',                'tidak ada kondisi lain yang terpicu')
ON CONFLICT DO NOTHING;

INSERT INTO activity_tags (code, label, category) VALUES
  ('olahraga_ringan',   'Olahraga ringan',        'gerak'),
  ('jalan_kaki',        'Jalan kaki',             'gerak'),
  ('bersosialisasi',    'Bersosialisasi',         'sosial'),
  ('tidur_cukup',       'Tidur cukup',            'tidur'),
  ('begadang',          'Begadang',               'tidur'),
  ('banyak_meeting',    'Banyak meeting',         'kerja'),
  ('lembur',            'Lembur',                 'kerja'),
  ('media_sosial_lama', 'Lama di media sosial',   'layar'),
  ('me_time',           'Waktu untuk diri sendiri','lainnya')
ON CONFLICT DO NOTHING;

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
   'pemeliharaan', 1, 'Kondisimu stabil. Catat 1 hal kecil yang berjalan baik hari ini.')
ON CONFLICT DO NOTHING;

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
JOIN quests q ON q.code = v.code
ON CONFLICT DO NOTHING;
