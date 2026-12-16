package dto

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ehanz12/BackendMindScape/services"
)

func TestFocusTasksPutRequestValidate(t *testing.T) {
	valid := FocusTasksPutRequest{
		Date: "2026-12-16",
		Tasks: []FocusTaskItemPayload{
			{ID: "uuid-client", Title: " Rangkum bab 4 ", Category: "BERAT", Done: false, Position: 0},
			{ID: "uuid-client-2", Title: "Latihan soal", Category: "", Done: true, Position: 1},
		},
	}
	valid.Normalize()
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid request ditolak: %v", err)
	}
	if valid.Tasks[0].Category != "berat" || valid.Tasks[1].Category != "ringan" {
		t.Fatalf("normalisasi kategori salah: %+v", valid.Tasks)
	}

	// Empty array diizinkan (full replace mengosongkan tanggal itu).
	empty := FocusTasksPutRequest{Date: "2026-12-16", Tasks: []FocusTaskItemPayload{}}
	empty.Normalize()
	if err := empty.Validate(); err != nil {
		t.Fatalf("empty tasks array seharusnya valid: %v", err)
	}

	// ID duplikat pada satu tanggal harus ditolak.
	dup := FocusTasksPutRequest{
		Date: "2026-12-16",
		Tasks: []FocusTaskItemPayload{
			{ID: "sama", Title: "Satu", Category: "ringan"},
			{ID: "sama", Title: "Dua", Category: "sedang"},
		},
	}
	dup.Normalize()
	if err := dup.Validate(); err == nil {
		t.Fatal("id tugas duplikat harus ditolak")
	}

	// Kategori tidak dikenal harus ditolak.
	badCat := FocusTasksPutRequest{
		Date: "2026-12-16",
		Tasks: []FocusTaskItemPayload{
			{ID: "t-1", Title: "Satu", Category: "ekstrem"},
		},
	}
	badCat.Normalize()
	if err := badCat.Validate(); err == nil {
		t.Fatal("kategori tidak dikenal harus ditolak")
	}
}

func TestFocusNotePutRequestValidateAndJSON(t *testing.T) {
	req := FocusNotePutRequest{
		Date:      "2026-12-16",
		Note:      "Catatan refleksi belajar\nBaris kedua",
		SessionID: nil,
	}
	req.Normalize()
	if err := req.Validate(); err != nil {
		t.Fatalf("note valid ditolak: %v", err)
	}

	badSession := "bukan-uuid"
	bad := FocusNotePutRequest{Date: "2026-12-16", Note: "isi", SessionID: &badSession}
	bad.Normalize()
	if err := bad.Validate(); err == nil {
		t.Fatal("session_id invalid harus ditolak")
	}

	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	resp := FromFocusNote(&services.FocusNoteResult{
		Date:      now,
		Note:      "isi catatan",
		SessionID: nil,
		UpdatedAt: &now,
	})
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"session_id":null`) {
		t.Fatalf("response harus menyertakan session_id:null sesuai kontrak FE: %s", raw)
	}
}

func TestFocusDNAAcceptedScheduleValidate(t *testing.T) {
	// Mendukung en-dash (–) maupun tanda hubung biasa (-).
	valid := FocusDNAAcceptedSchedulePutRequest{
		Date:          "2026-12-16",
		AcceptedSlots: []string{"09:00–11:30", "14:00-15:30"},
	}
	valid.Normalize()
	if err := valid.Validate(); err != nil {
		t.Fatalf("accepted_slots valid ditolak: %v", err)
	}

	invalidCases := [][]string{
		{"11:30–09:00"},
		{"09:00–09:00"},
		{"25:00–26:00"},
		{"pagi–siang"},
	}
	for _, slots := range invalidCases {
		bad := FocusDNAAcceptedSchedulePutRequest{Date: "2026-12-16", AcceptedSlots: slots}
		bad.Normalize()
		if err := bad.Validate(); err == nil {
			t.Fatalf("slot invalid %v harus ditolak", slots)
		}
	}
}

func TestSignalsIncludesFocusNotes(t *testing.T) {
	if !IsValidSignal("focus_notes") {
		t.Fatal("focus_notes harus terdaftar pada dto.Signals untuk Pusat Privasi")
	}
}
