package dto

import (
	"testing"
	"time"
)

func int32Ptr(v int32) *int32 { return &v }

func validWindowRequest() WindowIngestRequest {
	start := time.Date(2026, 12, 11, 9, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	return WindowIngestRequest{
		WindowStart:    start,
		WindowEnd:      start.Add(5 * time.Minute),
		TypingWPM:      float64Ptr(55.126),
		ErrorRate:      float64Ptr(0.04123),
		PauseMsMedian:  int32Ptr(320),
		TabLeaveCount:  2,
		IdleRatio:      float64Ptr(0.12345),
		ScrollVelocity: float64Ptr(150.987),
		TaskType:       stringPtr("deep_work"),
	}
}

func TestWindowIngestNormalize(t *testing.T) {
	req := validWindowRequest()
	req.Normalize()

	if req.WindowStart.Location() != time.UTC || req.WindowEnd.Location() != time.UTC {
		t.Fatal("waktu harus dinormalisasi ke UTC")
	}
	if req.TypingWPM == nil || *req.TypingWPM != 55.13 {
		t.Fatalf("typing_wpm = %v, want 55.13", req.TypingWPM)
	}
	if req.ErrorRate == nil || *req.ErrorRate != 0.0412 {
		t.Fatalf("error_rate = %v, want 0.0412", req.ErrorRate)
	}
	if req.IdleRatio == nil || *req.IdleRatio != 0.1235 {
		t.Fatalf("idle_ratio = %v, want 0.1235", req.IdleRatio)
	}
	if req.ScrollVelocity == nil || *req.ScrollVelocity != 150.99 {
		t.Fatalf("scroll_velocity = %v, want 150.99", req.ScrollVelocity)
	}
	if err := req.Validate(); err != nil {
		t.Fatalf("request valid ditolak: %v", err)
	}
}

func TestWindowIngestNormalizeEmptyTaskType(t *testing.T) {
	req := validWindowRequest()
	req.TaskType = stringPtr("   ")
	req.Normalize()
	if req.TaskType != nil {
		t.Fatalf("task_type kosong harus nil, dapat %q", *req.TaskType)
	}
}

func TestWindowIngestNormalizeTruncatesSubsecond(t *testing.T) {
	start := time.Date(2026, 12, 11, 9, 0, 0, 987654321, time.UTC)
	end := time.Date(2026, 12, 11, 9, 5, 0, 123456789, time.UTC)
	req := WindowIngestRequest{
		WindowStart: start,
		WindowEnd:   end,
	}
	req.Normalize()

	if req.WindowStart.Nanosecond() != 0 || req.WindowEnd.Nanosecond() != 0 {
		t.Fatalf("timestamp harus dipotong ke detik: %v / %v", req.WindowStart, req.WindowEnd)
	}
	if req.WindowEnd.Sub(req.WindowStart) != 5*time.Minute {
		t.Fatalf("durasi = %v, want 5m", req.WindowEnd.Sub(req.WindowStart))
	}
	if err := req.Validate(); err != nil {
		t.Fatalf("request valid ditolak: %v", err)
	}
}

func TestWindowIngestValidateTimes(t *testing.T) {
	start := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)

	cases := map[string]WindowIngestRequest{
		"start kosong":      {},
		"end kosong":        {WindowStart: start},
		"end sebelum start": {WindowStart: start, WindowEnd: start.Add(-time.Minute)},
		"end sama start":    {WindowStart: start, WindowEnd: start},
		"terlalu pendek":    {WindowStart: start, WindowEnd: start.Add(30 * time.Second)},
		"terlalu panjang":   {WindowStart: start, WindowEnd: start.Add(31 * time.Minute)},
	}
	for name, req := range cases {
		if err := req.Validate(); err == nil {
			t.Errorf("%s: request invalid diterima", name)
		}
	}
}

func TestWindowIngestValidateRanges(t *testing.T) {
	cases := map[string]func(*WindowIngestRequest){
		"typing rendah":    func(r *WindowIngestRequest) { r.TypingWPM = float64Ptr(-1) },
		"typing tinggi":    func(r *WindowIngestRequest) { r.TypingWPM = float64Ptr(301) },
		"error negatif":    func(r *WindowIngestRequest) { r.ErrorRate = float64Ptr(-0.1) },
		"error tinggi":     func(r *WindowIngestRequest) { r.ErrorRate = float64Ptr(1.1) },
		"pause negatif":    func(r *WindowIngestRequest) { r.PauseMsMedian = int32Ptr(-1) },
		"pause tinggi":     func(r *WindowIngestRequest) { r.PauseMsMedian = int32Ptr(600001) },
		"tab negatif":      func(r *WindowIngestRequest) { r.TabLeaveCount = -1 },
		"tab tinggi":       func(r *WindowIngestRequest) { r.TabLeaveCount = 1001 },
		"idle negatif":     func(r *WindowIngestRequest) { r.IdleRatio = float64Ptr(-0.1) },
		"idle tinggi":      func(r *WindowIngestRequest) { r.IdleRatio = float64Ptr(1.1) },
		"scroll negatif":   func(r *WindowIngestRequest) { r.ScrollVelocity = float64Ptr(-1) },
		"scroll tinggi":    func(r *WindowIngestRequest) { r.ScrollVelocity = float64Ptr(20001) },
		"task tak dikenal": func(r *WindowIngestRequest) { r.TaskType = stringPtr("belanja") },
	}
	for name, mutate := range cases {
		req := validWindowRequest()
		mutate(&req)
		req.Normalize()
		if err := req.Validate(); err == nil {
			t.Errorf("%s: request invalid diterima", name)
		}
	}
}
