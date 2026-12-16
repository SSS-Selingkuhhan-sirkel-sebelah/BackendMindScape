package services

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/models/quests"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	QuestDailyLimit = 3
	QuestDisclaimer = "Quest adalah saran kegiatan ringan, bukan terapi atau pengganti bantuan profesional. Kamu selalu boleh melewatinya tanpa penalti."
)

// QuestTodayInput adalah input GET /v1/quests/today.
type QuestTodayInput struct {
	UserID   uuid.UUID
	Timezone string
	IsDemo   bool
}

// QuestItem adalah satu quest yang ditampilkan hari ini.
type QuestItem struct {
	LogID         uuid.UUID
	Quest         quests.Quest
	Status        quests.QuestLogStatus
	CoachText     string
	Explanation   json.RawMessage
	Reward        *float64
	RespondedAt   *time.Time
	ConditionCode *string
}

// QuestTodayResult adalah payload GET /v1/quests/today.
type QuestTodayResult struct {
	Date           time.Time
	TimeBucket     quests.QuestTimeBucket
	PausedBySafety bool
	Conditions     []string
	Items          []QuestItem
}

// QuestRespondInput adalah input respons quest (mulai/nanti/lewati/selesai).
type QuestRespondInput struct {
	UserID   uuid.UUID
	Timezone string
	LogID    uuid.UUID
	Action   string
}

// QuestRespondResult adalah payload respons quest.
type QuestRespondResult struct {
	Log *quests.QuestLog
	Arm *quests.BanditArm
}

// QuestService memilih dan mencatat Recharge Quests harian.
type QuestService struct {
	repo     *repositories.QuestRepository
	consents *repositories.ConsentRepository
	analysis *AnalysisService
	safety   *SafetyService
}

func NewQuestService(
	repo *repositories.QuestRepository,
	consents *repositories.ConsentRepository,
	analysis *AnalysisService,
	safety *SafetyService,
) *QuestService {
	return &QuestService{repo: repo, consents: consents, analysis: analysis, safety: safety}
}

