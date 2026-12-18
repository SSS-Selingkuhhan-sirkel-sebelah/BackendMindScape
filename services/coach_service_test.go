package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/models/ml"
	"github.com/ehanz12/BackendMindScape/models/quests"
)

func TestDetectCrisisKeywords(t *testing.T) {
	cases := []struct {
		text    string
		rule    string
		matched bool
	}{
		{"Aku pengen mati aja", "bunuh_diri", true},
		{"Bunuh diri itu satu-satunya jalan keluar", "bunuh_diri", true},
		{"aku ingin hilang dari semuanya", "bunuh_diri", true},
		{"Aku sudah menyakiti diri sendiri", "menyakiti_diri", true},
		{"Minum obat berlebihan sampai overdosis", "overdosis", true},
		{"Aku capek hidup dan tidak ada harapan", "keputusasaan", true},
		{"Aku cuma lelah belajar hari ini", "", false},
		{"Fokusku turun setelah jam 14.00", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		rule, matched := DetectCrisisKeywords(tc.text)
		if matched != tc.matched || (tc.matched && rule != tc.rule) {
			t.Fatalf("DetectCrisisKeywords(%q) = (%q, %v), want (%q, %v)",
				tc.text, rule, matched, tc.rule, tc.matched)
		}
	}
}

func TestParseCoachInsightValidatesOutput(t *testing.T) {
	valid := `{"insight":"Skor stresmu 72 dari 100, sedikit di atas kebiasaanmu.","saran":["Ambil jeda 5 menit.","Kurangi pindah tab."],"alasan":["Skor stres 72 dari 100.","Faktor terbesar: tab_leave."]}`
	parsed, ok := parseCoachInsight(valid)
	if !ok {
		t.Fatal("insight valid ditolak")
	}
	if len(parsed.Saran) != 2 || len(parsed.Alasan) != 2 {
		t.Fatalf("saran/alasan = %d/%d", len(parsed.Saran), len(parsed.Alasan))
	}

	// Maksimal 3 saran dipertahankan.
	many := `{"insight":"Ringkasan.","saran":["a","b","c","d"],"alasan":["x"]}`
	parsed, ok = parseCoachInsight(many)
	if !ok || len(parsed.Saran) != 3 {
		t.Fatalf("saran harus dipotong ke 3, dapat %d (ok=%v)", len(parsed.Saran), ok)
	}

	// Istilah medis/diagnosis memaksa fallback.
	unsafe := `{"insight":"Kamu didiagnosis gangguan kecemasan.","saran":["Minum obat."],"alasan":["Data."]}`
	if _, ok := parseCoachInsight(unsafe); ok {
		t.Fatal("output dengan diagnosis/obat harus ditolak")
	}

	// Insight kosong atau tanpa alasan ditolak.
	if _, ok := parseCoachInsight(`{"insight":"","saran":["a"],"alasan":["b"]}`); ok {
		t.Fatal("insight kosong harus ditolak")
	}
	if _, ok := parseCoachInsight(`{"insight":"x","saran":["a"],"alasan":[]}`); ok {
		t.Fatal("alasan kosong harus ditolak")
	}
	if _, ok := parseCoachInsight("bukan json"); ok {
		t.Fatal("teks non-JSON harus ditolak")
	}
}

func TestParseCoachInsightTruncatesWords(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("kata ", CoachMaxInsightWords+40))
	payload, err := json.Marshal(map[string]any{
		"insight": long,
		"saran":   []string{"satu"},
		"alasan":  []string{"dua"},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	parsed, ok := parseCoachInsight(string(payload))
	if !ok {
		t.Fatal("insight panjang seharusnya tetap diterima dan dipotong")
	}
	if len(strings.Fields(parsed.Insight)) > CoachMaxInsightWords {
		t.Fatalf("jumlah kata = %d, want <= %d", len(strings.Fields(parsed.Insight)), CoachMaxInsightWords)
	}
}

func TestParseCoachChatValidatesOutput(t *testing.T) {
	payload := `{"reply":"Terima kasih sudah bercerita. Coba jeda 5 menit.","saran":["Tarik napas lambat."]}`
	parsed, ok := parseCoachChat(payload)
	if !ok || parsed.Reply == "" || len(parsed.Saran) != 1 {
		t.Fatalf("chat valid ditolak: %+v (ok=%v)", parsed, ok)
	}

	fenced := "```json\n" + payload + "\n```"
	if _, ok := parseCoachChat(fenced); !ok {
		t.Fatal("JSON dengan code fence harus diterima")
	}

	unsafe := `{"reply":"Kamu perlu resep obat tidur.","saran":[]}`
	if _, ok := parseCoachChat(unsafe); ok {
		t.Fatal("chat dengan resep obat harus ditolak")
	}
	if _, ok := parseCoachChat(`{"reply":"","saran":[]}`); ok {
		t.Fatal("reply kosong harus ditolak")
	}
}

func TestBuildCoachFallbacks(t *testing.T) {
	active := 42.0
	target := 120
	progress := 35.0
	summary := CoachInputSummary{
		BaselineReady:   false,
		DataDays:        3,
		Conditions:      []string{},
		ActiveMinutes:   &active,
		TargetMinutes:   &target,
		ProgressPercent: &progress,
	}
	result := &TodayResult{
		Date:       time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
		Conditions: []ml.DailyCondition{},
		Summary:    &ml.DailySummary{BaselineReady: false, DataDays: 3},
	}

	// Baseline belum siap TAPI ada data: harus jawab data yang ada, bukan cuma "belajar baseline".
	insight := buildCoachInsightFallback(result, summary)
	if !strings.Contains(strings.ToLower(insight.Insight), "waktu aktif") {
		t.Fatalf("fallback harus menampilkan data aktif saat baseline belum siap: %s", insight.Insight)
	}
	if len(insight.Saran) == 0 || len(insight.Alasan) == 0 {
		t.Fatalf("fallback harus punya saran dan alasan: %+v", insight)
	}

	reply, saran := buildCoachChatFallback(result, summary)
	lowerReply := strings.ToLower(reply)
	if !strings.Contains(lowerReply, "waktu aktif") || !strings.Contains(lowerReply, "42") {
		t.Fatalf("chat fallback harus menyebut waktu aktif yang tersedia: %s", reply)
	}
	if !strings.Contains(lowerReply, "baseline") {
		t.Fatalf("chat fallback boleh sebut baseline singkat sebagai konteks: %s", reply)
	}
	if len(saran) == 0 {
		t.Fatal("chat fallback harus punya saran")
	}

	// Baseline belum siap dan tidak ada data sama sekali: baru jelaskan dengan jujur.
	noDataSummary := CoachInputSummary{BaselineReady: false, DataDays: 1}
	noDataInsight := buildCoachInsightFallback(result, noDataSummary)
	if !strings.Contains(strings.ToLower(noDataInsight.Insight), "belajar baseline") {
		t.Fatalf("fallback tanpa data harus tetap menjelaskan baseline: %s", noDataInsight.Insight)
	}
	noDataReply, _ := buildCoachChatFallback(result, noDataSummary)
	if !strings.Contains(strings.ToLower(noDataReply), "belajar baseline") {
		t.Fatalf("chat fallback tanpa data harus tetap menjelaskan baseline: %s", noDataReply)
	}

	// Tanpa ringkasan sama sekali: jangan mengarang angka.
	emptyInsight := buildCoachInsightFallback(nil, CoachInputSummary{})
	if !strings.Contains(strings.ToLower(emptyInsight.Insight), "belum punya ringkasan") {
		t.Fatalf("fallback tanpa data salah: %s", emptyInsight.Insight)
	}

	// Kondisi stres tinggi memilih saran yang relevan.
	stressSuggestions := coachFallbackSuggestions(CoachInputSummary{Conditions: []string{"stres_tinggi"}}, true)
	if len(stressSuggestions) == 0 || !strings.Contains(strings.ToLower(stressSuggestions[0]), "jeda") {
		t.Fatalf("saran stres tinggi salah: %v", stressSuggestions)
	}
}

func TestNewGeminiClientRequiresKey(t *testing.T) {
	if client := NewGeminiClient(nil); client != nil {
		t.Fatal("config nil harus menghasilkan client nil")
	}
	if client := NewGeminiClient(&config.Config{LLMProvider: "gemini"}); client != nil {
		t.Fatal("API key kosong harus menghasilkan client nil")
	}
	if client := NewGeminiClient(&config.Config{LLMProvider: "openai", LLMAPIKey: "x"}); client != nil {
		t.Fatal("provider non-gemini harus menghasilkan client nil")
	}
	client := NewGeminiClient(&config.Config{LLMProvider: "gemini", LLMAPIKey: "secret", LLMModel: "models/gemini-test"})
	if client == nil || client.Model() != "gemini-test" {
		t.Fatalf("client gemini tidak terbentuk dengan benar: %+v", client)
	}
}

func TestGeminiClientGenerate(t *testing.T) {
	var gotPath, gotKey, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-goog-api-key")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"reply\":\"halo\"}"}]},"finishReason":"STOP"}]}`))
	}))
	defer server.Close()

	client := &GeminiClient{
		apiKey:  "secret-key",
		model:   "gemini-test",
		baseURL: server.URL,
		http:    server.Client(),
	}

	text, err := client.Generate(context.Background(), "sistem", "pengguna")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if text != `{"reply":"halo"}` {
		t.Fatalf("text = %q", text)
	}
	if gotPath != "/v1beta/models/gemini-test:generateContent" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotKey != "secret-key" {
		t.Fatalf("header x-goog-api-key = %q", gotKey)
	}
	if strings.Contains(server.URL+gotPath, "secret-key") || strings.Contains(gotBody, "secret-key") {
		t.Fatal("API key tidak boleh muncul di URL atau body")
	}
	if !strings.Contains(gotBody, "sistem") || !strings.Contains(gotBody, "pengguna") {
		t.Fatalf("body tidak memuat prompt: %s", gotBody)
	}
}

func TestGeminiClientGenerateErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"code":429,"message":"quota habis","status":"RESOURCE_EXHAUSTED"}}`))
	}))
	defer server.Close()

	client := &GeminiClient{
		apiKey:  "secret-key",
		model:   "gemini-test",
		baseURL: server.URL,
		http:    server.Client(),
	}
	if _, err := client.Generate(context.Background(), "sistem", "pengguna"); err == nil {
		t.Fatal("status non-2xx harus menghasilkan error")
	}
	if _, err := client.Generate(context.Background(), "sistem", "  "); err == nil {
		t.Fatal("prompt kosong harus menghasilkan error")
	}

	empty := &GeminiClient{apiKey: "", model: "gemini-test", baseURL: server.URL, http: server.Client()}
	if _, err := empty.Generate(context.Background(), "sistem", "pengguna"); err == nil {
		t.Fatal("API key kosong harus menghasilkan error")
	}
}

