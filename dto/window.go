package dto

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// Batas durasi satu feature window.
const (
	WindowMinDuration = time.Minute
	WindowMaxDuration = 30 * time.Minute
)

// TaskTypes adalah kategori tugas yang diterima untuk fitur window.
var TaskTypes = []string{"deep_work", "study", "admin", "creative", "general"}

// WindowIngestRequest adalah payload POST /v1/windows.
// Field mentah seperti keystroke, URL, atau nama situs tidak ada di sini dan
// akan ditolak oleh parser JSON ketat di handler.
type WindowIngestRequest struct {
	SessionID      *uuid.UUID `json:"session_id,omitempty"`
	WindowStart    time.Time  `json:"window_start"`
	WindowEnd      time.Time  `json:"window_end"`
	TypingWPM      *float64   `json:"typing_wpm,omitempty"`
	ErrorRate      *float64   `json:"error_rate,omitempty"`
	PauseMsMedian  *int32     `json:"pause_ms_median,omitempty"`
	TabLeaveCount  int32      `json:"tab_leave_count"`
	IdleRatio      *float64   `json:"idle_ratio,omitempty"`
	ScrollVelocity *float64   `json:"scroll_velocity,omitempty"`
	TaskType       *string    `json:"task_type,omitempty"`
}

// Normalize membulatkan nilai sesuai presisi kolom database.
func (r *WindowIngestRequest) Normalize() {
	// PostgreSQL menyimpan TIMESTAMPTZ hingga mikrodetik. Detik sudah cukup
	// untuk window 5 menit dan membuat pencocokan unique key saat retry stabil.
	r.WindowStart = r.WindowStart.UTC().Truncate(time.Second)
	r.WindowEnd = r.WindowEnd.UTC().Truncate(time.Second)

	if r.TypingWPM != nil {
		v := roundTo(*r.TypingWPM, 2)
		r.TypingWPM = &v
	}
	if r.ErrorRate != nil {
		v := roundTo(*r.ErrorRate, 4)
		r.ErrorRate = &v
	}
	if r.IdleRatio != nil {
		v := roundTo(*r.IdleRatio, 4)
		r.IdleRatio = &v
	}
	if r.ScrollVelocity != nil {
		v := roundTo(*r.ScrollVelocity, 2)
		r.ScrollVelocity = &v
	}
	if r.TaskType != nil {
		taskType := strings.TrimSpace(*r.TaskType)
		if taskType == "" {
			r.TaskType = nil
		} else {
			r.TaskType = &taskType
		}
	}
}

// Validate memeriksa field dan durasi window.
func (r *WindowIngestRequest) Validate() error {
	v := utils.NewValidator()

	if r.WindowStart.IsZero() {
		v.Add("window_start", "wajib diisi (RFC3339)")
	}
	if r.WindowEnd.IsZero() {
		v.Add("window_end", "wajib diisi (RFC3339)")
	}

	if !r.WindowStart.IsZero() && !r.WindowEnd.IsZero() {
		duration := r.WindowEnd.Sub(r.WindowStart)
		switch {
		case duration <= 0:
			v.Add("window_end", "harus setelah window_start")
		case duration < WindowMinDuration:
			v.Add("window_end", "durasi minimal 1 menit")
		case duration > WindowMaxDuration:
			v.Add("window_end", "durasi maksimal 30 menit")
		}
	}

	if r.TypingWPM != nil && (*r.TypingWPM < 0 || *r.TypingWPM > 300) {
		v.Add("typing_wpm", "harus antara 0 dan 300")
	}
	if r.ErrorRate != nil && (*r.ErrorRate < 0 || *r.ErrorRate > 1) {
		v.Add("error_rate", "harus antara 0 dan 1")
	}
	if r.PauseMsMedian != nil && (*r.PauseMsMedian < 0 || *r.PauseMsMedian > 600000) {
		v.Add("pause_ms_median", "harus antara 0 dan 600000")
	}
	if r.TabLeaveCount < 0 || r.TabLeaveCount > 1000 {
		v.Add("tab_leave_count", "harus antara 0 dan 1000")
	}
	if r.IdleRatio != nil && (*r.IdleRatio < 0 || *r.IdleRatio > 1) {
		v.Add("idle_ratio", "harus antara 0 dan 1")
	}
	if r.ScrollVelocity != nil && (*r.ScrollVelocity < 0 || *r.ScrollVelocity > 20000) {
		v.Add("scroll_velocity", "harus antara 0 dan 20000")
	}
	if r.TaskType != nil {
		if utf8.RuneCountInString(*r.TaskType) > 50 {
			v.Add("task_type", "maksimal 50 karakter")
		} else {
			v.OneOf("task_type", *r.TaskType, TaskTypes...)
		}
	}

	return v.Err()
}

// WindowResponse adalah representasi feature window yang aman dikirim balik.
type WindowResponse struct {
	ID             int64      `json:"id"`
	SessionID      *uuid.UUID `json:"session_id,omitempty"`
	WindowStart    time.Time  `json:"window_start"`
	WindowEnd      time.Time  `json:"window_end"`
	HourOfDay      int16      `json:"hour_of_day"`
	TypingWPM      *float64   `json:"typing_wpm,omitempty"`
	ErrorRate      *float64   `json:"error_rate,omitempty"`
	PauseMsMedian  *int32     `json:"pause_ms_median,omitempty"`
	TabLeaveCount  int32      `json:"tab_leave_count"`
	IdleRatio      *float64   `json:"idle_ratio,omitempty"`
	ScrollVelocity *float64   `json:"scroll_velocity,omitempty"`
	TaskType       *string    `json:"task_type,omitempty"`
}

// FromFeatureWindow memetakan model FeatureWindow ke DTO.
func FromFeatureWindow(w *focus.FeatureWindow) WindowResponse {
	return WindowResponse{
		ID:             w.ID,
		SessionID:      w.SessionID,
		WindowStart:    w.WindowStart.UTC(),
		WindowEnd:      w.WindowEnd.UTC(),
		HourOfDay:      w.HourOfDay,
		TypingWPM:      w.TypingWPM,
		ErrorRate:      w.ErrorRate,
		PauseMsMedian:  w.PauseMsMedian,
		TabLeaveCount:  w.TabLeaveCount,
		IdleRatio:      w.IdleRatio,
		ScrollVelocity: w.ScrollVelocity,
		TaskType:       w.TaskType,
	}
}

func roundTo(v float64, decimals int) float64 {
	factor := math.Pow(10, float64(decimals))
	return math.Round(v*factor) / factor
}
