package dto

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
)

// FocusDNAClusterResponse adalah satu klaster jam pada Focus DNA.
type FocusDNAClusterResponse struct {
	Label           string  `json:"label"`
	Hours           []int16 `json:"hours"`
	AvgFocusScore   float64 `json:"avg_focus_score"`
	AvgFocusMinutes float64 `json:"avg_focus_minutes"`
	MemberCount     int     `json:"member_count"`
	WindowCount     int     `json:"window_count"`
}

// FocusDNAScheduleBlockResponse adalah satu blok jadwal usulan.
type FocusDNAScheduleBlockResponse struct {
	Start        string `json:"start"`
	End          string `json:"end"`
	TaskType     string `json:"task_type"`
	Difficulty   string `json:"difficulty"`
	Title        string `json:"title"`
	ClusterLabel string `json:"cluster_label"`
	Reason       string `json:"reason"`
}

// FocusDNAScheduleResponse adalah jadwal harian yang diturunkan dari klaster.
type FocusDNAScheduleResponse struct {
	ForDate string                          `json:"for_date"`
	Rule    string                          `json:"rule"`
	Note    string                          `json:"note"`
	Blocks  []FocusDNAScheduleBlockResponse `json:"blocks"`
}

// FocusDNAExplainerResponse menjelaskan metode dan fitur yang dipakai.
type FocusDNAExplainerResponse struct {
	Method       string   `json:"method"`
	FeaturesUsed []string `json:"features_used"`
	Note         string   `json:"note"`
}

// FocusDNAResponse adalah payload GET /v1/focus-dna.
type FocusDNAResponse struct {
	Status              string                    `json:"status"`
	Reason              string                    `json:"reason,omitempty"`
	ForDate             string                    `json:"for_date"`
	Timezone            string                    `json:"timezone"`
	DataLabel           string                    `json:"data_label"`
	ActiveDays          int                       `json:"active_days"`
	MinActiveDays       int                       `json:"min_active_days"`
	DaysNeeded          int                       `json:"days_needed"`
	DistinctHours       int                       `json:"distinct_hours"`
	K                   int                       `json:"k"`
	Silhouette          *float64                  `json:"silhouette,omitempty"`
	Quality             string                    `json:"quality,omitempty"`
	ComputedAt          *time.Time                `json:"computed_at,omitempty"`
	GoldenHours         []int16                   `json:"golden_hours"`
	StableHours         []int16                   `json:"stable_hours"`
	SluggishHours       []int16                   `json:"sluggish_hours"`
	OptimalFocusMinutes *int                      `json:"optimal_focus_minutes,omitempty"`
	DurationSource      string                    `json:"duration_source,omitempty"`
	Clusters            []FocusDNAClusterResponse `json:"clusters"`
	Schedule            *FocusDNAScheduleResponse `json:"schedule,omitempty"`
	Explainer           FocusDNAExplainerResponse `json:"explainer"`
	Disclaimer          string                    `json:"disclaimer"`
}

const focusDNAExplainerNote = "Klaster dibentuk dari profil agregat per jam. Skor fokus 50 berarti sesuai rata-rata jam lain milikmu; label jam emas/lesu hanyalah urutan relatif, bukan diagnosis."

// FromFocusDNA memetakan hasil service ke response API tanpa user_id.
func FromFocusDNA(result *services.FocusDNAResult) FocusDNAResponse {
	out := FocusDNAResponse{
		Status:         result.Status,
		Reason:         result.Reason,
		ForDate:        result.ForDate.Format("2006-01-02"),
		Timezone:       result.Timezone,
		DataLabel:      result.DataLabel,
		ActiveDays:     result.ActiveDays,
		MinActiveDays:  result.MinActiveDays,
		DaysNeeded:     result.DaysNeeded,
		DistinctHours:  result.DistinctHours,
		K:              result.K,
		Quality:        result.Quality,
		GoldenHours:    ensureHours(result.GoldenHours),
		StableHours:    ensureHours(result.StableHours),
		SluggishHours:  ensureHours(result.SluggishHours),
		DurationSource: result.DurationSource,
		Clusters:       make([]FocusDNAClusterResponse, 0, len(result.Clusters)),
		Explainer: FocusDNAExplainerResponse{
			Method:       result.Method,
			FeaturesUsed: ensureStrings(result.FeaturesUsed),
			Note:         focusDNAExplainerNote,
		},
		Disclaimer: result.Disclaimer,
	}

	if result.Silhouette != nil {
		value := roundTo(*result.Silhouette, 3)
		out.Silhouette = &value
	}
	if result.ComputedAt != nil {
		value := result.ComputedAt.UTC()
		out.ComputedAt = &value
	}
	if result.OptimalFocusMinutes != nil {
		value := *result.OptimalFocusMinutes
		out.OptimalFocusMinutes = &value
	}

	for _, cluster := range result.Clusters {
		out.Clusters = append(out.Clusters, FocusDNAClusterResponse{
			Label:           string(cluster.Label),
			Hours:           ensureHours(cluster.Hours),
			AvgFocusScore:   roundTo(cluster.AvgFocusScore, 2),
			AvgFocusMinutes: roundTo(cluster.AvgFocusMinutes, 1),
			MemberCount:     cluster.MemberCount,
			WindowCount:     cluster.WindowCount,
		})
	}

	if result.Schedule != nil {
		blocks := make([]FocusDNAScheduleBlockResponse, 0, len(result.Schedule.Blocks))
		for _, block := range result.Schedule.Blocks {
			blocks = append(blocks, FocusDNAScheduleBlockResponse{
				Start:        block.Start,
				End:          block.End,
				TaskType:     block.TaskType,
				Difficulty:   block.Difficulty,
				Title:        block.Title,
				ClusterLabel: string(block.ClusterLabel),
				Reason:       block.Reason,
			})
		}
		out.Schedule = &FocusDNAScheduleResponse{
			ForDate: result.Schedule.ForDate.Format("2006-01-02"),
			Rule:    result.Schedule.Rule,
			Note:    result.Schedule.Note,
			Blocks:  blocks,
		}
	}

	return out
}

