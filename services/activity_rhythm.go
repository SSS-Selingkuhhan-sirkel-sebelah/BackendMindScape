package services

import (
	"math"
	"strconv"
	"time"

	"github.com/ehanz12/BackendMindScape/models/activity"
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/tasks"
	"github.com/google/uuid"
)

// Konstanta ritme aktivitas. Nilai adalah titik awal yang dapat dikalibrasi,
// bukan ambang klinis.
const (
	ActivityMinDaysForReady = 7

	activityScoreFullActiveMinutes = 45.0
	activityScoreDurationWeight    = 40.0
	activityScoreStabilityWeight   = 30.0
	activityScoreCompletionWeight  = 20.0
	activityScoreConsistencyWeight = 10.0

	activityDistractionMinAvgActiveMinutes = 10.0
	activityDistractionMinSwitches         = 2
)

// Zona skor jam aktivitas.
const (
	ActivityZoneProduktif = "produktif" // 75..100
	ActivityZoneStabil    = "stabil"    // 45..74
	ActivityZoneLesu      = "lesu"      // 1..44
	ActivityZoneIstirahat = "istirahat" // 0 / belum ada data
)

// Status ketersediaan data ritme.
const (
	ActivityStatusNoData       = "belum_ada_data"
	ActivityStatusCollecting   = "mengumpulkan_data"
	ActivityStatusReady        = "siap"
	activityConfidenceLow      = "rendah"
	activityConfidenceMedium   = "sedang"
	activityConfidenceHigh     = "tinggi"
	activityTrendDirectionUp   = "naik"
	activityTrendDirectionDown = "turun"
	activityTrendDirectionFlat = "stabil"
)

// activityHourKey mengidentifikasi satu bucket tanggal lokal + jam.
type activityHourKey struct {
	Date time.Time
	Hour int
}

// activityHourSlice adalah potongan interval yang jatuh pada satu tanggal lokal + jam.
type activityHourSlice struct {
	Date    time.Time // tanggal lokal direpresentasikan sebagai tengah malam UTC
	Hour    int
	Seconds int32
}

// ActivityHourStat adalah statistik satu jam hasil agregasi rentang analisis.
type ActivityHourStat struct {
	Hour            int
	Score           float64
	Zone            string
	HasData         bool
	ActiveSeconds   int32 // total pada rentang
	ActiveMinutes   float64
	TabSwitchCount  int32 // total pada rentang
	AvgTabSwitch    float64
	CompletedEvents int
	FocusSeconds    int32
	ActiveDays      int
}

// ActivityWindow adalah rentang jam berurutan (mis. 09:00–12:00).
// EndHour bersifat eksklusif, sehingga 09:00–12:00 mencakup jam 9, 10, 11.
type ActivityWindow struct {
	StartHour     int
	EndHour       int
	Hours         []int
	AvgScore      float64
	ActiveMinutes float64
	RatePerHour   float64
	Provisional   bool
}

// ActivityLongestSession adalah sesi terpanjang tanpa pindah tab.
type ActivityLongestSession struct {
	SessionID      uuid.UUID
	SessionDate    time.Time
	StartedAt      time.Time
	EndedAt        time.Time
	DurationSecond int
	StillOpen      bool
}

// ActivityTrend membandingkan rata-rata skor hari ini dengan 7 hari sebelumnya.
type ActivityTrend struct {
	TodayAvgScore     *float64
	Last7DaysAvgScore *float64
	DeltaPercent      *float64
	Direction         string
}

// ActivityRhythmInput adalah input perhitungan ritme (sudah diambil dari DB).
type ActivityRhythmInput struct {
	FromDate time.Time // tanggal lokal pertama rentang analisis (UTC midnight date)
	ToDate   time.Time // tanggal lokal terakhir rentang analisis (inklusif)
	Days     int
	Today    time.Time
	Now      time.Time
	Timezone string
	IsDemo   bool

	Hourly         []activity.Hourly    // minimal mencakup FromDate..ToDate
	FocusSessions  []focus.FocusSession // sesi Focus Room dalam rentang UTC analisis
	CompletedTasks []tasks.Task         // tugas selesai dalam rentang UTC analisis
	Sessions       []activity.Session   // sesi aktivitas dalam rentang tanggal analisis
}