func TestNewGeminiClientDefaultModel(t *testing.T) {
	client := NewGeminiClient(&config.Config{LLMProvider: "gemini", LLMAPIKey: "secret"})
	if client == nil {
		t.Fatal("client gemini seharusnya terbentuk")
	}
	if client.Model() != "gemini-3.8-flash" {
		t.Fatalf("model default = %q, want gemini-3.8-flash", client.Model())
	}
}

func TestClassifyCoachMessageScope(t *testing.T) {
	cases := []struct {
		text string
		want coachIntent
	}{
		{"Apa tujuan aplikasi ini dibuat?", coachIntentAppInfo},
		{"Kenapa aplikasi ini dibuat?", coachIntentAppInfo},
		{"Apa itu Mindscape?", coachIntentAppInfo},
		{"Apakah data saya aman?", coachIntentAppInfo},
		{"Fitur apa saja di aplikasi ini?", coachIntentAppInfo},
		{"Kamu siapa?", coachIntentAppInfo},
		{"Kapan Indonesia merdeka?", coachIntentOffTopic},
		{"Siapa presiden Indonesia?", coachIntentOffTopic},
		{"Apa ibu kota Indonesia?", coachIntentOffTopic},
		{"Berapa 2 + 2?", coachIntentOffTopic},
		{"Resep rendang dong", coachIntentOffTopic},
		{"Terjemahkan selamat pagi ke bahasa Inggris", coachIntentOffTopic},
		{"Kapan kamu lahir?", coachIntentOffTopic},
		{"Harga saham hari ini", coachIntentOffTopic},
		{"Siapa penemu lampu?", coachIntentOffTopic},
		{"asdfghjkl", coachIntentNonsense},
		{"???", coachIntentNonsense},
		{"wkwkwkwk", coachIntentNonsense},
		{"tes 123", coachIntentNonsense},
		{"p", coachIntentNonsense},
		{"gabut", coachIntentNonsense},
		{"123456", coachIntentNonsense},
		{"aaaaaa", coachIntentNonsense},
		{"bcdfghj", coachIntentNonsense},
		{"Aku merasa fokusku menurun akhir-akhir ini.", coachIntentOnTopic},
		{"Langkah kecil apa yang bisa aku coba?", coachIntentOnTopic},
		{"Aku capek belajar matematika dan sulit fokus.", coachIntentOnTopic},
		{"Aku stres memikirkan berita hari ini.", coachIntentOnTopic},
		{"Apa itu burnout?", coachIntentOnTopic},
		{"Apa tujuan hidupku?", coachIntentOnTopic},
		{"Aku sedih dan tidak bisa tidur.", coachIntentOnTopic},
		{"Badan pegal dan lelah banget, peregangan apa yang cocok?", coachIntentOnTopic},
		{"Tips biar tidur lebih nyenyak dan badan segar?", coachIntentOnTopic},
		{"Kepala agak pusing karena kurang minum air putih.", coachIntentOnTopic},
		{"Aku nyaman pakai aplikasi ini.", coachIntentOnTopic},
		{"Aku menghargai aplikasi ini.", coachIntentOnTopic},
		{"Beberapa hal membuat fokusku sulit.", coachIntentOnTopic},
		{"Aku susah bangun pagi, capek terus. Harus gimana?", coachIntentOnTopic},
		{"Lagi pilek dan badan pegel, enaknya olahraga nggak?", coachIntentOnTopic},
		{"Gimana cara biar ga gampang sakit?", coachIntentOnTopic},
		{"Aku lagi demam ringan, sebaiknya istirahat gimana?", coachIntentOnTopic},
		{"Kenapa aku gampang cemas sebelum presentasi?", coachIntentOnTopic},
		{"", coachIntentOnTopic},
	}
	for _, tc := range cases {
		if got := classifyCoachMessage(tc.text); got != tc.want {
			t.Fatalf("classifyCoachMessage(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestBuildCoachScopeResponse(t *testing.T) {
	appReply, appSaran := buildCoachScopeResponse(coachIntentAppInfo)
	if !strings.Contains(appReply, "Mindscape") || !strings.Contains(appReply, "bukan alat diagnosis") {
		t.Fatalf("jawaban app_info tidak akurat: %s", appReply)
	}
	if len(appSaran) == 0 || len(appSaran) > 3 {
		t.Fatalf("saran app_info tidak valid: %v", appSaran)
	}

	offReply, offSaran := buildCoachScopeResponse(coachIntentOffTopic)
	if !strings.Contains(offReply, "di luar cakupan") {
		t.Fatalf("jawaban off_topic tidak mengalihkan dengan jelas: %s", offReply)
	}
	if !strings.Contains(offReply, "kesehatan mental") || !strings.Contains(offReply, "kesehatan tubuh") {
		t.Fatalf("jawaban off_topic harus menyebut cakupan kesehatan mental & tubuh: %s", offReply)
	}
	if strings.Contains(offReply, "1945") || strings.Contains(offReply, "17 Agustus") {
		t.Fatalf("jawaban off_topic tidak boleh menjawab fakta di luar cakupan: %s", offReply)
	}
	if len(offSaran) == 0 || len(offSaran) > 3 {
		t.Fatalf("saran off_topic tidak valid: %v", offSaran)
	}

	nonsenseReply, nonsenseSaran := buildCoachScopeResponse(coachIntentNonsense)
	if !strings.Contains(nonsenseReply, "kesehatan mental") || !strings.Contains(nonsenseReply, "kesehatan tubuh") {
		t.Fatalf("jawaban nonsense harus mengarahkan ke kesehatan mental & tubuh: %s", nonsenseReply)
	}
	if len(nonsenseSaran) == 0 || len(nonsenseSaran) > 3 {
		t.Fatalf("saran nonsense tidak valid: %v", nonsenseSaran)
	}
}

func TestParseCoachChatTruncatesToPoint(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("poin ", CoachMaxChatWords+30))
	payload, err := json.Marshal(map[string]any{
		"scope": "on_topic",
		"reply": long,
		"saran": []string{"saran 1", "saran 2", "saran 3", "saran 4"},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	parsed, ok := parseCoachChat(string(payload))
	if !ok {
		t.Fatal("chat panjang seharusnya diterima lalu dipotong ke batas kata chat")
	}
	if got := len(strings.Fields(parsed.Reply)); got > CoachMaxChatWords {
		t.Fatalf("jumlah kata chat = %d, want <= %d", got, CoachMaxChatWords)
	}
	if len(parsed.Saran) != 3 {
		t.Fatalf("saran chat harus dipotong ke 3, dapat %d", len(parsed.Saran))
	}
}

func TestParseCoachChatScope(t *testing.T) {
	parsed, ok := parseCoachChat(`{"scope":"off_topic","reply":"","saran":[]}`)
	if !ok || parsed.Scope != coachScopeOffTopic || parsed.Reply != "" || len(parsed.Saran) != 0 {
		t.Fatalf("off_topic harus diterima tanpa reply: %+v (ok=%v)", parsed, ok)
	}

	parsed, ok = parseCoachChat(`{"scope":"ON_TOPIC","reply":"Coba jeda 5 menit.","saran":["Tarik napas."]}`)
	if !ok || parsed.Scope != coachScopeOnTopic || parsed.Reply != "Coba jeda 5 menit." {
		t.Fatalf("on_topic valid ditolak: %+v (ok=%v)", parsed, ok)
	}

	// Balasan lama tanpa scope tetap dianggap on_topic.
	parsed, ok = parseCoachChat(`{"reply":"Halo.","saran":[]}`)
	if !ok || parsed.Scope != coachScopeOnTopic {
		t.Fatalf("scope kosong harus default on_topic: %+v (ok=%v)", parsed, ok)
	}

	if _, ok := parseCoachChat(`{"scope":"rahasia","reply":"Halo.","saran":[]}`); ok {
		t.Fatal("scope tidak dikenal harus ditolak")
	}
	if _, ok := parseCoachChat(`{"scope":"off_topic","reply":"","saran":[]`); ok {
		t.Fatal("JSON rusak harus ditolak")
	}
}

func TestBuildCoachChatPromptIncludesTicket(t *testing.T) {
	ticket := issueCoachTicket("Kapan Indonesia merdeka?")
	prompt := buildCoachChatPrompt(ticket, []byte(`{"date":"2026-12-15"}`), nil, "Kapan Indonesia merdeka?")
	for _, want := range []string{`"ticket_status"`, "out_of_ticket", "Tiket jawaban", "Jangan menjawab pertanyaan di luar tiket"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt chat tidak memuat %q: %s", want, prompt)
		}
	}
}

func TestShouldPersistCoachTicket(t *testing.T) {
	cases := []struct {
		name      string
		message   string
		llmStatus string
		want      bool
	}{
		{"wellbeing", "Aku merasa fokusku menurun akhir-akhir ini.", coachTicketStatusOK, true},
		{"wellbeing tanpa status", "Aku merasa fokusku menurun akhir-akhir ini.", "", true},
		{"app info", "Apa tujuan aplikasi ini?", "", true},
		{"sapaan", "halo", "", false},
		{"off topic", "Kapan Indonesia merdeka?", "", false},
		{"asbun", "asdfghjkl", "", false},
		{"rekomendasi luar tiket", "Rekomendasi jurusan kuliah dong", "", false},
		{"data belum ada", "Berapa waktu aktif saya hari ini?", "", false},
		{"llm out of ticket", "Aku merasa fokusku menurun akhir-akhir ini.", coachTicketStatusOutOfTicket, false},
	}
	for _, tc := range cases {
		ticket := issueCoachTicket(tc.message)
		ticket = evaluateCoachTicket(ticket, CoachInputSummary{TopFactors: []string{}, Conditions: []string{}})
		if got := shouldPersistCoachTicket(ticket, tc.llmStatus); got != tc.want {
			t.Fatalf("%s: shouldPersistCoachTicket(%q, %q) = %v, want %v", tc.name, tc.message, tc.llmStatus, got, tc.want)
		}
	}
}

func TestCoachSummaryEnrichmentHelpers(t *testing.T) {
	summary := CoachInputSummary{Date: "2026-12-16", TopFactors: []string{}, Conditions: []string{}}

	applyActivityToSummary(&summary, &ActivityTodayResult{
		ActiveMinutes:   65.44,
		FocusSeconds:    2700, // 45 menit
		TargetMinutes:   120,
		ProgressPercent: 54.53,
		TargetReached:   false,
		Sessions:        3,
		TabSwitchCount:  8,
		LongestUndistractedSession: &ActivityLongestSession{
			DurationSecond: 1500, // 25 menit
		},
	})
	if summary.ActiveMinutes == nil || *summary.ActiveMinutes != 65.4 {
		t.Fatalf("active_minutes = %v, want 65.4", summary.ActiveMinutes)
	}
	if summary.FocusMinutes == nil || *summary.FocusMinutes != 45.0 {
		t.Fatalf("focus_minutes = %v, want 45.0", summary.FocusMinutes)
	}
	if summary.TargetMinutes == nil || *summary.TargetMinutes != 120 {
		t.Fatalf("target_minutes = %v, want 120", summary.TargetMinutes)
	}
	if summary.TabSwitchCount == nil || *summary.TabSwitchCount != 8 {
		t.Fatalf("tab_switch_count = %v, want 8", summary.TabSwitchCount)
	}
	if summary.LongestFocusMinutes == nil || *summary.LongestFocusMinutes != 25.0 {
		t.Fatalf("longest_focus_minutes = %v, want 25.0", summary.LongestFocusMinutes)
	}

	avgFocus := 34.6
	applyFocusClustersToSummary(&summary, []ml.FocusCluster{
		{Label: ml.FocusClusterJamEmas, PeakHours: ml.Int16Array{11, 9, 10, 13, 15}, AvgFocusMinutes: &avgFocus},
		{Label: ml.FocusClusterLesu, PeakHours: ml.Int16Array{16, 14}},
	})
	if len(summary.GoldenHours) != 4 || summary.GoldenHours[0] != "09:00" || summary.GoldenHours[3] != "13:00" {
		t.Fatalf("golden_hours = %v, want 4 jam terurut dari 09:00..13:00", summary.GoldenHours)
	}
	if summary.PeakDistraction != "14:00" {
		t.Fatalf("peak_distraction = %q, want 14:00", summary.PeakDistraction)
	}
	if summary.OptimalFocusMinutes == nil || *summary.OptimalFocusMinutes != 35 {
		t.Fatalf("optimal_focus_minutes = %v, want 35", summary.OptimalFocusMinutes)
	}

	today := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	applyForecastToSummary(&summary, []ml.Forecast{
		{TargetDate: today, BurnoutRisk: 0.35},
		{TargetDate: today.AddDate(0, 0, 1), BurnoutRisk: 0.42},
		{TargetDate: today.AddDate(0, 0, 2), BurnoutRisk: 0.55},
	}, today)
	if summary.ForecastRisk == nil || *summary.ForecastRisk != 0.35 {
		t.Fatalf("forecast_risk = %v, want 0.35", summary.ForecastRisk)
	}
	if summary.ForecastPeakRisk == nil || *summary.ForecastPeakRisk != 0.55 {
		t.Fatalf("forecast_peak_risk = %v, want 0.55", summary.ForecastPeakRisk)
	}
	if summary.ForecastDirection != "naik" || summary.ForecastRiskLevel != "sedang" {
		t.Fatalf("forecast direction/level = %q/%q, want naik/sedang", summary.ForecastDirection, summary.ForecastRiskLevel)
	}

	applyQuestsToSummary(&summary, []quests.QuestLog{
		{Status: quests.QuestLogStatusDone, Quest: &quests.Quest{Title: "Napas 4-7-8"}},
		{Status: quests.QuestLogStatusShown, Quest: &quests.Quest{Title: "Peregangan Leher"}},
	})
	if summary.QuestsDone == nil || *summary.QuestsDone != 1 || summary.QuestsTotal == nil || *summary.QuestsTotal != 2 {
		t.Fatalf("quests done/total = %v/%v, want 1/2", summary.QuestsDone, summary.QuestsTotal)
	}
	if len(summary.QuestsToday) != 2 || summary.QuestsToday[0] != "Napas 4-7-8 (done)" {
		t.Fatalf("quests_today = %v", summary.QuestsToday)
	}
}
