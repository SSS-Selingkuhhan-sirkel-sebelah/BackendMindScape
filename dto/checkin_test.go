package dto

import (
	"strings"
	"testing"
)

func int16Ptr(v int16) *int16       { return &v }
func float64Ptr(v float64) *float64 { return &v }
func stringPtr(v string) *string    { return &v }

func TestCheckinUpsertNormalize(t *testing.T) {
	req := CheckinUpsertRequest{
		CheckinDate: " 2026-12-11 ",
		Mood:        4,
		Energy:      int16Ptr(3),
		StressSelf:  int16Ptr(2),
		SleepHours:  float64Ptr(7.55),
		Note:        stringPtr("  hari ini tenang  "),
		Tags:        []string{" olahraga_ringan ", "olahraga_ringan", "", "tidur_cukup"},
	}
	req.Normalize()

	if req.CheckinDate != "2026-12-11" {
		t.Fatalf("checkin_date = %q", req.CheckinDate)
	}
	if req.Note == nil || *req.Note != "hari ini tenang" {
		t.Fatalf("note tidak di-trim: %+v", req.Note)
	}
	if req.SleepHours == nil || *req.SleepHours != 7.6 {
		t.Fatalf("sleep_hours = %v, want 7.6", req.SleepHours)
	}
	if len(req.Tags) != 2 || req.Tags[0] != "olahraga_ringan" || req.Tags[1] != "tidur_cukup" {
		t.Fatalf("tags tidak dinormalisasi: %v", req.Tags)
	}
	if err := req.Validate(); err != nil {
		t.Fatalf("request valid ditolak: %v", err)
	}
}

func TestCheckinUpsertNormalizeEmptyNote(t *testing.T) {
	req := CheckinUpsertRequest{Mood: 3, Note: stringPtr("   ")}
	req.Normalize()
	if req.Note != nil {
		t.Fatalf("note kosong harus menjadi nil, dapat %q", *req.Note)
	}
}

func TestCheckinUpsertValidateRanges(t *testing.T) {
	cases := map[string]CheckinUpsertRequest{
		"mood rendah":     {Mood: 0},
		"mood tinggi":     {Mood: 6},
		"energy rendah":   {Mood: 3, Energy: int16Ptr(0)},
		"energy tinggi":   {Mood: 3, Energy: int16Ptr(6)},
		"stress rendah":   {Mood: 3, StressSelf: int16Ptr(0)},
		"stress tinggi":   {Mood: 3, StressSelf: int16Ptr(6)},
		"sleep negatif":   {Mood: 3, SleepHours: float64Ptr(-0.1)},
		"sleep terlalu":   {Mood: 3, SleepHours: float64Ptr(24.1)},
		"tanggal invalid": {Mood: 3, CheckinDate: "2026-13-01"},
		"tanggal longgar": {Mood: 3, CheckinDate: "2026-1-1"},
	}
	for name, req := range cases {
		req.Normalize()
		if err := req.Validate(); err == nil {
			t.Errorf("%s: request invalid diterima", name)
		}
	}
}

func TestCheckinUpsertValidateLimits(t *testing.T) {
	tooManyTags := make([]string, 11)
	for i := range tooManyTags {
		tooManyTags[i] = "tag"
	}
	if err := (&CheckinUpsertRequest{Mood: 3, Tags: tooManyTags}).Validate(); err == nil {
		t.Fatal("11 tag harus ditolak")
	}

	longNote := strings.Repeat("a", 1001)
	if err := (&CheckinUpsertRequest{Mood: 3, Note: &longNote}).Validate(); err == nil {
		t.Fatal("note 1001 karakter harus ditolak")
	}
}

func TestCheckinUpsertValidateAcceptsOptional(t *testing.T) {
	req := CheckinUpsertRequest{Mood: 1}
	req.Normalize()
	if err := req.Validate(); err != nil {
		t.Fatalf("mood saja harus valid: %v", err)
	}
}
