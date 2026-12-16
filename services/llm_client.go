package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
)

// LLMClient adalah antarmuka kecil agar coach dapat diuji tanpa jaringan.
// Implementasi nyata hanya boleh berjalan di server; API key tidak pernah
// dikirim ke frontend.
type LLMClient interface {
	Generate(ctx context.Context, systemPrompt, userPrompt string) (string, error)
	Model() string
}

const (
	defaultGeminiBaseURL = "https://generativelanguage.googleapis.com"
	defaultLLMTimeout    = 8 * time.Second
	maxLLMResponseBytes  = 1 << 20 // 1 MiB
	llmCacheTTL          = 2 * time.Minute
	llmCacheMaxEntries   = 256
)

type llmCacheEntry struct {
	text      string
	expiresAt time.Time
}

// GeminiClient memanggil Gemini generateContent dengan response JSON.
type GeminiClient struct {
	apiKey  string
	model   string
	baseURL string
	http    *http.Client

	mu    sync.Mutex
	cache map[string]llmCacheEntry
}

// NewGeminiClient mengembalikan nil bila provider bukan gemini atau API key
// kosong. Dengan begitu aplikasi tetap berjalan memakai fallback template.
func NewGeminiClient(cfg *config.Config) LLMClient {
	if cfg == nil {
		return nil
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.LLMProvider))
	if provider != "" && provider != "gemini" {
		return nil
	}
	apiKey := strings.TrimSpace(cfg.LLMAPIKey)
	if apiKey == "" {
		return nil
	}
	timeout := cfg.LLMTimeout
	if timeout <= 0 {
		timeout = defaultLLMTimeout
	}
	model := strings.TrimSpace(cfg.LLMModel)
	if model == "" {
		model = "gemini-3.8-flash"
	}
	model = strings.TrimPrefix(model, "models/")

	return &GeminiClient{
		apiKey:  apiKey,
		model:   model,
		baseURL: defaultGeminiBaseURL,
		http:    &http.Client{Timeout: timeout},
	}
}

// Model mengembalikan nama model yang dipakai (aman ditampilkan).
func (c *GeminiClient) Model() string { return c.model }

type geminiPart struct {
	Text    string `json:"text"`
	Thought bool   `json:"thought,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiThinkingConfig struct {
	ThinkingBudget *int   `json:"thinkingBudget,omitempty"`
	ThinkingLevel  string `json:"thinkingLevel,omitempty"`
}

type geminiGenerationConfig struct {
	Temperature      float64               `json:"temperature,omitempty"`
	MaxOutputTokens  int                   `json:"maxOutputTokens,omitempty"`
	ResponseMimeType string                `json:"responseMimeType,omitempty"`
	ThinkingConfig   *geminiThinkingConfig `json:"thinkingConfig,omitempty"`
}

type geminiRequest struct {
	SystemInstruction *geminiContent         `json:"systemInstruction,omitempty"`
	Contents          []geminiContent        `json:"contents"`
	GenerationConfig  geminiGenerationConfig `json:"generationConfig"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []geminiPart `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

// Generate mengirim prompt ke Gemini dan mengembalikan teks mentah. API key
// dikirim lewat header, bukan query string, agar tidak mudah bocor di log.
func (c *GeminiClient) Generate(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	if c == nil || strings.TrimSpace(c.apiKey) == "" {
		return "", fmt.Errorf("llm tidak dikonfigurasi")
	}
	if strings.TrimSpace(userPrompt) == "" {
		return "", fmt.Errorf("prompt kosong")
	}

	cacheKey := llmPromptCacheKey(c.model, systemPrompt, userPrompt)
	if cached, ok := c.getCached(cacheKey); ok {
		return cached, nil
	}

	body, err := json.Marshal(geminiRequest{
		SystemInstruction: &geminiContent{Parts: []geminiPart{{Text: systemPrompt}}},
		Contents:          []geminiContent{{Role: "user", Parts: []geminiPart{{Text: userPrompt}}}},
		GenerationConfig: geminiGenerationConfig{
			Temperature:      0.3,
			MaxOutputTokens:  1024,
			ResponseMimeType: "application/json",
			ThinkingConfig:   thinkingConfigForModel(c.model),
		},
	})
	if err != nil {
		return "", err
	}

	url := strings.TrimRight(c.baseURL, "/") + "/v1beta/models/" + c.model + ":generateContent"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.apiKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxLLMResponseBytes))
	if err != nil {
		return "", err
	}

	var parsed geminiResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("respons llm tidak valid (status %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || parsed.Error != nil {
		message := "tanpa pesan"
		if parsed.Error != nil && strings.TrimSpace(parsed.Error.Message) != "" {
			message = parsed.Error.Message
		}
		return "", fmt.Errorf("llm menolak permintaan (status %d): %s", resp.StatusCode, message)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("llm tidak mengembalikan teks")
	}

	var text strings.Builder
	for _, part := range parsed.Candidates[0].Content.Parts {
		if part.Thought {
			continue
		}
		text.WriteString(part.Text)
	}
	out := strings.TrimSpace(text.String())
	if out == "" {
		return "", fmt.Errorf("llm mengembalikan teks kosong (finishReason=%s)", parsed.Candidates[0].FinishReason)
	}
	c.putCached(cacheKey, out)
	return out, nil
}

// thinkingConfigForModel menekan pemakaian token reasoning internal pada model
// generasi baru agar balasan singkat Coach tetap cepat, murah, dan tidak
// terpotong sebelum JSON selesai ditulis.
func thinkingConfigForModel(model string) *geminiThinkingConfig {
	lower := strings.ToLower(strings.TrimSpace(model))
	switch {
	case strings.HasPrefix(lower, "gemini-3"), strings.HasPrefix(lower, "gemini-4"):
		return &geminiThinkingConfig{ThinkingLevel: "LOW"}
	case strings.HasPrefix(lower, "gemini-2.5"):
		zero := 0
		return &geminiThinkingConfig{ThinkingBudget: &zero}
	default:
		return nil
	}
}

func llmPromptCacheKey(model, systemPrompt, userPrompt string) string {
	sum := sha256.Sum256([]byte(model + "\x00" + systemPrompt + "\x00" + userPrompt))
	return hex.EncodeToString(sum[:])
}

func (c *GeminiClient) getCached(key string) (string, bool) {
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		return "", false
	}
	entry, ok := c.cache[key]
	if !ok {
		return "", false
	}
	if now.After(entry.expiresAt) {
		delete(c.cache, key)
		return "", false
	}
	return entry.text, true
}

func (c *GeminiClient) putCached(key, text string) {
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		c.cache = make(map[string]llmCacheEntry, 32)
	}
	if len(c.cache) >= llmCacheMaxEntries {
		for k, v := range c.cache {
			if now.After(v.expiresAt) {
				delete(c.cache, k)
			}
		}
		if len(c.cache) >= llmCacheMaxEntries {
			for k := range c.cache {
				delete(c.cache, k)
				break
			}
		}
	}
	c.cache[key] = llmCacheEntry{
		text:      text,
		expiresAt: now.Add(llmCacheTTL),
	}
}
