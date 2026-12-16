package services

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/insights"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// FocusDNADisclaimer selalu disertakan agar pola ritme tidak dibaca sebagai
// diagnosis atau penilaian klinis.
const FocusDNADisclaimer = "Bukan diagnosis medis. Focus DNA adalah pola ritme dari data perilaku agregat, bukan penilaian klinis."

const focusDNAMethodText = "K-Means deterministik pada profil jam; k 2–4 dipilih lewat silhouette; skor fokus relatif terhadap jam lain milikmu."

// FocusDNAInput adalah input GET /v1/focus-dna.
type FocusDNAInput struct {
	UserID   uuid.UUID
	Timezone string
	IsDemo   bool
}

// FocusDNAClusterResult adalah satu klaster jam yang aman ditampilkan.
type FocusDNAClusterResult struct {
	Label           ml.FocusClusterLabel
	Hours           []int16
	AvgFocusScore   float64
	AvgFocusMinutes float64
	MemberCount     int
	WindowCount     int
	Features        map[string]float64
}

// FocusDNAScheduleBlock adalah satu blok jadwal usulan.
type FocusDNAScheduleBlock struct {
	Start        string
	End          string
	TaskType     string
	Difficulty   string
	Title        string
	ClusterLabel ml.FocusClusterLabel
	Reason       string
}

// FocusDNAScheduleResult adalah jadwal harian yang diturunkan dari klaster.
type FocusDNAScheduleResult struct {
	ForDate time.Time
	Rule    string
	Note    string
	Blocks  []FocusDNAScheduleBlock
}

// FocusDNAResult adalah payload lengkap Focus DNA.
type FocusDNAResult struct {
	Status              string
	Reason              string
	ForDate             time.Time
	Timezone            string
	DataLabel           string
	ActiveDays          int
	MinActiveDays       int
	DaysNeeded          int
	DistinctHours       int
	K                   int
	Silhouette          *float64
	Quality             string
	ComputedAt          *time.Time
	GoldenHours         []int16
	StableHours         []int16
	SluggishHours       []int16
	OptimalFocusMinutes *int
	DurationSource      string
	Clusters            []FocusDNAClusterResult
	Schedule            *FocusDNAScheduleResult
	FeaturesUsed        []string
	Method              string
	Disclaimer          string
}

// FocusDNAAcceptedScheduleGetInput adalah input GET /v1/focus-dna/schedule.
type FocusDNAAcceptedScheduleGetInput struct {
	UserID   uuid.UUID
	Timezone string
	Date     string
}

// FocusDNAAcceptedSchedulePutInput adalah input PUT /v1/focus-dna/schedule.
type FocusDNAAcceptedSchedulePutInput struct {
	UserID        uuid.UUID
	Timezone      string
	Date          string
	AcceptedSlots []string
}

// FocusDNAAcceptedScheduleResult adalah payload accepted schedule Focus DNA.
type FocusDNAAcceptedScheduleResult struct {
	Date          time.Time
	Status        string
	AcceptedSlots []string
	UpdatedAt     *time.Time
}

// FocusDNAService menghitung dan menyajikan Focus DNA (F9).
type FocusDNAService struct {
	repo     *repositories.FocusDNARepository
	consents *repositories.ConsentRepository
}

func NewFocusDNAService(repo *repositories.FocusDNARepository, consents *repositories.ConsentRepository) *FocusDNAService {
	return &FocusDNAService{repo: repo, consents: consents}
}

// Get mengembalikan snapshot Focus DNA. Snapshot dihitung ulang hanya bila
// belum ada, data window berubah, consent berubah, atau snapshot lama masih
// sintetis (mis. dari seeder demo).
func (s *FocusDNAService) Get(ctx context.Context, in FocusDNAInput) (*FocusDNAResult, error) {
	loc := locationOrDefault(in.Timezone)
	now := time.Now()

	mask, err := loadConsentMask(ctx, s.consents, in.UserID)
	if err != nil {
		return nil, err
	}

	clusters, err := s.repo.CurrentClusters(ctx, in.UserID)
	if err != nil {
		return nil, utils.Internal(err)
	}

	refresh, err := s.needsRefresh(ctx, in.UserID, clusters, now, loc)
	if err != nil {
		return nil, err
	}

	if refresh {
		result, rows, err := s.compute(ctx, in, loc, mask, now)
		if err != nil {
			return nil, err
		}

		if result.Status == focusDNAStatusReady {
			if err := s.repo.ReplaceCurrent(ctx, in.UserID, rows); err != nil {
				return nil, utils.Internal(err)
			}
			return result, nil
		}

		// Jangan biarkan snapshot lama tetap tampil saat data tidak lagi cukup.
		if len(clusters) > 0 {
			if err := s.repo.ReplaceCurrent(ctx, in.UserID, nil); err != nil {
				return nil, utils.Internal(err)
			}
		}
		return result, nil
	}

	return s.fromStored(clusters, loc, now, in.IsDemo)
}

