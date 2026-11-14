// Package settings defines the global configuration document, per-deck overrides
// and the merge that yields the options actually used for a deck.
package settings

import (
	"errors"
	"fmt"
	"time"
)

// CardType is one of the supported flashcard kinds.
type CardType string

// Supported card types.
const (
	CardBasic    CardType = "basic"
	CardCloze    CardType = "cloze"
	CardMCQ      CardType = "mcq"
	CardReversed CardType = "reversed"
	// CardChallenge is an open prompt answered in writing and graded by the LLM
	// against a rubric (ADR 0006).
	CardChallenge CardType = "challenge"
)

// AllCardTypes lists every valid CardType.
var AllCardTypes = []CardType{CardBasic, CardCloze, CardMCQ, CardReversed, CardChallenge}

// Valid reports whether t is a supported card type.
func (t CardType) Valid() bool {
	for _, c := range AllCardTypes {
		if t == c {
			return true
		}
	}
	return false
}

// GenerationOptions steer how the LLM turns a note into cards.
type GenerationOptions struct {
	// CardTypes maps each enabled type to a relative weight (0 disables it).
	CardTypes map[CardType]int `json:"card_types"`
	// Difficulty is recall | understanding | application.
	Difficulty string `json:"difficulty"`
	// Density is low | medium | high (cards per ~500 words).
	Density string `json:"density"`
	// MaxCardsPerNote caps the cards produced from one note.
	MaxCardsPerNote int `json:"max_cards_per_note"`
	// Language is source | en | vi.
	Language string `json:"language"`
	// Variation asks for 2-3 alternative phrasings of each question.
	Variation bool `json:"variation"`
	// AnswerLength is short | detailed.
	AnswerLength string `json:"answer_length"`
	// CustomInstructions is appended verbatim to the prompt.
	CustomInstructions string `json:"custom_instructions"`
	// IncludeCode allows cards about code blocks.
	IncludeCode bool `json:"include_code"`
	// AutoTags derives card tags from frontmatter tags and headings.
	AutoTags bool `json:"auto_tags"`
}

// ReviewLimits bound the daily review workload.
type ReviewLimits struct {
	// NewPerDay is the maximum number of new cards introduced per day.
	NewPerDay int `json:"new_per_day"`
	// ReviewsPerDay is the maximum number of due reviews shown per day.
	ReviewsPerDay int `json:"reviews_per_day"`
}

// Settings is the global configuration document stored in the settings table.
type Settings struct {
	Generation GenerationOptions `json:"generation"`
	Review     ReviewLimits      `json:"review"`
	// DesiredRetention is the FSRS target recall probability (0.7-0.99).
	DesiredRetention float64 `json:"desired_retention"`
	// MaxIntervalDays caps the FSRS interval.
	MaxIntervalDays int `json:"max_interval_days"`
	// Timezone is an IANA zone used to decide when a review day starts.
	Timezone string `json:"timezone"`
	// DayRolloverHour is the local hour (0-23) at which a new review day starts.
	DayRolloverHour int `json:"day_rollover_hour"`
	// Excludes are vault-relative patterns never tracked ("dir/" or a glob).
	Excludes []string `json:"excludes"`
	// MaxNoteBytes rejects notes larger than this.
	MaxNoteBytes int `json:"max_note_bytes"`
	// LLMModel overrides the model from OPENAI_MODEL when non-empty.
	LLMModel string `json:"llm_model"`
}

// Defaults returns the built-in configuration used before the user changes anything.
func Defaults() Settings {
	return Settings{
		Generation: GenerationOptions{
			// Challenge starts disabled so existing behavior is unchanged until the user opts in.
			CardTypes:       map[CardType]int{CardBasic: 50, CardCloze: 30, CardMCQ: 10, CardReversed: 10, CardChallenge: 0},
			Difficulty:      "understanding",
			Density:         "medium",
			MaxCardsPerNote: 15,
			Language:        "source",
			AnswerLength:    "short",
			AutoTags:        true,
		},
		Review:           ReviewLimits{NewPerDay: 20, ReviewsPerDay: 200},
		DesiredRetention: 0.9,
		MaxIntervalDays:  365,
		Timezone:         "Asia/Ho_Chi_Minh",
		DayRolloverHour:  4,
		Excludes:         []string{".trash/", ".obsidian/", "templates/"},
		MaxNoteBytes:     1 << 20,
	}
}

