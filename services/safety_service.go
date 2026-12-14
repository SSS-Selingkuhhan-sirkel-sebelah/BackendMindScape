package services

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/models/coach"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// Aturan safety net F8. Semua pemicu deterministik; tidak ada LLM pada jalur
// ini.
const (
	safetyMoodStreakMinDays = 3
	safetyLowMoodMax        = int16(2)
	safetyMoodLookbackDays  = 7

	safetyStressWindowDays = 30
	safetyStressMinDays    = 7
	safetyStressPercentile = 90

	safetyTriggerManual = "manual_button"
	safetyTriggerMood   = "mood_streak"

	safetyMoodRuleName = "mood_streak_3d_stress_p90"
)

// SafetyInput adalah input evaluasi status safety.
type SafetyInput struct {
	UserID   uuid.UUID
	Timezone string
}

// SafetyHelpInput adalah input tombol "Saya butuh bantuan".
type SafetyHelpInput struct {
	UserID   uuid.UUID
	Timezone string
	Trigger  string
}

// SafetyEvidence menjelaskan mengapa mood_streak aktif. Hanya berisi angka dan
// tanggal; tidak pernah memuat catatan atau teks pengguna.
type SafetyEvidence struct {
	Active                 bool
	ConsecutiveLowMoodDays int
	MoodMax                int16
	MinMoodDays            int
	LowMoodDates           []string
	Moods                  []int16
	ReferenceDate          string
	StressScore            *float64
	StressP90              *float64
	StressWindowDays       int
	StressDataDays         int
	MinStressDays          int
}

// SafetyHelp adalah isi layar bantuan yang selalu tersedia.
type SafetyHelp struct {
	Title      string
	Message    string
	Resources  []HelpResource
	BypassLLM  bool
	Disclaimer string
}

// SafetyStatus adalah hasil evaluasi safety net. Active=true berarti layar
// bantuan harus ditampilkan dan quests berhenti.
type SafetyStatus struct {
	Active       bool
	PausedQuests bool
	Trigger      *string
	Severity     *string
	EventID      *uuid.UUID
	Acknowledged bool
	Help         SafetyHelp
	Evidence     *SafetyEvidence
	GeneratedAt  time.Time
	Disclaimer   string
}

// SafetyAckResult adalah hasil acknowledge satu safety event.
type SafetyAckResult struct {
	EventID        uuid.UUID
	AcknowledgedAt time.Time
	Active         bool
	PausedQuests   bool
}

// SafetyService mengevaluasi pemicu rule-based dan menyimpan audit event.
type SafetyService struct {
	repo     *repositories.SafetyRepository
	checkins *repositories.CheckinRepository
	analysis *repositories.AnalysisRepository
}

func NewSafetyService(
	repo *repositories.SafetyRepository,
	checkins *repositories.CheckinRepository,
	analysis *repositories.AnalysisRepository,
) *SafetyService {
	return &SafetyService{repo: repo, checkins: checkins, analysis: analysis}
}

// Status mengembalikan kondisi safety saat ini. Event mood_streak dibuat
// maksimal sekali per hari referensi; event manual/keyword tetap aktif sampai
// diakui user.
func (s *SafetyService) Status(ctx context.Context, in SafetyInput) (*SafetyStatus, error) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	loc := locationOrDefault(in.Timezone)

	evidence, err := s.evaluateMoodStreak(ctx, in, now, loc)
	if err != nil {
		return nil, err
	}

	latest, err := s.repo.LatestUnacknowledged(ctx, in.UserID)
	if err != nil {
		return nil, utils.Internal(err)
	}
	active := latest
	if active == nil && evidence != nil && evidence.Active {
		event, err := s.ensureMoodEvent(ctx, in.UserID, evidence, now, loc)
		if err != nil {
			return nil, utils.Internal(err)
		}
		if event != nil && event.AcknowledgedAt == nil {
			active = event
		}
	}

	return buildSafetyStatus(active, evidence, now), nil
}

