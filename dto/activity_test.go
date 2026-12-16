package dto

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ehanz12/BackendMindScape/services"
	"github.com/google/uuid"
)

func validHeartbeatRequest() ActivityHeartbeatRequest {
	return ActivityHeartbeatRequest{
		SessionID:      uuid.New(),
		TabSwitchDelta: 3,
	}
}

func TestActivityHeartbeatValidate(t *testing.T) {
	req := validHeartbeatRequest()
	if err := req.Validate(); err != nil {
		t.Fatalf("request valid ditolak: %v", err)
	}

	if err := (&ActivityHeartbeatRequest{}).Validate(); err == nil {
		t.Fatal("session_id kosong harus ditolak")
	}

	negative := validHeartbeatRequest()
	negative.TabSwitchDelta = -1
	if err := negative.Validate(); err == nil {
		t.Fatal("delta negatif harus ditolak")
	}
}

func TestActivityHeartbeatNormalizeClampsDelta(t *testing.T) {
	req := validHeartbeatRequest()
	req.TabSwitchDelta = 500
	req.Normalize()
	if req.TabSwitchDelta != ActivityTabSwitchDeltaMax {
		t.Fatalf("delta = %d, want %d", req.TabSwitchDelta, ActivityTabSwitchDeltaMax)
	}

	req.TabSwitchDelta = -9
	req.Normalize()
	if req.TabSwitchDelta != 0 {
		t.Fatalf("delta = %d, want 0", req.TabSwitchDelta)
	}
}

func TestActivityStopValidate(t *testing.T) {
	stop := ActivityStopRequest{SessionID: uuid.New()}
	if err := stop.Validate(); err != nil {
		t.Fatalf("request valid ditolak: %v", err)
	}
	if err := (&ActivityStopRequest{}).Validate(); err == nil {
		t.Fatal("session_id kosong harus ditolak")
	}
}

func TestActivityHourLabel(t *testing.T) {
	cases := map[int]string{
		0:  "00:00",
		9:  "09:00",
		13: "13:00",
		23: "23:00",
		24: "24:00",
	}
	for hour, want := range cases {
		if got := activityHourLabel(hour); got != want {
			t.Fatalf("activityHourLabel(%d) = %q, want %q", hour, got, want)
		}
	}
}

func TestFromActivityTodayOmitsUserID(t *testing.T) {
	ratio := 66.44
	result := &services.ActivityTodayResult{
		Status:          services.ActivityStatusReady,
		ForDate:         time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC),
		Timezone:        "Asia/Jakarta",
		DataLabel:       "data_pengguna",
		ActiveSeconds:   8130,
		ActiveMinutes:   135.5,
		Sessions:        2,
		TargetMinutes:   120,
		ProgressPercent: 100,
		TargetReached:   true,
		OpenSeconds:     9300,
		FocusSeconds:    5400,
		FocusRatio:      &ratio,
		TabSwitchCount:  11,
		DistractionRate: 4.9,
		Note:            "Target waktu aktif hari ini tercapai.",
	}

	out := FromActivityToday(result)
	if out.Status != services.ActivityStatusReady {
		t.Fatalf("status = %q", out.Status)
	}
	if out.ForDate != "2026-12-16" {
		t.Fatalf("for_date = %q", out.ForDate)
	}
	if out.FocusRatio == nil || *out.FocusRatio != 66.4 {
		t.Fatalf("focus_ratio = %v, want 66.4", out.FocusRatio)
	}
	if out.DistractionRate != 4.9 {
		t.Fatalf("distraction_rate = %.1f", out.DistractionRate)
	}
}

func TestFromActivityTodayNoDataStatus(t *testing.T) {
	result := &services.ActivityTodayResult{
		Status:    services.ActivityStatusNoData,
		ForDate:   time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC),
		Timezone:  "Asia/Jakarta",
		DataLabel: "data_pengguna",
		Note:      "Belum ada aktivitas hari ini.",
	}
	out := FromActivityToday(result)
	if out.Status != services.ActivityStatusNoData {
		t.Fatalf("status = %q, want %q", out.Status, services.ActivityStatusNoData)
	}
	if out.FocusRatio != nil {
		t.Fatal("focus_ratio tanpa data harus nil")
	}
}

func TestFromActivityRhythmAlwaysHas24Hours(t *testing.T) {
	hours := make([]services.ActivityHourStat, 24)
	for i := range hours {
		hours[i] = services.ActivityHourStat{Hour: i, Zone: services.ActivityZoneIstirahat}
	}
	hours[9] = services.ActivityHourStat{
		Hour: 9, Score: 86.44, Zone: services.ActivityZoneProduktif, HasData: true,
		ActiveSeconds: 3420, ActiveMinutes: 57, TabSwitchCount: 1, AvgTabSwitch: 0.5,
		CompletedEvents: 1, FocusSeconds: 1500, ActiveDays: 2,
	}

	peak := 9
	result := &services.ActivityRhythmResult{
		Status:       services.ActivityStatusCollecting,
		ForDate:      time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC),
		FromDate:     time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		ToDate:       time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC),
		Timezone:     "Asia/Jakarta",
		DataLabel:    "data_pengguna",
		RangeDays:    7,
		DaysWithData: 2,
		DaysNeeded:   5,
		MinDays:      7,
		Provisional:  true,
		Confidence:   "rendah",
		PeakHour:     &peak,
		Hours:        hours,
		ProductiveWindow: &services.ActivityWindow{
			StartHour: 9, EndHour: 11, Hours: []int{9, 10},
			AvgScore: 82.5, ActiveMinutes: 51.3, Provisional: true,
		},
		Trend: services.ActivityTrend{Direction: "stabil"},
	}

	out := FromActivityRhythm(result)
	if len(out.Hours) != 24 {
		t.Fatalf("hours = %d, want 24", len(out.Hours))
	}
	if out.Hours[9].Label != "09:00" || out.Hours[9].Score != 86.4 {
		t.Fatalf("jam 9 = %+v", out.Hours[9])
	}
	if out.Hours[9].FocusMinutes != 25 {
		t.Fatalf("focus_minutes = %.1f, want 25", out.Hours[9].FocusMinutes)
	}
	if out.ProductiveWindow == nil || out.ProductiveWindow.Label != "09:00–11:00" {
		t.Fatalf("productive_window = %+v", out.ProductiveWindow)
	}
	if !out.ProductiveWindow.Provisional {
		t.Fatal("window pada data kurang harus provisional")
	}
	if out.Explainer.Weights["durasi_aktif"] != 40 || out.Explainer.Weights["stabilitas"] != 30 {
		t.Fatalf("bobot explainer salah: %+v", out.Explainer.Weights)
	}
	if len(out.Explainer.Zones) != 4 {
		t.Fatalf("zones = %d, want 4", len(out.Explainer.Zones))
	}
	if out.Disclaimer == "" {
		t.Fatal("disclaimer wajib ada")
	}
}

func TestActivityResponseJSONHasNoUserID(t *testing.T) {
	today := FromActivityToday(&services.ActivityTodayResult{
		Status:   services.ActivityStatusReady,
		ForDate:  time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC),
		Timezone: "Asia/Jakarta",
	})

	payloads := map[string]any{
		"today":   today,
		"session": ActivitySessionResponse{SessionID: uuid.New(), Today: today},
	}
	for name, payload := range payloads {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal %s: %v", name, err)
		}
		if strings.Contains(string(raw), "user_id") {
			t.Fatalf("response %s tidak boleh memuat user_id: %s", name, raw)
		}
	}
}
