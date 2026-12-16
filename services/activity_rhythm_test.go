package services

import (
	"testing"
	"time"

	"github.com/ehanz12/BackendMindScape/models/activity"
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/tasks"
	"github.com/google/uuid"
)

func jakartaLocation(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	return loc
}

func TestSplitActivityIntervalAcrossHours(t *testing.T) {
	loc := jakartaLocation(t)
	start := time.Date(2026, 12, 14, 9, 40, 0, 0, loc)
	end := time.Date(2026, 12, 14, 10, 20, 0, 0, loc)

	slices := splitActivityInterval(start, end, loc)
	if len(slices) != 2 {
		t.Fatalf("slices = %d, want 2 (%+v)", len(slices), slices)
	}
	if slices[0].Hour != 9 || slices[0].Seconds != 20*60 {
		t.Fatalf("slice pertama = %+v, want jam 9 selama 1200 detik", slices[0])
	}
	if slices[1].Hour != 10 || slices[1].Seconds != 20*60 {
		t.Fatalf("slice kedua = %+v, want jam 10 selama 1200 detik", slices[1])
	}
	if slices[0].Date.Format("2006-01-02") != "2026-12-14" {
		t.Fatalf("tanggal slice = %v", slices[0].Date)
	}
}

func TestSplitActivityIntervalAcrossMidnight(t *testing.T) {
	loc := jakartaLocation(t)
	start := time.Date(2026, 12, 14, 23, 40, 0, 0, loc)
	end := time.Date(2026, 12, 15, 0, 20, 0, 0, loc)

	slices := splitActivityInterval(start, end, loc)
	if len(slices) != 2 {
		t.Fatalf("slices = %d, want 2 (%+v)", len(slices), slices)
	}
	if slices[0].Date.Format("2006-01-02") != "2026-12-14" || slices[0].Hour != 23 {
		t.Fatalf("slice pertama = %+v, want 2026-12-14 jam 23", slices[0])
	}
	if slices[1].Date.Format("2006-01-02") != "2026-12-15" || slices[1].Hour != 0 {
		t.Fatalf("slice kedua = %+v, want 2026-12-15 jam 0", slices[1])
	}
	if slices[0].Seconds != 20*60 || slices[1].Seconds != 20*60 {
		t.Fatalf("durasi tidak terbagi rata: %d / %d", slices[0].Seconds, slices[1].Seconds)
	}
}

func TestSplitActivityIntervalIgnoresEmptyAndNegative(t *testing.T) {
	loc := jakartaLocation(t)
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, loc)
	if got := splitActivityInterval(at, at, loc); got != nil {
		t.Fatalf("interval kosong harus nil, dapat %+v", got)
	}
	if got := splitActivityInterval(at, at.Add(-time.Minute), loc); got != nil {
		t.Fatalf("interval negatif harus nil, dapat %+v", got)
	}
}

func TestActivityHourScoreWeights(t *testing.T) {
	// 45 menit aktif per hari selama 30 hari, 1 pindah tab/hari, 2 event/hari:
	// 40 (durasi penuh) + 30 (stabil) + 20 (penyelesaian) + 10 (konsistensi).
	full := activityHourScore(45*60*30, 30, 30, 60)
	if full != 100 {
		t.Fatalf("skor maksimal = %.1f, want 100", full)
	}

	// Tanpa aktivitas selalu 0.
	if zero := activityHourScore(0, 0, 7, 0); zero != 0 {
		t.Fatalf("skor tanpa aktivitas = %.1f, want 0", zero)
	}

	// Banyak pindah tab menurunkan komponen stabilitas sampai 0.
	noisy := activityHourScore(45*60*7, 7*40, 7, 0)
	if noisy >= 45+10 {
		t.Fatalf("skor berisik = %.1f, stabilitas seharusnya habis", noisy)
	}

	// Durasi setengah target memberi 20 poin durasi (40*22.5/45).
	half := activityHourScore(int32(22.5*60)*7, 7, 7, 0)
	if half != 60 {
		t.Fatalf("skor setengah durasi = %.1f, want 60 (20 durasi + 30 stabil + 10 konsistensi)", half)
	}
}

