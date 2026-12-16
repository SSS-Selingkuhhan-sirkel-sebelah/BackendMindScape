package dto

import (
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/utils"
)

// DemoStartRequest adalah payload opsional POST /v1/demo/start.
type DemoStartRequest struct {
	Timezone string `json:"timezone,omitempty"`
}

func (r *DemoStartRequest) Normalize() {
	r.Timezone = strings.TrimSpace(r.Timezone)
	if r.Timezone == "" {
		r.Timezone = "Asia/Jakarta"
	}
}

func (r *DemoStartRequest) Validate() error {
	v := utils.NewValidator()
	v.Timezone("timezone", r.Timezone)
	return v.Err()
}

// DemoEpisodeResponse menandai pola yang sengaja ditanam di data demo.
type DemoEpisodeResponse struct {
	Condition string `json:"condition"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Note      string `json:"note"`
}

// DemoInfoResponse merangkum data demo yang baru dibuat.
type DemoInfoResponse struct {
	Synthetic         bool                  `json:"synthetic"`
	Notice            string                `json:"notice"`
	ExpiresAt         time.Time             `json:"expires_at"`
	Days              int                   `json:"days"`
	Checkins          int                   `json:"checkins"`
	FeatureWindows    int                   `json:"feature_windows"`
	DailySummaries    int                   `json:"daily_summaries"`
	FeatureBaselines  int                   `json:"feature_baselines"`
	FocusClusters     int                   `json:"focus_clusters"`
	Forecasts         int                   `json:"forecasts"`
	QuestLogs         int                   `json:"quest_logs"`
	ActivitySessions  int                   `json:"activity_sessions"`
	ActivityHourly    int                   `json:"activity_hourly"`
	Consents          int                   `json:"consents"`
	BaselineReady     bool                  `json:"baseline_ready"`
	LatestStressScore float64               `json:"latest_stress_score"`
	LatestFocusScore  float64               `json:"latest_focus_score"`
	Episodes          []DemoEpisodeResponse `json:"known_episodes"`
}

// DemoStartResponse dikembalikan setelah sesi demo dibuat.
// Token tetap hanya ada di cookie httpOnly.
type DemoStartResponse struct {
	User             UserResponse     `json:"user"`
	AccessExpiresAt  time.Time        `json:"access_expires_at"`
	RefreshExpiresAt time.Time        `json:"refresh_expires_at"`
	Demo             DemoInfoResponse `json:"demo"`
}
