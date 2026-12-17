package seeder

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"time"

	"github.com/ehanz12/BackendMindScape/models/activity"
	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/models/quests"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// DemoDays adalah panjang data sintetis demo (30 hari).
const DemoDays = 30

// Episode menandai pola yang sengaja ditanam di data demo untuk evaluasi internal.
type Episode struct {
	Condition string `json:"condition"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Note      string `json:"note"`
}

// DemoStats merangkum data yang baru dibuat. Dipakai response /demo/start
// dan test, sehingga frontend tahu demo langsung siap dipakai.
type DemoStats struct {
	Days              int       `json:"days"`
	Checkins          int       `json:"checkins"`
	FeatureWindows    int       `json:"feature_windows"`
	DailySummaries    int       `json:"daily_summaries"`
	FeatureBaselines  int       `json:"feature_baselines"`
	FocusClusters     int       `json:"focus_clusters"`
	Forecasts         int       `json:"forecasts"`
	QuestLogs         int       `json:"quest_logs"`
	ActivitySessions  int       `json:"activity_sessions"`
	ActivityHourly    int       `json:"activity_hourly"`
	Consents          int       `json:"consents"`
	BaselineReady     bool      `json:"baseline_ready"`
	LatestStressScore float64   `json:"latest_stress_score"`
	LatestFocusScore  float64   `json:"latest_focus_score"`
	Episodes          []Episode `json:"known_episodes"`
}

// demoData menampung seluruh baris yang akan di-insert dalam satu transaksi.
type demoData struct {
	consents   []users.Consent
	checkins   []checkins.Checkin
	windows    []focus.FeatureWindow
	summaries  []ml.DailySummary
	conditions []ml.DailyCondition
	baselines  []ml.FeatureBaseline
	clusters   []ml.FocusCluster
	forecasts  []ml.Forecast
	questLogs  []quests.QuestLog
	activity   []activity.Session
	hourly     []activity.Hourly
	stats      *DemoStats
}

type demoDay struct {
	date       time.Time
	mood       int16
	energy     int16
	stressSelf int16
	sleep      float64
	windows    []focus.FeatureWindow
	avgWPM     float64
	avgError   float64
	avgPause   float64
	avgTab     float64
	avgIdle    float64
	avgScroll  float64
	stress     float64
	focus      float64
	deviation  float64
	conditions []string
	baselineOK bool
}

type baselineStat struct {
	mean float64
	std  float64
}

type demoFactor struct {
	Code           string  `json:"code"`
	Label          string  `json:"label"`
	Value          float64 `json:"value"`
	Baseline       float64 `json:"baseline"`
	DeviationSigma float64 `json:"deviation_sigma"`
}

// calendarDate menormalkan tanggal lokal ke midnight UTC agar kolom DATE di
// PostgreSQL tidak bergeser mundur 1 hari saat sesi DB memakai timezone UTC.
func calendarDate(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
}

// buildDemoData menghasilkan 30 hari data sintetis yang konsisten:
// check-in, feature window, ringkasan harian, baseline, klaster fokus,
// forecast, dan quest. Semua nilai berasal dari pola yang sama sehingga
// dashboard, explainer, dan ML demo tidak saling bertentangan.
func buildDemoData(
	userID uuid.UUID,
	timezone string,
	now time.Time,
	seed int64,
	questIDs map[string]int16,
) (*demoData, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, fmt.Errorf("timezone demo tidak valid: %w", err)
	}

	localNow := now.In(loc)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	rng := rand.New(rand.NewSource(seed))

	days := make([]*demoDay, 0, DemoDays)
	data := &demoData{}

	for i := 0; i < DemoDays; i++ {
		date := today.AddDate(0, 0, -(DemoDays - 1 - i))
		level := stressLevel(i, rng)

		d := &demoDay{
			date:       date,
			mood:       clampInt16(int16(math.Round(4.3-2.2*level+rng.NormFloat64()*0.25)), 1, 5),
			energy:     clampInt16(int16(math.Round(4.4-1.7*level+rng.NormFloat64()*0.25)), 1, 5),
			stressSelf: clampInt16(int16(math.Round(1+3.3*level+rng.NormFloat64()*0.25)), 1, 5),
			sleep:      clampFloat(7.4-2.5*level+rng.NormFloat64()*0.25, 4.0, 9.0),
		}

		// Empat jendela 5 menit per hari. Untuk hari ini, lewati jam yang
		// belum terjadi agar data demo tidak berisi timestamp masa depan.
		for wi, hour := range []int{9, 11, 14, 16} {
			if date.Equal(today) && hour > localNow.Hour() {
				continue
			}
			start := date.Add(time.Duration(hour) * time.Hour)
			d.windows = append(d.windows, makeDemoWindow(userID, start, level, rng, wi))
		}
		if date.Equal(today) && len(d.windows) == 0 {
			hour := clampInt(localNow.Hour()-1, 0, 16)
			start := date.Add(time.Duration(hour) * time.Hour)
			d.windows = append(d.windows, makeDemoWindow(userID, start, level, rng, 0))
		}

		d.avgWPM, d.avgError, d.avgPause, d.avgTab, d.avgIdle, d.avgScroll = aggregateWindows(d.windows)
		d.stress = stressFromDay(d)
		d.focus = focusFromDay(d)
		days = append(days, d)
	}

	// Baseline personal hanya memakai 18 hari pertama (sebelum episode stres),
	// sehingga penyimpangan pada episode benar-benar terlihat.
	const baselineDays = 18
	var moods, sleeps, stressSelves, errors, tabs, idles []float64
	var wpms, pauses, scrolls []float64
	for i := 0; i < baselineDays && i < len(days); i++ {
		d := days[i]
		moods = append(moods, float64(d.mood))
		sleeps = append(sleeps, d.sleep)
		stressSelves = append(stressSelves, float64(d.stressSelf))
		errors = append(errors, d.avgError)
		tabs = append(tabs, d.avgTab)
		idles = append(idles, d.avgIdle)
		wpms = append(wpms, d.avgWPM)
		pauses = append(pauses, d.avgPause)
		scrolls = append(scrolls, d.avgScroll)
	}

	statsByFeature := map[string]baselineStat{
		"mood":        statOf(moods),
		"sleep_hours": statOf(sleeps),
		"stress_self": statOf(stressSelves),
		"error_rate":  statOf(errors),
		"tab_leaves":  statOf(tabs),
		"idle_ratio":  statOf(idles),
		"typing_wpm":  statOf(wpms),
		"pause":       statOf(pauses),
		"scroll":      statOf(scrolls),
	}

	var stressVals []float64
	for i := 0; i < baselineDays && i < len(days); i++ {
		stressVals = append(stressVals, days[i].stress)
	}
	stressStat := statOf(stressVals)

	for i, d := range days {
		d.baselineOK = i+1 >= 7
		d.deviation = (d.stress - stressStat.mean) / math.Max(stressStat.std, 1.0)
		d.conditions = conditionsForDay(d, i)

		factors := topFactors(d, statsByFeature)
		topJSON, err := json.Marshal(factors)
		if err != nil {
			return nil, fmt.Errorf("gagal membentuk top_factors demo: %w", err)
		}

		calDate := calendarDate(d.date)
		summary := ml.DailySummary{
			ID:             uuid.New(),
			UserID:         userID,
			SummaryDate:    calDate,
			StressScore:    floatPtr(round2(d.stress)),
			FocusScore:     floatPtr(round2(d.focus)),
			SleepHours:     floatPtr(round1(d.sleep)),
			MoodAvg:        floatPtr(round2(float64(d.mood))),
			DeviationSigma: floatPtr(round2(d.deviation)),
			TopFactors:     topJSON,
			BaselineReady:  d.baselineOK,
			DataDays:       int32(i + 1),
			ComputedAt:     time.Now().UTC(),
		}
		switch {
		case i+1 >= 21:
			summary.Confidence = confidencePtr(ml.ConfidenceTinggi)
		case i+1 >= 14:
			summary.Confidence = confidencePtr(ml.ConfidenceSedang)
		default:
			summary.Confidence = confidencePtr(ml.ConfidenceRendah)
		}
		data.summaries = append(data.summaries, summary)

		for _, code := range d.conditions {
			data.conditions = append(data.conditions, ml.DailyCondition{
				UserID:        userID,
				SummaryDate:   calDate,
				ConditionCode: code,
			})
		}

		// Check-in harian.
		createdAt := d.date.Add(19 * time.Hour)
		if d.date.Equal(today) && createdAt.After(localNow) {
			createdAt = localNow
		}
		mood, energy, stressSelf, sleep := d.mood, d.energy, d.stressSelf, round1(d.sleep)
		data.checkins = append(data.checkins, checkins.Checkin{
			ID:          uuid.New(),
			UserID:      userID,
			CheckinDate: calDate,
			Mood:        mood,
			Energy:      &energy,
			StressSelf:  &stressSelf,
			SleepHours:  &sleep,
			CreatedAt:   createdAt.UTC(),
			UpdatedAt:   createdAt.UTC(),
		})

		data.windows = append(data.windows, d.windows...)
	}

	// Baseline fitur untuk seluruh user demo.
	featureValues := map[ml.BaselineFeature][]float64{
		ml.BaselineTypingWPM:      wpms,
		ml.BaselineErrorRate:      errors,
		ml.BaselinePauseMsMedian:  pauses,
		ml.BaselineTabLeaveCount:  tabs,
		ml.BaselineIdleRatio:      idles,
		ml.BaselineScrollVelocity: scrolls,
	}
	for _, feature := range []ml.BaselineFeature{
		ml.BaselineTypingWPM, ml.BaselineErrorRate, ml.BaselinePauseMsMedian,
		ml.BaselineTabLeaveCount, ml.BaselineIdleRatio, ml.BaselineScrollVelocity,
	} {
		vals := featureValues[feature]
		stat := statOf(vals)
		data.baselines = append(data.baselines, ml.FeatureBaseline{
			UserID:    userID,
			Feature:   feature,
			EWMAMean:  round4(stat.mean),
			EWMAVar:   round4(stat.std * stat.std),
			NObs:      int32(len(vals)),
			NDays:     baselineDays,
			UpdatedAt: time.Now().UTC(),
		})
	}

	last := days[len(days)-1]
	data.clusters = buildFocusClusters(userID, data.windows, now)
	data.forecasts = buildForecasts(userID, today, last.stress)
	data.questLogs = buildQuestLogs(userID, days, questIDs)
	data.activity, data.hourly = buildDemoActivity(userID, days, today, localNow, loc, rng)

	episodes := []Episode{
		{
			Condition: "stres_tinggi",
			StartDate: days[18].date.Format("2006-01-02"),
			EndDate:   days[21].date.Format("2006-01-02"),
			Note:      "Episode stres sintetis 4 hari (mood rendah, tidur kurang, error rate naik) untuk evaluasi internal.",
		},
		{
			Condition: "risiko_burnout_naik",
			StartDate: days[24].date.Format("2006-01-02"),
			EndDate:   days[29].date.Format("2006-01-02"),
			Note:      "Tren burnout meningkat sintetis 6 hari (tidur menurun, stres naik bertahap) untuk evaluasi internal.",
		},
	}

	// Demo mendapat seluruh consent agar juri bisa mencoba semua alur.
	// Ini tetap data sintetis dan hanya berlaku untuk akun demo.
	consentAt := now.UTC()
	for _, signal := range []users.ConsentSignal{
		users.ConsentSignalTypingDynamics,
		users.ConsentSignalTabActivity,
		users.ConsentSignalIdleActivity,
		users.ConsentSignalScrollActivity,
		users.ConsentSignalCheckinData,
		users.ConsentSignalCoachLLM,
		users.ConsentSignalFocusNotes,
	} {
		grantedAt := consentAt
		data.consents = append(data.consents, users.Consent{
			UserID:        userID,
			Signal:        signal,
			Granted:       true,
			PolicyVersion: "v1",
			GrantedAt:     &grantedAt,
			UpdatedAt:     grantedAt,
		})
	}

	data.stats = &DemoStats{
		Days:              DemoDays,
		Checkins:          len(data.checkins),
		FeatureWindows:    len(data.windows),
		DailySummaries:    len(data.summaries),
		FeatureBaselines:  len(data.baselines),
		FocusClusters:     len(data.clusters),
		Forecasts:         len(data.forecasts),
		QuestLogs:         len(data.questLogs),
		ActivitySessions:  len(data.activity),
		ActivityHourly:    len(data.hourly),
		Consents:          len(data.consents),
		BaselineReady:     last.baselineOK,
		LatestStressScore: round2(last.stress),
		LatestFocusScore:  round2(last.focus),
		Episodes:          episodes,
	}

	return data, nil
}

// demoActivityBlock mendeskripsikan satu blok sesi aktivitas sintetis.
type demoActivityBlock struct {
	startHour int
	startMin  int
	minutes   int
	tabSwitch int32
}

// demoActivityPattern adalah ritme sintetis yang konsisten dengan data demo:
// pagi panjang dan stabil, sore pendek dan sering pindah tab. Dengan pola ini
// "jam paling produktif" jatuh di pagi dan "jam rawan" di sore hari.
var demoActivityPattern = []demoActivityBlock{
	{startHour: 9, startMin: 0, minutes: 95, tabSwitch: 0},
	{startHour: 11, startMin: 5, minutes: 50, tabSwitch: 1},
	{startHour: 14, startMin: 0, minutes: 45, tabSwitch: 9},
	{startHour: 16, startMin: 10, minutes: 35, tabSwitch: 7},
}

// buildDemoActivity membuat sesi aktivitas dan agregat per jam untuk data demo.
// Sesi hari ini dipotong agar tidak melewati `now` (tidak ada timestamp masa depan).
func buildDemoActivity(
	userID uuid.UUID,
	days []*demoDay,
	today time.Time,
	now time.Time,
	loc *time.Location,
	rng *rand.Rand,
) ([]activity.Session, []activity.Hourly) {
	sessions := make([]activity.Session, 0, len(days)*len(demoActivityPattern))
	hourly := make([]activity.Hourly, 0, len(days)*6)
	hourIndex := make(map[string]int)
	addHourly := func(date time.Time, hour int, seconds int32, switches int32) {
		if seconds <= 0 && switches <= 0 {
			return
		}
		key := date.Format("2006-01-02") + "#" + strconv.Itoa(hour)
		if idx, ok := hourIndex[key]; ok {
			hourly[idx].ActiveSeconds += seconds
			hourly[idx].TabSwitchCount += switches
			return
		}
		hourIndex[key] = len(hourly)
		hourly = append(hourly, activity.Hourly{
			UserID:         userID,
			ActivityDate:   calendarDate(date),
			Hour:           int16(hour),
			ActiveSeconds:  seconds,
			TabSwitchCount: switches,
			UpdatedAt:      now.UTC(),
		})
	}

	for _, day := range days {
		date := day.date
		createdToday := false
		addBlock := func(start time.Time, minutes int, tabSwitch int32) {
			end := start.Add(time.Duration(minutes) * time.Minute)
			if date.Equal(today) && end.After(now) {
				end = now
			}
			if !end.After(start.Add(2 * time.Minute)) {
				return
			}
			createdToday = true

			activeSeconds := int32(end.Sub(start) / time.Second)
			sessions = append(sessions, activity.Session{
				ID:             uuid.New(),
				UserID:         userID,
				SessionDate:    calendarDate(date),
				StartedAt:      start.UTC(),
				LastSeenAt:     end.UTC(),
				EndedAt:        timePtr(end.UTC()),
				ActiveSeconds:  activeSeconds,
				TabSwitchCount: tabSwitch,
				EndReason:      endReasonPtr(activity.EndReasonTabClosed),
				CreatedAt:      start.UTC(),
				UpdatedAt:      end.UTC(),
			})

			// Pecah interval per jam lokal agar agregat konsisten dengan sesi.
			cur := start
			for cur.Before(end) {
				hourStart := time.Date(cur.Year(), cur.Month(), cur.Day(), cur.Hour(), 0, 0, 0, loc)
				next := hourStart.Add(time.Hour)
				if next.After(end) {
					next = end
				}
				seconds := int32(next.Sub(cur) / time.Second)
				addHourly(date, cur.Hour(), seconds, 0)
				cur = next
			}
			// Pindah tab diatribusikan ke jam mulai blok (cukup untuk demo,
			// karena blok demo tidak melewati banyak jam).
			addHourly(date, start.Hour(), 0, tabSwitch)
		}

		for _, block := range demoActivityPattern {
			start := time.Date(date.Year(), date.Month(), date.Day(), block.startHour, block.startMin, 0, 0, loc)
			// Variasi kecil agar data tidak terlihat kaku.
			start = start.Add(time.Duration(rng.Intn(9)-4) * time.Minute)
			minutes := block.minutes + rng.Intn(11) - 5
			if minutes < 10 {
				minutes = 10
			}
			tabSwitch := block.tabSwitch
			if tabSwitch > 0 {
				tabSwitch += int32(rng.Intn(3))
			}
			addBlock(start, minutes, tabSwitch)
		}

		// Hari ini bisa saja masih sangat pagi sehingga seluruh blok pola belum
		// terjadi. Tambahkan satu sesi pendek sebelum `now` agar timer demo
		// tidak kosong dan data tetap konsisten (tidak ada timestamp masa depan).
		if date.Equal(today) && !createdToday {
			start := now.Add(-35 * time.Minute)
			dayStart := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, loc)
			if start.Before(dayStart) {
				start = dayStart.Add(time.Minute)
			}
			addBlock(start, 25, 0)
		}
	}

	return sessions, hourly
}

func timePtr(t time.Time) *time.Time { return &t }

func endReasonPtr(reason activity.EndReason) *activity.EndReason { return &reason }

// stressLevel menghasilkan level stres 0..1 dengan episode yang disengaja.
func stressLevel(day int, rng *rand.Rand) float64 {
	base := 0.22 + 0.06*math.Sin(float64(day)*0.55) + rng.NormFloat64()*0.03
	switch {
	case day >= 18 && day <= 21:
		base = 0.84 + rng.NormFloat64()*0.03
	case day >= 24:
		base = 0.42 + 0.065*float64(day-24) + rng.NormFloat64()*0.02
	}
	return clampFloat(base, 0.05, 0.95)
}

func makeDemoWindow(userID uuid.UUID, start time.Time, level float64, rng *rand.Rand, idx int) focus.FeatureWindow {
	// Ritme jam yang disengaja: pagi lebih kuat, sore lebih lesu. Tanpa ini,
	// klaster Focus DNA demo hanya membagi noise dan jam emas bisa menyesatkan.
	rhythm := demoHourRhythm(start.Hour())
	wpm := clampFloat(48-14*level+6*rhythm+rng.NormFloat64()*3, 10, 160)
	errRate := clampFloat(0.035+0.10*level-0.015*rhythm+rng.NormFloat64()*0.008, 0, 1)
	pause := clampFloat(320+380*level-50*rhythm+rng.NormFloat64()*30, 50, 3000)
	tab := int32(clampInt(int(math.Round(1+4.5*level-1.5*rhythm+rng.NormFloat64()*0.6)), 0, 20))
	idle := clampFloat(0.10+0.20*level-0.035*rhythm+rng.NormFloat64()*0.02, 0, 1)
	scroll := clampFloat(110+55*level-18*rhythm+rng.NormFloat64()*10, 0, 1200)
	taskTypes := []string{"deep_work", "study", "admin", "creative", "general"}
	taskType := taskTypes[idx%len(taskTypes)]

	pauseVal := int32(math.Round(pause))
	return focus.FeatureWindow{
		UserID:         userID,
		WindowStart:    start.UTC(),
		WindowEnd:      start.Add(5 * time.Minute).UTC(),
		HourOfDay:      int16(start.Hour()),
		TypingWPM:      floatPtr(round2(wpm)),
		ErrorRate:      floatPtr(round4(errRate)),
		PauseMsMedian:  &pauseVal,
		TabLeaveCount:  tab,
		IdleRatio:      floatPtr(round4(idle)),
		ScrollVelocity: floatPtr(round2(scroll)),
		TaskType:       &taskType,
	}
}

// demoHourRhythm memberi pola pagi-kuat/sore-lesu yang konsisten di data demo.
func demoHourRhythm(hour int) float64 {
	switch hour {
	case 9:
		return 0.40
	case 11:
		return 0.22
	case 14:
		return -0.28
	case 16:
		return -0.38
	default:
		return 0
	}
}

func aggregateWindows(ws []focus.FeatureWindow) (wpm, errRate, pause, tab, idle, scroll float64) {
	if len(ws) == 0 {
		return 0, 0, 0, 0, 0, 0
	}
	for _, w := range ws {
		if w.TypingWPM != nil {
			wpm += *w.TypingWPM
		}
		if w.ErrorRate != nil {
			errRate += *w.ErrorRate
		}
		if w.PauseMsMedian != nil {
			pause += float64(*w.PauseMsMedian)
		}
		tab += float64(w.TabLeaveCount)
		if w.IdleRatio != nil {
			idle += *w.IdleRatio
		}
		if w.ScrollVelocity != nil {
			scroll += *w.ScrollVelocity
		}
	}
	n := float64(len(ws))
	return wpm / n, errRate / n, pause / n, tab / n, idle / n, scroll / n
}

func stressFromDay(d *demoDay) float64 {
	stress := float64(5-d.mood)*9 +
		float64(d.stressSelf-1)*7 +
		math.Max(0, 7.5-d.sleep)*6 +
		d.avgError*200 +
		d.avgTab*2.5 +
		d.avgIdle*35
	return clampFloat(stress, 0, 96)
}

func focusFromDay(d *demoDay) float64 {
	focus := 100 - d.stress*0.72 + (float64(d.mood)-3)*3 - d.avgTab*1.5 - d.avgError*60
	return clampFloat(focus, 0, 100)
}

func conditionsForDay(d *demoDay, index int) []string {
	set := map[string]bool{}
	if d.sleep < 6.0 {
		set["kurang_tidur"] = true
	}
	if d.stress >= 65 {
		set["stres_tinggi"] = true
	}
	if index >= 7 && d.focus < 48 {
		set["fokus_drop"] = true
	}
	if index >= 24 {
		set["risiko_burnout_naik"] = true
	}
	if len(set) == 0 {
		set["kondisi_baik"] = true
	}

	order := []string{"stres_tinggi", "kurang_tidur", "fokus_drop", "risiko_burnout_naik", "kondisi_baik"}
	out := make([]string, 0, len(set))
	for _, code := range order {
		if set[code] {
			out = append(out, code)
		}
	}
	return out
}

// topFactors memilih maksimal 3 faktor dengan deviasi positif terbesar.
func topFactors(d *demoDay, stats map[string]baselineStat) []demoFactor {
	candidates := []demoFactor{
		factorOf("mood", "Suasana hati lebih rendah", float64(d.mood), stats["mood"], true),
		factorOf("sleep_hours", "Tidur kurang", d.sleep, stats["sleep_hours"], true),
		factorOf("stress_self", "Stres yang dirasakan", float64(d.stressSelf), stats["stress_self"], false),
		factorOf("error_rate", "Error rate meningkat", d.avgError, stats["error_rate"], false),
		factorOf("tab_leave_count", "Sering berpindah tab", d.avgTab, stats["tab_leaves"], false),
		factorOf("idle_ratio", "Banyak waktu idle", d.avgIdle, stats["idle_ratio"], false),
	}

	positive := make([]demoFactor, 0, len(candidates))
	for _, c := range candidates {
		if c.DeviationSigma > 0.3 {
			positive = append(positive, c)
		}
	}
	if len(positive) == 0 {
		positive = candidates
	}
	sort.SliceStable(positive, func(i, j int) bool {
		return positive[i].DeviationSigma > positive[j].DeviationSigma
	})
	if len(positive) > 3 {
		positive = positive[:3]
	}
	return positive
}

func factorOf(code, label string, value float64, stat baselineStat, invert bool) demoFactor {
	z := (value - stat.mean) / math.Max(stat.std, 1e-6)
	if invert {
		z = -z
	}
	return demoFactor{
		Code:           code,
		Label:          label,
		Value:          round2(value),
		Baseline:       round2(stat.mean),
		DeviationSigma: round2(z),
	}
}

func buildFocusClusters(userID uuid.UUID, windows []focus.FeatureWindow, now time.Time) []ml.FocusCluster {
	type hourAgg struct {
		sum   float64
		count int
	}
	byHour := map[int16]*hourAgg{}
	for _, w := range windows {
		agg, ok := byHour[w.HourOfDay]
		if !ok {
			agg = &hourAgg{}
			byHour[w.HourOfDay] = agg
		}
		agg.sum += windowFocusProxy(w)
		agg.count++
	}
	if len(byHour) < 3 {
		return nil
	}

	type rankedHour struct {
		hour  int16
		score float64
	}
	ranked := make([]rankedHour, 0, len(byHour))
	for hour, agg := range byHour {
		ranked = append(ranked, rankedHour{hour: hour, score: agg.sum / float64(agg.count)})
	}
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })

	runAt := now.UTC()
	split := len(ranked) / 3
	if split < 1 {
		split = 1
	}
	top := ranked[:split]
	middle := ranked[split : len(ranked)-split]
	bottom := ranked[len(ranked)-split:]
	if len(middle) == 0 {
		middle = ranked[1:2]
	}

	clusters := []struct {
		label    ml.FocusClusterLabel
		hourList []rankedHour
		minutes  float64
	}{
		{ml.FocusClusterJamEmas, top, 50},
		{ml.FocusClusterStabil, middle, 35},
		{ml.FocusClusterLesu, bottom, 20},
	}
	out := make([]ml.FocusCluster, 0, len(clusters))
	for idx, c := range clusters {
		hours := make(ml.Int16Array, 0, len(c.hourList))
		score := 0.0
		for _, h := range c.hourList {
			hours = append(hours, h.hour)
			score += h.score
		}
		if len(c.hourList) > 0 {
			score /= float64(len(c.hourList))
		}
		centroid, _ := json.Marshal(map[string]any{
			"hours":     []int16(hours),
			"avg_focus": round2(score),
			"synthetic": true,
		})
		out = append(out, ml.FocusCluster{
			ID:              uuid.New(),
			UserID:          userID,
			RunAt:           runAt,
			IsCurrent:       true,
			K:               int16(len(clusters)),
			Silhouette:      floatPtr(0.54),
			ClusterIdx:      int16(idx),
			Label:           c.label,
			PeakHours:       hours,
			AvgFocusMinutes: floatPtr(round1(c.minutes)),
			AvgFocusScore:   floatPtr(round2(score)),
			Centroid:        centroid,
		})
	}
	return out
}

func windowFocusProxy(w focus.FeatureWindow) float64 {
	wpm, errRate, _, tab, idle := 45.0, 0.05, 0.0, 1.0, 0.12
	if w.TypingWPM != nil {
		wpm = *w.TypingWPM
	}
	if w.ErrorRate != nil {
		errRate = *w.ErrorRate
	}
	if w.IdleRatio != nil {
		idle = *w.IdleRatio
	}
	tab = float64(w.TabLeaveCount)
	return clampFloat(45+(wpm-45)*1.1-errRate*250-idle*40-tab*3, 0, 100)
}

func buildForecasts(userID uuid.UUID, today time.Time, latestStress float64) []ml.Forecast {
	drivers := json.RawMessage(`[{"factor":"sleep_hours","direction":"turun"},{"factor":"stress_score","direction":"naik"}]`)
	calToday := calendarDate(today)
	out := make([]ml.Forecast, 0, 7)
	for i := 1; i <= 7; i++ {
		risk := clampFloat(0.40+0.055*float64(i)+(latestStress-50)/350, 0.05, 0.95)
		lower := clampFloat(risk-0.07, 0, 1)
		upper := clampFloat(risk+0.07, 0, 1)
		out = append(out, ml.Forecast{
			ID:          uuid.New(),
			UserID:      userID,
			GeneratedOn: calToday,
			TargetDate:  calToday.AddDate(0, 0, i),
			BurnoutRisk: round3(risk),
			RiskLower:   floatPtr(round3(lower)),
			RiskUpper:   floatPtr(round3(upper)),
			Method:      ml.ForecastMethodLinear,
			Drivers:     drivers,
		})
	}
	return out
}

func buildQuestLogs(userID uuid.UUID, days []*demoDay, questIDs map[string]int16) []quests.QuestLog {
	if len(questIDs) == 0 || len(days) < 7 {
		return nil
	}

	questByCondition := map[string][]string{
		"stres_tinggi":        {"napas_1mnt", "tulis_3_beban"},
		"kurang_tidur":        {"layar_off_30"},
		"fokus_drop":          {"jalan_5mnt", "mata_20_20"},
		"risiko_burnout_naik": {"geser_tugas_berat", "chat_orang_nyaman"},
		"kondisi_baik":        {"syukur_1_hal"},
	}
	buckets := []struct {
		timeBucket quests.QuestTimeBucket
		hour       int
	}{
		{quests.QuestTimeBucketPagi, 8},
		{quests.QuestTimeBucketSiang, 13},
		{quests.QuestTimeBucketMalam, 19},
	}

	var out []quests.QuestLog
	for offset, d := range days[len(days)-7:] {
		for bucketIdx, bucket := range buckets {
			code, condition := pickQuest(d.conditions, questByCondition, offset, bucketIdx)
			if code == "" {
				continue
			}
			questID, ok := questIDs[code]
			if !ok {
				continue
			}

			status := quests.QuestLogStatusShown
			switch bucketIdx {
			case 0:
				status = quests.QuestLogStatusDone
			case 1:
				if offset%2 == 0 {
					status = quests.QuestLogStatusSkipped
				} else {
					status = quests.QuestLogStatusLater
				}
			}

			shownAt := d.date.Add(time.Duration(bucket.hour) * time.Hour)
			stressBefore := round2(d.stress)
			entry := quests.QuestLog{
				ID:           uuid.New(),
				UserID:       userID,
				QuestID:      questID,
				Source:       quests.QuestSourceDaily,
				TriggerType:  questTriggerPtr(quests.QuestTriggerDailyPlan),
				IssuedDate:   calendarDate(d.date),
				TimeBucket:   bucket.timeBucket,
				Status:       status,
				ShownAt:      shownAt.UTC(),
				StressBefore: &stressBefore,
				Explanation:  json.RawMessage(`{"reason":"Data demo sintetis untuk memperlihatkan alur intervensi."}`),
			}
			if condition != "" {
				c := condition
				entry.ConditionCode = &c
			}
			if status == quests.QuestLogStatusDone {
				responded := shownAt.Add(5 * time.Minute)
				after := clampFloat(d.stress-8, 0, 100)
				entry.RespondedAt = &responded
				entry.StressAfter = floatPtr(round2(after))
				entry.Reward = floatPtr(1)
			}
			out = append(out, entry)
		}
	}
	return out
}

func pickQuest(conditions []string, questByCondition map[string][]string, offset, bucketIdx int) (string, string) {
	for _, cond := range conditions {
		codes := questByCondition[cond]
		if len(codes) == 0 {
			continue
		}
		return codes[(offset+bucketIdx)%len(codes)], cond
	}
	return "", ""
}

func statOf(values []float64) baselineStat {
	if len(values) == 0 {
		return baselineStat{}
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	mean := sum / float64(len(values))
	variance := 0.0
	for _, v := range values {
		variance += (v - mean) * (v - mean)
	}
	variance /= float64(len(values))
	return baselineStat{mean: mean, std: math.Sqrt(variance)}
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampInt16(v, lo, hi int16) int16 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func floatPtr(v float64) *float64 { return &v }

func confidencePtr(c ml.Confidence) *ml.Confidence { return &c }

func questTriggerPtr(t quests.QuestTriggerType) *quests.QuestTriggerType { return &t }
