package llm

import (
	"context"
	"fmt"
	"strings"

	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

// Fake is a deterministic offline Client for development, demos and tests
// (LLM_PROVIDER=fake). It turns each non-empty line of the chunk into a card of
// the first enabled type; it never calls a network.
type Fake struct{}

// Generate implements Client.
func (Fake) Generate(_ context.Context, req Request) (Result, error) {
	cardType := settings.CardBasic
	for _, t := range settings.AllCardTypes {
		if req.Options.CardTypes[t] > 0 {
			cardType = t
			break
		}
	}
	var cards []CardDraft
	for _, line := range strings.Split(req.Content, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "#-*> "))
		if line == "" || len(cards) >= req.TargetCards {
			continue
		}
		c := CardDraft{Type: cardType, AnswerIndex: -1, Options: []string{}, Variations: []string{}, Tags: []string{}}
		switch cardType {
		case settings.CardCloze:
			words := strings.Fields(line)
			last := words[len(words)-1]
			c.Front = strings.Join(append(words[:len(words)-1:len(words)-1], "{{"+last+"}}"), " ")
		case settings.CardMCQ:
			c.Front = fmt.Sprintf("Which line appears in %q?", req.NoteTitle)
			c.Options = []string{line, "None of these", "Something else"}
			c.AnswerIndex = 0
			c.Back = "It is quoted from the note."
		default:
			c.Front = fmt.Sprintf("%s: what does the note say?", req.NoteTitle)
			c.Back = line
		}
		cards = append(cards, c)
	}
	return Result{Cards: cards, Usage: Usage{InputTokens: int64(len(req.Content) / 4), OutputTokens: int64(len(cards) * 20)}}, nil
}
