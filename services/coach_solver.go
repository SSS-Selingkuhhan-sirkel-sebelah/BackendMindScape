package services

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/repositories"
)

const coachHistoryWindowDays = 30

func formatCoachDay(date time.Time) string {
	return fmt.Sprintf("%s, %s", indonesianWeekday(date.Weekday()), date.Format("2006-01-02"))
}

func formatActivityWindow(win *ActivityWindow) string {
	if win == nil {
		return ""
	}
	return fmt.Sprintf("%02d:00-%02d:00", win.StartHour, win.EndHour)
}

func applyActivityRhythmToSummary(summary *CoachInputSummary, rhythm *ActivityRhythmResult) {
	if summary == nil || rhythm == nil {
		return
	}
	if rhythm.ProductiveWindow != nil {
		summary.ProductiveWindow = formatActivityWindow(rhythm.ProductiveWindow)
	}
	if rhythm.DistractionWindow != nil {
		summary.DistractionWindow = formatActivityWindow(rhythm.DistractionWindow)
	}
}

func applyBestActivityDayToSummary(summary *CoachInputSummary, peak *repositories.CoachActivityDayStat) {
	if summary == nil || peak == nil || peak.ActiveSeconds <= 0 {
		return
	}
	minutes := roundTo(float64(peak.ActiveSeconds)/60.0, 1)
	summary.BestActiveDay = formatCoachDay(peak.ActivityDate)
	summary.BestActiveMinutes = &minutes
}

func applyHistoryToSummary(summary *CoachInputSummary, rows []ml.DailySummary, today time.Time, allowCheckin bool) {
	if summary == nil || len(rows) == 0 {
		return
	}

	var (
		historyDays int
		bestFocus   *ml.DailySummary
		lowFocus    *ml.DailySummary
		highStress  *ml.DailySummary
		lowStress   *ml.DailySummary
		bestSleep   *ml.DailySummary
		lowSleep    *ml.DailySummary
	)

	for i := range rows {
		row := &rows[i]
		hasAny := row.FocusScore != nil || row.StressScore != nil ||
			(allowCheckin && (row.SleepHours != nil || row.MoodAvg != nil))
		if hasAny {
			historyDays++
		}
		if row.FocusScore != nil {
			if bestFocus == nil || *row.FocusScore >= *bestFocus.FocusScore {
				bestFocus = row
			}
			if lowFocus == nil || *row.FocusScore <= *lowFocus.FocusScore {
				lowFocus = row
			}
		}
		if row.StressScore != nil {
			if highStress == nil || *row.StressScore >= *highStress.StressScore {
				highStress = row
			}
			if lowStress == nil || *row.StressScore <= *lowStress.StressScore {
				lowStress = row
			}
		}
		if allowCheckin && row.SleepHours != nil {
			if bestSleep == nil || *row.SleepHours >= *bestSleep.SleepHours {
				bestSleep = row
			}
			if lowSleep == nil || *row.SleepHours <= *lowSleep.SleepHours {
				lowSleep = row
			}
		}
	}

	summary.HistoryDays = historyDays
	if bestFocus != nil && bestFocus.FocusScore != nil {
		val := roundTo(*bestFocus.FocusScore, 1)
		summary.BestFocusDay = formatCoachDay(bestFocus.SummaryDate)
		summary.BestFocusScore = &val
	}
	if lowFocus != nil && lowFocus.FocusScore != nil {
		val := roundTo(*lowFocus.FocusScore, 1)
		summary.LowestFocusDay = formatCoachDay(lowFocus.SummaryDate)
		summary.LowestFocusScore = &val
	}
	if highStress != nil && highStress.StressScore != nil {
		val := roundTo(*highStress.StressScore, 1)
		summary.HighestStressDay = formatCoachDay(highStress.SummaryDate)
		summary.HighestStressScore = &val
	}
	if lowStress != nil && lowStress.StressScore != nil {
		val := roundTo(*lowStress.StressScore, 1)
		summary.LowestStressDay = formatCoachDay(lowStress.SummaryDate)
		summary.LowestStressScore = &val
	}
	if bestSleep != nil && bestSleep.SleepHours != nil {
		val := roundTo(*bestSleep.SleepHours, 1)
		summary.BestSleepDay = formatCoachDay(bestSleep.SummaryDate)
		summary.BestSleepHours = &val
	}
	if lowSleep != nil && lowSleep.SleepHours != nil {
		val := roundTo(*lowSleep.SleepHours, 1)
		summary.LowestSleepDay = formatCoachDay(lowSleep.SummaryDate)
		summary.LowestSleepHours = &val
	}

	// Data kemarin & rata-rata 7 hari terakhir vs 7 hari sebelumnya.
	yesterdayDate := dateOnlyUTC(today).AddDate(0, 0, -1)
	weekStart := dateOnlyUTC(today).AddDate(0, 0, -(weeklyPeriodDays - 1))
	prevStart := weekStart.AddDate(0, 0, -weeklyPeriodDays)
	var curWeek, prevWeek []ml.DailySummary
	for _, row := range rows {
		d := dateOnlyUTC(row.SummaryDate)
		if d.Equal(yesterdayDate) {
			summary.YesterdayDay = formatCoachDay(row.SummaryDate)
			if row.FocusScore != nil {
				v := roundTo(*row.FocusScore, 1)
				summary.YesterdayFocusScore = &v
			}
			if row.StressScore != nil {
				v := roundTo(*row.StressScore, 1)
				summary.YesterdayStressScore = &v
			}
			if allowCheckin {
				if row.SleepHours != nil {
					v := roundTo(*row.SleepHours, 1)
					summary.YesterdaySleepHours = &v
				}
				if row.MoodAvg != nil {
					v := roundTo(*row.MoodAvg, 1)
					summary.YesterdayMoodAvg = &v
				}
			}
		}
		if !d.Before(weekStart) && !d.After(dateOnlyUTC(today)) {
			curWeek = append(curWeek, row)
		} else if !d.Before(prevStart) && d.Before(weekStart) {
			prevWeek = append(prevWeek, row)
		}
	}

	focusMetric := buildWeeklyMetric(curWeek, prevWeek, func(r *ml.DailySummary) *float64 { return r.FocusScore })
	stressMetric := buildWeeklyMetric(curWeek, prevWeek, func(r *ml.DailySummary) *float64 { return r.StressScore })
	summary.WeeklyFocusAvg = focusMetric.Average
	summary.FocusTrendDelta = focusMetric.Delta
	summary.WeeklyStressAvg = stressMetric.Average
	summary.StressTrendDelta = stressMetric.Delta

	if allowCheckin {
		sleepMetric := buildWeeklyMetric(curWeek, prevWeek, func(r *ml.DailySummary) *float64 { return r.SleepHours })
		summary.WeeklySleepAvg = sleepMetric.Average
		if mood, ok := averageMetric(curWeek, func(r *ml.DailySummary) *float64 { return r.MoodAvg }); ok {
			rounded := roundTo(mood, 1)
			summary.WeeklyMoodAvg = &rounded
		}
	}
}