func ensureHours(values []int16) []int16 {
	if values == nil {
		return []int16{}
	}
	return values
}

func ensureStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

const FocusDNAMaxAcceptedSlots = 24

// FocusDNAAcceptedSchedulePutRequest adalah body PUT /v1/focus-dna/schedule.
type FocusDNAAcceptedSchedulePutRequest struct {
	Date          string   `json:"date"`
	AcceptedSlots []string `json:"accepted_slots"`
}

func (r *FocusDNAAcceptedSchedulePutRequest) Normalize() {
	r.Date = strings.TrimSpace(r.Date)
	for i := range r.AcceptedSlots {
		r.AcceptedSlots[i] = strings.TrimSpace(r.AcceptedSlots[i])
	}
}

func (r *FocusDNAAcceptedSchedulePutRequest) Validate() error {
	v := utils.NewValidator()
	v.Required("date", r.Date)
	if r.Date != "" {
		if _, err := time.Parse("2006-01-02", r.Date); err != nil {
			v.Add("date", "format harus YYYY-MM-DD")
		}
	}
	if r.AcceptedSlots == nil {
		v.Add("accepted_slots", "wajib berupa array")
		return v.Err()
	}
	if len(r.AcceptedSlots) > FocusDNAMaxAcceptedSlots {
		v.Add("accepted_slots", fmt.Sprintf("maksimal %d slot jadwal", FocusDNAMaxAcceptedSlots))
		return v.Err()
	}
	for i, slot := range r.AcceptedSlots {
		if !isValidScheduleSlotRange(slot) {
			v.Add(fmt.Sprintf("accepted_slots[%d]", i), "format harus HH:MM–HH:MM dengan jam akhir lebih besar dari jam mulai")
		}
	}
	return v.Err()
}

func isValidScheduleSlotRange(slot string) bool {
	normalized := strings.ReplaceAll(slot, "–", "-")
	normalized = strings.ReplaceAll(normalized, "—", "-")
	parts := strings.Split(normalized, "-")
	if len(parts) != 2 {
		return false
	}
	startMin, okStart := parseClockMinutes(strings.TrimSpace(parts[0]), false)
	endMin, okEnd := parseClockMinutes(strings.TrimSpace(parts[1]), true)
	if !okStart || !okEnd {
		return false
	}
	return endMin > startMin
}

func parseClockMinutes(clock string, allow24 bool) (int, bool) {
	if len(clock) != 5 || clock[2] != ':' {
		return 0, false
	}
	h, errH := strconv.Atoi(clock[:2])
	m, errM := strconv.Atoi(clock[3:])
	if errH != nil || errM != nil || m < 0 || m > 59 {
		return 0, false
	}
	if h == 24 && allow24 && m == 0 {
		return 24 * 60, true
	}
	if h < 0 || h > 23 {
		return 0, false
	}
	return h*60 + m, true
}

// FocusDNAAcceptedScheduleResponse adalah response GET/PUT /v1/focus-dna/schedule.
type FocusDNAAcceptedScheduleResponse struct {
	Date          string     `json:"date"`
	Status        string     `json:"status"`
	AcceptedSlots []string   `json:"accepted_slots"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

func FromFocusDNAAcceptedSchedule(result *services.FocusDNAAcceptedScheduleResult) FocusDNAAcceptedScheduleResponse {
	out := FocusDNAAcceptedScheduleResponse{
		Date:          result.Date.Format("2006-01-02"),
		Status:        result.Status,
		AcceptedSlots: ensureStrings(result.AcceptedSlots),
	}
	if result.UpdatedAt != nil {
		ts := result.UpdatedAt.UTC()
		out.UpdatedAt = &ts
	}
	return out
}