// Today mengembalikan maksimal tiga quest untuk hari ini. Bila sudah ada quest
// yang diberikan hari ini, daftar yang sama dikembalikan (idempoten). Saat
// safety aktif, quest dijeda dan tidak ada quest baru yang dibuat.
func (s *QuestService) Today(ctx context.Context, in QuestTodayInput) (*QuestTodayResult, error) {
	loc := locationOrDefault(in.Timezone)
	now := time.Now()
	today := localDate(now, loc)
	bucket := questTimeBucket(now.In(loc).Hour())

	// Defense-in-depth: route sudah memasang consent typing.
	if _, err := loadConsentMask(ctx, s.consents, in.UserID); err != nil {
		return nil, err
	}

	result := &QuestTodayResult{
		Date:       today,
		TimeBucket: bucket,
		Conditions: []string{},
		Items:      []QuestItem{},
	}

	status, err := s.safety.Status(ctx, SafetyInput{UserID: in.UserID, Timezone: in.Timezone})
	if err != nil {
		return nil, err
	}
	if status != nil && status.PausedQuests {
		result.PausedBySafety = true
		return result, nil
	}

	existing, err := s.repo.LogsForDate(ctx, in.UserID, today)
	if err != nil {
		return nil, utils.Internal(err)
	}
	if len(existing) > 0 {
		result.Items = questItems(existing)
		return result, nil
	}

	todayInsight, err := s.analysis.Today(ctx, TodayInput{UserID: in.UserID, Timezone: in.Timezone})
	if err != nil {
		return nil, err
	}
	conditions := sortQuestConditions(conditionCodes(todayInsight.Conditions))
	selectionConditions := conditions
	learningFallback := false
	if len(selectionConditions) == 0 {
		selectionConditions = []string{"kondisi_baik"}
		if todayInsight.Summary != nil && todayInsight.Summary.BaselineReady {
			conditions = selectionConditions
		} else {
			// Baseline belum siap (atau belum ada data): pilih quest netral
			// tanpa mengklaim kondisi_baik sebagai kondisi hari ini.
			learningFallback = true
		}
	}
	result.Conditions = conditions

	var stressScore, focusScore, sleepHours *float64
	if todayInsight.Summary != nil {
		stressScore = todayInsight.Summary.StressScore
		focusScore = todayInsight.Summary.FocusScore
		sleepHours = todayInsight.Summary.SleepHours
	}

	catalog, conditionsByQuest, err := s.repo.Catalog(ctx)
	if err != nil {
		return nil, utils.Internal(err)
	}
	arms, err := s.repo.BanditArms(ctx, in.UserID, bucket)
	if err != nil {
		return nil, utils.Internal(err)
	}
	armByQuest := make(map[int16]quests.BanditArm, len(arms))
	for _, arm := range arms {
		armByQuest[arm.QuestID] = arm
	}

	candidates := make([]questCandidate, 0, len(catalog))
	fallbackCandidates := make([]questCandidate, 0, len(catalog))
	conditionSet := make(map[string]bool, len(selectionConditions))
	for _, condition := range selectionConditions {
		conditionSet[condition] = true
	}
	for _, quest := range catalog {
		questConditions := conditionsByQuest[quest.ID]
		arm := armByQuest[quest.ID]
		alpha, beta := arm.Alpha, arm.Beta
		if alpha <= 0 {
			alpha = 1
		}
		if beta <= 0 {
			beta = 1
		}
		cand := questCandidate{
			Quest:      quest,
			Conditions: questConditions,
			Alpha:      alpha,
			Beta:       beta,
		}
		if questMatchesAnyCondition(questConditions, conditionSet) {
			candidates = append(candidates, cand)
		} else {
			fallbackCandidates = append(fallbackCandidates, cand)
		}
	}

	rng := rand.New(rand.NewSource(questSeed(in.UserID, today, bucket)))
	selected := rankQuestCandidates(candidates, selectionConditions, rng, QuestDailyLimit)
	if len(selected) < QuestDailyLimit && len(fallbackCandidates) > 0 {
		// Lengkapi hingga QuestDailyLimit (3 quest) dari katalog pelengkap
		// agar user selalu mendapat pilihan quest harian yang utuh.
		extra := rankQuestCandidates(fallbackCandidates, selectionConditions, rng, QuestDailyLimit-len(selected))
		selected = append(selected, extra...)
	}
	if len(selected) == 0 {
		return result, nil
	}

	nowUTC := now.UTC().Truncate(time.Microsecond)
	logs := make([]quests.QuestLog, 0, len(selected))
	newArms := make([]quests.BanditArm, 0, len(selected))
	for _, ranked := range selected {
		condition := firstMatchingCondition(ranked.Candidate.Conditions, conditionSet)
		if learningFallback {
			condition = ""
		}
		explanation := questExplanation{
			Method:      "thompson_sampling",
			Condition:   condition,
			Conditions:  conditions,
			Alpha:       roundTo(ranked.Candidate.Alpha, 3),
			Beta:        roundTo(ranked.Candidate.Beta, 3),
			Sampled:     roundTo(ranked.Sampled, 4),
			TimeBucket:  string(bucket),
			StressScore: stressScore,
			FocusScore:  focusScore,
			SleepHours:  sleepHours,
			Note:        "Dipilih dengan Thompson Sampling dari katalog yang cocok dengan kondisi hari ini.",
		}
		if learningFallback {
			explanation.Note = "Dipilih dengan Thompson Sampling dari katalog quest netral karena baseline masih dipelajari."
		}
		rawExplanation, err := json.Marshal(explanation)
		if err != nil {
			return nil, utils.Internal(err)
		}
		coachText := ranked.Candidate.Quest.FallbackText
		if coachText == "" {
			coachText = ranked.Candidate.Quest.Description
		}
		trigger := quests.QuestTriggerDailyPlan
		var conditionPtr *string
		if !learningFallback {
			displayCondition := condition
			if displayCondition == "" && len(conditions) > 0 {
				displayCondition = conditions[0]
			}
			if displayCondition != "" {
				conditionPtr = &displayCondition
			}
		}
		logs = append(logs, quests.QuestLog{
			ID:            uuid.New(),
			UserID:        in.UserID,
			QuestID:       ranked.Candidate.Quest.ID,
			ConditionCode: conditionPtr,
			Source:        quests.QuestSourceDaily,
			TriggerType:   &trigger,
			IssuedDate:    today,
			TimeBucket:    bucket,
			Status:        quests.QuestLogStatusShown,
			ShownAt:       nowUTC,
			StressBefore:  stressScore,
			CoachText:     &coachText,
			Explanation:   rawExplanation,
		})
		newArms = append(newArms, quests.BanditArm{
			UserID:     in.UserID,
			QuestID:    ranked.Candidate.Quest.ID,
			TimeBucket: bucket,
			Alpha:      1,
			Beta:       1,
			Pulls:      0,
			UpdatedAt:  nowUTC,
		})
	}

	created, err := s.repo.CreateDailyQuests(ctx, in.UserID, today, logs, newArms)
	if err != nil {
		return nil, utils.Internal(err)
	}
	if !created {
		existing, err = s.repo.LogsForDate(ctx, in.UserID, today)
		if err != nil {
			return nil, utils.Internal(err)
		}
		result.Items = questItems(existing)
		return result, nil
	}

	for i := range logs {
		quest := catalogQuest(catalog, logs[i].QuestID)
		logs[i].Quest = &quest
	}
	result.Items = questItems(logs)
	return result, nil
}