// buildCoachDirectDataAnswer menjawab pertanyaan data (`data_query`) secara
// deterministik langsung dari angka di DB tanpa memanggil LLM (0 token,
// tidak mungkin mengarang angka, dan instan).
func buildCoachDirectDataAnswer(message string, ticket coachTicket, summary CoachInputSummary) (string, []string, bool) {
	normalized := normalizeCrisisText(message)

	// 1. Pertanyaan riwayat, rekor hari tertinggi/terendah, atau rata-rata mingguan.
	if ticket.wantsDomain(coachDomainHistory) || isCoachHistoryQuestion(normalized) {
		if reply, saran, ok := buildCoachHistoryAnswer(normalized, summary); ok {
			return reply, saran, true
		}
	}

	// 2. Pertanyaan Focus DNA (jam emas / jam lesu / durasi blok optimal).
	if ticket.wantsDomain(coachDomainFocusDNA) && len(summary.GoldenHours) > 0 {
		reply := fmt.Sprintf("Berdasarkan Focus DNA-mu, jam emas (paling fokus) berada di pukul %s", strings.Join(summary.GoldenHours, ", "))
		if len(summary.SluggishHours) > 0 {
			reply += fmt.Sprintf(", dengan jam lesu (rawan terdistraksi) di pukul %s", strings.Join(summary.SluggishHours, ", "))
		} else if summary.PeakDistraction != "" {
			reply += fmt.Sprintf(", dengan jam rawan distraksi sekitar pukul %s", summary.PeakDistraction)
		}
		if summary.OptimalFocusMinutes != nil {
			reply += fmt.Sprintf(". Durasi blok fokus optimalmu sekitar %d menit.", *summary.OptimalFocusMinutes)
		} else {
			reply += "."
		}
		return reply, []string{
			"Jadwalkan tugas terberat di jam emasmu untuk hasil lebih optimal.",
			"Gunakan jam lesu untuk tugas ringan atau istirahat singkat.",
		}, true
	}

	// 3. Pertanyaan aktivitas web (waktu aktif, jam produktif/rawan, pindah tab, rekor sesi).
	if ticket.wantsDomain(coachDomainActivity) {
		asksWindow := containsAnyCoachPhrase(normalized, []string{
			"jam produktif", "jam produktifku", "jam paling produktif",
			"jam rawan", "jam rawanku", "rawan gangguan",
		})
		if asksWindow && (summary.ProductiveWindow != "" || summary.DistractionWindow != "") {
			parts := make([]string, 0, 2)
			if summary.ProductiveWindow != "" {
				parts = append(parts, "jam paling produktifmu di "+summary.ProductiveWindow)
			}
			if summary.DistractionWindow != "" {
				parts = append(parts, "jam rawan gangguan di "+summary.DistractionWindow)
			}
			reply := "Dari ritme aktivitas webmu, " + strings.Join(parts, " dan ") + "."
			return reply, []string{
				"Manfaatkan rentang jam produktif untuk satu tugas prioritas tanpa banyak tab.",
				"Pasang jeda singkat saat memasuki jam rawan gangguan.",
			}, true
		}
		if summary.ActiveMinutes != nil && *summary.ActiveMinutes > 0 {
			reply := fmt.Sprintf("Hari ini waktu aktifmu tercatat %s menit", formatMetric(*summary.ActiveMinutes))
			if summary.TargetMinutes != nil && summary.ProgressPercent != nil {
				reply += fmt.Sprintf(" dari target %d menit (%s%%)", *summary.TargetMinutes, formatMetric(*summary.ProgressPercent))
			}
			details := make([]string, 0, 3)
			if summary.FocusMinutes != nil && *summary.FocusMinutes > 0 {
				details = append(details, fmt.Sprintf("waktu fokus nyata %s menit", formatMetric(*summary.FocusMinutes)))
			}
			if summary.SessionsToday != nil && *summary.SessionsToday > 0 {
				details = append(details, fmt.Sprintf("%d sesi", *summary.SessionsToday))
			}
			if summary.TabSwitchCount != nil {
				details = append(details, fmt.Sprintf("%d kali pindah tab", *summary.TabSwitchCount))
			}
			if len(details) > 0 {
				reply += ", dengan " + strings.Join(details, ", ")
			}
			reply += "."
			if summary.LongestFocusMinutes != nil && *summary.LongestFocusMinutes > 0 {
				reply += fmt.Sprintf(" Rekor sesi fokus tanpa pindah tab: %s menit.", formatMetric(*summary.LongestFocusMinutes))
			}
			return reply, []string{
				"Pertahankan satu tab utama saat mengerjakan tugas yang butuh konsentrasi.",
				"Ambil jeda peregangan singkat setiap menyelesaikan satu blok fokus.",
			}, true
		}
	}

	// 4. Pertanyaan prakiraan risiko burnout 7 hari.
	if ticket.wantsDomain(coachDomainForecast) && summary.ForecastRisk != nil {
		pct := roundTo(*summary.ForecastRisk*100, 1)
		reply := fmt.Sprintf("Prakiraan risiko burnout terdekatmu berada di %s%%", formatMetric(pct))
		if summary.ForecastRiskLevel != "" {
			reply += fmt.Sprintf(" (level %s", summary.ForecastRiskLevel)
			if summary.ForecastDirection != "" {
				reply += ", tren " + summary.ForecastDirection
			}
			reply += ")"
		}
		if summary.ForecastPeakRisk != nil {
			peakPct := roundTo(*summary.ForecastPeakRisk*100, 1)
			reply += fmt.Sprintf(", dengan puncak 7 hari di %s%%", formatMetric(peakPct))
			if summary.ForecastPeakDay != "" {
				reply += " pada " + summary.ForecastPeakDay
			}
		}
		reply += "."
		return reply, []string{
			"Jaga jam tidur tetap konsisten untuk menahan kenaikan risiko kelelahan.",
			"Sisihkan jeda pemulihan singkat di sela jadwal padat minggu ini.",
		}, true
	}

	// 5. Pertanyaan quest hari ini.
	if ticket.wantsDomain(coachDomainQuest) && summary.QuestsTotal != nil && *summary.QuestsTotal > 0 {
		done := 0
		if summary.QuestsDone != nil {
			done = *summary.QuestsDone
		}
		reply := fmt.Sprintf("Hari ini kamu punya %d quest (%d selesai)", *summary.QuestsTotal, done)
		if len(summary.QuestsToday) > 0 {
			reply += ": " + strings.Join(summary.QuestsToday, ", ")
		}
		reply += "."
		return reply, []string{
			"Pilih satu quest paling ringan dulu untuk mulai mengisi ulang energimu.",
			"Kamu bebas melewati quest yang belum cocok hari ini tanpa penalti.",
		}, true
	}

	// 6. Pertanyaan check-in (tidur / mood) spesifik.
	if ticket.wantsDomain(coachDomainCheckin) && !ticket.wantsDomain(coachDomainFocus) &&
		(summary.SleepHours != nil || summary.MoodAvg != nil) {
		parts := make([]string, 0, 2)
		if summary.SleepHours != nil {
			parts = append(parts, fmt.Sprintf("durasi tidur %s jam", formatMetric(*summary.SleepHours)))
		}
		if summary.MoodAvg != nil {
			parts = append(parts, fmt.Sprintf("skor mood %s/5", formatMetric(*summary.MoodAvg)))
		}
		reply := "Dari check-in harianmu hari ini, tercatat " + strings.Join(parts, " dan ") + "."
		return reply, []string{
			"Pertahankan jam tidur dan bangun yang konsisten agar energimu stabil.",
			"Lanjutkan check-in singkat setiap hari agar tren mingguanmu makin akurat.",
		}, true
	}

	// 7. Status baseline (pertanyaan konsultan data).
	if containsAnyCoachPhrase(normalized, []string{"baseline", "anomali", "sigma"}) &&
		containsAnyCoachPhrase(normalized, []string{"sudah siap", "belum siap", "berapa hari", "berapa lama lagi", "kapan siap", "status baseline", "sudah kebentuk", "kebentuk belum", "kenapa belum", "masih belajar"}) {
		if summary.BaselineReady {
			reply := fmt.Sprintf("Baseline pribadimu sudah siap (%d hari data). Aku sudah bisa membandingkan pola hari ini dengan kebiasaanmu.", summary.DataDays)
			if summary.Deviation != "" {
				reply += " Status deviasi hari ini: " + summary.Deviation + "."
			}
			return reply, []string{
				"Tanyakan 'Ringkasan dataku hari ini bagaimana?' untuk lihat detail angkanya.",
				"Pertahankan check-in dan Focus Room rutin agar baseline makin akurat.",
			}, true
		}
		remaining := 7 - summary.DataDays
		if remaining < 1 {
			remaining = 1
		}
		reply := fmt.Sprintf("Baseline pribadimu belum siap: baru %d dari 7 hari data (kurang sekitar %d hari). Tapi data yang sudah ada tetap bisa aku bacakan sekarang.", summary.DataDays, remaining)
		return reply, []string{
			"Tanyakan 'Berapa waktu aktifku sekarang?' atau 'Ringkasan dataku hari ini'.",
			"Isi check-in dan jalankan Focus Room tiap hari agar baseline cepat terbentuk.",
		}, true
	}

	// 7b. Pertanyaan "kenapa skor/fokus/stres begini?" (konsultan data, aman/associative).
	if containsAnyCoachPhrase(normalized, []string{"kenapa", "mengapa", "kok", "penyebab", "karena apa"}) &&
		(summary.StressScore != nil || summary.FocusScore != nil || len(summary.TopFactors) > 0 || summary.Deviation != "") {
		parts := make([]string, 0, 4)
		if summary.StressScore != nil {
			item := fmt.Sprintf("skor stres %s/100", formatMetric(*summary.StressScore))
			if summary.BaselineReady && summary.Deviation != "" {
				item += " (" + summary.Deviation + " dari baseline pribadimu)"
			}
			parts = append(parts, item)
		}
		if summary.FocusScore != nil {
			parts = append(parts, fmt.Sprintf("skor fokus %s/100", formatMetric(*summary.FocusScore)))
		}
		if summary.SleepHours != nil {
			parts = append(parts, fmt.Sprintf("tidur %s jam", formatMetric(*summary.SleepHours)))
		}
		if summary.ActiveMinutes != nil && *summary.ActiveMinutes > 0 {
			parts = append(parts, fmt.Sprintf("waktu aktif %s menit", formatMetric(*summary.ActiveMinutes)))
		}
		reply := "Aku tidak bisa memastikan sebab pastinya, tapi dari data yang ada hari ini "
		if len(parts) > 0 {
			reply += "terlihat " + strings.Join(parts, ", ") + "."
		} else {
			reply += "aku belum melihat pola yang cukup lengkap."
		}
		if len(summary.TopFactors) > 0 {
			reply += " Faktor yang paling terlihat bersamaan: " + strings.Join(summary.TopFactors, ", ") + "."
		}
		if !summary.BaselineReady {
			reply += fmt.Sprintf(" Baseline masih dipelajari (%d/7 hari), jadi ini belum perbandingan anomali penuh.", summary.DataDays)
		}
		return reply, []string{
			"Coba cek kebiasaan yang berubah hari ini (tidur, jeda, distraksi) lalu bandingkan besok.",
			"Isi check-in dan jalankan Focus Room rutin agar pola penyebabnya makin jelas.",
		}, true
	}

	// 7c. Minta saran/rekomendasi berdasarkan data yang ada.
	if (containsAnyCoachPhrase(normalized, coachRecommendationTerms) || containsAnyCoachPhrase(normalized, []string{"apa yang harus aku lakukan", "apa yang harus saya lakukan", "gimana kondisi saya", "bagaimana kondisi saya", "kondisiku gimana", "harus gimana hari ini"})) &&
		(summary.StressScore != nil || summary.FocusScore != nil || summary.SleepHours != nil || (summary.ActiveMinutes != nil && *summary.ActiveMinutes > 0) || summary.MoodAvg != nil || len(summary.Conditions) > 0) {
		reply, saran := buildCoachDataDrivenAdvice(summary)
		return reply, saran, true
	}

	// 8. Ringkasan umum / skor stres & fokus hari ini (konsultan data).
	parts := make([]string, 0, 6)
	if summary.ActiveMinutes != nil && *summary.ActiveMinutes > 0 {
		item := fmt.Sprintf("waktu aktif %s menit", formatMetric(*summary.ActiveMinutes))
		if summary.TargetMinutes != nil && *summary.TargetMinutes > 0 {
			item += fmt.Sprintf(" (target %d menit)", *summary.TargetMinutes)
		}
		parts = append(parts, item)
	}
	if summary.FocusScore != nil {
		parts = append(parts, fmt.Sprintf("skor fokus %s/100", formatMetric(*summary.FocusScore)))
	}
	if summary.StressScore != nil {
		item := fmt.Sprintf("skor stres %s/100", formatMetric(*summary.StressScore))
		if summary.BaselineReady && summary.Deviation != "" {
			item += " (" + summary.Deviation + " dari baseline)"
		}
		parts = append(parts, item)
	}
	if summary.SleepHours != nil {
		parts = append(parts, fmt.Sprintf("tidur %s jam", formatMetric(*summary.SleepHours)))
	}
	if summary.MoodAvg != nil {
		parts = append(parts, fmt.Sprintf("mood %s/5", formatMetric(*summary.MoodAvg)))
	}
	if summary.QuestsTotal != nil && *summary.QuestsTotal > 0 {
		done := 0
		if summary.QuestsDone != nil {
			done = *summary.QuestsDone
		}
		parts = append(parts, fmt.Sprintf("quest %d/%d selesai", done, *summary.QuestsTotal))
	}
	if len(parts) > 0 {
		reply := "Ringkasan datamu hari ini (" + summary.Date + "): " + strings.Join(parts, ", ") + "."
		if !summary.BaselineReady {
			reply += fmt.Sprintf(" Baseline pribadimu masih dipelajari (%d dari 7 hari data), jadi perbandingan anomali belum dipakai.", summary.DataDays)
		}
		return reply, coachFallbackSuggestions(summary, summary.BaselineReady)[:2], true
	}

	// Ada data aktivitas tapi nil/0 menit (tercatat tapi belum ada durasi) atau tidak ada data sama sekali.
	if summary.ActiveMinutes != nil || (summary.SessionsToday != nil && *summary.SessionsToday > 0) {
		activeMinutes := 0.0
		if summary.ActiveMinutes != nil {
			activeMinutes = *summary.ActiveMinutes
		}
		reply := fmt.Sprintf("Hari ini waktu aktifmu tercatat %s menit.", formatMetric(activeMinutes))
		if summary.SessionsToday != nil && *summary.SessionsToday > 0 {
			reply += fmt.Sprintf(" Ada %d sesi aktivitas.", *summary.SessionsToday)
		}
		if !summary.BaselineReady {
			reply += fmt.Sprintf(" Baseline masih dipelajari (%d/7 hari data).", summary.DataDays)
		}
		return reply, coachFallbackSuggestions(summary, summary.BaselineReady)[:2], true
	}

	return "", nil, false
}

