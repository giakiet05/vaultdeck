package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

// baseRequest returns a request using default options.
func baseRequest() Request {
	return Request{
		NoteTitle:   "Go channels",
		Section:     "Buffered",
		Content:     "A buffered channel blocks only when full.",
		Tags:        []string{"go"},
		Options:     settings.Defaults().Generation,
		TargetCards: 3,
		Avoid:       []string{"What is a channel?"},
	}
}

func TestBuildUserPrompt(t *testing.T) {
	req := baseRequest()
	req.Options.Language = "en"
	req.Options.CustomInstructions = "focus on deadlocks"
	req.Options.CardTypes = map[settings.CardType]int{settings.CardBasic: 3, settings.CardCloze: 1}
	p := BuildUserPrompt(req)
	for _, want := range []string{
		"about 3 flashcards", "basic ~75%", "cloze ~25%", "in English", "focus on deadlocks",
		"What is a channel?", "Section: Buffered", "<note>\nA buffered channel", "note tags when relevant: go",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "mcq") {
		t.Error("disabled type mentioned")
	}
}

func TestResponseSchemaIsStrictCompatible(t *testing.T) {
	s := ResponseSchema()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	// Strict mode requires every property to be listed in required.
	card := s["properties"].(map[string]any)["cards"].(map[string]any)["items"].(map[string]any)
	props := card["properties"].(map[string]any)
	if len(card["required"].([]string)) != len(props) {
		t.Fatalf("all card properties must be required: %s", raw)
	}
}

// openAIStub returns a server answering Chat Completions with content and counts calls.
func openAIStub(t *testing.T, failFirst int, content string) (*httptest.Server, *atomic.Int32, *[]byte) {
	t.Helper()
	var calls atomic.Int32
	var lastBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		lastBody, _ = io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer sk-test" || r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "bad request shape", 400)
			return
		}
		if int(n) <= failFirst {
			http.Error(w, `{"error":"rate limited"}`, 429)
			return
		}
		resp := map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 100, "completion_tokens": 50},
		}
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("encode: %v", err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &calls, &lastBody
}

func TestOpenAI_GenerateRetriesAndDecodes(t *testing.T) {
	content := `{"cards":[{"type":"basic","front":"Q","back":"A","options":[],"answer_index":-1,"variations":[],"tags":["go"]}]}`
	srv, calls, body := openAIStub(t, 2, content)
	c := NewOpenAI(srv.URL+"/v1", "sk-test", func() string { return "test-model" }, nil)
	c.backoff = time.Millisecond

	res, err := c.Generate(context.Background(), baseRequest())
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 || len(res.Cards) != 1 || res.Cards[0].Front != "Q" || res.Usage.InputTokens != 100 {
		t.Fatalf("calls=%d res=%+v", calls.Load(), res)
	}
	var sent chatRequest
	if err := json.Unmarshal(*body, &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Model != "test-model" || !sent.ResponseFormat.JSONSchema.Strict || len(sent.Messages) != 2 {
		t.Fatalf("unexpected request: %+v", sent)
	}
	// Some models (e.g. gpt-6-luna) reject sampling params, so the request must never carry them.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(*body, &raw); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"temperature", "top_p"} {
		if _, ok := raw[k]; ok {
			t.Fatalf("request must not send %q: %s", k, *body)
		}
	}
}

func TestOpenAI_GivesUpOnClientErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"bad key"}`, 401)
	}))
	defer srv.Close()
	c := NewOpenAI(srv.URL, "sk-test", func() string { return "m" }, nil)
	c.backoff = time.Millisecond
	_, err := c.Generate(context.Background(), baseRequest())
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenAI_RejectsMalformedOutput(t *testing.T) {
	srv, calls, _ := openAIStub(t, 0, `not json`)
	c := NewOpenAI(srv.URL+"/v1", "sk-test", func() string { return "m" }, nil)
	c.backoff = time.Millisecond
	if _, err := c.Generate(context.Background(), baseRequest()); err == nil {
		t.Fatal("expected error")
	}
	// Model output is non-deterministic, so malformed output is retried.
	if calls.Load() != 4 {
		t.Fatalf("calls = %d, want 4 (1 + 3 retries)", calls.Load())
	}
}

func TestFakeRespectsTargetAndType(t *testing.T) {
	req := baseRequest()
	req.Content = "line one\nline two\nline three\nline four"
	req.Options.CardTypes = map[settings.CardType]int{settings.CardCloze: 1}
	res, err := Fake{}.Generate(context.Background(), req)
	if err != nil || len(res.Cards) != 3 || res.Cards[0].Type != settings.CardCloze || !strings.Contains(res.Cards[0].Front, "{{one}}") {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}
