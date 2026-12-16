package models

import (
	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/models/coach"
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/insights"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/models/quests"
	"github.com/ehanz12/BackendMindScape/models/tasks"
	"github.com/ehanz12/BackendMindScape/models/users"
)

// AllModels mengembalikan semua model sesuai urutan dependensi (parent dulu),
// siap dipakai untuk db.AutoMigrate(models.AllModels()...).
//
// Catatan: schema.sql sudah membuat tabel lengkap dengan constraint CHECK,
// trigger updated_at, function purge_user_data, dan seed data. AutoMigrate
// hanya untuk lingkungan dev/test; jangan dijalankan di produksi.
func AllModels() []any {
	return []any{
		// [CORE] identitas, sesi, consent
		&users.User{},
		&users.AuthSession{},
		&users.Consent{},

		// [CORE] Focus Room
		&tasks.Task{},
		&focus.FocusSession{},
		&focus.FeatureWindow{},
		&focus.FocusNote{},

		// [CORE] check-in harian
		&checkins.ActivityTag{},
		&checkins.Checkin{},
		&checkins.CheckinTag{},

		// [CORE] hasil ML
		&ml.FeatureBaseline{},
		&ml.DailySummary{},
		&ml.ConditionLabel{},
		&ml.DailyCondition{},
		&ml.FocusCluster{},
		&ml.Forecast{},

		// [CORE] AI coach & safety
		&coach.CoachMessage{},
		&coach.SafetyEvent{},

		// [ADDON] recharge quests
		&quests.Quest{},
		&quests.QuestCondition{},
		&quests.QuestLog{},
		&quests.BanditArm{},

		// [ADDON] drift, pola, jadwal
		&insights.DriftEvent{},
		&insights.PatternInsight{},
		&insights.ScheduleSuggestion{},
		&insights.ScheduleItem{},
	}
}
