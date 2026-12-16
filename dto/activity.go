package dto

import (
	"fmt"
	"time"

	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// Batas nilai pindah tab yang diterima per permintaan.
const (
	ActivityTabSwitchDeltaMax = 100
	ActivityRangeDaysMin      = 1
	ActivityRangeDaysMax      = 30
	ActivityDefaultRangeDays  = 7
)

// ActivityStartRequest adalah body POST /v1/activity/sessions/start.
// Body boleh kosong: seluruh timestamp ditentukan server.
type ActivityStartRequest struct{}

// ActivityHeartbeatRequest adalah body POST /v1/activity/sessions/heartbeat.
type ActivityHeartbeatRequest struct {
	SessionID      uuid.UUID `json:"session_id"`
	TabSwitchDelta int32     `json:"tab_switch_delta"`
}

// Normalize membatasi nilai agar aman disimpan.
func (r *ActivityHeartbeatRequest) Normalize() {
	r.TabSwitchDelta = clampActivitySwitch(r.TabSwitchDelta)
}

// Validate memeriksa session_id dan rentang delta.
func (r *ActivityHeartbeatRequest) Validate() error {
	v := utils.NewValidator()
	if r.SessionID == uuid.Nil {
		v.Add("session_id", "wajib diisi")
	}
	if r.TabSwitchDelta < 0 {
		v.Add("tab_switch_delta", "tidak boleh negatif")
	}
	return v.Err()
}

// ActivityStopRequest adalah body POST /v1/activity/sessions/stop.
type ActivityStopRequest struct {
	SessionID      uuid.UUID `json:"session_id"`
	TabSwitchDelta int32     `json:"tab_switch_delta"`
}

// Normalize membatasi nilai agar aman disimpan.
func (r *ActivityStopRequest) Normalize() {
	r.TabSwitchDelta = clampActivitySwitch(r.TabSwitchDelta)
}

// Validate memeriksa session_id dan rentang delta.
func (r *ActivityStopRequest) Validate() error {
	v := utils.NewValidator()
	if r.SessionID == uuid.Nil {
		v.Add("session_id", "wajib diisi")
	}
	if r.TabSwitchDelta < 0 {
		v.Add("tab_switch_delta", "tidak boleh negatif")
	}
	return v.Err()
}

// ActivityTodayResponse adalah payload ringkasan "Waktu Aktif Hari Ini".
type ActivityTodayResponse struct {
	Status                     string                         `json:"status"`
	ForDate                    string                         `json:"for_date"`
	Timezone                   string                         `json:"timezone"`
	DataLabel                  string                         `json:"data_label"`
	ActiveSeconds              int32                          `json:"active_seconds"`
	ActiveMinutes              float64                        `json:"active_minutes"`
	Sessions                   int                            `json:"sessions"`
	TargetMinutes              int                            `json:"target_minutes"`
	ProgressPercent            float64                        `json:"progress_percent"`
	TargetReached              bool                           `json:"target_reached"`
	OpenSeconds                int32                          `json:"open_seconds"`
	FocusSeconds               int32                          `json:"focus_seconds"`
	FocusRatio                 *float64                       `json:"focus_ratio,omitempty"`
	TabSwitchCount             int32                          `json:"tab_switch_count"`
	DistractionRate            float64                        `json:"distraction_rate"`
	LongestUndistractedSession *ActivitySessionRecordResponse `json:"longest_undistracted_session,omitempty"`
	RunningSessionID           *uuid.UUID                     `json:"running_session_id,omitempty"`
	RunningSince               *time.Time                     `json:"running_since,omitempty"`
	LastSeenAt                 *time.Time                     `json:"last_seen_at,omitempty"`
	Provisional                bool                           `json:"provisional"`
	Note                       string                         `json:"note"`
}

// ActivitySessionRecordResponse adalah rekor sesi tanpa pindah tab.
type ActivitySessionRecordResponse struct {
	SessionID      uuid.UUID `json:"session_id"`
	SessionDate    string    `json:"session_date"`
	StartedAt      time.Time `json:"started_at"`
	EndedAt        time.Time `json:"ended_at"`
	DurationSecond int       `json:"duration_seconds"`
	StillRunning   bool      `json:"still_running"`
}

// ActivitySessionResponse adalah payload start/heartbeat/stop: info sesi plus
// ringkasan hari ini agar kartu timer dapat diperbarui dalam satu panggilan.
type ActivitySessionResponse struct {
	SessionID   uuid.UUID             `json:"session_id"`
	SessionDate string                `json:"session_date"`
	StartedAt   time.Time             `json:"started_at"`
	LastSeenAt  time.Time             `json:"last_seen_at"`
	Running     bool                  `json:"running"`
	Resumed     bool                  `json:"resumed"`
	Rotated     bool                  `json:"rotated"`
	Today       ActivityTodayResponse `json:"today"`
}

// ActivityHourResponse adalah satu batang jam pada peta ritme.
type ActivityHourResponse struct {
	Hour            int     `json:"hour"`
	Label           string  `json:"label"`
	Score           float64 `json:"score"`
	Zone            string  `json:"zone"`
	HasData         bool    `json:"has_data"`
	ActiveSeconds   int32   `json:"active_seconds"`
	ActiveMinutes   float64 `json:"active_minutes"`
	TabSwitchCount  int32   `json:"tab_switch_count"`
	AvgTabSwitch    float64 `json:"avg_tab_switch"`
	CompletedEvents int     `json:"completed_events"`
	FocusMinutes    float64 `json:"focus_minutes"`
	ActiveDays      int     `json:"active_days"`
}

// ActivityWindowResponse adalah rentang jam berurutan (mis. 09:00–12:00).
type ActivityWindowResponse struct {
	StartHour     int     `json:"start_hour"`
	EndHour       int     `json:"end_hour"`
	Start         string  `json:"start"`
	End           string  `json:"end"`
	Label         string  `json:"label"`
	Hours         []int   `json:"hours"`
	AvgScore      float64 `json:"avg_score"`
	ActiveMinutes float64 `json:"active_minutes"`
	RatePerHour   float64 `json:"distraction_rate_per_hour,omitempty"`
	Provisional   bool    `json:"provisional"`
}

// ActivityTrendResponse membandingkan skor hari ini dengan 7 hari sebelumnya.
type ActivityTrendResponse struct {
	TodayAvgScore     *float64 `json:"today_avg_score,omitempty"`
	Last7DaysAvgScore *float64 `json:"last_7_days_avg_score,omitempty"`
	DeltaPercent      *float64 `json:"delta_percent,omitempty"`
	Direction         string   `json:"direction"`
}

// ActivityRhythmResponse adalah payload GET /v1/activity/rhythm.
type ActivityRhythmResponse struct {
	Status                     string                         `json:"status"`
	ForDate                    string                         `json:"for_date"`
	RangeDays                  int                            `json:"range_days"`
	FromDate                   string                         `json:"from_date"`
	ToDate                     string                         `json:"to_date"`
	Timezone                   string                         `json:"timezone"`
	DataLabel                  string                         `json:"data_label"`
	DaysWithData               int                            `json:"days_with_data"`
	DaysNeeded                 int                            `json:"days_needed"`
	MinDays                    int                            `json:"min_days"`
	Provisional                bool                           `json:"provisional"`
	Confidence                 string                         `json:"confidence"`
	Note                       string                         `json:"note"`
	ActiveSeconds              int32                          `json:"active_seconds"`
	TabSwitchCount             int32                          `json:"tab_switch_count"`
	DistractionRate            float64                        `json:"distraction_rate"`
	PeakHour                   *int                           `json:"peak_hour,omitempty"`
	ProductiveWindow           *ActivityWindowResponse        `json:"productive_window,omitempty"`
	DistractionWindow          *ActivityWindowResponse        `json:"distraction_window,omitempty"`
	LongestUndistractedSession *ActivitySessionRecordResponse `json:"longest_undistracted_session,omitempty"`
	Hours                      []ActivityHourResponse         `json:"hours"`
	Trend                      ActivityTrendResponse          `json:"trend"`
	Explainer                  ActivityExplainerResponse      `json:"explainer"`
	Disclaimer                 string                         `json:"disclaimer"`
}

// ActivityExplainerResponse menjelaskan cara skor dihitung.
type ActivityExplainerResponse struct {
	Method   string             `json:"method"`
	Weights  map[string]float64 `json:"weights"`
	Zones    []ActivityZoneInfo `json:"zones"`
	Features []string           `json:"features_used"`
	Note     string             `json:"note"`
}

// ActivityZoneInfo menjelaskan rentang skor tiap zona.
type ActivityZoneInfo struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Range string `json:"range"`
}

