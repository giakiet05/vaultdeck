package generation

import (
	"regexp"
	"strings"

	"github.com/giakiet05/obsidian-flashcard-server/internal/card"
	"github.com/giakiet05/obsidian-flashcard-server/internal/llm"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

// clozeRe finds {{hidden}} deletions.
var clozeRe = regexp.MustCompile(`\{\{[^{}]+\}\}`)

// Field length limits protect the UI and database from runaway model output.
const (
	maxFrontLen = 2000
	maxBackLen  = 4000
	maxOptLen   = 500
	maxTags     = 5
)

// Validate normalizes model output and drops cards that are malformed, use a
// disabled type, or duplicate an earlier card's front (case-insensitive).
//
// @param drafts model output.
// @param opts effective generation options.
// @param seen lowercased fronts already present; updated with accepted cards.
// @returns the accepted cards and how many were rejected.
func Validate(drafts []llm.CardDraft, opts settings.GenerationOptions, seen map[string]bool) ([]llm.CardDraft, int) {
	var out []llm.CardDraft
	rejected := 0
	for _, d := range drafts {
		d.Front = strings.TrimSpace(d.Front)
		d.Back = strings.TrimSpace(d.Back)
		d.Tags = cleanTags(d.Tags, opts.AutoTags)
		d.Variations = cleanList(d.Variations, maxFrontLen)
		if !opts.Variation {
			d.Variations = []string{}
		}
		if !validDraft(&d, opts) {
			rejected++
			continue
		}
		key := strings.ToLower(d.Front)
		if seen[key] {
			rejected++
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	return out, rejected
}

// validDraft checks one card and normalizes its type-specific fields in place.
func validDraft(d *llm.CardDraft, opts settings.GenerationOptions) bool {
	if !d.Type.Valid() || opts.CardTypes[d.Type] <= 0 {
		return false
	}
	if d.Front == "" || len([]rune(d.Front)) > maxFrontLen || len([]rune(d.Back)) > maxBackLen {
		return false
	}
	switch d.Type {
	case settings.CardMCQ:
		cleaned := cleanList(d.Options, maxOptLen)
		// Dropping a blank option would shift answer_index, so reject instead.
		if len(cleaned) != len(d.Options) {
			return false
		}
		d.Options = cleaned
		if len(d.Options) < 2 || len(d.Options) > 6 || d.AnswerIndex < 0 || d.AnswerIndex >= len(d.Options) {
			return false
		}
	case settings.CardCloze:
		if !clozeRe.MatchString(d.Front) {
			return false
		}
		d.Options, d.AnswerIndex = []string{}, -1
	case settings.CardChallenge:
		cleaned := cleanList(d.Rubric, card.MaxRubricLen)
		if d.Back == "" || len(cleaned) < card.MinRubricPoints || len(cleaned) > card.MaxRubricPoints {
			return false
		}
		d.Rubric = cleaned
		d.Options, d.AnswerIndex = []string{}, -1
		return true
	default:
		if d.Back == "" {
			return false
		}
		d.Options, d.AnswerIndex = []string{}, -1
	}
	d.Rubric = []string{}
	return true
}

// draftData builds the stored type-specific fields of an accepted draft.
//
// @param d a draft that passed Validate.
func draftData(d llm.CardDraft) card.Data {
	data := card.Data{Options: d.Options, Variations: d.Variations}
	switch d.Type {
	case settings.CardMCQ:
		idx := d.AnswerIndex
		data.AnswerIndex = &idx
	case settings.CardChallenge:
		data.Rubric = d.Rubric
	}
	return data
}

// cleanList trims entries, drops empty or oversized ones.
func cleanList(in []string, maxLen int) []string {
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && len([]rune(s)) <= maxLen {
			out = append(out, s)
		}
	}
	return out
}

// cleanTags lowercases, dedupes and caps tags; returns none when auto-tagging is off.
func cleanTags(in []string, enabled bool) []string {
	out := []string{}
	if !enabled {
		return out
	}
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.ToLower(strings.Trim(strings.TrimSpace(t), "#"))
		t = strings.Join(strings.Fields(t), "-")
		if t == "" || len(t) > 40 || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
		if len(out) == maxTags {
			break
		}
	}
	return out
}