// Respond mencatat Mulai/Nanti/Lewati/Selesai dan memperbarui bandit. Status
// non-terminal yang sama bersifat idempoten dan tidak menambah pull; `done`
// bersifat terminal sehingga request berikutnya ditolak 409 QUEST_COMPLETED.
func (s *QuestService) Respond(ctx context.Context, in QuestRespondInput) (*QuestRespondResult, error) {
	if _, err := loadConsentMask(ctx, s.consents, in.UserID); err != nil {
		return nil, err
	}

	status, err := s.safety.Status(ctx, SafetyInput{UserID: in.UserID, Timezone: in.Timezone})
	if err != nil {
		return nil, err
	}
	if status != nil && status.PausedQuests {
		return nil, utils.Conflict("SAFETY_ACTIVE", "Quest dijeda karena layar bantuan sedang aktif")
	}

	target, ok := questStatusForAction(in.Action)
	if !ok {
		return nil, utils.BadRequest(utils.CodeValidation,
			"action harus salah satu: started, later, skipped, done")
	}

	log, err := s.repo.FindLog(ctx, in.UserID, in.LogID)
	if err == gorm.ErrRecordNotFound {
		return nil, utils.NotFound("Quest tidak ditemukan")
	}
	if err != nil {
		return nil, utils.Internal(err)
	}

	// `done` bersifat terminal: request pertama mengembalikan status done,
	// request berikutnya (termasuk `selesai` ulang) ditolak 409 agar state
	// tidak pernah kembali ke offered/shown dan FE bisa mematikan aksinya.
	if log.Status == quests.QuestLogStatusDone {
		return nil, utils.Conflict("QUEST_COMPLETED", "Quest ini sudah ditandai selesai")
	}
	if log.Status == target {
		return &QuestRespondResult{Log: log, Arm: s.findArm(ctx, in.UserID, log)},
			nil
	}

	reward := questReward(target)
	now := time.Now().UTC().Truncate(time.Microsecond)
	updated, arm, err := s.repo.Respond(ctx, in.UserID, in.LogID, target, reward, now, log.StressBefore)
	if err == repositories.ErrQuestCompleted {
		return nil, utils.Conflict("QUEST_COMPLETED", "Quest ini sudah ditandai selesai")
	}
	if err == gorm.ErrRecordNotFound {
		return nil, utils.NotFound("Quest tidak ditemukan")
	}
	if err != nil {
		return nil, utils.Internal(err)
	}
	return &QuestRespondResult{Log: updated, Arm: arm}, nil
}

func (s *QuestService) findArm(ctx context.Context, userID uuid.UUID, log *quests.QuestLog) *quests.BanditArm {
	arms, err := s.repo.BanditArms(ctx, userID, log.TimeBucket)
	if err != nil {
		return nil
	}
	for i := range arms {
		if arms[i].QuestID == log.QuestID {
			return &arms[i]
		}
	}
	return nil
}