// ActivityDisclaimer selalu disertakan agar ritme tidak dibaca sebagai diagnosis.
const ActivityDisclaimer = "Bukan diagnosis medis. Peta ritme dihitung dari agregat durasi aktif dan pindah tab di web, bukan penilaian klinis."

const activityExplainerNote = "Skor tiap jam menggabungkan durasi aktif (40%), stabilitas tab (30%), penyelesaian sesi/tugas (20%), dan konsistensi (10%). Di bawah 7 hari data, jam produktif dan jam rawan masih sementara."

// FromActivityToday memetakan hasil service ke response API tanpa user_id.
func FromActivityToday(result *services.ActivityTodayResult) ActivityTodayResponse {
	out := ActivityTodayResponse{
		Status:           result.Status,
		ForDate:          result.ForDate.Format("2006-01-02"),
		Timezone:         result.Timezone,
		DataLabel:        result.DataLabel,
		ActiveSeconds:    result.ActiveSeconds,
		ActiveMinutes:    roundTo(result.ActiveMinutes, 1),
		Sessions:         result.Sessions,
		TargetMinutes:    result.TargetMinutes,
		ProgressPercent:  roundTo(result.ProgressPercent, 1),
		TargetReached:    result.TargetReached,
		OpenSeconds:      result.OpenSeconds,
		FocusSeconds:     result.FocusSeconds,
		TabSwitchCount:   result.TabSwitchCount,
		DistractionRate:  roundTo(result.DistractionRate, 1),
		RunningSessionID: result.RunningSessionID,
		RunningSince:     result.RunningSince,
		LastSeenAt:       result.LastSeenAt,
		Provisional:      result.Provisional,
		Note:             result.Note,
	}
	if result.FocusRatio != nil {
		v := roundTo(*result.FocusRatio, 1)
		out.FocusRatio = &v
	}
	out.LongestUndistractedSession = fromActivitySessionRecord(result.LongestUndistractedSession)
	return out
}