func isCoachHistoryQuestion(normalized string) bool {
	return containsAnyCoachPhrase(normalized, []string{
		"data tertinggi", "data tertinggiku", "data terendah", "data terbaik", "data terberat", "data kemarin",
		"hari apa", "di hari apa", "pada hari apa", "hari terbaik", "hari terberat", "kemarin",
		"fokus tertinggi", "fokus terendah", "paling fokus", "stres tertinggi", "stres terendah", "paling stres",
		"aktif tertinggi", "aktif terlama", "tidur terlama", "rata rata", "laporan mingguan",
		"paling tinggi", "paling rendah", "paling bagus", "paling lama",
	})
}

func buildCoachHistoryAnswer(normalized string, summary CoachInputSummary) (string, []string, bool) {
	if strings.Contains(normalized, "kemarin") {
		parts := make([]string, 0, 4)
		if summary.YesterdayFocusScore != nil {
			parts = append(parts, fmt.Sprintf("fokus %s/100", formatMetric(*summary.YesterdayFocusScore)))
		}
		if summary.YesterdayStressScore != nil {
			parts = append(parts, fmt.Sprintf("stres %s/100", formatMetric(*summary.YesterdayStressScore)))
		}
		if summary.YesterdaySleepHours != nil {
			parts = append(parts, fmt.Sprintf("tidur %s jam", formatMetric(*summary.YesterdaySleepHours)))
		}
		if summary.YesterdayMoodAvg != nil {
			parts = append(parts, fmt.Sprintf("mood %s/5", formatMetric(*summary.YesterdayMoodAvg)))
		}
		if len(parts) > 0 {
			return fmt.Sprintf("Ringkasan datamu kemarin (%s): %s.", summary.YesterdayDay, strings.Join(parts, ", ")),
				[]string{
					"Bandingkan dengan ringkasan hari ini untuk melihat perubahan ritmemu.",
					"Tanyakan 'Data tertinggiku di hari apa?' untuk melihat rekor harianmu.",
				}, true
		}
		return "Belum ada ringkasan fokus, stres, atau check-in yang tercatat untuk hari kemarin, jadi aku tidak akan mengarang angkanya.",
			[]string{
				"Tanyakan ringkasan datamu hari ini atau rata-rata 7 hari terakhir.",
				"Isi check-in rutin setiap hari agar perbandingan kemarin dan hari ini terisi.",
			}, true
	}

	wantsLowest := containsAnyCoachPhrase(normalized, []string{
		"terendah", "terendahku", "paling rendah", "terburuk", "paling sedikit", "paling kurang", "tersingkat",
	})
	wantsHardest := containsAnyCoachPhrase(normalized, []string{
		"terberat", "terberatku", "paling berat", "stres tertinggi", "stres tertinggiku", "stres paling tinggi",
	})
	wantsWeekly := containsAnyCoachPhrase(normalized, []string{
		"rata rata", "laporan mingguan", "ringkasan mingguan", "tren mingguan", "minggu lalu", "dibanding minggu",
	})
	mentionsFocus := strings.Contains(normalized, "fokus")
	mentionsStress := strings.Contains(normalized, "stres")
	mentionsActive := containsAnyCoachPhrase(normalized, []string{"waktu aktif", "aktif"})
	mentionsSleep := strings.Contains(normalized, "tidur")

	// Rata-rata / laporan mingguan
	if wantsWeekly && (summary.WeeklyFocusAvg != nil || summary.WeeklyStressAvg != nil || summary.WeeklySleepAvg != nil) {
		parts := make([]string, 0, 4)
		if summary.WeeklyFocusAvg != nil {
			item := fmt.Sprintf("rata-rata fokus %s/100", formatMetric(*summary.WeeklyFocusAvg))
			if summary.FocusTrendDelta != nil && math.Abs(*summary.FocusTrendDelta) >= 0.5 {
				item += " (" + deltaPhrase(*summary.FocusTrendDelta) + " dari minggu lalu)"
			}
			parts = append(parts, item)
		}
		if summary.WeeklyStressAvg != nil {
			item := fmt.Sprintf("rata-rata stres %s/100", formatMetric(*summary.WeeklyStressAvg))
			if summary.StressTrendDelta != nil && math.Abs(*summary.StressTrendDelta) >= 0.5 {
				item += " (" + deltaPhrase(*summary.StressTrendDelta) + " dari minggu lalu)"
			}
			parts = append(parts, item)
		}
		if summary.WeeklySleepAvg != nil {
			parts = append(parts, fmt.Sprintf("rata-rata tidur %s jam", formatMetric(*summary.WeeklySleepAvg)))
		}
		if summary.WeeklyMoodAvg != nil {
			parts = append(parts, fmt.Sprintf("rata-rata mood %s/5", formatMetric(*summary.WeeklyMoodAvg)))
		}
		reply := "Dalam 7 hari terakhir: " + strings.Join(parts, ", ") + "."
		return reply, []string{
			"Pertahankan kebiasaan dari hari dengan skor fokus terbaikmu minggu ini.",
			"Tanyakan 'Data tertinggiku di hari apa?' untuk melihat rekor harianmu.",
		}, true
	}

	// Spesifik metrik tertentu
	if mentionsActive && !wantsLowest && summary.BestActiveDay != "" && summary.BestActiveMinutes != nil {
		return fmt.Sprintf("Waktu aktif tertinggimu tercatat pada %s selama %s menit.",
				summary.BestActiveDay, formatMetric(*summary.BestActiveMinutes)),
			[]string{
				"Amati jam belajar/kerja di hari itu untuk ditiru dalam blok fokus singkat.",
				"Jangan lupa selingi waktu aktif panjang dengan jeda peregangan 3–5 menit.",
			}, true
	}
	if mentionsSleep {
		if wantsLowest && summary.LowestSleepDay != "" && summary.LowestSleepHours != nil {
			return fmt.Sprintf("Durasi tidur paling singkatmu tercatat pada %s (%s jam).",
					summary.LowestSleepDay, formatMetric(*summary.LowestSleepHours)),
				[]string{
					"Usahakan tidur 20–30 menit lebih awal malam ini untuk memulihkan fokus.",
					"Kurangi paparan layar terang 30 menit sebelum jam tidur.",
				}, true
		}
		if summary.BestSleepDay != "" && summary.BestSleepHours != nil {
			return fmt.Sprintf("Durasi tidur terlamamu tercatat pada %s (%s jam).",
					summary.BestSleepDay, formatMetric(*summary.BestSleepHours)),
				[]string{
					"Jaga jam tidur yang konsisten agar pemulihan energi tetap stabil.",
					"Bandingkan skor fokusmu setelah malam dengan tidur yang cukup.",
				}, true
		}
	}
	if mentionsStress || wantsHardest {
		if wantsLowest && !wantsHardest && summary.LowestStressDay != "" && summary.LowestStressScore != nil {
			return fmt.Sprintf("Skor stres paling rendahmu (hari paling tenang) tercatat pada %s sebesar %s/100.",
					summary.LowestStressDay, formatMetric(*summary.LowestStressScore)),
				[]string{
					"Ingat ritme kerja dan istirahat di hari tersebut sebagai patokan pemulihan.",
					"Pertahankan jeda singkat di antara tugas padat.",
				}, true
		}
		if summary.HighestStressDay != "" && summary.HighestStressScore != nil {
			return fmt.Sprintf("Skor stres tertinggimu tercatat pada %s sebesar %s/100.",
					summary.HighestStressDay, formatMetric(*summary.HighestStressScore)),
				[]string{
					"Gunakan jadwal lebih longgar bila pola beban serupa mulai berulang.",
					"Ambil jeda napas lambat atau Recharge Quest singkat saat beban meningkat.",
				}, true
		}
	}
	if mentionsFocus {
		if wantsLowest && summary.LowestFocusDay != "" && summary.LowestFocusScore != nil {
			return fmt.Sprintf("Skor fokus terendahmu tercatat pada %s sebesar %s/100.",
					summary.LowestFocusDay, formatMetric(*summary.LowestFocusScore)),
				[]string{
					"Fokus yang turun wajar terjadi; cek apakah berbarengan dengan kurang tidur.",
					"Mulai kembali dengan satu blok fokus ringan 15–20 menit.",
				}, true
		}
		if summary.BestFocusDay != "" && summary.BestFocusScore != nil {
			return fmt.Sprintf("Skor fokus tertinggimu tercatat pada %s sebesar %s/100.",
					summary.BestFocusDay, formatMetric(*summary.BestFocusScore)),
				[]string{
					"Ulangi jam mulai dan pola minim distraksi yang kamu pakai di hari tersebut.",
					"Tanyakan 'Bagaimana jam emas saya?' untuk melihat jam fokus terbaikmu.",
				}, true
		}
	}

	// Pertanyaan umum seperti "data tertinggiku di hari apa?" atau "data terendahku di hari apa?"
	if wantsLowest {
		parts := make([]string, 0, 3)
		if summary.LowestFocusDay != "" && summary.LowestFocusScore != nil {
			parts = append(parts, fmt.Sprintf("fokus terendah pada %s (%s/100)", summary.LowestFocusDay, formatMetric(*summary.LowestFocusScore)))
		}
		if summary.LowestStressDay != "" && summary.LowestStressScore != nil {
			parts = append(parts, fmt.Sprintf("stres terendah pada %s (%s/100)", summary.LowestStressDay, formatMetric(*summary.LowestStressScore)))
		}
		if summary.LowestSleepDay != "" && summary.LowestSleepHours != nil {
			parts = append(parts, fmt.Sprintf("tidur tersingkat pada %s (%s jam)", summary.LowestSleepDay, formatMetric(*summary.LowestSleepHours)))
		}
		if len(parts) > 0 {
			return "Dari riwayat datamu: " + strings.Join(parts, ", ") + ".",
				[]string{
					"Gunakan hari berfokus rendah sebagai sinyal untuk mengecek jam tidur & jeda.",
					"Tanyakan metrik spesifik bila ingin melihat rincian hari ini.",
				}, true
		}
	}

	parts := make([]string, 0, 4)
	if summary.BestFocusDay != "" && summary.BestFocusScore != nil {
		parts = append(parts, fmt.Sprintf("fokus tertinggi pada %s (%s/100)", summary.BestFocusDay, formatMetric(*summary.BestFocusScore)))
	}
	if summary.BestActiveDay != "" && summary.BestActiveMinutes != nil {
		parts = append(parts, fmt.Sprintf("waktu aktif tertinggi pada %s (%s menit)", summary.BestActiveDay, formatMetric(*summary.BestActiveMinutes)))
	}
	if summary.BestSleepDay != "" && summary.BestSleepHours != nil {
		parts = append(parts, fmt.Sprintf("tidur terlama pada %s (%s jam)", summary.BestSleepDay, formatMetric(*summary.BestSleepHours)))
	}
	if summary.HighestStressDay != "" && summary.HighestStressScore != nil {
		parts = append(parts, fmt.Sprintf("stres tertinggi pada %s (%s/100)", summary.HighestStressDay, formatMetric(*summary.HighestStressScore)))
	}
	if len(parts) > 0 {
		prefix := "Berdasarkan riwayat datamu"
		if summary.HistoryDays == 1 {
			prefix = "Dari 1 hari data yang tercatat sejauh ini"
		}
		return prefix + ": " + strings.Join(parts, ", ") + ".",
			[]string{
				"Perhatikan pola jam kerja dan waktu tidur di hari fokus tertinggimu untuk diulang.",
				"Tanyakan 'Rata-rata fokus dan stres minggu ini' untuk melihat tren mingguanmu.",
			}, true
	}

	return "", nil, false
}

