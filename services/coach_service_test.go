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
	summary := CoachInputSummary{
		BaselineReady: false,
		DataDays:      3,
		Conditions:    []string{},
	}
	result := &TodayResult{
		Date:       time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
		Conditions: []ml.DailyCondition{},
		Summary:    &ml.DailySummary{BaselineReady: false, DataDays: 3},
	}

	insight := buildCoachInsightFallback(result, summary)
	if !strings.Contains(strings.ToLower(insight.Insight), "belajar baseline") {
		t.Fatalf("fallback learning tidak menyebut baseline: %s", insight.Insight)
	}
	if len(insight.Saran) == 0 || len(insight.Alasan) == 0 {
		t.Fatalf("fallback harus punya saran dan alasan: %+v", insight)
	}

	reply, saran := buildCoachChatFallback(result, summary)
	if !strings.Contains(strings.ToLower(reply), "belajar baseline") {
		t.Fatalf("chat fallback learning salah: %s", reply)
	}
	if len(saran) == 0 {
		t.Fatal("chat fallback harus punya saran")
	}

	// Tanpa ringkasan sama sekali: jangan mengarang angka.
	emptyInsight := buildCoachInsightFallback(nil, CoachInputSummary{})
	if !strings.Contains(strings.ToLower(emptyInsight.Insight), "belum punya ringkasan") {
		t.Fatalf("fallback tanpa data salah: %s", emptyInsight.Insight)
	}

	// Kondisi stres tinggi memilih saran yang relevan.
	stressSuggestions := coachFallbackSuggestions([]string{"stres_tinggi"}, true)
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