func TestActivityZoneMapping(t *testing.T) {
	cases := []struct {
		score   float64
		hasData bool
		want    string
	}{
		{100, true, ActivityZoneProduktif},
		{75, true, ActivityZoneProduktif},
		{74.9, true, ActivityZoneStabil},
		{45, true, ActivityZoneStabil},
		{44.9, true, ActivityZoneLesu},
		{0.1, true, ActivityZoneLesu},
		{0, false, ActivityZoneIstirahat},
	}
	for _, c := range cases {
		if got := activityZone(c.score, c.hasData); got != c.want {
			t.Fatalf("activityZone(%.1f, %v) = %q, want %q", c.score, c.hasData, got, c.want)
		}
	}
}

func buildHourlyStats(t *testing.T, rows []activity.Hourly) []ActivityHourStat {
	t.Helper()
	return aggregateActivityHours(rows, dateOnlyUTC(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)),
		dateOnlyUTC(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)), nil, nil)
}

func TestAggregateActivityHoursDropsOutOfRangeRows(t *testing.T) {
	uid := uuid.New()
	rows := []activity.Hourly{
		{UserID: uid, ActivityDate: dateOnlyUTC(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)), Hour: 9, ActiveSeconds: 600},
		{UserID: uid, ActivityDate: dateOnlyUTC(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)), Hour: 9, ActiveSeconds: 999},
	}
	stats := buildHourlyStats(t, rows)
	if stats[9].ActiveSeconds != 600 {
		t.Fatalf("active_seconds = %d, want 600 (baris luar rentang harus diabaikan)", stats[9].ActiveSeconds)
	}
	if !stats[9].HasData || stats[9].Zone == ActivityZoneIstirahat {
		t.Fatalf("jam 9 harus punya data: %+v", stats[9])
	}
	if stats[3].HasData || stats[3].Zone != ActivityZoneIstirahat {
		t.Fatalf("jam 3 harus istirahat: %+v", stats[3])
	}
}

func TestAggregateActivityHoursCountsActiveDaysRegardlessOfOrder(t *testing.T) {
	uid := uuid.New()
	date := func(d int) time.Time {
		return dateOnlyUTC(time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC))
	}
	rows := []activity.Hourly{
		{UserID: uid, ActivityDate: date(10), Hour: 9, ActiveSeconds: 600},
		{UserID: uid, ActivityDate: date(14), Hour: 9, ActiveSeconds: 1200},
		{UserID: uid, ActivityDate: date(10), Hour: 9, ActiveSeconds: 300},
	}
	stats := buildHourlyStats(t, rows)
	if stats[9].ActiveDays != 2 {
		t.Fatalf("active_days = %d, want 2 (dua tanggal berbeda)", stats[9].ActiveDays)
	}
	if stats[9].ActiveSeconds != 2100 {
		t.Fatalf("active_seconds = %d, want 2100", stats[9].ActiveSeconds)
	}
	if stats[9].ActiveMinutes != 17.5 {
		t.Fatalf("active_minutes = %.1f, want 17.5 (2100 detik / 2 hari)", stats[9].ActiveMinutes)
	}
}

func TestSelectProductiveWindowPrefersBestConsecutiveBlock(t *testing.T) {
	stats := make([]ActivityHourStat, 24)
	for i := range stats {
		stats[i] = ActivityHourStat{Hour: i, Zone: ActivityZoneIstirahat}
	}
	stats[9] = ActivityHourStat{Hour: 9, HasData: true, Score: 90, ActiveSeconds: 3000, Zone: ActivityZoneProduktif}
	stats[10] = ActivityHourStat{Hour: 10, HasData: true, Score: 88, ActiveSeconds: 2900, Zone: ActivityZoneProduktif}
	stats[11] = ActivityHourStat{Hour: 11, HasData: true, Score: 20, ActiveSeconds: 900, Zone: ActivityZoneLesu}
	stats[15] = ActivityHourStat{Hour: 15, HasData: true, Score: 92, ActiveSeconds: 3200, Zone: ActivityZoneProduktif}

	window := selectProductiveWindow(stats)
	if window == nil {
		t.Fatal("window produktif kosong")
	}
	// Blok 2 jam (9–11) rata-rata 89 mengalahkan jam tunggal 15 (92).
	if window.StartHour != 9 || window.EndHour != 11 {
		t.Fatalf("window = %d..%d, want 9..11", window.StartHour, window.EndHour)
	}
	if window.AvgScore < 88.9 || window.AvgScore > 89.1 {
		t.Fatalf("avg_score = %.1f, want 89", window.AvgScore)
	}
}