func (s *FocusDNAService) resolveScheduleDate(rawDate, timezone string) (time.Time, error) {
	trimmed := strings.TrimSpace(rawDate)
	if trimmed == "" {
		loc := locationOrDefault(timezone)
		return localDate(time.Now().UTC(), loc), nil
	}
	parsed, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return time.Time{}, utils.BadRequest(utils.CodeValidation, "Parameter date harus berformat YYYY-MM-DD")
	}
	return dateOnlyUTC(parsed), nil
}

// GetAcceptedSchedule membaca slot jadwal Focus DNA yang diterima user pada satu tanggal.
func (s *FocusDNAService) GetAcceptedSchedule(
	ctx context.Context,
	in FocusDNAAcceptedScheduleGetInput,
) (*FocusDNAAcceptedScheduleResult, error) {
	if _, err := loadConsentMask(ctx, s.consents, in.UserID); err != nil {
		return nil, err
	}
	forDate, err := s.resolveScheduleDate(in.Date, in.Timezone)
	if err != nil {
		return nil, err
	}

	row, err := s.repo.GetAcceptedSchedule(ctx, in.UserID, forDate)
	if err != nil {
		return nil, utils.Internal(err)
	}
	if row == nil {
		return &FocusDNAAcceptedScheduleResult{
			Date:          forDate,
			Status:        "none",
			AcceptedSlots: []string{},
		}, nil
	}

	var slots []string
	if len(row.AcceptedSlots) > 0 {
		if err := json.Unmarshal(row.AcceptedSlots, &slots); err != nil {
			slots = []string{}
		}
	}
	if slots == nil {
		slots = []string{}
	}
	updatedAt := row.UpdatedAt.UTC()
	return &FocusDNAAcceptedScheduleResult{
		Date:          forDate,
		Status:        string(row.Status),
		AcceptedSlots: slots,
		UpdatedAt:     &updatedAt,
	}, nil
}

