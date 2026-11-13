package settings

import "errors"

// DeckOverrides holds per-deck values; a nil field inherits the global setting.
type DeckOverrides struct {
	CardTypes          map[CardType]int `json:"card_types,omitempty"`
	Difficulty         *string          `json:"difficulty,omitempty"`
	Density            *string          `json:"density,omitempty"`
	MaxCardsPerNote    *int             `json:"max_cards_per_note,omitempty"`
	Language           *string          `json:"language,omitempty"`
	Variation          *bool            `json:"variation,omitempty"`
	AnswerLength       *string          `json:"answer_length,omitempty"`
	CustomInstructions *string          `json:"custom_instructions,omitempty"`
	IncludeCode        *bool            `json:"include_code,omitempty"`
	AutoTags           *bool            `json:"auto_tags,omitempty"`
	NewPerDay          *int             `json:"new_per_day,omitempty"`
	ReviewsPerDay      *int             `json:"reviews_per_day,omitempty"`
}

// Effective is the merged configuration that applies to one deck.
type Effective struct {
	Generation GenerationOptions `json:"generation"`
	Review     ReviewLimits      `json:"review"`
}

// Merge applies deck overrides on top of the global settings.
//
// @param global the global settings.
// @param o the deck overrides.
// @returns the effective options; global maps are copied, never aliased.
func Merge(global Settings, o DeckOverrides) Effective {
	g := global.Generation
	g.CardTypes = make(map[CardType]int, len(global.Generation.CardTypes))
	for k, v := range global.Generation.CardTypes {
		g.CardTypes[k] = v
	}
	if len(o.CardTypes) > 0 {
		g.CardTypes = make(map[CardType]int, len(o.CardTypes))
		for k, v := range o.CardTypes {
			g.CardTypes[k] = v
		}
	}
	setIf(&g.Difficulty, o.Difficulty)
	setIf(&g.Density, o.Density)
	setIf(&g.MaxCardsPerNote, o.MaxCardsPerNote)
	setIf(&g.Language, o.Language)
	setIf(&g.Variation, o.Variation)
	setIf(&g.AnswerLength, o.AnswerLength)
	setIf(&g.CustomInstructions, o.CustomInstructions)
	setIf(&g.IncludeCode, o.IncludeCode)
	setIf(&g.AutoTags, o.AutoTags)

	r := global.Review
	setIf(&r.NewPerDay, o.NewPerDay)
	setIf(&r.ReviewsPerDay, o.ReviewsPerDay)
	return Effective{Generation: g, Review: r}
}

// setIf copies *src into dst when src is non-nil.
func setIf[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

// Validate checks that the overrides, applied to the defaults, form valid options.
// Merging onto Defaults isolates override errors from the current global settings.
//
// @returns the validation error, or nil.
func (o DeckOverrides) Validate() error {
	e := Merge(Defaults(), o)
	return errors.Join(e.Generation.Validate(), e.Review.Validate())
}
