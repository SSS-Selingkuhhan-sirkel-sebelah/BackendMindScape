package services

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ehanz12/BackendMindScape/models/ml"
)

func TestComputeForecastLinearShortSeries(t *testing.T) {
	samples := make([]forecastSample, 0, 10)
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 10; i++ {
		samples = append(samples, forecastSample{
			Date:  base.AddDate(0, 0, i),
			Value: 0.20 + 0.02*float64(i),
		})
	}

	result, ok := computeForecastSeries(samples, forecastHorizon)
	if !ok {
		t.Fatal("forecast tidak terbentuk")
	}
	if result.Method != ml.ForecastMethodLinear {
		t.Fatalf("method = %s, want linear", result.Method)
	}
	if len(result.Points) != forecastHorizon {
		t.Fatalf("points = %d, want %d", len(result.Points), forecastHorizon)
	}
	for i, point := range result.Points {
		if point.Lower > point.Value || point.Value > point.Upper {
			t.Fatalf("rentang tidak valid pada titik %d: %+v", i, point)
		}
		if point.Value < 0 || point.Value > 1 {
			t.Fatalf("risiko di luar 0–1: %+v", point)
		}
		if i > 0 && point.Value <= result.Points[i-1].Value {
			t.Fatalf("tren naik tidak tercermin: %+v", result.Points)
		}
	}
}

func TestComputeForecastHoltWintersSeasonal(t *testing.T) {
	samples := make([]forecastSample, 0, 21)
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	seasonal := []float64{0.10, 0.05, 0.0, -0.05, -0.02, 0.03, 0.08}
	for i := 0; i < 21; i++ {
		samples = append(samples, forecastSample{
			Date:  base.AddDate(0, 0, i),
			Value: 0.45 + 0.01*float64(i) + seasonal[i%7],
		})
	}

	result, ok := computeForecastSeries(samples, forecastHorizon)
	if !ok {
		t.Fatal("forecast tidak terbentuk")
	}
	if result.Method != ml.ForecastMethodHoltWinters {
		t.Fatalf("method = %s, want holt_winters", result.Method)
	}
	if len(result.Points) != forecastHorizon {
		t.Fatalf("points = %d, want %d", len(result.Points), forecastHorizon)
	}
	for _, point := range result.Points {
		if math.IsNaN(point.Value) || math.IsInf(point.Value, 0) {
			t.Fatalf("nilai forecast tidak terbatas: %+v", point)
		}
		if point.Lower > point.Value || point.Value > point.Upper {
			t.Fatalf("rentang tidak valid: %+v", point)
		}
	}
	if result.BacktestMAE == nil || *result.BacktestMAE < 0 {
		t.Fatal("backtest MAE tidak dihitung")
	}
	if result.BacktestDays != forecastHorizon {
		t.Fatalf("backtest days = %d, want %d", result.BacktestDays, forecastHorizon)
	}
}

func TestComputeForecastInsufficientData(t *testing.T) {
	samples := []forecastSample{
		{Date: time.Now(), Value: 0.3},
		{Date: time.Now().AddDate(0, 0, 1), Value: 0.4},
	}
	if _, ok := computeForecastSeries(samples, forecastHorizon); ok {
		t.Fatal("forecast seharusnya gagal dengan data < 7 hari")
	}
}

func TestBuildForecastFeedbackNoData(t *testing.T) {
	feedback := buildForecastFeedback(0, 0, nil, true)
	if feedback.Code != ForecastStatusNoData || feedback.AvailableDays != 0 {
		t.Fatalf("feedback tanpa data salah: %+v", feedback)
	}
	if len(feedback.Highlights) != 0 || feedback.Message == "" || feedback.Title == "" {
		t.Fatalf("feedback tanpa data harus punya pesan jelas: %+v", feedback)
	}
}

func TestBuildForecastFeedbackEarlyBaseline(t *testing.T) {
	sleep := 6.4
	mood := 3.5
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var summaries []ml.DailySummary
	for i := 0; i < 3; i++ {
		sleepDay := sleep + float64(i)*0.1
		moodDay := mood + float64(i)*0.1
		summaries = append(summaries, ml.DailySummary{
			SummaryDate:   base.AddDate(0, 0, i),
			SleepHours:    &sleepDay,
			MoodAvg:       &moodDay,
			BaselineReady: false,
			DataDays:      int32(i + 1),
		})
	}

	available := countAvailableSummaryDays(summaries, true)
	if available != 3 {
		t.Fatalf("available days = %d, want 3", available)
	}
	feedback := buildForecastFeedback(available, 0, summaries, true)
	if feedback.Code != "data_terbatas" || feedback.Title != "Baseline masih dipelajari" || feedback.AvailableDays != 3 {
		t.Fatalf("feedback early baseline salah: %+v", feedback)
	}
	joined := strings.Join(feedback.Highlights, "|")
	for _, want := range []string{"3 hari data", "Rata-rata tidur", "Rata-rata mood"} {
		if !strings.Contains(joined, want) {
			t.Errorf("highlight tidak memuat %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "stres") || strings.Contains(joined, "fokus") {
		t.Fatalf("skor yang belum tersedia tidak boleh muncul di highlight: %s", joined)
	}

	drivers := buildForecastDrivers(summaries, true)
	foundSleep, foundMood := false, false
	for _, driver := range drivers {
		if driver.Factor == "sleep_hours" {
			foundSleep = true
		}
		if driver.Factor == "mood_avg" {
			foundMood = true
		}
		if driver.Factor == "stress_score" || driver.Factor == "focus_score" {
			t.Fatalf("driver skor kosong tidak boleh muncul: %+v", driver)
		}
	}
	if !foundSleep || !foundMood {
		t.Fatalf("driver tidur/mood harus tersedia: %+v", drivers)
	}

	// Tanpa consent check-in, metrik check-in tidak boleh muncul di feedback/driver.
	masked := buildForecastFeedback(available, 0, summaries, false)
	maskedJoined := strings.Join(masked.Highlights, "|")
	if strings.Contains(maskedJoined, "tidur") || strings.Contains(maskedJoined, "mood") {
		t.Fatalf("feedback membocorkan data check-in tanpa consent: %s", maskedJoined)
	}
}

func TestDailyBurnoutLoadMasksSleep(t *testing.T) {
	stress := 60.0
	sleep := 4.0
	summary := &ml.DailySummary{StressScore: &stress, SleepHours: &sleep}

	withSleep, ok := dailyBurnoutLoad(summary, true)
	if !ok {
		t.Fatal("load tidak terbentuk")
	}
	withoutSleep, ok := dailyBurnoutLoad(summary, false)
	if !ok {
		t.Fatal("load tanpa tidur tidak terbentuk")
	}
	if withSleep <= withoutSleep {
		t.Fatalf("defisit tidur seharusnya menaikkan beban: with=%v without=%v", withSleep, withoutSleep)
	}
	if withoutSleep != 0.6 {
		t.Fatalf("beban tanpa tidur = %v, want 0.6", withoutSleep)
	}
}