// PutAcceptedSchedule menyimpan daftar slot jadwal Focus DNA yang disetujui user.
func (s *FocusDNAService) PutAcceptedSchedule(
	ctx context.Context,
	in FocusDNAAcceptedSchedulePutInput,
) (*FocusDNAAcceptedScheduleResult, error) {
	if _, err := loadConsentMask(ctx, s.consents, in.UserID); err != nil {
		return nil, err
	}
	forDate, err := s.resolveScheduleDate(in.Date, in.Timezone)
	if err != nil {
		return nil, err
	}

	slots := make([]string, 0, len(in.AcceptedSlots))
	seen := make(map[string]bool, len(in.AcceptedSlots))
	for _, slot := range in.AcceptedSlots {
		trimmed := strings.TrimSpace(slot)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		slots = append(slots, trimmed)
	}

	rawSlots, err := json.Marshal(slots)
	if err != nil {
		return nil, utils.Internal(err)
	}

	status := insights.ScheduleStatusAccepted
	if len(slots) == 0 {
		status = insights.ScheduleStatusDismissed
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	row := &insights.ScheduleSuggestion{
		ID:            uuid.New(),
		UserID:        in.UserID,
		ForDate:       forDate,
		Status:        status,
		AcceptedSlots: rawSlots,
		GeneratedAt:   now,
		RespondedAt:   &now,
		UpdatedAt:     now,
	}
	if err := s.repo.UpsertAcceptedSchedule(ctx, row); err != nil {
		return nil, utils.Internal(err)
	}

	return &FocusDNAAcceptedScheduleResult{
		Date:          forDate,
		Status:        string(status),
		AcceptedSlots: slots,
		UpdatedAt:     &now,
	}, nil
}

const (
	focusDNAStatusReady        = "siap"
	focusDNAStatusInsufficient = "belum_cukup_data"
	focusDNAStatusNoData       = "belum_ada_data"

	focusDNASessionDays = 90
)

func (s *FocusDNAService) compute(
	ctx context.Context,
	in FocusDNAInput,
	loc *time.Location,
	mask consentMask,
	now time.Time,
) (*FocusDNAResult, []ml.FocusCluster, error) {
	today := localDate(now, loc)
	from := localMidnightUTC(today.AddDate(0, 0, -(FocusDNADays-1)), loc)
	to := localMidnightUTC(today.AddDate(0, 0, 1), loc)

	result := newFocusDNABaseResult(today, loc, in.IsDemo)

	windows, err := s.repo.ListWindows(ctx, in.UserID, from, to)
	if err != nil {
		return nil, nil, utils.Internal(err)
	}
	result.ActiveDays = countActiveDays(windows, loc)
	result.DistinctHours = countDistinctHours(windows)

	if len(windows) == 0 {
		result.Status = focusDNAStatusNoData
		result.Reason = "belum_ada_window"
		result.DaysNeeded = FocusDNAMinActiveDays
		return result, nil, nil
	}
	if result.ActiveDays < FocusDNAMinActiveDays {
		result.Status = focusDNAStatusInsufficient
		result.Reason = "hari_aktif_kurang"
		result.DaysNeeded = FocusDNAMinActiveDays - result.ActiveDays
		return result, nil, nil
	}
	if result.DistinctHours < focusDNAMinK {
		result.Status = focusDNAStatusInsufficient
		result.Reason = "variasi_jam_kurang"
		return result, nil, nil
	}

	profiles, specs := extractFocusDNAProfiles(windows, mask)
	if len(profiles) < focusDNAMinK || len(specs) == 0 {
		result.Status = focusDNAStatusInsufficient
		result.Reason = "fitur_tidak_tersedia"
		return result, nil, nil
	}

	engine := computeFocusDNAEngine(profiles, specs)
	if engine == nil {
		result.Status = focusDNAStatusInsufficient
		result.Reason = "variasi_jam_kurang"
		return result, nil, nil
	}

	durationSource := "estimasi_skor"
	sessionFrom := localMidnightUTC(today.AddDate(0, 0, -(focusDNASessionDays-1)), loc)
	sessionMinutes, err := s.repo.CompletedSessionMinutes(ctx, in.UserID, sessionFrom)
	if err != nil {
		return nil, nil, utils.Internal(err)
	}
	if duration, ok := medianSessionDuration(sessionMinutes); ok {
		durationSource = "sesi_fokus"
		for i := range engine.Clusters {
			if engine.Clusters[i].Label == ml.FocusClusterJamEmas {
				engine.Clusters[i].AvgFocusMinutes = float64(duration)
			}
		}
	}

	runAt := now.UTC().Truncate(time.Microsecond)
	fillFocusDNAResult(result, engine, durationSource, runAt, now, loc)
	rows, err := focusDNARows(in.UserID, runAt, result)
	if err != nil {
		return nil, nil, utils.Internal(err)
	}
	return result, rows, nil
}

func newFocusDNABaseResult(today time.Time, loc *time.Location, isDemo bool) *FocusDNAResult {
	return &FocusDNAResult{
		Status:        focusDNAStatusInsufficient,
		ForDate:       today,
		Timezone:      loc.String(),
		DataLabel:     dataLabel(isDemo),
		MinActiveDays: FocusDNAMinActiveDays,
		GoldenHours:   []int16{},
		StableHours:   []int16{},
		SluggishHours: []int16{},
		Clusters:      []FocusDNAClusterResult{},
		FeaturesUsed:  []string{},
		Method:        focusDNAMethodText,
		Disclaimer:    FocusDNADisclaimer,
	}
}

func fillFocusDNAResult(
	result *FocusDNAResult,
	engine *focusDNAEngineResult,
	durationSource string,
	runAt time.Time,
	now time.Time,
	loc *time.Location,
) {
	result.Status = focusDNAStatusReady
	result.K = engine.K
	result.Silhouette = floatPtr(roundTo(engine.Silhouette, 3))
	result.Quality = focusDNAQuality(result.Silhouette)
	result.ComputedAt = &runAt
	result.DurationSource = durationSource
	result.FeaturesUsed = append([]string{}, engine.FeaturesUsed...)
	result.Clusters = make([]FocusDNAClusterResult, 0, len(engine.Clusters))

	scheduleClusters := make([]focusDNACluster, 0, len(engine.Clusters))
	for _, cluster := range engine.Clusters {
		result.Clusters = append(result.Clusters, FocusDNAClusterResult{
			Label:           cluster.Label,
			Hours:           append([]int16{}, cluster.Hours...),
			AvgFocusScore:   roundTo(cluster.AvgFocusScore, 2),
			AvgFocusMinutes: roundTo(cluster.AvgFocusMinutes, 1),
			MemberCount:     cluster.MemberCount,
			WindowCount:     cluster.WindowCount,
			Features:        cluster.Features,
		})
		scheduleClusters = append(scheduleClusters, cluster)

		switch cluster.Label {
		case ml.FocusClusterJamEmas:
			result.GoldenHours = append(result.GoldenHours, cluster.Hours...)
			minutes := int(math.Round(cluster.AvgFocusMinutes))
			if minutes < 10 {
				minutes = 10
			}
			result.OptimalFocusMinutes = &minutes
		case ml.FocusClusterStabil:
			result.StableHours = append(result.StableHours, cluster.Hours...)
		case ml.FocusClusterLesu:
			result.SluggishHours = append(result.SluggishHours, cluster.Hours...)
		}
	}

	result.GoldenHours = sortedUniqueHours(result.GoldenHours)
	result.StableHours = sortedUniqueHours(result.StableHours)
	result.SluggishHours = sortedUniqueHours(result.SluggishHours)

	optimal := 0
	if result.OptimalFocusMinutes != nil {
		optimal = *result.OptimalFocusMinutes
	}
	if schedule := buildFocusDNASchedule(scheduleClusters, optimal, now, loc); schedule != nil {
		result.ForDate = schedule.ForDate
		result.Schedule = &FocusDNAScheduleResult{
			ForDate: schedule.ForDate,
			Rule:    schedule.Rule,
			Note:    schedule.Note,
			Blocks:  mapScheduleBlocks(schedule.Blocks),
		}
	}
}

func mapScheduleBlocks(blocks []focusDNAScheduleBlock) []FocusDNAScheduleBlock {
	out := make([]FocusDNAScheduleBlock, 0, len(blocks))
	for _, block := range blocks {
		out = append(out, FocusDNAScheduleBlock{
			Start:        block.Start,
			End:          block.End,
			TaskType:     block.TaskType,
			Difficulty:   block.Difficulty,
			Title:        block.Title,
			ClusterLabel: block.ClusterLabel,
			Reason:       block.Reason,
		})
	}
	return out
}

func (s *FocusDNAService) needsRefresh(
	ctx context.Context,
	userID uuid.UUID,
	clusters []ml.FocusCluster,
	now time.Time,
	loc *time.Location,
) (bool, error) {
	if len(clusters) == 0 {
		return true, nil
	}

	meta, ok := parseFocusClusterMeta(clusters[0].Centroid)
	if !ok || meta.Synthetic || meta.ActiveDays < 1 || meta.DistinctHours < focusDNAMinK || meta.DurationSource == "" {
		return true, nil
	}
	if int(clusters[0].K) != len(clusters) {
		return true, nil
	}
	for _, cluster := range clusters {
		if len(cluster.PeakHours) == 0 {
			return true, nil
		}
	}

	today := localDate(now, loc)
	from := localMidnightUTC(today.AddDate(0, 0, -(FocusDNADays-1)), loc)
	latestWindow, ok, err := s.repo.LatestWindowAt(ctx, userID, from)
	if err != nil {
		return false, utils.Internal(err)
	}
	if ok && latestWindow.After(clusters[0].RunAt) {
		return true, nil
	}

	latestConsent, ok, err := s.repo.LatestConsentUpdate(ctx, userID)
	if err != nil {
		return false, utils.Internal(err)
	}
	if ok && latestConsent.After(clusters[0].RunAt) {
		return true, nil
	}
	return false, nil
}

func (s *FocusDNAService) fromStored(
	clusters []ml.FocusCluster,
	loc *time.Location,
	now time.Time,
	isDemo bool,
) (*FocusDNAResult, error) {
	meta, ok := parseFocusClusterMeta(clusters[0].Centroid)
	if !ok {
		return nil, utils.Internal(fmt.Errorf("metadata focus dna tidak terbaca"))
	}

	result := &FocusDNAResult{
		Status:         focusDNAStatusReady,
		ForDate:        localDate(now, loc),
		Timezone:       loc.String(),
		DataLabel:      dataLabel(isDemo),
		ActiveDays:     meta.ActiveDays,
		MinActiveDays:  FocusDNAMinActiveDays,
		DistinctHours:  meta.DistinctHours,
		K:              int(clusters[0].K),
		Silhouette:     clusters[0].Silhouette,
		ComputedAt:     timePtr(clusters[0].RunAt.UTC()),
		DurationSource: meta.DurationSource,
		FeaturesUsed:   append([]string{}, meta.FeaturesUsed...),
		GoldenHours:    []int16{},
		StableHours:    []int16{},
		SluggishHours:  []int16{},
		Clusters:       make([]FocusDNAClusterResult, 0, len(clusters)),
		Method:         focusDNAMethodText,
		Disclaimer:     FocusDNADisclaimer,
	}
	result.Quality = focusDNAQuality(result.Silhouette)

	scheduleClusters := make([]focusDNACluster, 0, len(clusters))
	for _, cluster := range clusters {
		clusterMeta, _ := parseFocusClusterMeta(cluster.Centroid)
		hours := append([]int16{}, cluster.PeakHours...)
		score := float64Value(cluster.AvgFocusScore)
		minutes := float64Value(cluster.AvgFocusMinutes)

		result.Clusters = append(result.Clusters, FocusDNAClusterResult{
			Label:           cluster.Label,
			Hours:           hours,
			AvgFocusScore:   roundTo(score, 2),
			AvgFocusMinutes: roundTo(minutes, 1),
			MemberCount:     clusterMeta.Members,
			WindowCount:     clusterMeta.WindowCount,
		})
		scheduleClusters = append(scheduleClusters, focusDNACluster{
			Label:           cluster.Label,
			Hours:           hours,
			AvgFocusScore:   score,
			AvgFocusMinutes: minutes,
			MemberCount:     clusterMeta.Members,
			WindowCount:     clusterMeta.WindowCount,
			Features:        clusterMeta.Features,
		})

		switch cluster.Label {
		case ml.FocusClusterJamEmas:
			result.GoldenHours = append(result.GoldenHours, hours...)
			value := int(math.Round(minutes))
			if value < 10 {
				value = 10
			}
			result.OptimalFocusMinutes = &value
		case ml.FocusClusterStabil:
			result.StableHours = append(result.StableHours, hours...)
		case ml.FocusClusterLesu:
			result.SluggishHours = append(result.SluggishHours, hours...)
		}
	}

	result.GoldenHours = sortedUniqueHours(result.GoldenHours)
	result.StableHours = sortedUniqueHours(result.StableHours)
	result.SluggishHours = sortedUniqueHours(result.SluggishHours)

	optimal := 0
	if result.OptimalFocusMinutes != nil {
		optimal = *result.OptimalFocusMinutes
	}
	if schedule := buildFocusDNASchedule(scheduleClusters, optimal, now, loc); schedule != nil {
		result.ForDate = schedule.ForDate
		result.Schedule = &FocusDNAScheduleResult{
			ForDate: schedule.ForDate,
			Rule:    schedule.Rule,
			Note:    schedule.Note,
			Blocks:  mapScheduleBlocks(schedule.Blocks),
		}
	}
	return result, nil
}

// focusClusterMeta adalah metadata yang ikut disimpan di kolom JSONB centroid.
// Isinya tidak pernah dikirim langsung ke klien.
type focusClusterMeta struct {
	Hours          []int16            `json:"hours"`
	Features       map[string]float64 `json:"features"`
	FocusScore     float64            `json:"focus_score"`
	Members        int                `json:"members"`
	WindowCount    int                `json:"window_count"`
	ActiveDays     int                `json:"active_days"`
	DistinctHours  int                `json:"distinct_hours"`
	FeaturesUsed   []string           `json:"features_used"`
	DurationSource string             `json:"duration_source"`
	Synthetic      bool               `json:"synthetic"`
}

func focusDNARows(userID uuid.UUID, runAt time.Time, result *FocusDNAResult) ([]ml.FocusCluster, error) {
	rows := make([]ml.FocusCluster, 0, len(result.Clusters))
	for idx, cluster := range result.Clusters {
		meta := focusClusterMeta{
			Hours:          cluster.Hours,
			Features:       cluster.Features,
			FocusScore:     roundTo(cluster.AvgFocusScore, 2),
			Members:        cluster.MemberCount,
			WindowCount:    cluster.WindowCount,
			ActiveDays:     result.ActiveDays,
			DistinctHours:  result.DistinctHours,
			FeaturesUsed:   result.FeaturesUsed,
			DurationSource: result.DurationSource,
			Synthetic:      false,
		}
		centroid, err := json.Marshal(meta)
		if err != nil {
			return nil, err
		}
		rows = append(rows, ml.FocusCluster{
			ID:              uuid.New(),
			UserID:          userID,
			RunAt:           runAt,
			IsCurrent:       true,
			K:               int16(result.K),
			Silhouette:      result.Silhouette,
			ClusterIdx:      int16(idx),
			Label:           cluster.Label,
			PeakHours:       ml.Int16Array(cluster.Hours),
			AvgFocusMinutes: floatPtr(roundTo(cluster.AvgFocusMinutes, 1)),
			AvgFocusScore:   floatPtr(roundTo(cluster.AvgFocusScore, 2)),
			Centroid:        centroid,
		})
	}
	return rows, nil
}

func parseFocusClusterMeta(raw json.RawMessage) (focusClusterMeta, bool) {
	var meta focusClusterMeta
	if len(raw) == 0 {
		return meta, false
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return meta, false
	}
	return meta, true
}

func medianSessionDuration(minutes []int32) (int, bool) {
	values := make([]int, 0, len(minutes))
	for _, value := range minutes {
		if value > 0 {
			values = append(values, int(value))
		}
	}
	if len(values) == 0 {
		return 0, false
	}
	sort.Ints(values)

	median := 0.0
	length := len(values)
	if length%2 == 1 {
		median = float64(values[length/2])
	} else {
		median = float64(values[length/2-1]+values[length/2]) / 2
	}
	median = clampFloat(median, 15, 120)
	rounded := int(roundToNearestFive(median))
	if rounded < 15 {
		rounded = 15
	}
	return rounded, true
}

func countActiveDays(windows []focus.FeatureWindow, loc *time.Location) int {
	days := make(map[string]struct{})
	for _, window := range windows {
		days[window.WindowStart.In(loc).Format("2006-01-02")] = struct{}{}
	}
	return len(days)
}

func countDistinctHours(windows []focus.FeatureWindow) int {
	hours := make(map[int16]struct{})
	for _, window := range windows {
		if window.HourOfDay >= 0 && window.HourOfDay <= 23 {
			hours[window.HourOfDay] = struct{}{}
		}
	}
	return len(hours)
}

func sortedUniqueHours(values []int16) []int16 {
	if len(values) == 0 {
		return []int16{}
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	out := make([]int16, 0, len(values))
	for _, value := range values {
		if len(out) == 0 || out[len(out)-1] != value {
			out = append(out, value)
		}
	}
	return out
}

func focusDNAQuality(silhouette *float64) string {
	if silhouette == nil {
		return "rendah"
	}
	switch {
	case *silhouette >= 0.50:
		return "tinggi"
	case *silhouette >= 0.25:
		return "sedang"
	default:
		return "rendah"
	}
}

func dataLabel(isDemo bool) string {
	if isDemo {
		return "demo_sintetis"
	}
	return "data_pengguna"
}

func float64Value(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

func timePtr(value time.Time) *time.Time {
	return &value
}