func buildCoachDataDrivenAdvice(summary CoachInputSummary) (string, []string) {
	parts := make([]string, 0, 4)
	if summary.StressScore != nil {
		parts = append(parts, fmt.Sprintf("stres %s/100", formatMetric(*summary.StressScore)))
	}
	if summary.FocusScore != nil {
		parts = append(parts, fmt.Sprintf("fokus %s/100", formatMetric(*summary.FocusScore)))
	}
	if summary.SleepHours != nil {
		parts = append(parts, fmt.Sprintf("tidur %s jam", formatMetric(*summary.SleepHours)))
	}
	if summary.ActiveMinutes != nil && *summary.ActiveMinutes > 0 {
		parts = append(parts, fmt.Sprintf("waktu aktif %s menit", formatMetric(*summary.ActiveMinutes)))
	}
	if summary.MoodAvg != nil {
		parts = append(parts, fmt.Sprintf("mood %s/5", formatMetric(*summary.MoodAvg)))
	}

	advice := make([]string, 0, 3)
	switch {
	case summary.SleepHours != nil && *summary.SleepHours < 6:
		advice = append(advice, "Prioritaskan tidur 30-60 menit lebih awal malam ini karena tidurmu masih kurang.")
	case summary.StressScore != nil && *summary.StressScore >= 70:
		advice = append(advice, "Ambil jeda napas lambat 2-5 menit dan kecilkan beban jadi 1 tugas paling penting dulu.")
	case summary.FocusScore != nil && *summary.FocusScore > 0 && *summary.FocusScore < 50:
		advice = append(advice, "Mulai blok fokus 15-20 menit tanpa distraksi untuk membangun momentum.")
	case summary.ActiveMinutes != nil && *summary.ActiveMinutes >= 180:
		advice = append(advice, "Kamu sudah aktif cukup lama; ambil jeda peregangan/air putih sebelum lanjut.")
	default:
		advice = append(advice, "Pertahankan ritme yang sudah jalan dan pilih 1 prioritas kecil berikutnya.")
	}
	if summary.TabSwitchCount != nil && *summary.TabSwitchCount >= 20 && len(advice) < 3 {
		advice = append(advice, "Kurangi pindah tab/notifikasi selama satu blok kerja agar fokus lebih stabil.")
	}
	if len(advice) < 3 {
		advice = append(advice, "Lanjutkan check-in/fokus harian agar rekomendasinya makin personal.")
	}

	reply := "Berdasarkan data yang ada hari ini"
	if len(parts) > 0 {
		reply += " (" + strings.Join(parts, ", ") + ")"
	}
	reply += ", saran paling realistis: " + advice[0]
	if len(advice) > 1 {
		reply += " " + advice[1]
	}
	if !summary.BaselineReady {
		reply += fmt.Sprintf(" (Baseline masih dipelajari %d/7 hari, jadi ini dari data yang tersedia.)", summary.DataDays)
	}
	if len(advice) > 3 {
		advice = advice[:3]
	}
	return reply, advice
}