// ActivityRhythmResult adalah hasil lengkap perhitungan ritme.
type ActivityRhythmResult struct {
	Status                     string
	ForDate                    time.Time
	FromDate                   time.Time
	ToDate                     time.Time
	Timezone                   string
	DataLabel                  string
	RangeDays                  int
	DaysWithData               int
	DaysNeeded                 int
	MinDays                    int
	Provisional                bool
	Confidence                 string
	Note                       string
	Hours                      []ActivityHourStat
	ProductiveWindow           *ActivityWindow
	DistractionWindow          *ActivityWindow
	PeakHour                   *int
	LongestUndistractedSession *ActivityLongestSession
	DistractionRate            float64
	TabSwitchCount             int32
	ActiveSeconds              int32
	Trend                      ActivityTrend
}

// splitActivityInterval memecah interval [start, end) menjadi potongan per
// tanggal lokal dan jam. Contoh: 09:40–10:20 menjadi 20 menit di jam 9 dan
// 20 menit di jam 10; 23:40–00:20 (WIB) menjadi 20 menit di tanggal D jam 23
// dan 20 menit di tanggal D+1 jam 0.
func splitActivityInterval(start, end time.Time, loc *time.Location) []activityHourSlice {
	if !end.After(start) {
		return nil
	}

	out := make([]activityHourSlice, 0, 4)
	cur := start.In(loc)
	for cur.Before(end) {
		hourStart := time.Date(cur.Year(), cur.Month(), cur.Day(), cur.Hour(), 0, 0, 0, loc)
		next := hourStart.Add(time.Hour)
		segEnd := next
		if segEnd.After(end) {
			segEnd = end
		}
		seconds := int32(segEnd.Sub(cur) / time.Second)
		if seconds > 0 {
			out = append(out, activityHourSlice{
				Date:    time.Date(cur.Year(), cur.Month(), cur.Day(), 0, 0, 0, 0, time.UTC),
				Hour:    cur.Hour(),
				Seconds: seconds,
			})
		}
		cur = segEnd
	}
	return out
}

// mergeActivityHourly menggabungkan baris dengan kunci (tanggal, jam) sama
// agar satu batch upsert tidak menabrak baris yang sama dua kali.
func mergeActivityHourly(rows []activity.Hourly) []activity.Hourly {
	if len(rows) == 0 {
		return nil
	}
	type key struct {
		date string
		hour int16
	}
	index := make(map[key]int, len(rows))
	out := make([]activity.Hourly, 0, len(rows))
	for _, row := range rows {
		if row.ActiveSeconds == 0 && row.TabSwitchCount == 0 {
			continue
		}
		k := key{date: row.ActivityDate.Format("2006-01-02"), hour: row.Hour}
		if i, ok := index[k]; ok {
			out[i].ActiveSeconds += row.ActiveSeconds
			out[i].TabSwitchCount += row.TabSwitchCount
			continue
		}
		index[k] = len(out)
		row.ActivityDate = time.Date(row.ActivityDate.Year(), row.ActivityDate.Month(), row.ActivityDate.Day(), 0, 0, 0, 0, time.UTC)
		out = append(out, row)
	}
	return out
}

// activityHourlyRows menyusun baris agregat per jam dari interval [from, to)
// ditambah opsional satu baris tambahan (mis. pindah tab pada jam saat ini).
func activityHourlyRows(userID uuid.UUID, from, to time.Time, loc *time.Location, extra *activity.Hourly) []activity.Hourly {
	rows := make([]activity.Hourly, 0, 4)
	for _, slice := range splitActivityInterval(from, to, loc) {
		rows = append(rows, activity.Hourly{
			UserID:        userID,
			ActivityDate:  slice.Date,
			Hour:          int16(slice.Hour),
			ActiveSeconds: slice.Seconds,
		})
	}
	if extra != nil {
		rows = append(rows, *extra)
	}
	return mergeActivityHourly(rows)
}

