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

// Generate implements Client.
func (c *OpenAI) Generate(ctx context.Context, req Request) (Result, error) {
	var out struct {
		Cards []CardDraft `json:"cards"`
	}
	usage, err := c.complete(ctx, SystemPrompt, BuildUserPrompt(req), "flashcards", ResponseSchema(), &out)
	if err != nil {
		return Result{}, err
	}
	return Result{Cards: out.Cards, Usage: usage}, nil
}

// Grade implements Grader.
func (c *OpenAI) Grade(ctx context.Context, req GradeRequest) (GradeResult, error) {
	var out GradeResult
	usage, err := c.complete(ctx, GradeSystemPrompt, BuildGradePrompt(req), "grade", GradeSchema(), &out)
	if err != nil {
		return GradeResult{}, err
	}
	out.Usage = usage
	return out, nil
}

// complete sends a structured-output chat request and decodes the message into out.
// 429/5xx, network errors and malformed output are retried with exponential
// backoff (2s, 4s, 8s) unless ctx ends first. No sampling params are sent: some
// models reject them.
//
// @param system system prompt.
// @param user user message.
// @param schemaName name of the JSON schema.
// @param schema strict JSON schema the output must follow.
// @param out pointer the JSON content is decoded into.
// @returns token usage of the successful call.
func (c *OpenAI) complete(ctx context.Context, system, user, schemaName string, schema map[string]any, out any) (Usage, error) {
	model := c.model()
	if override, ok := ctx.Value(modelKey{}).(string); ok && override != "" {
		model = override
	}
	body, err := json.Marshal(chatRequest{
		Model: model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		ResponseFormat: responseFormat{Type: "json_schema", JSONSchema: jsonSchema{
			Name: schemaName, Strict: true, Schema: schema,
		}},
	})
	if err != nil {
		return Usage{}, fmt.Errorf("openai: failed to encode request: %w", err)
	}

	delay := c.backoff
	for attempt := 0; ; attempt++ {
		content, usage, finish, err := c.once(ctx, body)
		if err == nil {
			if derr := json.Unmarshal([]byte(content), out); derr != nil {
				err = fmt.Errorf("openai: model output is not valid %s JSON (finish_reason=%s): %w", schemaName, finish, derr)
			} else {
				return usage, nil
			}
		}
		var apiErr *apiError
		retry := ctx.Err() == nil && (!errors.As(err, &apiErr) || apiErr.retryable())
		if !retry || attempt >= c.maxRetries {
			return Usage{}, err
		}
		slog.WarnContext(ctx, "openai request failed, retrying", "schema", schemaName, "attempt", attempt+1, "delay", delay.String(), "error", err)
		select {
		case <-ctx.Done():
			return Usage{}, fmt.Errorf("openai: %w", ctx.Err())
		case <-time.After(delay):
		}
		delay *= 2
	}
}

// once performs a single HTTP call and returns the message content.
func (c *OpenAI) once(ctx context.Context, body []byte) (string, Usage, string, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", Usage{}, "", fmt.Errorf("openai: failed to build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return "", Usage{}, "", fmt.Errorf("openai: request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", Usage{}, "", fmt.Errorf("openai: failed to read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", Usage{}, "", &apiError{status: resp.StatusCode, body: truncate(string(raw), 500)}
	}

	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return "", Usage{}, "", fmt.Errorf("openai: invalid response JSON: %w", err)
	}
	if len(cr.Choices) == 0 {
		return "", Usage{}, "", errors.New("openai: response has no choices")
	}
	msg := cr.Choices[0].Message
	finish := cr.Choices[0].FinishReason
	if msg.Refusal != nil && *msg.Refusal != "" {
		return "", Usage{}, "", fmt.Errorf("openai: model refused: %s", truncate(*msg.Refusal, 300))
	}
	if msg.Content == nil {
		return "", Usage{}, "", fmt.Errorf("openai: empty message (finish_reason=%s)", finish)
	}
	return *msg.Content, Usage{InputTokens: cr.Usage.PromptTokens, OutputTokens: cr.Usage.CompletionTokens}, finish, nil
}

// truncate shortens s to n bytes for error messages.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// modelKey carries an account's effective model without mutable shared client state.
type modelKey struct{}

// WithModel sets a per-operation model override; an empty value uses the server default.
func WithModel(ctx context.Context, model string) context.Context {
	return context.WithValue(ctx, modelKey{}, model)
}
