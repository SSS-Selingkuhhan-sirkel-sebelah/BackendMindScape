package dto

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/services"
	"github.com/google/uuid"
)

func TestInsightRecomputeRequestValidate(t *testing.T) {
	valid := InsightRecomputeRequest{Date: "2026-12-11"}
	valid.Normalize()
	if err := valid.Validate(); err != nil {
		t.Fatalf("tanggal valid ditolak: %v", err)
	}

	empty := InsightRecomputeRequest{}
	empty.Normalize()
	if err := empty.Validate(); err != nil {
		t.Fatalf("tanggal kosong harus boleh: %v", err)
	}

	for _, raw := range []string{"11-12-2026", "2026-12-32", "2026-02-30", "2026-12-11T00:00:00Z"} {
		req := InsightRecomputeRequest{Date: raw}
		req.Normalize()
		if err := req.Validate(); err == nil {
			t.Errorf("format %q seharusnya ditolak", raw)
		}
	}
}

func TestFromRecomputeMapsSummary(t *testing.T) {
	stress := 96.14
	focus := 10.0
	sleep := 6.0
	mood := 3.0
	deviation := 3.19
	confidence := ml.ConfidenceTinggi
	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

	result := &services.RecomputeResult{
		Date:          day,
		DaysProcessed: 30,
		Summary: &ml.DailySummary{
			UserID:         uuid.New(),
			SummaryDate:    day,
			StressScore:    &stress,
			FocusScore:     &focus,
			SleepHours:     &sleep,
			MoodAvg:        &mood,
			DeviationSigma: &deviation,
			TopFactors:     json.RawMessage(`[{"code":"error_rate","label":"Error rate meningkat","value":0.11,"baseline":0.06,"deviation_sigma":4}]`),
			BaselineReady:  true,
			DataDays:       30,
			Confidence:     &confidence,
			ComputedAt:     day,
		},
		Conditions: []ml.DailyCondition{{ConditionCode: "stres_tinggi"}},
		Baselines: []ml.FeatureBaseline{{
			Feature:   ml.BaselineErrorRate,
			EWMAMean:  0.0645,
			EWMAVar:   0.000036,
			NObs:      120,
			NDays:     30,
			UpdatedAt: day,
		}},
	}

	resp := FromRecompute(result)
	if resp.Summary == nil || resp.Date != "2026-12-11" || resp.DaysProcessed != 30 {
		t.Fatalf("hasil mapping tidak sesuai: %+v", resp)
	}
	if resp.Summary.Confidence == nil || *resp.Summary.Confidence != "tinggi" {
		t.Fatalf("confidence salah: %v", resp.Summary.Confidence)
	}
	if len(resp.Summary.TopFactors) != 1 || resp.Summary.TopFactors[0].Code != "error_rate" {
		t.Fatalf("top_factors tidak ter-mapping: %+v", resp.Summary.TopFactors)
	}
	if len(resp.Summary.Conditions) != 1 || resp.Summary.Conditions[0] != "stres_tinggi" {
		t.Fatalf("conditions tidak ter-mapping: %+v", resp.Summary.Conditions)
	}
	if len(resp.Baselines) != 1 || math.Abs(resp.Baselines[0].StdDev-0.006) > 1e-9 {
		t.Fatalf("std_dev turunan salah: %+v", resp.Baselines)
	}
	if resp.Baselines[0].EWMAVar != 0.000036 {
		t.Fatalf("ewma_var tidak boleh dibulatkan sampai 0: %v", resp.Baselines[0].EWMAVar)
	}

	encoded, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if _, leaked := raw["user_id"]; leaked {
		t.Fatal("response tidak boleh memuat user_id")
	}
}

func TestFromRecomputeEmptyUser(t *testing.T) {
	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	resp := FromRecompute(&services.RecomputeResult{Date: day})
	if resp.Summary != nil {
		t.Fatal("summary harus null untuk user tanpa data")
	}
	if resp.Baselines == nil || len(resp.Baselines) != 0 {
		t.Fatalf("baselines harus array kosong, dapat %v", resp.Baselines)
	}
	if resp.DaysProcessed != 0 || resp.Date != "2026-12-11" {
		t.Fatalf("hasil kosong tidak sesuai: %+v", resp)
	}
}