// FromActivitySession memetakan hasil start/heartbeat/stop ke response API.
func FromActivitySession(result *services.ActivitySessionResult) ActivitySessionResponse {
	return ActivitySessionResponse{
		SessionID:   result.SessionID,
		SessionDate: result.SessionDate.Format("2006-01-02"),
		StartedAt:   result.StartedAt.UTC(),
		LastSeenAt:  result.LastSeenAt.UTC(),
		Running:     result.Running,
		Resumed:     result.Resumed,
		Rotated:     result.Rotated,
		Today:       FromActivityToday(&result.Today),
	}
}

// FromActivityRhythm memetakan hasil ritme ke response API.
func FromActivityRhythm(result *services.ActivityRhythmResult) ActivityRhythmResponse {
	out := ActivityRhythmResponse{
		Status:          result.Status,
		ForDate:         result.ForDate.Format("2006-01-02"),
		RangeDays:       result.RangeDays,
		FromDate:        result.FromDate.Format("2006-01-02"),
		ToDate:          result.ToDate.Format("2006-01-02"),
		Timezone:        result.Timezone,
		DataLabel:       result.DataLabel,
		DaysWithData:    result.DaysWithData,
		DaysNeeded:      result.DaysNeeded,
		MinDays:         result.MinDays,
		Provisional:     result.Provisional,
		Confidence:      result.Confidence,
		Note:            result.Note,
		ActiveSeconds:   result.ActiveSeconds,
		TabSwitchCount:  result.TabSwitchCount,
		DistractionRate: roundTo(result.DistractionRate, 1),
		PeakHour:        result.PeakHour,
		Hours:           make([]ActivityHourResponse, 0, len(result.Hours)),
		Trend: ActivityTrendResponse{
			TodayAvgScore:     result.Trend.TodayAvgScore,
			Last7DaysAvgScore: result.Trend.Last7DaysAvgScore,
			DeltaPercent:      result.Trend.DeltaPercent,
			Direction:         result.Trend.Direction,
		},
		Explainer: ActivityExplainerResponse{
			Method: "Skor 0–100 per jam dari agregat aktivitas; window dipilih dari 2–3 jam berurutan terbaik.",
			Weights: map[string]float64{
				"durasi_aktif": 40,
				"stabilitas":   30,
				"penyelesaian": 20,
				"konsistensi":  10,
			},
			Zones: []ActivityZoneInfo{
				{Code: string(services.ActivityZoneProduktif), Label: "Jam Produktif", Range: "75–100"},
				{Code: string(services.ActivityZoneStabil), Label: "Normal / Stabil", Range: "45–74"},
				{Code: string(services.ActivityZoneLesu), Label: "Jam Lesu", Range: "1–44"},
				{Code: string(services.ActivityZoneIstirahat), Label: "Istirahat / Belum ada data", Range: "0"},
			},
			Features: []string{"active_seconds", "tab_switch_count", "focus_session_completed", "task_completed"},
			Note:     activityExplainerNote,
		},
		Disclaimer: ActivityDisclaimer,
	}

	for _, hour := range result.Hours {
		out.Hours = append(out.Hours, ActivityHourResponse{
			Hour:            hour.Hour,
			Label:           activityHourLabel(hour.Hour),
			Score:           roundTo(hour.Score, 1),
			Zone:            hour.Zone,
			HasData:         hour.HasData,
			ActiveSeconds:   hour.ActiveSeconds,
			ActiveMinutes:   roundTo(hour.ActiveMinutes, 1),
			TabSwitchCount:  hour.TabSwitchCount,
			AvgTabSwitch:    roundTo(hour.AvgTabSwitch, 2),
			CompletedEvents: hour.CompletedEvents,
			FocusMinutes:    roundTo(float64(hour.FocusSeconds)/60.0, 1),
			ActiveDays:      hour.ActiveDays,
		})
	}

	out.ProductiveWindow = fromActivityWindow(result.ProductiveWindow)
	out.DistractionWindow = fromActivityWindow(result.DistractionWindow)
	out.LongestUndistractedSession = fromActivitySessionRecord(result.LongestUndistractedSession)
	return out
}

