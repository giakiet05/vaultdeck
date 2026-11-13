package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// OpenAI is a Client for the OpenAI Chat Completions API (or any compatible
// server, e.g. a local Ollama via OPENAI_BASE_URL) using structured outputs.
type OpenAI struct {
	baseURL    string
	apiKey     string
	model      func() string
	httpClient *http.Client
	maxRetries int
	backoff    time.Duration
}

// NewOpenAI builds an OpenAI client.
//
// @param baseURL API root, e.g. https://api.openai.com/v1.
// @param apiKey bearer key.
// @param model returns the model to use per call (settings may override the default).
// @param httpClient transport; nil uses a client with a 3-minute timeout.
func NewOpenAI(baseURL, apiKey string, model func() string, httpClient *http.Client) *OpenAI {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 3 * time.Minute}
	}
	return &OpenAI{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		model:      model,
		httpClient: httpClient,
		maxRetries: 3,
		backoff:    2 * time.Second,
	}
}

// chatRequest is the subset of the Chat Completions request we send.
type chatRequest struct {
	Model          string         `json:"model"`
	Messages       []chatMessage  `json:"messages"`
	ResponseFormat responseFormat `json:"response_format"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type       string     `json:"type"`
	JSONSchema jsonSchema `json:"json_schema"`
}

type jsonSchema struct {
	Name   string         `json:"name"`
	Strict bool           `json:"strict"`
	Schema map[string]any `json:"schema"`
}

// chatResponse is the subset of the Chat Completions response we read.
type chatResponse struct {
	Choices []struct {
		Message struct {
			Content *string `json:"content"`
			Refusal *string `json:"refusal"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
	} `json:"usage"`
}

// apiError carries a non-2xx response.
type apiError struct {
	status int
	body   string
}

// Error implements error.
func (e *apiError) Error() string {
	return fmt.Sprintf("openai: HTTP %d: %s", e.status, e.body)
}

// retryable reports whether the request may succeed later.
func (e *apiError) retryable() bool {
	return e.status == http.StatusTooManyRequests || e.status >= 500
}

// Generate implements Client. 429/5xx and network errors are retried with
// exponential backoff (2s, 4s, 8s) unless ctx ends first.
func (c *OpenAI) Generate(ctx context.Context, req Request) (Result, error) {
	body, err := json.Marshal(chatRequest{
		Model: c.model(),
		Messages: []chatMessage{
			{Role: "system", Content: SystemPrompt},
			{Role: "user", Content: BuildUserPrompt(req)},
		},
		ResponseFormat: responseFormat{Type: "json_schema", JSONSchema: jsonSchema{
			Name: "flashcards", Strict: true, Schema: ResponseSchema(),
		}},
	})
	if err != nil {
		return Result{}, fmt.Errorf("openai: failed to encode request: %w", err)
	}

	delay := c.backoff
	for attempt := 0; ; attempt++ {
		res, err := c.once(ctx, body)
		if err == nil {
			return res, nil
		}
		var apiErr *apiError
		retry := ctx.Err() == nil && (!errors.As(err, &apiErr) || apiErr.retryable())
		if !retry || attempt >= c.maxRetries {
			return Result{}, err
		}
		slog.WarnContext(ctx, "openai request failed, retrying", "attempt", attempt+1, "delay", delay.String(), "error", err)
		select {
		case <-ctx.Done():
			return Result{}, fmt.Errorf("openai: %w", ctx.Err())
		case <-time.After(delay):
		}
		delay *= 2
	}
}

// once performs a single HTTP call and decodes the cards.
func (c *OpenAI) once(ctx context.Context, body []byte) (Result, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Result{}, fmt.Errorf("openai: failed to build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return Result{}, fmt.Errorf("openai: request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return Result{}, fmt.Errorf("openai: failed to read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Result{}, &apiError{status: resp.StatusCode, body: truncate(string(raw), 500)}
	}

	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return Result{}, fmt.Errorf("openai: invalid response JSON: %w", err)
	}
	if len(cr.Choices) == 0 {
		return Result{}, errors.New("openai: response has no choices")
	}
	msg := cr.Choices[0].Message
	if msg.Refusal != nil && *msg.Refusal != "" {
		return Result{}, fmt.Errorf("openai: model refused: %s", truncate(*msg.Refusal, 300))
	}
	if msg.Content == nil {
		return Result{}, fmt.Errorf("openai: empty message (finish_reason=%s)", cr.Choices[0].FinishReason)
	}
	var out struct {
		Cards []CardDraft `json:"cards"`
	}
	if err := json.Unmarshal([]byte(*msg.Content), &out); err != nil {
		return Result{}, fmt.Errorf("openai: model output is not valid card JSON (finish_reason=%s): %w", cr.Choices[0].FinishReason, err)
	}
	return Result{Cards: out.Cards, Usage: Usage{InputTokens: cr.Usage.PromptTokens, OutputTokens: cr.Usage.CompletionTokens}}, nil
}

// truncate shortens s to n bytes for error messages.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