// tabSwitchRow membuat baris increment pindah tab pada tanggal & jam lokal t.
func tabSwitchRow(userID uuid.UUID, t time.Time, loc *time.Location, delta int32) *activity.Hourly {
	if delta == 0 {
		return nil
	}
	local := t.In(loc)
	return &activity.Hourly{
		UserID:         userID,
		ActivityDate:   time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC),
		Hour:           int16(local.Hour()),
		TabSwitchCount: delta,
	}
}

// activityHourScore menghitung skor 0..100 untuk satu jam:
//
//	durasi aktif 40% + stabilitas 30% + penyelesaian 20% + konsistensi 10%.
//
// activeDays dan completedEvents adalah total pada rentang analisis.
func activityHourScore(activeSeconds, tabSwitches int32, activeDays, completedEvents int) float64 {
	if activeDays <= 0 || activeSeconds <= 0 {
		return 0
	}
	days := float64(activeDays)

	// 1. Durasi aktif: target penuh 45 menit rata-rata per hari aktif = 40 poin.
	avgActiveMinutes := float64(activeSeconds) / days / 60.0
	duration := activityScoreDurationWeight * math.Min(1, avgActiveMinutes/activityScoreFullActiveMinutes)

	// 2. Stabilitas: 0–1 pindah tab per hari aktif = 30 poin; tiap tambahan -5.
	avgSwitch := float64(tabSwitches) / days
	over := math.Max(0, avgSwitch-1)
	stability := math.Max(0, activityScoreStabilityWeight-5*over)

	// 3. Penyelesaian sesi/tugas: 10 poin per event rata-rata per hari aktif, maks 20.
	avgEvents := float64(completedEvents) / days
	completion := math.Min(activityScoreCompletionWeight, 10*avgEvents)

	// 4. Konsistensi: proporsi hari aktif pada jam ini dibanding 7 hari.
	consistency := activityScoreConsistencyWeight * math.Min(1, days/ActivityMinDaysForReady)

	return roundActivity(duration+stability+completion+consistency, 1)
}

// activityZone memetakan skor ke zona. Skor 0 tanpa data adalah istirahat.
func activityZone(score float64, hasData bool) string {
	if !hasData {
		return ActivityZoneIstirahat
	}
	if score < 1 {
		// Ada aktivitas walau sangat singkat: tetap zona lesu, bukan istirahat.
		score = 1
	}
	switch {
	case score >= 75:
		return ActivityZoneProduktif
	case score >= 45:
		return ActivityZoneStabil
	default:
		return ActivityZoneLesu
	}
}

// focusOverlapByHour menghitung detik irisan sesi Focus Room dengan tiap jam
// lokal pada rentang [from, to). Sesi yang masih berjalan dianggap berakhir di now.
func focusOverlapByHour(sessions []focus.FocusSession, from, to, now time.Time, loc *time.Location) map[activityHourKey]int32 {
	out := make(map[activityHourKey]int32)
	for _, session := range sessions {
		start := session.StartedAt
		if start.Before(from) {
			start = from
		}
		end := now
		if session.EndedAt != nil {
			end = *session.EndedAt
			if end.After(now) {
				end = now
			}
		}
		if end.After(to) {
			end = to
		}
		if !end.After(start) {
			continue
		}
		for _, slice := range splitActivityInterval(start, end, loc) {
			out[activityHourKey{Date: slice.Date, Hour: slice.Hour}] += slice.Seconds
		}
	}
	return out
}

