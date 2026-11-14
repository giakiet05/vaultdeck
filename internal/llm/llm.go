// Package llm defines the provider-agnostic card generation contract, the prompt
// and JSON schema shared by providers, and the provider implementations.
package llm

import (
	"context"
	"errors"

	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

// ErrNotConfigured is returned when no API key/provider is configured.
var ErrNotConfigured = errors.New("LLM provider is not configured (set OPENAI_API_KEY)")

// CardDraft is one card proposed by the model, before validation.
type CardDraft struct {
	Type settings.CardType `json:"type"`
	// Front is the question; for cloze it is the sentence with {{answer}} deletions.
	Front string `json:"front"`
	// Back is the answer; for cloze extra context; for MCQ the explanation.
	Back string `json:"back"`
	// Options are MCQ choices (empty for other types).
	Options []string `json:"options"`
	// AnswerIndex is the index of the correct MCQ option (-1 for other types).
	AnswerIndex int `json:"answer_index"`
	// Variations are alternative phrasings of Front (empty unless requested).
	Variations []string `json:"variations"`
	// Tags are short topic tags.
	Tags []string `json:"tags"`
	// Rubric lists the key points a challenge answer must cover (empty for other types).
	Rubric []string `json:"rubric"`
}

// Request asks for cards from one chunk of a note.
type Request struct {
	// NoteTitle is the note's title (first H1 or file name).
	NoteTitle string
	// Section is the heading path of the chunk ("Channels > Buffered"), may be empty.
	Section string
	// Content is the Markdown chunk.
	Content string
	// Tags are the note's frontmatter tags, offered to the model.
	Tags []string
	// Options are the effective deck generation options.
	Options settings.GenerationOptions
	// TargetCards is the desired number of cards for this chunk.
	TargetCards int
	// Avoid lists existing questions the model must not repeat.
	Avoid []string
}

// Usage reports token consumption.
type Usage struct {
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`
}

// Result is a provider response.
type Result struct {
	Cards []CardDraft
	Usage Usage
}

// Client generates flashcards. Implementations must be safe for concurrent use.
type Client interface {
	// Generate returns proposed cards for req. Errors are wrapped with provider context.
	Generate(ctx context.Context, req Request) (Result, error)
}

// Grader grades a written answer to a challenge card. Implementations must be
// safe for concurrent use.
type Grader interface {
	// Grade judges req.Answer against the rubric. Errors are wrapped with provider context.
	Grade(ctx context.Context, req GradeRequest) (GradeResult, error)
}

// Provider is an LLM backend that both generates cards and grades answers.
type Provider interface {
	Client
	Grader
}

// Unconfigured is a Provider that always fails with ErrNotConfigured, used when no
// provider is set so the rest of the app still works.
type Unconfigured struct{}

// Generate implements Client.
func (Unconfigured) Generate(context.Context, Request) (Result, error) {
	return Result{}, ErrNotConfigured
}

// Grade implements Grader.
func (Unconfigured) Grade(context.Context, GradeRequest) (GradeResult, error) {
	return GradeResult{}, ErrNotConfigured
}