func TestSelectProductiveWindowFallsBackToPeakHour(t *testing.T) {
	stats := make([]ActivityHourStat, 24)
	for i := range stats {
		stats[i] = ActivityHourStat{Hour: i, Zone: ActivityZoneIstirahat}
	}
	stats[7] = ActivityHourStat{Hour: 7, HasData: true, Score: 61, ActiveSeconds: 1200, Zone: ActivityZoneStabil}

	window := selectProductiveWindow(stats)
	if window == nil || window.StartHour != 7 || window.EndHour != 8 {
		t.Fatalf("window = %+v, want satu jam di 7", window)
	}
}

func TestSelectDistractionWindowUsesRatioPerActiveMinute(t *testing.T) {
	stats := make([]ActivityHourStat, 24)
	for i := range stats {
		stats[i] = ActivityHourStat{Hour: i, Zone: ActivityZoneIstirahat}
	}
	// Jam 9: 60 menit aktif, 3 pindah tab -> 0.05/menit.
	stats[9] = ActivityHourStat{Hour: 9, HasData: true, ActiveSeconds: 3600, ActiveMinutes: 60,
		TabSwitchCount: 3, Score: 80, Zone: ActivityZoneProduktif}
	// Jam 14: 30 menit aktif, 12 pindah tab -> 0.4/menit (rawan).
	stats[14] = ActivityHourStat{Hour: 14, HasData: true, ActiveSeconds: 1800, ActiveMinutes: 30,
		TabSwitchCount: 12, Score: 30, Zone: ActivityZoneLesu}

	window := selectDistractionWindow(stats)
	if window == nil || window.StartHour != 14 {
		t.Fatalf("window rawan = %+v, want mulai jam 14", window)
	}
	if window.RatePerHour <= 0 {
		t.Fatalf("rate_per_hour = %.2f, harus positif", window.RatePerHour)
	}
}

func TestSelectDistractionWindowIgnoresShortOrCleanHours(t *testing.T) {
	stats := make([]ActivityHourStat, 24)
	for i := range stats {
		stats[i] = ActivityHourStat{Hour: i, Zone: ActivityZoneIstirahat}
	}
	// Aktivitas terlalu singkat (< 10 menit) walau rasionya besar.
	stats[9] = ActivityHourStat{Hour: 9, HasData: true, ActiveSeconds: 120, ActiveMinutes: 2,
		TabSwitchCount: 5, Zone: ActivityZoneLesu}
	// Cukup panjang tetapi hanya 1 pindah tab (di bawah ambang).
	stats[10] = ActivityHourStat{Hour: 10, HasData: true, ActiveSeconds: 3600, ActiveMinutes: 60,
		TabSwitchCount: 1, Zone: ActivityZoneStabil}

	if window := selectDistractionWindow(stats); window != nil {
		t.Fatalf("window rawan = %+v, harus nil", window)
	}
}

