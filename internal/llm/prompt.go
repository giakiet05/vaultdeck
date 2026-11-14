package llm

import (
	"fmt"
	"sort"
	"strings"

	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

// SystemPrompt is the fixed instruction shared by every request.
const SystemPrompt = `You turn study notes into high-quality spaced-repetition flashcards.

Rules:
- One fact or idea per card (minimum information principle). No yes/no questions.
- Questions must be answerable without seeing the note; include needed context in the question.
- Only use information present in the note. Never invent facts.
- Skip trivia, navigation text, links, TODOs and metadata.
- Card types:
  - "basic": front = question, back = concise answer.
  - "cloze": front = a self-contained sentence with one or more deletions written as {{hidden text}}; back = optional extra context (may be empty).
  - "mcq": front = question, options = 3-5 plausible choices, answer_index = index of the single correct option, back = one-line explanation.
  - "reversed": front = a term or concept name, back = its definition; it will be asked both ways, so both sides must make sense as prompts.
  - "challenge": an open question the learner answers in writing, in a few sentences. Make them think: explain why/how something works, apply a concept to a concrete scenario, compare options and their trade-offs, or predict/diagnose what goes wrong. front = the question (self-contained, with any scenario details needed); back = a model answer of 3-6 sentences; rubric = 2-5 short, independently checkable key points a good answer must contain, each a single idea taken from the note.
- For fields that do not apply to a type use: options = [], answer_index = -1, back = "" (cloze only), variations = [], rubric = [] (every type except challenge).
- Keep the user's requested language for every field.
- Markdown is allowed in front/back (inline code, lists). Do not wrap the whole answer in code fences unless it is code.`

// difficultyGuide explains each difficulty level to the model.
var difficultyGuide = map[string]string{
	"recall":        "Focus on facts, definitions and terminology (what / which / when).",
	"understanding": "Focus on understanding: why things work, how they relate, cause and effect, trade-offs.",
	"application":   "Focus on application: scenarios, predicting outcomes, choosing the right approach, spotting mistakes.",
}

// languageGuide maps the language option to an instruction.
var languageGuide = map[string]string{
	"source": "Write cards in the same language as the note (if mixed, use the note's main language; keep technical terms as written).",
	"en":     "Write every card in English, translating from the note if needed. Keep code and identifiers unchanged.",
	"vi":     "Write every card in Vietnamese, translating from the note if needed. Keep code, identifiers and common English technical terms unchanged.",
}

// BuildUserPrompt renders the per-request instructions and the note chunk.
//
// @param req the generation request.
// @returns the user message.
func BuildUserPrompt(req Request) string {
	o := req.Options
	var b strings.Builder

	fmt.Fprintf(&b, "Create about %d flashcards (fewer if the content is thin; never more than %d).\n", req.TargetCards, req.TargetCards+2)
	b.WriteString(typeMix(o.CardTypes))
	b.WriteString(difficultyGuide[o.Difficulty] + "\n")
	b.WriteString(languageGuide[o.Language] + "\n")
	if o.AnswerLength == "detailed" {
		b.WriteString("Answers may be a few sentences when the idea needs it.\n")
	} else {
		b.WriteString("Keep answers short: ideally one line, at most two.\n")
	}
	if o.CardTypes[settings.CardChallenge] > 0 {
		b.WriteString("Challenge questions must not be answerable with a single term; prefer the note's mechanisms, trade-offs and pitfalls.\n")
	}
	if o.Variation {
		b.WriteString("For each basic and mcq card add 2 alternative phrasings of the front in variations.\n")
	} else {
		b.WriteString("Leave variations empty.\n")
	}
	if !o.IncludeCode {
		b.WriteString("Do not make cards whose answer is a code snippet; concepts explained by code are fine.\n")
	}
	if o.AutoTags {
		b.WriteString("Add 1-3 short lowercase topic tags per card")
		if len(req.Tags) > 0 {
			fmt.Fprintf(&b, ", preferring these note tags when relevant: %s", strings.Join(req.Tags, ", "))
		}
		b.WriteString(".\n")
	} else {
		b.WriteString("Leave tags empty.\n")
	}
	if len(req.Avoid) > 0 {
		b.WriteString("Do not repeat these existing questions:\n")
		for _, q := range req.Avoid {
			fmt.Fprintf(&b, "- %s\n", oneLine(q, 200))
		}
	}
	if ci := strings.TrimSpace(o.CustomInstructions); ci != "" {
		fmt.Fprintf(&b, "Additional instructions from the user:\n%s\n", ci)
	}

	fmt.Fprintf(&b, "\nNote title: %s\n", req.NoteTitle)
	if req.Section != "" {
		fmt.Fprintf(&b, "Section: %s\n", req.Section)
	}
	b.WriteString("<note>\n")
	b.WriteString(req.Content)
	b.WriteString("\n</note>\n")
	return b.String()
}

// typeMix describes the enabled card types and their proportions.
func typeMix(weights map[settings.CardType]int) string {
	total := 0
	for _, w := range weights {
		total += w
	}
	var parts []string
	for _, t := range settings.AllCardTypes {
		if w := weights[t]; w > 0 {
			parts = append(parts, fmt.Sprintf("%s ~%d%%", t, w*100/total))
		}
	}
	sort.Strings(parts)
	return "Allowed card types and target mix: " + strings.Join(parts, ", ") + ". Use no other types.\n"
}

// oneLine collapses whitespace and truncates s to max runes.
func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

// ResponseSchema is the strict JSON schema the model must follow (OpenAI structured outputs).
func ResponseSchema() map[string]any {
	str := map[string]any{"type": "string"}
	strArr := map[string]any{"type": "array", "items": str}
	types := make([]string, 0, len(settings.AllCardTypes))
	for _, t := range settings.AllCardTypes {
		types = append(types, string(t))
	}
	card := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"type":         map[string]any{"type": "string", "enum": types},
			"front":        str,
			"back":         str,
			"options":      strArr,
			"answer_index": map[string]any{"type": "integer"},
			"variations":   strArr,
			"tags":         strArr,
			"rubric":       strArr,
		},
		"required":             []string{"type", "front", "back", "options", "answer_index", "variations", "tags", "rubric"},
		"additionalProperties": false,
	}
	return map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"cards": map[string]any{"type": "array", "items": card}},
		"required":             []string{"cards"},
		"additionalProperties": false,
	}
}