func questItems(logs []quests.QuestLog) []QuestItem {
	items := make([]QuestItem, 0, len(logs))
	for i := range logs {
		log := logs[i]
		if log.Quest == nil {
			continue
		}
		coachText := ""
		if log.CoachText != nil {
			coachText = *log.CoachText
		} else if log.Quest.FallbackText != "" {
			coachText = log.Quest.FallbackText
		}
		explanation := log.Explanation
		if len(explanation) == 0 {
			explanation = json.RawMessage(`{"method":"katalog"}`)
		}
		items = append(items, QuestItem{
			LogID:         log.ID,
			Quest:         *log.Quest,
			Status:        log.Status,
			CoachText:     coachText,
			Explanation:   explanation,
			Reward:        log.Reward,
			RespondedAt:   log.RespondedAt,
			ConditionCode: log.ConditionCode,
		})
	}
	return items
}

func catalogQuest(catalog []quests.Quest, questID int16) quests.Quest {
	for i := range catalog {
		if catalog[i].ID == questID {
			return catalog[i]
		}
	}
	return quests.Quest{ID: questID}
}

func sortQuestConditions(codes []string) []string {
	out := append([]string{}, codes...)
	priority := map[string]int{
		"stres_tinggi":        0,
		"risiko_burnout_naik": 1,
		"fokus_drop":          2,
		"kurang_tidur":        3,
		"beban_tinggi":        4,
		"kondisi_baik":        5,
	}
	sort.SliceStable(out, func(i, j int) bool {
		return priority[out[i]] < priority[out[j]]
	})
	return out
}

func questMatchesAnyCondition(questConditions []string, active map[string]bool) bool {
	for _, condition := range questConditions {
		if active[condition] {
			return true
		}
	}
	return false
}

func firstMatchingCondition(questConditions []string, active map[string]bool) string {
	for _, condition := range questConditions {
		if active[condition] {
			return condition
		}
	}
	return ""
}

func questTimeBucket(hour int) quests.QuestTimeBucket {
	switch {
	case hour >= 5 && hour < 12:
		return quests.QuestTimeBucketPagi
	case hour >= 12 && hour < 18:
		return quests.QuestTimeBucketSiang
	default:
		return quests.QuestTimeBucketMalam
	}
}

func questSeed(userID uuid.UUID, date time.Time, bucket quests.QuestTimeBucket) int64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(userID.String()))
	_, _ = hash.Write([]byte(date.Format("2006-01-02")))
	_, _ = hash.Write([]byte(bucket))
	return int64(hash.Sum64())
}

func questStatusForAction(action string) (quests.QuestLogStatus, bool) {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case string(quests.QuestLogStatusStarted), "mulai":
		return quests.QuestLogStatusStarted, true
	case string(quests.QuestLogStatusLater), "nanti":
		return quests.QuestLogStatusLater, true
	case string(quests.QuestLogStatusSkipped), "lewati":
		return quests.QuestLogStatusSkipped, true
	case string(quests.QuestLogStatusDone), "selesai":
		return quests.QuestLogStatusDone, true
	default:
		return "", false
	}
}

func questReward(status quests.QuestLogStatus) float64 {
	switch status {
	case quests.QuestLogStatusDone:
		return 1.0
	case quests.QuestLogStatusStarted:
		return 0.40
	case quests.QuestLogStatusLater:
		return 0.15
	default:
		return 0.0
	}
}

// questExplanation adalah isi kartu "Kenapa quest ini?".
type questExplanation struct {
	Method      string   `json:"method"`
	Condition   string   `json:"condition,omitempty"`
	Conditions  []string `json:"conditions"`
	Alpha       float64  `json:"alpha"`
	Beta        float64  `json:"beta"`
	Sampled     float64  `json:"sampled_probability"`
	TimeBucket  string   `json:"time_bucket"`
	StressScore *float64 `json:"stress_score,omitempty"`
	FocusScore  *float64 `json:"focus_score,omitempty"`
	SleepHours  *float64 `json:"sleep_hours,omitempty"`
	Note        string   `json:"note"`
}