func coachPersonalDataNoteFor(summary CoachInputSummary, context string) string {
	switch context {
	case "tired", "sleep", "wake":
		if summary.SleepHours != nil && *summary.SleepHours < 6 {
			return fmt.Sprintf(" Dari data terakhirmu, tidurmu sekitar %s jam, jadi pemulihan perlu diprioritaskan.", formatMetric(*summary.SleepHours))
		}
		if summary.ActiveMinutes != nil && *summary.ActiveMinutes >= 180 {
			return fmt.Sprintf(" Waktu aktifmu sudah %s menit hari ini, jadi tubuhmu pantas dapat jeda.", formatMetric(*summary.ActiveMinutes))
		}
	case "stress":
		if summary.StressScore != nil && *summary.StressScore >= 70 {
			return fmt.Sprintf(" Skor stresmu hari ini %s/100, jadi langkah kecil yang menenangkan akan membantu.", formatMetric(*summary.StressScore))
		}
		if summary.SleepHours != nil && *summary.SleepHours < 6 {
			return fmt.Sprintf(" Tidurmu tercatat %s jam, dan itu bisa ikut bikin tubuh/emosi lebih sensitif.", formatMetric(*summary.SleepHours))
		}
	case "focus":
		if summary.FocusScore != nil && *summary.FocusScore > 0 && *summary.FocusScore < 50 {
			return fmt.Sprintf(" Skor fokusmu hari ini %s/100, jadi mulai dari target kecil akan lebih realistis.", formatMetric(*summary.FocusScore))
		}
		if summary.TabSwitchCount != nil && *summary.TabSwitchCount >= 20 {
			return fmt.Sprintf(" Tercatat %d pindah tab hari ini, jadi mengurangi distraksi bisa bantu banget.", *summary.TabSwitchCount)
		}
	}
	return ""
}

