package llm

import (
	"context"
	"fmt"
	"strings"

	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

// Fake is a deterministic offline Provider for development, demos and tests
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
		c := CardDraft{Type: cardType, AnswerIndex: -1, Options: []string{}, Variations: []string{}, Tags: []string{}, Rubric: []string{}}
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
		case settings.CardChallenge:
			c.Front = fmt.Sprintf("Explain this idea from %q in your own words: %s", req.NoteTitle, line)
			c.Back = line
			c.Rubric = []string{line, "Explains why it matters"}
		default:
			c.Front = fmt.Sprintf("%s: what does the note say?", req.NoteTitle)
			c.Back = line
		}
		cards = append(cards, c)
	}
	return Result{Cards: cards, Usage: Usage{InputTokens: int64(len(req.Content) / 4), OutputTokens: int64(len(cards) * 20)}}, nil
}

// Grade implements Grader with a keyword overlap heuristic: a rubric point is
// covered when the answer contains at least half of the point's words longer
// than three letters, partial when it contains some, missed otherwise.
func (Fake) Grade(_ context.Context, req GradeRequest) (GradeResult, error) {
	answer := strings.ToLower(req.Answer)
	res := GradeResult{Misconceptions: []string{}, Points: make([]PointVerdict, 0, len(req.Rubric))}
	covered := 0
	for i, p := range req.Rubric {
		var words, hits int
		for _, w := range strings.Fields(strings.ToLower(p)) {
			w = strings.Trim(w, ".,;:!?()\"'`")
			if len([]rune(w)) <= 3 {
				continue
			}
			words++
			if strings.Contains(answer, w) {
				hits++
			}
		}
		v := PointVerdict{Index: i, Verdict: VerdictMissed, Comment: "Not mentioned."}
		switch {
		case words > 0 && hits*2 >= words:
			v.Verdict, v.Comment = VerdictCovered, "Mentioned."
			covered++
		case hits > 0:
			v.Verdict, v.Comment = VerdictPartial, "Partly mentioned."
		}
		res.Points = append(res.Points, v)
	}
	res.Feedback = fmt.Sprintf("You covered %d of %d key points.", covered, len(req.Rubric))
	res.Usage = Usage{InputTokens: int64(len(req.Answer) / 4), OutputTokens: 20}
	return res, nil
}