// completedEventsByHour menghitung event penyelesaian per jam lokal:
// sesi Focus Room yang selesai (end_reason = completed) dan tugas berstatus done.
func completedEventsByHour(focusSessions []focus.FocusSession, completedTasks []tasks.Task, loc *time.Location) map[activityHourKey]int {
	out := make(map[activityHourKey]int)
	for _, session := range focusSessions {
		if session.EndedAt == nil || session.EndReason == nil {
			continue
		}
		if *session.EndReason != focus.EndReasonCompleted {
			continue
		}
		out[activityHourKeyFromTime(*session.EndedAt, loc)]++
	}
	for _, task := range completedTasks {
		if task.CompletedAt == nil {
			continue
		}
		out[activityHourKeyFromTime(*task.CompletedAt, loc)]++
	}
	return out
}

func activityHourKeyFromTime(t time.Time, loc *time.Location) activityHourKey {
	local := t.In(loc)
	return activityHourKey{
		Date: time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC),
		Hour: local.Hour(),
	}
}

// aggregateActivityHours membangun 24 statistik jam dari agregat mentah dalam
// rentang [from, to]. Baris di luar rentang diabaikan.
func aggregateActivityHours(
	rows []activity.Hourly,
	from, to time.Time,
	focusSeconds map[activityHourKey]int32,
	completedEvents map[activityHourKey]int,
) []ActivityHourStat {
	stats := make([]ActivityHourStat, 24)
	type hourAcc struct {
		activeSeconds int32
		switches      int32
		events        int
		focusSeconds  int32
	}
	acc := make([]hourAcc, 24)
	// Satu tanggal dihitung sekali per jam, tak peduli urutan baris masukan.
	activeDates := make([]map[string]bool, 24)

	for _, row := range rows {
		date := dateOnlyUTC(row.ActivityDate)
		if date.Before(from) || date.After(to) {
			continue
		}
		hour := int(row.Hour)
		if hour < 0 || hour > 23 {
			continue
		}
		acc[hour].activeSeconds += row.ActiveSeconds
		acc[hour].switches += row.TabSwitchCount
		if row.ActiveSeconds > 0 {
			if activeDates[hour] == nil {
				activeDates[hour] = make(map[string]bool)
			}
			activeDates[hour][date.Format("2006-01-02")] = true
		}
	}

	// Event dan fokus dihitung per (tanggal, jam) lalu dijumlah hanya untuk
	// tanggal dalam rentang analisis.
	for key, seconds := range focusSeconds {
		if key.Date.Before(from) || key.Date.After(to) || key.Hour < 0 || key.Hour > 23 {
			continue
		}
		acc[key.Hour].focusSeconds += seconds
	}
	for key, count := range completedEvents {
		if key.Date.Before(from) || key.Date.After(to) || key.Hour < 0 || key.Hour > 23 {
			continue
		}
		acc[key.Hour].events += count
	}

	for hour := 0; hour < 24; hour++ {
		a := acc[hour]
		activeDays := len(activeDates[hour])
		hasData := a.activeSeconds > 0
		score := activityHourScore(a.activeSeconds, a.switches, activeDays, a.events)
		stat := ActivityHourStat{
			Hour:            hour,
			Score:           score,
			Zone:            activityZone(score, hasData),
			HasData:         hasData,
			ActiveSeconds:   a.activeSeconds,
			TabSwitchCount:  a.switches,
			CompletedEvents: a.events,
			FocusSeconds:    a.focusSeconds,
			ActiveDays:      activeDays,
		}
		if activeDays > 0 {
			days := float64(activeDays)
			stat.ActiveMinutes = roundActivity(float64(a.activeSeconds)/days/60.0, 1)
			stat.AvgTabSwitch = roundActivity(float64(a.switches)/days, 2)
		}
		stats[hour] = stat
	}
	return stats
}

// selectPeakHour mengembalikan jam dengan skor tertinggi yang punya data.
func selectPeakHour(stats []ActivityHourStat) *int {
	best := -1
	for i := range stats {
		if !stats[i].HasData {
			continue
		}
		if best == -1 || stats[i].Score > stats[best].Score ||
			(stats[i].Score == stats[best].Score && stats[i].ActiveSeconds > stats[best].ActiveSeconds) {
			best = i
		}
	}
	if best == -1 {
		return nil
	}
	hour := stats[best].Hour
	return &hour
}