// oneOf reports whether v is in allowed.
func oneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

// Validate checks every option of g.
//
// @returns an error joining every invalid field, or nil.
func (g GenerationOptions) Validate() error {
	var errs []error
	total := 0
	for t, w := range g.CardTypes {
		if !t.Valid() {
			errs = append(errs, fmt.Errorf("card_types: unknown type %q", t))
		}
		if w < 0 || w > 100 {
			errs = append(errs, fmt.Errorf("card_types: weight of %s must be 0-100", t))
		}
		total += w
	}
	if total == 0 {
		errs = append(errs, errors.New("card_types: at least one type needs a positive weight"))
	}
	if !oneOf(g.Difficulty, "recall", "understanding", "application") {
		errs = append(errs, errors.New("difficulty must be recall, understanding or application"))
	}
	if !oneOf(g.Density, "low", "medium", "high") {
		errs = append(errs, errors.New("density must be low, medium or high"))
	}
	if g.MaxCardsPerNote < 1 || g.MaxCardsPerNote > 100 {
		errs = append(errs, errors.New("max_cards_per_note must be 1-100"))
	}
	if !oneOf(g.Language, "source", "en", "vi") {
		errs = append(errs, errors.New("language must be source, en or vi"))
	}
	if !oneOf(g.AnswerLength, "short", "detailed") {
		errs = append(errs, errors.New("answer_length must be short or detailed"))
	}
	if len(g.CustomInstructions) > 2000 {
		errs = append(errs, errors.New("custom_instructions must be at most 2000 characters"))
	}
	return errors.Join(errs...)
}

// Validate checks the review limits.
func (r ReviewLimits) Validate() error {
	var errs []error
	if r.NewPerDay < 0 || r.NewPerDay > 9999 {
		errs = append(errs, errors.New("new_per_day must be 0-9999"))
	}
	if r.ReviewsPerDay < 0 || r.ReviewsPerDay > 99999 {
		errs = append(errs, errors.New("reviews_per_day must be 0-99999"))
	}
	return errors.Join(errs...)
}

// Validate checks the whole settings document.
//
// @returns an error joining every invalid field, or nil.
func (s Settings) Validate() error {
	errs := []error{s.Generation.Validate(), s.Review.Validate()}
	if s.DesiredRetention < 0.7 || s.DesiredRetention > 0.99 {
		errs = append(errs, errors.New("desired_retention must be 0.70-0.99"))
	}
	if s.MaxIntervalDays < 1 || s.MaxIntervalDays > 36500 {
		errs = append(errs, errors.New("max_interval_days must be 1-36500"))
	}
	if _, err := time.LoadLocation(s.Timezone); err != nil || s.Timezone == "" {
		errs = append(errs, fmt.Errorf("timezone %q is not a valid IANA zone", s.Timezone))
	}
	if s.DayRolloverHour < 0 || s.DayRolloverHour > 23 {
		errs = append(errs, errors.New("day_rollover_hour must be 0-23"))
	}
	if s.MaxNoteBytes < 1024 || s.MaxNoteBytes > 10<<20 {
		errs = append(errs, errors.New("max_note_bytes must be 1 KiB - 10 MiB"))
	}
	for _, e := range s.Excludes {
		if e == "" || len(e) > 200 {
			errs = append(errs, errors.New("excludes entries must be 1-200 characters"))
			break
		}
	}
	return errors.Join(errs...)
}

// Location returns the review timezone, falling back to UTC if it cannot be loaded.
func (s Settings) Location() *time.Location {
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// DayStart returns the start of the review day containing now.
//
// @param now the reference instant.
// @returns the most recent local DayRolloverHour:00 not after now.
func (s Settings) DayStart(now time.Time) time.Time {
	local := now.In(s.Location())
	start := time.Date(local.Year(), local.Month(), local.Day(), s.DayRolloverHour, 0, 0, 0, local.Location())
	if local.Before(start) {
		start = start.AddDate(0, 0, -1)
	}
	return start
}
