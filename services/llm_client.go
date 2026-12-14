package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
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
)

// GeminiClient memanggil Gemini generateContent dengan response JSON.
type GeminiClient struct {
	apiKey  string
	model   string
	baseURL string
	http    *http.Client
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
		model = "gemini-2.0-flash"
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
	Text string `json:"text"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiGenerationConfig struct {
	Temperature      float64 `json:"temperature,omitempty"`
	MaxOutputTokens  int     `json:"maxOutputTokens,omitempty"`
	ResponseMimeType string  `json:"responseMimeType,omitempty"`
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

	body, err := json.Marshal(geminiRequest{
		SystemInstruction: &geminiContent{Parts: []geminiPart{{Text: systemPrompt}}},
		Contents:          []geminiContent{{Role: "user", Parts: []geminiPart{{Text: userPrompt}}}},
		GenerationConfig: geminiGenerationConfig{
			Temperature:      0.4,
			MaxOutputTokens:  512,
			ResponseMimeType: "application/json",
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
		text.WriteString(part.Text)
	}
	out := strings.TrimSpace(text.String())
	if out == "" {
		return "", fmt.Errorf("llm mengembalikan teks kosong")
	}
	return out, nil
}