// selectProductiveWindow memilih 2–3 jam berurutan dengan rata-rata skor
// tertinggi (semua jam dalam blok harus punya data). Bila tidak ada blok
// berurutan, memakai satu jam terbaik.
func selectProductiveWindow(stats []ActivityHourStat) *ActivityWindow {
	byHour := make(map[int]ActivityHourStat, len(stats))
	for _, stat := range stats {
		byHour[stat.Hour] = stat
	}

	best := (*ActivityWindow)(nil)
	bestTotalActive := int32(-1)

	for _, span := range []int{3, 2} {
		for start := 0; start+span <= 24; start++ {
			sumScore := 0.0
			totalActive := int32(0)
			avgMinutes := 0.0
			ok := true
			hours := make([]int, 0, span)
			for h := start; h < start+span; h++ {
				stat, exists := byHour[h]
				if !exists || !stat.HasData {
					ok = false
					break
				}
				sumScore += stat.Score
				totalActive += stat.ActiveSeconds
				avgMinutes += stat.ActiveMinutes
				hours = append(hours, h)
			}
			if !ok {
				continue
			}
			avgScore := roundActivity(sumScore/float64(span), 1)
			candidate := &ActivityWindow{
				StartHour:     start,
				EndHour:       start + span,
				Hours:         hours,
				AvgScore:      avgScore,
				ActiveMinutes: roundActivity(avgMinutes, 1),
			}
			if best == nil || candidate.AvgScore > best.AvgScore ||
				(candidate.AvgScore == best.AvgScore && totalActive > bestTotalActive) ||
				(candidate.AvgScore == best.AvgScore && totalActive == bestTotalActive && len(candidate.Hours) > len(best.Hours)) {
				best = candidate
				bestTotalActive = totalActive
			}
		}
	}
	if best != nil {
		return best
	}

	peak := selectPeakHour(stats)
	if peak == nil {
		return nil
	}
	stat := byHour[*peak]
	return &ActivityWindow{
		StartHour:     *peak,
		EndHour:       *peak + 1,
		Hours:         []int{*peak},
		AvgScore:      stat.Score,
		ActiveMinutes: stat.ActiveMinutes,
	}
}

// selectDistractionWindow memilih jam dengan rasio pindah tab per menit aktif
// tertinggi (argmax tab_switch / menit_aktif) lalu menggabungkannya dengan jam
// tetangga yang rasionya lebih tinggi bila memenuhi syarat.
func selectDistractionWindow(stats []ActivityHourStat) *ActivityWindow {
	ratio := make(map[int]float64, len(stats))
	for _, stat := range stats {
		if !stat.HasData || stat.ActiveMinutes <= 0 {
			continue
		}
		if stat.ActiveMinutes < activityDistractionMinAvgActiveMinutes {
			continue
		}
		if stat.TabSwitchCount < activityDistractionMinSwitches {
			continue
		}
		ratio[stat.Hour] = float64(stat.TabSwitchCount) / stat.ActiveMinutes
	}
	if len(ratio) == 0 {
		return nil
	}

	peakHour := -1
	for hour := 0; hour < 24; hour++ {
		r, ok := ratio[hour]
		if !ok {
			continue
		}
		if peakHour == -1 || r > ratio[peakHour] {
			peakHour = hour
		}
	}

	start, end := peakHour, peakHour+1
	pick := func(a, b int) int {
		ra, okA := ratio[a]
		rb, okB := ratio[b]
		if okA && okB {
			if rb > ra {
				return b
			}
			return a
		}
		if okA {
			return a
		}
		return b
	}
	switch {
	case peakHour > 0 && ratio[peakHour-1] > 0 && peakHour < 23 && ratio[peakHour+1] > 0:
		if neighbor := pick(peakHour-1, peakHour+1); neighbor < peakHour {
			start = neighbor
		} else {
			end = neighbor + 1
		}
	case peakHour > 0 && ratio[peakHour-1] > 0:
		start = peakHour - 1
	case peakHour < 23 && ratio[peakHour+1] > 0:
		end = peakHour + 2
	}

	hours := make([]int, 0, end-start)
	sumScore := 0.0
	activeMinutes := 0.0
	activeSeconds := int32(0)
	switches := int32(0)
	for hour := start; hour < end; hour++ {
		stat := stats[hour]
		hours = append(hours, hour)
		sumScore += stat.Score
		activeMinutes += stat.ActiveMinutes
		activeSeconds += stat.ActiveSeconds
		switches += stat.TabSwitchCount
	}
	window := &ActivityWindow{
		StartHour:     start,
		EndHour:       end,
		Hours:         hours,
		AvgScore:      roundActivity(sumScore/float64(len(hours)), 1),
		ActiveMinutes: roundActivity(activeMinutes, 1),
	}
	if activeSeconds > 0 {
		window.RatePerHour = roundActivity(float64(switches)/(float64(activeSeconds)/3600.0), 1)
	}
	return window
}