func fromActivityWindow(window *services.ActivityWindow) *ActivityWindowResponse {
	if window == nil {
		return nil
	}
	hours := window.Hours
	if hours == nil {
		hours = []int{}
	}
	return &ActivityWindowResponse{
		StartHour:     window.StartHour,
		EndHour:       window.EndHour,
		Start:         activityHourLabel(window.StartHour),
		End:           activityHourLabel(window.EndHour),
		Label:         activityHourLabel(window.StartHour) + "–" + activityHourLabel(window.EndHour),
		Hours:         hours,
		AvgScore:      roundTo(window.AvgScore, 1),
		ActiveMinutes: roundTo(window.ActiveMinutes, 1),
		RatePerHour:   roundTo(window.RatePerHour, 1),
		Provisional:   window.Provisional,
	}
}

func fromActivitySessionRecord(record *services.ActivityLongestSession) *ActivitySessionRecordResponse {
	if record == nil {
		return nil
	}
	return &ActivitySessionRecordResponse{
		SessionID:      record.SessionID,
		SessionDate:    record.SessionDate.Format("2006-01-02"),
		StartedAt:      record.StartedAt.UTC(),
		EndedAt:        record.EndedAt.UTC(),
		DurationSecond: record.DurationSecond,
		StillRunning:   record.StillOpen,
	}
}

// activityHourLabel memformat jam menjadi "09:00". Nilai 24 menjadi "24:00"
// agar rentang 22:00–24:00 tetap terbaca.
func activityHourLabel(hour int) string {
	if hour < 0 {
		hour = 0
	}
	if hour > 24 {
		hour = 24
	}
	return fmt.Sprintf("%02d:00", hour)
}

func clampActivitySwitch(value int32) int32 {
	if value < 0 {
		return 0
	}
	if value > ActivityTabSwitchDeltaMax {
		return ActivityTabSwitchDeltaMax
	}
	return value
}