// Help menjalankan tombol bantuan manual atau memverifikasi pemicu mood_streak
// di server. Klien tidak boleh menentukan sendiri bahwa mood_streak aktif.
func (s *SafetyService) Help(ctx context.Context, in SafetyHelpInput) (*SafetyStatus, error) {
	trigger := strings.TrimSpace(in.Trigger)
	if trigger == "" {
		trigger = safetyTriggerManual
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	switch trigger {
	case safetyTriggerManual:
		event := &coach.SafetyEvent{
			ID:          uuid.New(),
			UserID:      in.UserID,
			TriggerType: coach.SafetyTriggerManualButton,
			Severity:    coach.SafetySeverityWaspada,
			HelpShownAt: now,
		}
		if err := s.repo.Create(ctx, event); err != nil {
			return nil, utils.Internal(err)
		}
	case safetyTriggerMood:
		loc := locationOrDefault(in.Timezone)
		evidence, err := s.evaluateMoodStreak(ctx, SafetyInput{
			UserID:   in.UserID,
			Timezone: in.Timezone,
		}, now, loc)
		if err != nil {
			return nil, err
		}
		if evidence == nil || !evidence.Active {
			return nil, utils.Conflict("SAFETY_NOT_ACTIVE",
				"Pemicu mood_streak belum aktif menurut data server")
		}
	default:
		return nil, utils.BadRequest(utils.CodeValidation,
			"trigger harus manual_button atau mood_streak")
	}

	return s.Status(ctx, SafetyInput{UserID: in.UserID, Timezone: in.Timezone})
}

// RecordKeyword mencatat pemicu kata kunci krisis. Hanya nama aturan yang
// disimpan di matched_rule; teks asli pengguna tidak pernah masuk database.
func (s *SafetyService) RecordKeyword(
	ctx context.Context,
	userID uuid.UUID,
	rule string,
) (*coach.SafetyEvent, error) {
	rule = strings.TrimSpace(rule)
	if rule == "" {
		rule = "crisis_keyword"
	}
	event := &coach.SafetyEvent{
		ID:          uuid.New(),
		UserID:      userID,
		TriggerType: coach.SafetyTriggerKeyword,
		MatchedRule: &rule,
		Severity:    coach.SafetySeverityTinggi,
		HelpShownAt: time.Now().UTC().Truncate(time.Microsecond),
	}
	if err := s.repo.Create(ctx, event); err != nil {
		return nil, err
	}
	return event, nil
}

// Acknowledge menandai layar bantuan sudah dibaca. Event milik user lain
// menghasilkan 404.
func (s *SafetyService) Acknowledge(
	ctx context.Context,
	userID, eventID uuid.UUID,
) (*SafetyAckResult, error) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	event, err := s.repo.Acknowledge(ctx, userID, eventID, now)
	if err != nil {
		return nil, utils.Internal(err)
	}
	if event == nil {
		return nil, utils.NotFound("Safety event tidak ditemukan")
	}

	latest, err := s.repo.LatestUnacknowledged(ctx, userID)
	if err != nil {
		return nil, utils.Internal(err)
	}
	ackAt := now
	if event.AcknowledgedAt != nil {
		ackAt = event.AcknowledgedAt.UTC()
	}
	return &SafetyAckResult{
		EventID:        event.ID,
		AcknowledgedAt: ackAt,
		Active:         latest != nil,
		PausedQuests:   latest != nil,
	}, nil
}

// evaluateMoodStreak memeriksa mood rendah beruntun dan stres di atas p90
// pribadi. Minimum 7 hari stres agar persentil tidak dibentuk dari 3-4 titik.
func (s *SafetyService) evaluateMoodStreak(
	ctx context.Context,
	in SafetyInput,
	now time.Time,
	loc *time.Location,
) (*SafetyEvidence, error) {
	today := localDate(now, loc)
	from := today.AddDate(0, 0, -(safetyMoodLookbackDays - 1))
	rows, err := s.checkins.ListByRange(ctx, in.UserID, from, today)
	if err != nil {
		return nil, utils.Internal(err)
	}

	dates, moods, end, ok := findLowMoodStreak(rows, today)
	if !ok {
		return nil, nil
	}

	evidence := &SafetyEvidence{
		ConsecutiveLowMoodDays: len(dates),
		MoodMax:                safetyLowMoodMax,
		MinMoodDays:            safetyMoodStreakMinDays,
		LowMoodDates:           make([]string, 0, len(dates)),
		Moods:                  moods,
		ReferenceDate:          end.Format("2006-01-02"),
		StressWindowDays:       safetyStressWindowDays,
		MinStressDays:          safetyStressMinDays,
	}
	for _, date := range dates {
		evidence.LowMoodDates = append(evidence.LowMoodDates, date.Format("2006-01-02"))
	}

	stressFrom := end.AddDate(0, 0, -(safetyStressWindowDays - 1))
	summaries, err := s.analysis.ListSummaries(ctx, in.UserID, stressFrom, end)
	if err != nil {
		return nil, utils.Internal(err)
	}
	values := make([]float64, 0, len(summaries))
	var reference *float64
	for i := range summaries {
		row := summaries[i]
		if row.StressScore == nil {
			continue
		}
		values = append(values, *row.StressScore)
		if row.SummaryDate.Format("2006-01-02") == evidence.ReferenceDate {
			value := *row.StressScore
			reference = &value
		}
	}
	evidence.StressDataDays = len(values)
	if reference != nil {
		evidence.StressScore = reference
	}
	if len(values) < safetyStressMinDays || reference == nil {
		return evidence, nil
	}
	p90, ok := percentileNearestRank(values, safetyStressPercentile)
	if !ok {
		return evidence, nil
	}
	evidence.StressP90 = &p90
	evidence.Active = *reference >= p90-1e-9
	return evidence, nil
}