// selectFallbackDistractionWindow memastikan endpoint /activity/rhythm tetap
// memiliki distraction_window saat user sudah punya data aktivitas tetapi belum
// melewati ambang 10 menit/hari & >=2 pindah tab pada satu jam. Memilih jam
// aktif dengan rasio pindah tab tertinggi (atau skor fokus terendah) di luar
// window produktif bila memungkinkan.
func selectFallbackDistractionWindow(stats []ActivityHourStat, productive *ActivityWindow) *ActivityWindow {
	inProductive := func(hour int) bool {
		return productive != nil && hour >= productive.StartHour && hour < productive.EndHour
	}

	pickFrom := func(allowInsideProductive bool) *ActivityWindow {
		bestHour := -1
		bestRate := -1.0
		bestScore := math.Inf(1)

		for _, stat := range stats {
			if !stat.HasData || stat.ActiveSeconds <= 0 {
				continue
			}
			if !allowInsideProductive && inProductive(stat.Hour) {
				continue
			}
			rate := 0.0
			if stat.TabSwitchCount > 0 {
				denom := stat.ActiveMinutes
				if denom < 0.1 {
					denom = float64(stat.ActiveSeconds) / 60.0
				}
				if denom < 0.1 {
					denom = 0.1
				}
				rate = float64(stat.TabSwitchCount) / denom
			}
			better := false
			if bestHour == -1 {
				better = true
			} else if rate > 0 || bestRate > 0 {
				if rate > bestRate+1e-9 || (math.Abs(rate-bestRate) <= 1e-9 && stat.Score < bestScore) {
					better = true
				}
			} else if stat.Score < bestScore-1e-9 || (math.Abs(stat.Score-bestScore) <= 1e-9 && stat.Hour > bestHour) {
				better = true
			}
			if better {
				bestHour = stat.Hour
				bestRate = rate
				bestScore = stat.Score
			}
		}

		if bestHour < 0 {
			return nil
		}
		stat := stats[bestHour]
		win := &ActivityWindow{
			StartHour:     bestHour,
			EndHour:       bestHour + 1,
			Hours:         []int{bestHour},
			AvgScore:      roundActivity(stat.Score, 1),
			ActiveMinutes: roundActivity(stat.ActiveMinutes, 1),
			Provisional:   true,
		}
		if stat.ActiveSeconds > 0 && stat.TabSwitchCount > 0 {
			win.RatePerHour = roundActivity(float64(stat.TabSwitchCount)/(float64(stat.ActiveSeconds)/3600.0), 1)
		}
		return win
	}

	if win := pickFrom(false); win != nil {
		return win
	}
	return pickFrom(true)
}

