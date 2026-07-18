package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"hyperliquid-agent/internal/config"
)

// ChatRequest represents a chat completion request compatible with OpenAI API format.
type ChatRequest struct {
	Model       string        `json:"model"`
	Messages    []ChatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
}

// ChatMessage represents a single message in a chat conversation.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatResponse represents a chat completion response.
type ChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Provider is the interface for AI/LLM chat completions.
type Provider interface {
	Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error)
	TestConnection(ctx context.Context) error
	UpdateConfig(cfg *config.AIConfig)
}

// OpenAIProvider implements Provider using OpenAI-compatible HTTP API.
type OpenAIProvider struct {
	baseURL string
	apiKey  string
	model   string
	client  *http.Client
}

// NewOpenAIProvider creates a new OpenAIProvider from an AIConfig.
func NewOpenAIProvider(cfg *config.AIConfig) *OpenAIProvider {
	transport := &http.Transport{
		MaxIdleConns:        10,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  false,
	}

	return &OpenAIProvider{
		baseURL: cfg.BaseURL,
		apiKey:  cfg.APIKey,
		model:   cfg.Model,
		client: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
	}
}

// Chat sends a chat completion request and returns the response.
func (p *OpenAIProvider) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	if req.Model == "" {
		req.Model = p.model
	}
	if req.Temperature == 0 {
		req.Temperature = 0.7
	}
	if req.MaxTokens == 0 {
		req.MaxTokens = 2048
	}

	url := p.baseURL + "/chat/completions"

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal chat request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create http request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}

	var chatResp ChatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return nil, fmt.Errorf("unmarshal chat response: %w", err)
	}

	if len(chatResp.Choices) == 0 {
		return nil, fmt.Errorf("no choices in response")
	}

	return &chatResp, nil
}

// TestConnection sends a simple ping message to verify the API is reachable and responding.
func (p *OpenAIProvider) TestConnection(ctx context.Context) error {
	req := &ChatRequest{
		Model: p.model,
		Messages: []ChatMessage{
			{
				Role:    "user",
				Content: "Respond with the single word 'ok'.",
			},
		},
		Temperature: 0,
		MaxTokens:   10,
	}

	resp, err := p.Chat(ctx, req)
	if err != nil {
		return fmt.Errorf("connection test failed: %w", err)
	}

	if len(resp.Choices) == 0 || resp.Choices[0].Message.Content == "" {
		return fmt.Errorf("connection test: empty response")
	}

	return nil
}

// UpdateConfig updates the provider's configuration.
func (p *OpenAIProvider) UpdateConfig(cfg *config.AIConfig) {
	if cfg.BaseURL != "" {
		p.baseURL = cfg.BaseURL
	}
	if cfg.APIKey != "" {
		p.apiKey = cfg.APIKey
	}
	if cfg.Model != "" {
		p.model = cfg.Model
	}
	p.client.Timeout = 30 * time.Second
}