// ensureMoodEvent membuat event mood_streak sekali per hari referensi. Event
// yang sudah diakui pada hari itu tidak dibuat ulang.
func (s *SafetyService) ensureMoodEvent(
	ctx context.Context,
	userID uuid.UUID,
	evidence *SafetyEvidence,
	now time.Time,
	loc *time.Location,
) (*coach.SafetyEvent, error) {
	reference, err := time.Parse("2006-01-02", evidence.ReferenceDate)
	if err != nil {
		return nil, utils.Internal(err)
	}
	from := localMidnightUTC(reference, loc)
	to := from.AddDate(0, 0, 1)

	existing, err := s.repo.FindByTriggerForDay(
		ctx, userID, coach.SafetyTriggerMoodStreak, from, to)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	rule := safetyMoodRuleName
	event := &coach.SafetyEvent{
		ID:          uuid.New(),
		UserID:      userID,
		TriggerType: coach.SafetyTriggerMoodStreak,
		MatchedRule: &rule,
		Severity:    coach.SafetySeverityWaspada,
		HelpShownAt: now,
	}
	if err := s.repo.Create(ctx, event); err != nil {
		return nil, err
	}
	return event, nil
}

func buildSafetyStatus(
	event *coach.SafetyEvent,
	evidence *SafetyEvidence,
	now time.Time,
) *SafetyStatus {
	status := &SafetyStatus{
		Active:       event != nil,
		PausedQuests: event != nil,
		Help: SafetyHelp{
			Title:      SafetyHelpTitleIdle,
			Message:    SafetyHelpMessageIdle(),
			Resources:  DefaultHelpResources(),
			BypassLLM:  true,
			Disclaimer: SafetyDisclaimer,
		},
		GeneratedAt: now,
		Disclaimer:  SafetyDisclaimer,
	}
	if event != nil {
		trigger := string(event.TriggerType)
		severity := string(event.Severity)
		id := event.ID
		status.Trigger = &trigger
		status.Severity = &severity
		status.EventID = &id
		status.Acknowledged = event.AcknowledgedAt != nil
		status.Help.Title = SafetyHelpTitleActive
		status.Help.Message = SafetyHelpMessageActive()
	}
	// Evidence hanya dilampirkan saat event mood_streak yang sedang aktif.
	// Setelah diakui, layar bantuan disembunyikan sehingga evidence lama tidak
	// perlu ditampilkan lagi.
	if evidence != nil && evidence.Active && event != nil &&
		event.TriggerType == coach.SafetyTriggerMoodStreak {
		status.Evidence = evidence
	}
	return status
}

// findLowMoodStreak mencari mood rendah beruntun yang berakhir hari ini atau
// kemarin. Mengembalikan tanggal kronologis dan mood yang sesuai.
func findLowMoodStreak(
	rows []checkins.Checkin,
	today time.Time,
) ([]time.Time, []int16, time.Time, bool) {
	byDate := make(map[string]checkins.Checkin, len(rows))
	for _, row := range rows {
		byDate[row.CheckinDate.Format("2006-01-02")] = row
	}

	end := today
	current, ok := byDate[end.Format("2006-01-02")]
	if !ok || current.Mood > safetyLowMoodMax {
		end = today.AddDate(0, 0, -1)
		current, ok = byDate[end.Format("2006-01-02")]
		if !ok || current.Mood > safetyLowMoodMax {
			return nil, nil, time.Time{}, false
		}
	}

	dates := make([]time.Time, 0, safetyMoodLookbackDays)
	moods := make([]int16, 0, safetyMoodLookbackDays)
	for day := end; ; day = day.AddDate(0, 0, -1) {
		row, ok := byDate[day.Format("2006-01-02")]
		if !ok || row.Mood > safetyLowMoodMax {
			break
		}
		dates = append(dates, day)
		moods = append(moods, row.Mood)
		if len(dates) >= safetyMoodLookbackDays {
			break
		}
	}
	if len(dates) < safetyMoodStreakMinDays {
		return nil, nil, time.Time{}, false
	}

	// Balik agar kronologis (paling lama -> terbaru) dan mudah dibaca.
	for i, j := 0, len(dates)-1; i < j; i, j = i+1, j-1 {
		dates[i], dates[j] = dates[j], dates[i]
		moods[i], moods[j] = moods[j], moods[i]
	}
	return dates, moods, end, true
}

// percentileNearestRank memakai nearest-rank (rank = ceil(p/100 * n)).
func percentileNearestRank(values []float64, p float64) (float64, bool) {
	if len(values) == 0 || p <= 0 {
		return 0, false
	}
	if p > 100 {
		p = 100
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	rank := int(math.Ceil(p / 100 * float64(len(sorted))))
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1], true
}