// selectLongestUndistractedSession memilih sesi tanpa pindah tab terlama.
// Durasi memakai detik aktif yang benar-benar tercatat (bukan durasi kalender)
// agar jeda yang tidak dihitung tidak menggelembungkan rekor.
func selectLongestUndistractedSession(sessions []activity.Session) *ActivityLongestSession {
	var best *ActivityLongestSession
	for _, session := range sessions {
		if session.TabSwitchCount > 0 {
			continue
		}
		end := session.LastSeenAt
		stillOpen := session.EndedAt == nil
		if session.EndedAt != nil {
			end = *session.EndedAt
		}
		seconds := int(session.ActiveSeconds)
		if seconds <= 0 {
			// Baris lama/manual tanpa active_seconds: pakai durasi kalender.
			seconds = int(end.Sub(session.StartedAt) / time.Second)
		}
		if seconds <= 0 {
			continue
		}
		if best == nil || seconds > best.DurationSecond {
			best = &ActivityLongestSession{
				SessionID:      session.ID,
				SessionDate:    session.SessionDate,
				StartedAt:      session.StartedAt,
				EndedAt:        end,
				DurationSecond: seconds,
				StillOpen:      stillOpen,
			}
		}
	}
	return best
}

// dailyAverageActivityScore menghitung rata-rata skor jam yang punya aktivitas
// pada satu tanggal lokal. Skor tiap jam diambil dari stats rentang analisis.
func dailyAverageActivityScore(rows []activity.Hourly, stats []ActivityHourStat, date time.Time) *float64 {
	sum := 0.0
	count := 0
	seen := make(map[int]bool)
	date = dateOnlyUTC(date)
	for _, row := range rows {
		if !dateOnlyUTC(row.ActivityDate).Equal(date) {
			continue
		}
		hour := int(row.Hour)
		if hour < 0 || hour > 23 || seen[hour] {
			continue
		}
		if row.ActiveSeconds <= 0 || !stats[hour].HasData {
			continue
		}
		seen[hour] = true
		sum += stats[hour].Score
		count++
	}
	if count == 0 {
		return nil
	}
	value := roundActivity(sum/float64(count), 1)
	return &value
}

// computeActivityTrend membandingkan rata-rata skor hari ini dengan rata-rata
// skor 7 hari sebelumnya (tidak termasuk hari ini).
func computeActivityTrend(hourly []activity.Hourly, stats []ActivityHourStat, today time.Time) ActivityTrend {
	trend := ActivityTrend{Direction: activityTrendDirectionFlat}
	today = dateOnlyUTC(today)
	trend.TodayAvgScore = dailyAverageActivityScore(hourly, stats, today)

	sum := 0.0
	count := 0
	for offset := 1; offset <= 7; offset++ {
		date := today.AddDate(0, 0, -offset)
		if value := dailyAverageActivityScore(hourly, stats, date); value != nil {
			sum += *value
			count++
		}
	}
	if count > 0 {
		value := roundActivity(sum/float64(count), 1)
		trend.Last7DaysAvgScore = &value
	}

	if trend.TodayAvgScore != nil && trend.Last7DaysAvgScore != nil && *trend.Last7DaysAvgScore > 0 {
		delta := roundActivity((*trend.TodayAvgScore-*trend.Last7DaysAvgScore)/(*trend.Last7DaysAvgScore)*100, 1)
		trend.DeltaPercent = &delta
		switch {
		case delta >= 5:
			trend.Direction = activityTrendDirectionUp
		case delta <= -5:
			trend.Direction = activityTrendDirectionDown
		default:
			trend.Direction = activityTrendDirectionFlat
		}
	}
	return trend
}

// countActivityDaysWithData menghitung jumlah tanggal lokal berbeda yang
// memiliki aktivitas > 0 pada rentang [from, to].
func countActivityDaysWithData(rows []activity.Hourly, from, to time.Time) int {
	dates := make(map[string]bool)
	for _, row := range rows {
		date := dateOnlyUTC(row.ActivityDate)
		if date.Before(from) || date.After(to) || row.ActiveSeconds <= 0 {
			continue
		}
		dates[date.Format("2006-01-02")] = true
	}
	return len(dates)
}

