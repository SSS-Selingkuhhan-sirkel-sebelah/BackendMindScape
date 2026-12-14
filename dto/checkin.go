package dto

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/utils"
)

// CheckinUpsertRequest adalah payload POST /v1/checkins.
// checkin_date opsional; bila kosong dipakai tanggal lokal user hari ini.
type CheckinUpsertRequest struct {
	CheckinDate string   `json:"checkin_date,omitempty"`
	Mood        int16    `json:"mood"`
	Energy      *int16   `json:"energy,omitempty"`
	StressSelf  *int16   `json:"stress_self,omitempty"`
	SleepHours  *float64 `json:"sleep_hours,omitempty"`
	Note        *string  `json:"note,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// Normalize merapikan input dan membuang duplikasi tag.
func (r *CheckinUpsertRequest) Normalize() {
	r.CheckinDate = strings.TrimSpace(r.CheckinDate)

	if r.Note != nil {
		note := strings.TrimSpace(*r.Note)
		if note == "" {
			r.Note = nil
		} else {
			r.Note = &note
		}
	}

	if r.SleepHours != nil {
		rounded := math.Round(*r.SleepHours*10) / 10
		r.SleepHours = &rounded
	}

	if len(r.Tags) > 0 {
		seen := make(map[string]bool, len(r.Tags))
		tags := make([]string, 0, len(r.Tags))
		for _, tag := range r.Tags {
			tag = strings.TrimSpace(tag)
			if tag == "" || seen[tag] {
				continue
			}
			seen[tag] = true
			tags = append(tags, tag)
		}
		r.Tags = tags
	}
}

// Validate memeriksa rentang nilai sesuai CHECK constraint database.
// Pemeriksaan tanggal masa depan dilakukan di service karena butuh timezone user.
func (r *CheckinUpsertRequest) Validate() error {
	v := utils.NewValidator()

	if r.CheckinDate != "" {
		parsed, err := time.Parse("2006-01-02", r.CheckinDate)
		if err != nil || parsed.Format("2006-01-02") != r.CheckinDate {
			v.Add("checkin_date", "format harus YYYY-MM-DD")
		}
	}

	if r.Mood < 1 || r.Mood > 5 {
		v.Add("mood", "harus antara 1 dan 5")
	}
	if r.Energy != nil && (*r.Energy < 1 || *r.Energy > 5) {
		v.Add("energy", "harus antara 1 dan 5")
	}
	if r.StressSelf != nil && (*r.StressSelf < 1 || *r.StressSelf > 5) {
		v.Add("stress_self", "harus antara 1 dan 5")
	}
	if r.SleepHours != nil && (*r.SleepHours < 0 || *r.SleepHours > 24) {
		v.Add("sleep_hours", "harus antara 0 dan 24")
	}
	if r.Note != nil && utf8.RuneCountInString(*r.Note) > 1000 {
		v.Add("note", "maksimal 1000 karakter")
	}
	if len(r.Tags) > 10 {
		v.Add("tags", "maksimal 10 tag")
	}
	for _, tag := range r.Tags {
		if len(tag) > 64 {
			v.Add("tags", "kode tag terlalu panjang")
			break
		}
	}

	return v.Err()
}

// ActivityTagResponse adalah representasi aman satu tag aktivitas.
type ActivityTagResponse struct {
	Code     string `json:"code"`
	Label    string `json:"label"`
	Category string `json:"category"`
}

// FromActivityTag memetakan model ActivityTag ke DTO.
func FromActivityTag(t *checkins.ActivityTag) ActivityTagResponse {
	return ActivityTagResponse{
		Code:     t.Code,
		Label:    t.Label,
		Category: string(t.Category),
	}
}

// CheckinResponse adalah representasi check-in milik user sendiri.
type CheckinResponse struct {
	ID          string                `json:"id"`
	CheckinDate string                `json:"checkin_date"`
	Mood        int16                 `json:"mood"`
	Energy      *int16                `json:"energy,omitempty"`
	StressSelf  *int16                `json:"stress_self,omitempty"`
	SleepHours  *float64              `json:"sleep_hours,omitempty"`
	Note        *string               `json:"note,omitempty"`
	Tags        []ActivityTagResponse `json:"tags"`
	Safety      *SafetyStatusResponse `json:"safety,omitempty"`
	CreatedAt   time.Time             `json:"created_at"`
	UpdatedAt   time.Time             `json:"updated_at"`
}

// FromCheckin memetakan model Checkin ke DTO.
func FromCheckin(c *checkins.Checkin) CheckinResponse {
	tags := make([]ActivityTagResponse, 0, len(c.Tags))
	for i := range c.Tags {
		tags = append(tags, FromActivityTag(&c.Tags[i]))
	}
	return CheckinResponse{
		ID:          c.ID.String(),
		CheckinDate: c.CheckinDate.Format("2006-01-02"),
		Mood:        c.Mood,
		Energy:      c.Energy,
		StressSelf:  c.StressSelf,
		SleepHours:  c.SleepHours,
		Note:        c.Note,
		Tags:        tags,
		CreatedAt:   c.CreatedAt.UTC(),
		UpdatedAt:   c.UpdatedAt.UTC(),
	}
}

// CheckinListResponse adalah payload GET /v1/checkins.
type CheckinListResponse struct {
	From     string            `json:"from"`
	To       string            `json:"to"`
	Checkins []CheckinResponse `json:"checkins"`
}

// ActivityTagListResponse adalah payload GET /v1/activity-tags.
type ActivityTagListResponse struct {
	Tags []ActivityTagResponse `json:"tags"`
}
