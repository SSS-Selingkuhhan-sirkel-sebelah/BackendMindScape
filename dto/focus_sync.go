package dto

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ehanz12/BackendMindScape/services"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

const (
	FocusMaxTasksPerDay  = 100
	FocusTaskMaxTitleLen = 280
	FocusTaskMaxIDLen    = 100
	FocusNoteMaxRunes    = 10000
)

// FocusTaskItemPayload adalah satu item tugas pada PUT/GET /v1/focus/tasks.
type FocusTaskItemPayload struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Category string `json:"category"`
	Done     bool   `json:"done"`
	Position int    `json:"position"`
}

// FocusTasksPutRequest adalah body PUT /v1/focus/tasks.
type FocusTasksPutRequest struct {
	Date  string                 `json:"date"`
	Tasks []FocusTaskItemPayload `json:"tasks"`
}

func (r *FocusTasksPutRequest) Normalize() {
	r.Date = strings.TrimSpace(r.Date)
	for i := range r.Tasks {
		r.Tasks[i].ID = strings.TrimSpace(r.Tasks[i].ID)
		if r.Tasks[i].ID == "" {
			r.Tasks[i].ID = uuid.NewString()
		}
		r.Tasks[i].Title = strings.TrimSpace(r.Tasks[i].Title)
		cat := strings.ToLower(strings.TrimSpace(r.Tasks[i].Category))
		if cat == "" {
			cat = "ringan"
		}
		r.Tasks[i].Category = cat
	}
}

func (r *FocusTasksPutRequest) Validate() error {
	v := utils.NewValidator()
	v.Required("date", r.Date)
	if r.Date != "" {
		if _, err := time.Parse("2006-01-02", r.Date); err != nil {
			v.Add("date", "format harus YYYY-MM-DD")
		}
	}
	if r.Tasks == nil {
		v.Add("tasks", "wajib berupa array")
		return v.Err()
	}
	if len(r.Tasks) > FocusMaxTasksPerDay {
		v.Add("tasks", fmt.Sprintf("maksimal %d tugas per tanggal", FocusMaxTasksPerDay))
		return v.Err()
	}

	seenID := make(map[string]bool, len(r.Tasks))
	for i, item := range r.Tasks {
		fieldPrefix := fmt.Sprintf("tasks[%d]", i)
		if utf8.RuneCountInString(item.ID) < 1 || utf8.RuneCountInString(item.ID) > FocusTaskMaxIDLen {
			v.Add(fieldPrefix+".id", fmt.Sprintf("panjang harus antara 1 dan %d karakter", FocusTaskMaxIDLen))
		} else if seenID[item.ID] {
			v.Add(fieldPrefix+".id", "id tugas duplikat pada tanggal yang sama")
		} else {
			seenID[item.ID] = true
		}
		v.LenRange(fieldPrefix+".title", item.Title, 1, FocusTaskMaxTitleLen)
		v.OneOf(fieldPrefix+".category", item.Category, "berat", "sedang", "ringan")
		if item.Position < 0 || item.Position > 10000 {
			v.Add(fieldPrefix+".position", "harus bernilai antara 0 dan 10000")
		}
	}
	return v.Err()
}

// FocusTasksResponse adalah response GET/PUT /v1/focus/tasks.
type FocusTasksResponse struct {
	Date      string                 `json:"date"`
	Tasks     []FocusTaskItemPayload `json:"tasks"`
	UpdatedAt time.Time              `json:"updated_at"`
}

func FromFocusTasks(result *services.FocusTasksResult) FocusTasksResponse {
	items := make([]FocusTaskItemPayload, 0, len(result.Tasks))
	for _, t := range result.Tasks {
		items = append(items, FocusTaskItemPayload{
			ID:       t.ID,
			Title:    t.Title,
			Category: t.Category,
			Done:     t.Done,
			Position: t.Position,
		})
	}
	return FocusTasksResponse{
		Date:      result.Date.Format("2006-01-02"),
		Tasks:     items,
		UpdatedAt: result.UpdatedAt.UTC(),
	}
}

// FocusNotePutRequest adalah body PUT /v1/focus/notes.
type FocusNotePutRequest struct {
	Date      string  `json:"date"`
	Note      string  `json:"note"`
	SessionID *string `json:"session_id"`
}

func (r *FocusNotePutRequest) Normalize() {
	r.Date = strings.TrimSpace(r.Date)
	r.Note = strings.ReplaceAll(r.Note, "\x00", "")
	if r.SessionID != nil {
		trimmed := strings.TrimSpace(*r.SessionID)
		if trimmed == "" {
			r.SessionID = nil
		} else {
			r.SessionID = &trimmed
		}
	}
}

func (r *FocusNotePutRequest) Validate() error {
	v := utils.NewValidator()
	v.Required("date", r.Date)
	if r.Date != "" {
		if _, err := time.Parse("2006-01-02", r.Date); err != nil {
			v.Add("date", "format harus YYYY-MM-DD")
		}
	}
	if utf8.RuneCountInString(r.Note) > FocusNoteMaxRunes {
		v.Add("note", fmt.Sprintf("maksimal %d karakter", FocusNoteMaxRunes))
	}
	if r.SessionID != nil {
		if parsed, err := uuid.Parse(*r.SessionID); err != nil || parsed == uuid.Nil {
			v.Add("session_id", "format UUID tidak valid")
		}
	}
	return v.Err()
}

// FocusNoteResponse adalah response GET/PUT /v1/focus/notes.
type FocusNoteResponse struct {
	Date          string     `json:"date"`
	Note          string     `json:"note"`
	SessionID     *string    `json:"session_id"`
	Encrypted     bool       `json:"encrypted"`
	RetentionDays int        `json:"retention_days"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

func FromFocusNote(result *services.FocusNoteResult) FocusNoteResponse {
	out := FocusNoteResponse{
		Date:          result.Date.Format("2006-01-02"),
		Note:          result.Note,
		Encrypted:     true,
		RetentionDays: services.FocusNoteRetentionDays,
	}
	if result.SessionID != nil {
		s := result.SessionID.String()
		out.SessionID = &s
	}
	if result.ExpiresAt != nil {
		t := result.ExpiresAt.UTC()
		out.ExpiresAt = &t
	}
	if result.UpdatedAt != nil {
		t := result.UpdatedAt.UTC()
		out.UpdatedAt = &t
	}
	return out
}