func TestSelectLongestUndistractedSession(t *testing.T) {
	uid := uuid.New()
	date := dateOnlyUTC(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
	sessions := []activity.Session{
		{ID: uid, SessionDate: date, StartedAt: date.Add(9 * time.Hour), LastSeenAt: date.Add(10 * time.Hour),
			ActiveSeconds: 1200, TabSwitchCount: 2},
		{ID: uuid.New(), SessionDate: date, StartedAt: date.Add(13 * time.Hour), LastSeenAt: date.Add(14 * time.Hour),
			ActiveSeconds: 2700, TabSwitchCount: 0},
		{ID: uuid.New(), SessionDate: date, StartedAt: date.Add(16 * time.Hour), LastSeenAt: date.Add(16 * time.Hour),
			ActiveSeconds: 900, TabSwitchCount: 0},
	}
	best := selectLongestUndistractedSession(sessions)
	if best == nil {
		t.Fatal("rekor sesi kosong")
	}
	if best.DurationSecond != 2700 {
		t.Fatalf("duration = %d, want 2700", best.DurationSecond)
	}
	if !best.StillOpen {
		t.Fatal("LastSeenAt == LastSeenAt tapi belum EndedAt: sesi dianggap masih berjalan")
	}
}

func TestBuildActivityRhythmCollectingData(t *testing.T) {
	loc := jakartaLocation(t)
	today := dateOnlyUTC(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
	uid := uuid.New()

	hourly := make([]activity.Hourly, 0, 6)
	for day := 0; day < 3; day++ {
		date := today.AddDate(0, 0, -day)
		hourly = append(hourly,
			activity.Hourly{UserID: uid, ActivityDate: date, Hour: 9, ActiveSeconds: 3600, TabSwitchCount: 1},
			activity.Hourly{UserID: uid, ActivityDate: date, Hour: 14, ActiveSeconds: 1800, TabSwitchCount: 10},
		)
	}

	result := buildActivityRhythm(ActivityRhythmInput{
		FromDate: today.AddDate(0, 0, -6),
		ToDate:   today,
		Days:     7,
		Today:    today,
		Now:      time.Date(2026, 12, 14, 18, 0, 0, 0, loc),
		Hourly:   hourly,
	}, loc)

	if result.Status != ActivityStatusCollecting {
		t.Fatalf("status = %q, want %q", result.Status, ActivityStatusCollecting)
	}
	if !result.Provisional {
		t.Fatal("data < 7 hari harus provisional")
	}
	if result.DaysWithData != 3 || result.DaysNeeded != 4 {
		t.Fatalf("days_with_data=%d days_needed=%d, want 3/4", result.DaysWithData, result.DaysNeeded)
	}
	if result.ProductiveWindow == nil || result.ProductiveWindow.StartHour != 9 {
		t.Fatalf("window produktif = %+v, want mulai jam 9", result.ProductiveWindow)
	}
	if !result.ProductiveWindow.Provisional {
		t.Fatal("window produktif pada data kurang harus provisional")
	}
	if result.DistractionWindow == nil || result.DistractionWindow.StartHour != 14 {
		t.Fatalf("window rawan = %+v, want mulai jam 14", result.DistractionWindow)
	}
	if result.Confidence != activityConfidenceMedium {
		t.Fatalf("confidence = %q", result.Confidence)
	}
}

func TestBuildActivityRhythmReadyWithTrend(t *testing.T) {
	loc := jakartaLocation(t)
	today := dateOnlyUTC(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
	uid := uuid.New()

	hourly := make([]activity.Hourly, 0, 8*2)
	for day := 0; day < 8; day++ {
		date := today.AddDate(0, 0, -day)
		hourly = append(hourly,
			activity.Hourly{UserID: uid, ActivityDate: date, Hour: 9, ActiveSeconds: 3600, TabSwitchCount: 0},
			activity.Hourly{UserID: uid, ActivityDate: date, Hour: 10, ActiveSeconds: 2700, TabSwitchCount: 0},
		)
	}

	result := buildActivityRhythm(ActivityRhythmInput{
		FromDate: today.AddDate(0, 0, -6),
		ToDate:   today,
		Days:     7,
		Today:    today,
		Now:      time.Date(2026, 12, 14, 18, 0, 0, 0, loc),
		Hourly:   hourly,
	}, loc)

	if result.Status != ActivityStatusReady {
		t.Fatalf("status = %q, want %q", result.Status, ActivityStatusReady)
	}
	if result.Provisional {
		t.Fatal("7+ hari data tidak boleh provisional")
	}
	if result.Trend.TodayAvgScore == nil || result.Trend.Last7DaysAvgScore == nil {
		t.Fatalf("trend tidak lengkap: %+v", result.Trend)
	}
	if result.Trend.Direction != activityTrendDirectionFlat {
		t.Fatalf("direction = %q, want stabil karena pola sama tiap hari", result.Trend.Direction)
	}
	if result.DistractionRate != 0 {
		t.Fatalf("distraction_rate = %.2f, want 0 (tanpa pindah tab)", result.DistractionRate)
	}
	if len(result.Hours) != 24 {
		t.Fatalf("hours = %d, want 24", len(result.Hours))
	}
}

func TestBuildActivityRhythmNoData(t *testing.T) {
	loc := jakartaLocation(t)
	today := dateOnlyUTC(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))

	result := buildActivityRhythm(ActivityRhythmInput{
		FromDate: today.AddDate(0, 0, -6),
		ToDate:   today,
		Days:     7,
		Today:    today,
		Now:      time.Date(2026, 12, 14, 18, 0, 0, 0, loc),
	}, loc)

	if result.Status != ActivityStatusNoData {
		t.Fatalf("status = %q, want %q", result.Status, ActivityStatusNoData)
	}
	if result.ProductiveWindow != nil || result.DistractionWindow != nil || result.PeakHour != nil {
		t.Fatalf("tanpa data tidak boleh ada window: %+v", result)
	}
	if result.Confidence != activityConfidenceLow {
		t.Fatalf("confidence = %q", result.Confidence)
	}
}

func TestBuildActivityRhythmUsesFocusSessionsForCompletion(t *testing.T) {
	loc := jakartaLocation(t)
	today := dateOnlyUTC(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
	uid := uuid.New()

	hourly := []activity.Hourly{
		{UserID: uid, ActivityDate: today, Hour: 9, ActiveSeconds: 3600},
	}
	ended := time.Date(2026, 12, 14, 9, 25, 0, 0, loc)
	reason := focus.EndReasonCompleted
	completedTaskAt := time.Date(2026, 12, 14, 9, 50, 0, 0, loc)

	result := buildActivityRhythm(ActivityRhythmInput{
		FromDate: today,
		ToDate:   today,
		Days:     1,
		Today:    today,
		Now:      time.Date(2026, 12, 14, 12, 0, 0, 0, loc),
		Hourly:   hourly,
		FocusSessions: []focus.FocusSession{
			{ID: uuid.New(), UserID: uid,
				StartedAt: time.Date(2026, 12, 14, 9, 0, 0, 0, loc), EndedAt: &ended, EndReason: &reason},
		},
		CompletedTasks: []tasks.Task{
			{ID: uuid.New(), UserID: uid, Status: tasks.TaskStatusDone, CompletedAt: &completedTaskAt},
		},
	}, loc)

	if result.Hours[9].CompletedEvents != 2 {
		t.Fatalf("completed_events jam 9 = %d, want 2", result.Hours[9].CompletedEvents)
	}
	if result.Hours[9].FocusSeconds != 25*60 {
		t.Fatalf("focus_seconds jam 9 = %d, want 1500", result.Hours[9].FocusSeconds)
	}
}

func TestNextLocalMidnight(t *testing.T) {
	loc := jakartaLocation(t)
	from := time.Date(2026, 12, 14, 22, 0, 0, 0, loc)
	to := time.Date(2026, 12, 14, 23, 0, 0, 0, loc)
	if _, crossed := nextLocalMidnight(from, to, loc); crossed {
		t.Fatal("belum lewat tengah malam")
	}

	to = time.Date(2026, 12, 15, 0, 30, 0, 0, loc)
	midnight, crossed := nextLocalMidnight(from, to, loc)
	if !crossed {
		t.Fatal("harus terdeteksi melewati tengah malam")
	}
	if got := midnight.In(loc).Format("2006-01-02 15:04"); got != "2026-12-15 00:00" {
		t.Fatalf("midnight = %q", got)
	}
}

func TestIsResumable(t *testing.T) {
	loc := jakartaLocation(t)
	today := dateOnlyUTC(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, loc)

	base := activity.Session{
		SessionDate: today,
		StartedAt:   now.Add(-30 * time.Minute),
		LastSeenAt:  now.Add(-5 * time.Minute),
	}
	if !isResumable(base, now.UTC(), today, loc, 10*time.Minute) {
		t.Fatal("sesi 5 menit lalu pada hari sama harus bisa dilanjutkan")
	}
	if isResumable(base, now.UTC(), today, loc, 2*time.Minute) {
		t.Fatal("jeda 5 menit melebihi resume window 2 menit")
	}

	ended := now.Add(-time.Minute)
	closed := base
	closed.EndedAt = &ended
	if isResumable(closed, now.UTC(), today, loc, 10*time.Minute) {
		t.Fatal("sesi yang sudah ditutup tidak boleh dilanjutkan")
	}

	yesterday := base
	yesterday.SessionDate = today.AddDate(0, 0, -1)
	if isResumable(yesterday, now.UTC(), today, loc, 10*time.Minute) {
		t.Fatal("sesi kemarin harus jadi sesi baru")
	}
}

func TestActivityHourlyRowsMergesSameBucket(t *testing.T) {
	loc := jakartaLocation(t)
	uid := uuid.New()
	start := time.Date(2026, 12, 14, 9, 30, 0, 0, loc)
	end := time.Date(2026, 12, 14, 9, 50, 0, 0, loc)

	extra := tabSwitchRow(uid, end, loc, 2)
	rows := activityHourlyRows(uid, start, end, loc, extra)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1 gabungan (%+v)", len(rows), rows)
	}
	if rows[0].ActiveSeconds != 1200 || rows[0].TabSwitchCount != 2 {
		t.Fatalf("row = %+v, want 1200 detik + 2 switch", rows[0])
	}
}
