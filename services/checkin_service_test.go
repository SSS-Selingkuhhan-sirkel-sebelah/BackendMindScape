package services

import (
	"testing"
	"time"
)

func TestLocalDateUsesUserTimezone(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}

	// 2026-12-11 18:30 UTC = 2026-12-12 01:30 WIB.
	now := time.Date(2026, 12, 11, 18, 30, 0, 0, time.UTC)
	got := localDate(now, loc)
	if want := "2026-12-12"; got.Format("2006-01-02") != want {
		t.Fatalf("localDate = %s, want %s", got.Format("2006-01-02"), want)
	}
	if got.Location() != time.UTC {
		t.Fatal("localDate harus mengembalikan UTC midnight")
	}
}

func TestResolveCheckinDate(t *testing.T) {
	today := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

	got, err := resolveCheckinDate("", today)
	if err != nil || !got.Equal(today) {
		t.Fatalf("tanggal kosong = %v, %v", got, err)
	}

	got, err = resolveCheckinDate("2026-12-01", today)
	if err != nil || got.Format("2006-01-02") != "2026-12-01" {
		t.Fatalf("tanggal eksplisit = %v, %v", got, err)
	}

	for _, bad := range []string{"2026-1-1", "2026-13-01", "11-12-2026", "2026-12-11T00:00:00Z"} {
		if _, err := resolveCheckinDate(bad, today); err == nil {
			t.Errorf("tanggal %q seharusnya ditolak", bad)
		}
	}
}

func TestParseDateParam(t *testing.T) {
	if _, err := parseDateParam("from", "2026-12-01"); err != nil {
		t.Fatalf("tanggal valid ditolak: %v", err)
	}
	if _, err := parseDateParam("from", "bukan-tanggal"); err == nil {
		t.Fatal("tanggal invalid harus ditolak")
	}
}

func TestLocationOrDefault(t *testing.T) {
	if loc := locationOrDefault("Asia/Jakarta"); loc.String() != "Asia/Jakarta" {
		t.Fatalf("loc = %s", loc)
	}
	if loc := locationOrDefault("Bukan/Zona"); loc.String() != "Asia/Jakarta" {
		t.Fatalf("fallback loc = %s", loc)
	}
}