func TestFromTodayMapsDashboard(t *testing.T) {
	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	stress := 96.14
	focus := 10.0
	sigma := 3.19
	confidence := ml.ConfidenceTinggi
	summary := &ml.DailySummary{
		SummaryDate:    day,
		StressScore:    &stress,
		FocusScore:     &focus,
		DeviationSigma: &sigma,
		BaselineReady:  true,
		DataDays:       30,
		Confidence:     &confidence,
		ComputedAt:     day,
		TopFactors:     json.RawMessage(`[{"code":"error_rate","label":"Error rate meningkat","value":0.11,"baseline":0.06,"deviation_sigma":4}]`),
	}
	result := &services.TodayResult{
		Date:       day,
		Summary:    summary,
		Conditions: []ml.DailyCondition{{ConditionCode: "stres_tinggi"}},
		Trend: []services.TrendPoint{{
			Date:        day,
			StressScore: &stress,
			FocusScore:  &focus,
			Conditions:  []string{"stres_tinggi"},
		}},
		Insight: services.MainInsight{
			Code: "stres_tinggi", Title: "Stres hari ini di atas kebiasaanmu",
			Message: "Skor stres 96.1 dari 100.", Tone: "perhatian",
		},
	}

	resp := FromToday(result)
	if resp.Date != "2026-12-11" || resp.TrendDays != 14 {
		t.Fatalf("metadata response salah: %+v", resp)
	}
	if resp.Summary == nil || len(resp.Summary.Conditions) != 1 {
		t.Fatalf("summary tidak ter-mapping: %+v", resp.Summary)
	}
	if len(resp.Trend) != 1 || resp.Trend[0].Date != "2026-12-11" {
		t.Fatalf("trend tidak ter-mapping: %+v", resp.Trend)
	}
	if resp.Insight.Code != "stres_tinggi" || resp.Insight.Tone != "perhatian" {
		t.Fatalf("insight tidak ter-mapping: %+v", resp.Insight)
	}
	if len(resp.Explainer.Factors) != 1 || resp.Explainer.Factors[0].Code != "error_rate" {
		t.Fatalf("explainer tidak ter-mapping: %+v", resp.Explainer)
	}
	if resp.LearningBaseline || resp.DataDays != 30 {
		t.Fatalf("status baseline salah: learning=%v days=%d", resp.LearningBaseline, resp.DataDays)
	}
	if resp.Disclaimer == "" {
		t.Fatal("disclaimer wajib ada")
	}

	encoded, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, leaked := raw["user_id"]; leaked {
		t.Fatal("response today tidak boleh memuat user_id")
	}
}

func TestFromTodayLearningBaselineScoresNull(t *testing.T) {
	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	resp := FromToday(&services.TodayResult{
		Date: day,
		Summary: &ml.DailySummary{
			SummaryDate:   day,
			TopFactors:    json.RawMessage(`[]`),
			BaselineReady: false,
			DataDays:      3,
			ComputedAt:    day,
		},
		Trend: []services.TrendPoint{{
			Date:       day,
			Conditions: []string{},
		}},
		Insight: services.MainInsight{Code: "belajar_baseline", Tone: "netral"},
	})
	if resp.Summary.StressScore != nil || resp.Summary.FocusScore != nil || resp.Summary.DeviationSigma != nil {
		t.Fatalf("skor belajar baseline harus null: %+v", resp.Summary)
	}
	if len(resp.Summary.Conditions) != 0 {
		t.Fatalf("kondisi belajar baseline harus kosong: %v", resp.Summary.Conditions)
	}

	encoded, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var raw struct {
		Summary map[string]json.RawMessage   `json:"summary"`
		Trend   []map[string]json.RawMessage `json:"trend"`
	}
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, key := range []string{"stress_score", "focus_score", "deviation_sigma"} {
		if string(raw.Summary[key]) != "null" {
			t.Errorf("summary.%s harus JSON null, dapat %s", key, raw.Summary[key])
		}
		if len(raw.Trend) != 1 || string(raw.Trend[0][key]) != "null" {
			t.Errorf("trend.%s harus JSON null, dapat %v", key, raw.Trend)
		}
	}
	if strings.Contains(string(encoded), "kondisi_baik") {
		t.Fatalf("respons belajar baseline tidak boleh memuat kondisi_baik: %s", encoded)
	}
}

func TestFromTodayNoData(t *testing.T) {
	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	resp := FromToday(&services.TodayResult{
		Date:    day,
		Trend:   []services.TrendPoint{},
		Insight: services.MainInsight{Code: "belum_ada_data", Tone: "netral"},
	})
	if resp.Summary != nil {
		t.Fatal("summary harus null tanpa data")
	}
	if resp.Trend == nil || len(resp.Trend) != 0 {
		t.Fatalf("trend harus array kosong: %v", resp.Trend)
	}
	if resp.Explainer.Factors == nil || len(resp.Explainer.Factors) != 0 {
		t.Fatalf("factors harus array kosong: %v", resp.Explainer.Factors)
	}
	if resp.DataDays != 0 || resp.LearningBaseline {
		t.Fatalf("tanpa data tidak boleh mengklaim baseline: %+v", resp)
	}
}