// activityConfidence memetakan jumlah hari data ke tingkat keyakinan.
func activityConfidence(days int) string {
	switch {
	case days >= 14:
		return activityConfidenceHigh
	case days >= 3:
		return activityConfidenceMedium
	default:
		return activityConfidenceLow
	}
}

// buildActivityRhythm menyusun hasil ritme lengkap dari input mentah.
func buildActivityRhythm(in ActivityRhythmInput, loc *time.Location) ActivityRhythmResult {
	from := dateOnlyUTC(in.FromDate)
	to := dateOnlyUTC(in.ToDate)
	today := dateOnlyUTC(in.Today)

	dayStart := localMidnightUTC(from, loc)
	dayEnd := localMidnightUTC(to.AddDate(0, 0, 1), loc)
	now := in.Now
	if now.After(dayEnd) {
		now = dayEnd
	}

	focusSeconds := focusOverlapByHour(in.FocusSessions, dayStart, dayEnd, now, loc)
	events := completedEventsByHour(in.FocusSessions, in.CompletedTasks, loc)
	stats := aggregateActivityHours(in.Hourly, from, to, focusSeconds, events)

	daysWithData := countActivityDaysWithData(in.Hourly, from, to)
	result := ActivityRhythmResult{
		ForDate:                    today,
		FromDate:                   from,
		ToDate:                     to,
		Timezone:                   loc.String(),
		DataLabel:                  dataLabel(in.IsDemo),
		RangeDays:                  in.Days,
		DaysWithData:               daysWithData,
		MinDays:                    ActivityMinDaysForReady,
		DaysNeeded:                 maxInt(ActivityMinDaysForReady-daysWithData, 0),
		Confidence:                 activityConfidence(daysWithData),
		Hours:                      stats,
		Trend:                      computeActivityTrend(in.Hourly, stats, today),
		LongestUndistractedSession: selectLongestUndistractedSession(in.Sessions),
	}

	for i := range stats {
		result.TabSwitchCount += stats[i].TabSwitchCount
		result.ActiveSeconds += stats[i].ActiveSeconds
	}
	if result.ActiveSeconds > 0 {
		result.DistractionRate = roundActivity(float64(result.TabSwitchCount)/(float64(result.ActiveSeconds)/3600.0), 1)
	}

	switch {
	case daysWithData == 0:
		result.Status = ActivityStatusNoData
		result.Provisional = true
		result.Note = "Belum ada data aktivitas. Buka web dan biarkan halaman tetap aktif untuk mulai mengumpulkan data."
		return result
	case daysWithData < ActivityMinDaysForReady:
		result.Status = ActivityStatusCollecting
		result.Provisional = true
		result.Note = "Lagi ngumpulin data (hari ke-" + strconv.Itoa(daysWithData) + " dari " + strconv.Itoa(ActivityMinDaysForReady) + "). Jam produktif dan jam rawan masih sementara."
	default:
		result.Status = ActivityStatusReady
	}

	result.PeakHour = selectPeakHour(stats)
	result.ProductiveWindow = selectProductiveWindow(stats)
	result.DistractionWindow = selectDistractionWindow(stats)
	fallbackDistraction := false
	if result.DistractionWindow == nil && result.ProductiveWindow != nil {
		result.DistractionWindow = selectFallbackDistractionWindow(stats, result.ProductiveWindow)
		fallbackDistraction = result.DistractionWindow != nil
	}
	if result.ProductiveWindow != nil {
		result.ProductiveWindow.Provisional = result.Provisional
	}
	if result.DistractionWindow != nil {
		result.DistractionWindow.Provisional = result.Provisional || fallbackDistraction
	}
	if result.Status == ActivityStatusReady {
		result.Note = "Pola ritme dihitung dari " + strconv.Itoa(daysWithData) + " hari data aktivitas terakhir."
	}
	return result
}

func dateOnlyUTC(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func roundActivity(v float64, decimals int) float64 {
	factor := math.Pow(10, float64(decimals))
	return math.Round(v*factor) / factor
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