// buildCoachSmartChatFallback memberikan balasan deterministik yang spesifik
// sesuai topik pesan user (olahraga ringan saat lelah, peregangan, tidur,
// mata lelah, cemas, fokus, maupun pertanyaan data) bila LLM sedang tidak
// dikonfigurasi, habis kuota, atau gagal validasi—sehingga jawaban tidak
// pernah melenceng ("ngawur") ke topik lain.
func buildCoachSmartChatFallback(message string, ticket coachTicket, result *TodayResult, summary CoachInputSummary) (string, []string) {
	if ticket.NeedsData {
		if reply, saran, ok := buildCoachDirectDataAnswer(message, ticket, summary); ok {
			return reply, saran
		}
	}

	normalized := normalizeCrisisText(message)
	isTired := containsAnyCoachPhrase(normalized, []string{
		"cape", "capek", "lelah", "letih", "lemas", "lemes", "remuk", "habis energi", "kurang energi",
	})
	wantsExercise := containsAnyCoachPhrase(normalized, []string{
		"olahraga", "olah raga", "gerak", "jalan kaki", "jogging", "lari", "senam", "yoga",
		"workout", "gym", "fitness", "kardio", "sepeda", "renang", "berenang", "kebugaran",
	})
	wantsStretchOrPosture := containsAnyCoachPhrase(normalized, []string{
		"pegal", "pegel", "kaku", "encok", "peregangan", "stretching", "postur", "duduk", "punggung", "leher", "bahu", "pinggang", "kram",
	})
	wantsEyeOrHeadOrWater := containsAnyCoachPhrase(normalized, []string{
		"mata", "layar", "pusing", "puyeng", "pening", "sakit kepala", "minum", "air putih", "hidrasi", "dehidrasi",
	})
	wantsSleep := containsAnyCoachPhrase(normalized, []string{
		"tidur", "tidurku", "ngantuk", "mengantuk", "begadang", "insomnia", "susah tidur", "sulit tidur",
	})
	wantsWakeUp := containsAnyCoachPhrase(normalized, []string{
		"susah bangun", "sulit bangun", "bangun pagi", "bangun siang", "kebangun", "telat bangun", "malas bangun",
	})
	wantsCalmOrAnxiety := containsAnyCoachPhrase(normalized, []string{
		"cemas", "panik", "gelisah", "khawatir", "overthinking", "kepikiran", "kewalahan",
		"overwhelmed", "burnout", "sedih", "galau", "down", "tertekan", "sesak",
	})
	wantsFocusHelp := containsAnyCoachPhrase(normalized, []string{
		"prokrastinasi", "menunda", "nunda", "malas", "mager", "terdistraksi", "distraksi",
		"sulit fokus", "susah fokus", "konsentrasi", "skripsi", "deadline", "ujian",
	})
	wantsSickMild := containsAnyCoachPhrase(normalized, []string{
		"pilek", "flu", "demam", "batuk", "meriang", "sakit", "ga enak badan", "gak enak badan", "kurang fit", "mual",
	})

	switch {
	case wantsSickMild:
		return "Kalau badan lagi kurang fit (mis. pilek/demam ringan/meriang), prioritaskan pemulihan: istirahat cukup, minum air hangat, makan bergizi yang mudah dicerna, dan hindari olahraga berat dulu. Aktivitas ringan seperti peregangan pelan boleh jika badan terasa sanggup.",
			[]string{
				"Istirahat, perbanyak minum air, dan pantau suhu/keluhan selama 24–48 jam.",
				"Kalau demam tinggi, sesak, nyeri berat, atau keluhan memburuk/lebih dari 3 hari, periksakan ke tenaga kesehatan.",
				"Tunda olahraga intens; pilih gerak ringan hanya bila tubuh sudah lebih enak.",
			}
	case wantsWakeUp:
		return "Susah bangun pagi biasanya terkait ritme tidur. Coba kunci jam tidur dan bangun yang sama tiap hari, pasang alarm jauh dari tempat tidur, lalu kena paparan cahaya/gerak ringan segera setelah bangun agar tubuh lebih 'nyala'." + coachPersonalDataNoteFor(summary, "wake"),
			[]string{
				"Tentukan jam tidur tetap malam ini dan hindari layar 30 menit sebelum tidur.",
				"Taruh alarm jauh dari kasur dan lakukan peregangan 2 menit setelah bangun.",
				"Paparkan diri ke cahaya pagi dan minum air putih untuk memicu energi.",
			}
	case wantsExercise && isTired:
		return "Saat badan sedang capek, jangan paksakan kardio berat. Pilih olahraga pemulihan intensitas ringan 5–10 menit: jalan kaki santai, putar bahu dan leher perlahan, serta peregangan punggung sambil napas panjang agar peredaran darah lancar tanpa menguras sisa energimu.",
			[]string{
				"Mulai dengan peregangan leher, bahu, dan punggung 3–5 menit dengan gerakan pelan.",
				"Jalan santai 5–10 menit lalu minum air putih; istirahat penuh bila mulai pusing.",
			}
	case wantsExercise:
		return "Untuk olahraga ringan yang menyegarkan tubuh dan pikiran, coba jalan cepat atau santai 10–15 menit, dilanjut mobilitas sendi (putar bahu, buka dada, regangkan pinggul) selama 5 menit. Intensitas ringan-sedang sudah cukup membantu fokus dan suasana hati.",
			[]string{
				"Coba jalan kaki 10–15 menit di sela jadwal belajar atau kerja.",
				"Tambahkan peregangan dinamis bahu dan punggung 3 menit serta cukupi air putih.",
			}
	case wantsStretchOrPosture:
		return "Untuk meredakan badan pegal atau kaku karena duduk lama, berdiri sejenak lalu lakukan putar bahu ke belakang 10 kali, miringkan leher kanan-kiri perlahan (tahan 10 detik), dan buka dada sambil menarik napas dalam selama 2–3 menit.",
			[]string{
				"Berdiri dan regangkan bahu, leher, serta punggung atas selama 2–3 menit sekarang.",
				"Pastikan layar sejajar mata dan telapak kaki menapak rata saat kembali duduk.",
			}
	case wantsEyeOrHeadOrWater:
		return "Keluhan pusing ringan atau mata lelah sering berkaitan dengan tatapan layar terlalu lama dan kurang cairan. Istirahatkan mata dari layar, minum satu gelas air putih sekarang, dan beri jeda tenang 5 menit di tempat dengan cahaya teduh.",
			[]string{
				"Terapkan aturan 20-20-20: alihkan pandangan ke objek jauh selama 20 detik.",
				"Minum segelas air putih; bila nyeri berat atau berlanjut, periksakan ke tenaga medis.",
			}
	case wantsSleep:
		return "Agar tidur lebih nyenyak dan badan pulih, redupkan lampu serta layar HP 30 menit sebelum tidur, hindari kafein sejak sore, dan lakukan napas lambat (tarik 4 detik, hembuskan 6 detik) di tempat tidur untuk menurunkan ketegangan tubuh.",
			[]string{
				"Jauhkan layar dan notifikasi 30 menit sebelum target jam tidurmu malam ini.",
				"Pertahankan jam bangun yang sama besok pagi agar ritme tubuhmu stabil.",
			}
	case wantsCalmOrAnxiety:
		return "Wajar merasa kewalahan saat beban menumpuk. Coba perlambat ritme sejenak: tarik napas lewat hidung 4 detik dan hembuskan pelan 6 detik selama 1–2 menit, lalu tulis satu hal paling kecil saja yang perlu kamu selesaikan berikutnya.",
			[]string{
				"Lakukan 5 siklus napas lambat (tarik 4 detik, buang 6 detik) sambil rilekskan bahu.",
				"Pecah bebanmu jadi satu tugas kecil 10 menit dan tunda sisanya dulu.",
			}
	case isTired && !wantsFocusHelp:
		return "Tubuh yang capek adalah sinyal wajar untuk menurunkan tempo, bukan dipaksa ngebut. Ambil jeda 10–15 menit tanpa layar, minum air putih, dan lakukan peregangan ringan pada bahu serta punggung sebelum memutuskan lanjut atau istirahat." + coachPersonalDataNoteFor(summary, "tired"),
			[]string{
				"Istirahat tanpa layar 10 menit sambil minum air putih dan meluruskan punggung.",
				"Pilih hanya satu tugas terpenting hari ini dan geser tugas non-mendesak.",
			}
	case wantsFocusHelp:
		return "Saat sulit fokus atau terasa berat memulai, jangan menargetkan selesai semuanya sekaligus. Tutup tab yang tidak dipakai, jauhkan HP sejenak, lalu mulai dengan komitmen 10–15 menit pada satu sub-tugas paling mudah.",
			[]string{
				"Mulai dari langkah 2 menit paling kecil hanya dengan satu tab kerja terbuka.",
				"Pasang blok fokus singkat 15–20 menit lalu beri jeda napas 3 menit.",
			}
	default:
		return buildCoachChatFallback(result, summary)
	}
}
