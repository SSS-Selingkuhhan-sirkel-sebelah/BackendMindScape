package services

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
)

// TestGeminiLiveAPI adalah pemeriksaan konektivitas ke API Gemini sungguhan.
// Tes ini otomatis dilewati bila GEMINI_API_KEY belum diset, sehingga suite
// unit tetap bisa dijalankan tanpa kredensial.
//
// Cara menjalankan:
//
//	GEMINI_API_KEY=... go test ./services -run TestGeminiLiveAPI -v -count=1
//
// Bisa juga menyertakan LLM_MODEL=gemini-3.8-flash (atau model lain yang
// mendukung generateContent) dan LLM_TIMEOUT=20s.
func TestGeminiLiveAPI(t *testing.T) {
	apiKey := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if apiKey == "" {
		t.Skip("GEMINI_API_KEY belum diset; lewati pemanggilan API sungguhan")
	}

	model := strings.TrimSpace(os.Getenv("LLM_MODEL"))
	if model == "" {
		model = "gemini-3.8-flash"
	}
	client := NewGeminiClient(&config.Config{
		LLMProvider: "gemini",
		LLMAPIKey:   apiKey,
		LLMModel:    model,
		LLMTimeout:  20 * time.Second,
	})
	if client == nil {
		t.Fatalf("client Gemini tidak terbentuk untuk model %q", model)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	message := "Aku capek setelah belajar, kasih satu saran singkat yang aman."
	ticket := issueCoachTicket(message)
	userPrompt := buildCoachChatPrompt(ticket, []byte(`{"date":"2026-12-18","conditions":[]}`), nil, message)

	raw, err := client.Generate(ctx, coachChatSystemPrompt, userPrompt)
	if err != nil {
		t.Fatalf("panggilan Gemini live gagal (model=%s): %v", model, err)
	}
	parsed, ok := parseCoachChat(raw)
	if !ok {
		t.Fatalf("balasan Gemini live bukan JSON Coach yang valid: %s", truncateRunes(raw, 300))
	}
	if parsed.Reply == "" {
		t.Fatal("balasan Gemini live tidak memuat reply")
	}
	t.Logf("Gemini live OK (model=%s): %s", model, truncateRunes(parsed.Reply, 160))
}
