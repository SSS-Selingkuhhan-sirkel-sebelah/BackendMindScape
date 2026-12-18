package services

import (
	"strings"
	"testing"
	"time"

	"github.com/ehanz12/BackendMindScape/models/ml"
)

func coachSmartSummary() CoachInputSummary {
	return CoachInputSummary{
		Date:          "2026-12-18",
		StressScore:   floatPtr(72),
		FocusScore:    floatPtr(61),
		SleepHours:    floatPtr(5.5),
		MoodAvg:       floatPtr(3),
		ActiveMinutes: floatPtr(42),
		TargetMinutes: coachIntPtr(120),
		QuestsDone:    coachIntPtr(1),
		QuestsTotal:   coachIntPtr(2),
		TopFactors:    []string{"tab_leave"},
		Conditions:    []string{},
		BaselineReady: false,
		DataDays:      3,
	}
}

func TestCoachSmartDataConsultantAnswers(t *testing.T) {
	summary := coachSmartSummary()

	// Baseline belum siap: tetap dijawab statusnya, bukan sekadar "masih belajar".
	baselineReply, baselineSaran, ok := buildCoachDirectDataAnswer(
		"Baseline saya sudah siap belum?",
		issueCoachTicket("Baseline saya sudah siap belum?"),
		summary,
	)
	if !ok {
		t.Fatal("jawaban status baseline tidak ditemukan")
	}
	lower := strings.ToLower(baselineReply)
	for _, want := range []string{"belum siap", "3 dari 7", "data yang sudah ada"} {
		if !strings.Contains(lower, want) {
			t.Fatalf("jawaban baseline tidak memuat %q: %s", want, baselineReply)
		}
	}
	if len(baselineSaran) == 0 || !strings.Contains(strings.ToLower(baselineSaran[0]), "waktu aktif") {
		t.Fatalf("saran baseline harus mengarah ke data yang ada: %v", baselineSaran)
	}

	// Ringkasan data: waktu aktif/quest ikut tampil walau baseline belum siap.
	summaryReply, _, ok := buildCoachDirectDataAnswer(
		"Ringkasan dataku hari ini bagaimana?",
		issueCoachTicket("Ringkasan dataku hari ini bagaimana?"),
		summary,
	)
	if !ok {
		t.Fatal("jawaban ringkasan data tidak ditemukan")
	}
	lower = strings.ToLower(summaryReply)
	for _, want := range []string{"ringkasan datamu", "waktu aktif 42 menit", "target 120 menit", "quest 1/2 selesai", "masih dipelajari"} {
		if !strings.Contains(lower, want) {
			t.Fatalf("jawaban ringkasan tidak memuat %q: %s", want, summaryReply)
		}
	}

	// Kenapa skor begini: asosiatif, sebut data yang ada, tidak klaim sebab pasti.
	whyReply, _, ok := buildCoachDirectDataAnswer(
		"Kenapa skor stresku tinggi?",
		issueCoachTicket("Kenapa skor stresku tinggi?"),
		summary,
	)
	if !ok {
		t.Fatal("jawaban kenapa skor tidak ditemukan")
	}
	lower = strings.ToLower(whyReply)
	for _, want := range []string{"tidak bisa memastikan", "skor stres 72/100", "tidur 5.5 jam", "tab_leave", "3/7 hari"} {
		if !strings.Contains(lower, want) {
			t.Fatalf("jawaban kenapa tidak memuat %q: %s", want, whyReply)
		}
	}

	// Rekomendasi berdasarkan data: saran mengikuti data yang paling mendesak.
	adviceReply, adviceSaran, ok := buildCoachDirectDataAnswer(
		"Kasih saran berdasarkan dataku hari ini",
		issueCoachTicket("Kasih saran berdasarkan dataku hari ini"),
		summary,
	)
	if !ok {
		t.Fatal("jawaban saran berbasis data tidak ditemukan")
	}
	lower = strings.ToLower(adviceReply)
	for _, want := range []string{"berdasarkan data", "stres 72/100", "tidur 5.5 jam", "prioritaskan tidur"} {
		if !strings.Contains(lower, want) {
			t.Fatalf("jawaban saran tidak memuat %q: %s", want, adviceReply)
		}
	}
	if len(adviceSaran) == 0 || len(adviceSaran) > 3 {
		t.Fatalf("saran saran berbasis data tidak valid: %v", adviceSaran)
	}
}

func TestCoachSmartFallbackUsesPersonalDataNote(t *testing.T) {
	summary := coachSmartSummary()
	result := &TodayResult{
		Date:       time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC),
		Conditions: []ml.DailyCondition{},
		Summary:    &ml.DailySummary{BaselineReady: false, DataDays: 3},
	}
	message := "Aku capek banget hari ini"
	reply, _ := buildCoachSmartChatFallback(message, issueCoachTicket(message), result, summary)
	if !strings.Contains(strings.ToLower(reply), "tidurmu sekitar 5.5 jam") {
		t.Fatalf("fallback capek tidak memakai data tidur yang ada: %s", reply)
	}
}

func TestCoachGeneralDataTicketReadsActivityAndQuest(t *testing.T) {
	keys := coachDataKeysForTicket(nil, true)
	for _, want := range []string{"active_minutes", "quests_today", "stress_score", "mood_avg"} {
		found := false
		for _, key := range keys {
			if key == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("ticket data umum tidak memuat %q: %v", want, keys)
		}
	}
}

func TestCoachCapabilityQuestionsAlwaysAnswered(t *testing.T) {
	for _, message := range []string{
		"fitur apa aja yang kamu punya?",
		"apa yang bisa kamu lakukan?",
		"kamu bisa apa?",
		"apa kemampuanmu?",
	} {
		if got := classifyCoachMessageWithContext(message, false); got != coachIntentAppInfo {
			t.Fatalf("classify(%q) = %q, want app_info", message, got)
		}
		reply, saran := buildCoachTicketTemplate(issueCoachTicket(message))
		lower := strings.ToLower(reply)
		for _, want := range []string{"mindscape coach", "fitur", "data", "tidak mengarang angka"} {
			if !strings.Contains(lower, want) {
				t.Fatalf("jawaban %q tidak memuat %q: %s", message, want, reply)
			}
		}
		if len(saran) < 2 {
			t.Fatalf("jawaban %q tidak punya contoh pertanyaan: %v", message, saran)
		}
	}
}

func TestCoachAppInfoEmptyDataAndConsultantIdentity(t *testing.T) {
	for _, message := range []string{
		"Kenapa dataku kosong?",
		"Kenapa skor tidak muncul?",
		"Data belum ada ya?",
	} {
		if got := classifyCoachMessageWithContext(message, false); got != coachIntentAppInfo {
			t.Fatalf("classify(%q) = %q, want app_info", message, got)
		}
		reply, _ := buildCoachAppInfoResponse(message)
		lower := strings.ToLower(reply)
		if !strings.Contains(lower, "consent") || !strings.Contains(lower, "tidak akan mengarang angka") {
			t.Fatalf("jawaban data kosong tidak membantu: %s", reply)
		}
	}

	reply, _ := buildCoachAppInfoResponse("Kamu bisa jawab apa saja?")
	lower := strings.ToLower(reply)
	for _, want := range []string{"konsultasi aplikasi mindscape", "data pribadimu", "kesehatan mental", "kesehatan tubuh"} {
		if !strings.Contains(lower, want) {
			t.Fatalf("jawaban identitas konsultan tidak memuat %q: %s", want, reply)
		}
	}
}
