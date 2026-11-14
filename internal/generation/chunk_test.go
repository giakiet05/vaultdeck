package generation

import (
	"reflect"
	"strings"
	"testing"

	"github.com/giakiet05/obsidian-flashcard-server/internal/llm"
	"github.com/giakiet05/obsidian-flashcard-server/internal/settings"
)

func TestParseNote(t *testing.T) {
	tests := []struct {
		name, path, content string
		want                Note
	}{
		{
			name: "inline tags and title", path: "go/ch.md",
			content: "---\ntags: [go, concurrency]\n---\n# Channels\nbody",
			want:    Note{Title: "Channels", Tags: []string{"go", "concurrency"}, Body: "# Channels\nbody"},
		},
		{
			name: "block tags, skip flag, CRLF", path: "x/Note A.md",
			content: "---\r\nofs: false\r\ntags:\r\n  - \"#Go\"\r\n  - db\r\n---\r\ntext",
			want:    Note{Title: "Note A", Tags: []string{"Go", "db"}, Skip: true, Body: "text"},
		},
		{
			name: "no frontmatter", path: "plain.md", content: "## Only h2\nx",
			want: Note{Title: "plain", Body: "## Only h2\nx"},
		},
		{
			name: "empty frontmatter", path: "e.md", content: "---\n---\nhi",
			want: Note{Title: "e", Body: "hi"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseNote(tc.path, tc.content); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

func TestChunkNote(t *testing.T) {
	body := "# A\nintro\n## B\nb text\n```go\n# not a heading\n```\n## C\nc text\n"
	chunks := ChunkNote(body, 10_000)
	if len(chunks) != 1 || chunks[0].Section != "A" || !strings.Contains(chunks[0].Text, "# not a heading") {
		t.Fatalf("small note should be one chunk: %+v", chunks)
	}

	chunks = ChunkNote(body, 40)
	var sections []string
	for _, c := range chunks {
		sections = append(sections, c.Section)
	}
	if !reflect.DeepEqual(sections, []string{"A", "A > B", "A > C"}) {
		t.Fatalf("sections = %v (fenced # must not split)", sections)
	}

	huge := strings.Repeat("word ", 100) + "\n\n" + strings.Repeat("more ", 100)
	for _, c := range ChunkNote(huge, 200) {
		if len([]rune(c.Text)) > 200 {
			t.Fatalf("chunk exceeds limit: %d", len([]rune(c.Text)))
		}
	}
}

func TestTargetCards(t *testing.T) {
	chunks := []Chunk{{Words: 500}, {Words: 500}, {Words: 5}}
	if got := TargetCards(chunks, "medium", 100); !reflect.DeepEqual(got, []int{4, 4, 0}) {
		t.Fatalf("medium: %v", got)
	}
	if got := TargetCards(chunks, "high", 5); got[0]+got[1] > 5 || got[0] < 1 || got[1] < 1 {
		t.Fatalf("cap not respected: %v", got)
	}
	if got := TargetCards([]Chunk{{Words: 20}}, "low", 10); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("tiny note should still get 1: %v", got)
	}
}

func TestValidate(t *testing.T) {
	opts := settings.Defaults().Generation
	opts.CardTypes = map[settings.CardType]int{settings.CardBasic: 1, settings.CardCloze: 1, settings.CardMCQ: 1}
	drafts := []llm.CardDraft{
		{Type: "basic", Front: " Q1 ", Back: "A1", Tags: []string{"#Go", "go", "Data Race"}},
		{Type: "basic", Front: "q1", Back: "dup"},
		{Type: "basic", Front: "Q2", Back: ""},
		{Type: "cloze", Front: "no deletion here"},
		{Type: "cloze", Front: "Go has {{goroutines}}"},
		{Type: "mcq", Front: "Pick", Options: []string{"a", "b"}, AnswerIndex: 2},
		{Type: "mcq", Front: "Pick blank", Options: []string{"a", " ", "b"}, AnswerIndex: 2},
		{Type: "mcq", Front: "Pick one", Options: []string{" a", "b "}, AnswerIndex: 1},
		{Type: "reversed", Front: "term", Back: "def"},
		{Type: "essay", Front: "x", Back: "y"},
	}
	got, rejected := Validate(drafts, opts, map[string]bool{})
	if rejected != 7 || len(got) != 3 {
		t.Fatalf("accepted=%d rejected=%d: %+v", len(got), rejected, got)
	}
	if got[0].Front != "Q1" || !reflect.DeepEqual(got[0].Tags, []string{"go", "data-race"}) {
		t.Fatalf("normalization: %+v", got[0])
	}
	if mcq := got[2]; !reflect.DeepEqual(mcq.Options, []string{"a", "b"}) || mcq.AnswerIndex != 1 {
		t.Fatalf("mcq: %+v", mcq)
	}
}

func TestValidateChallenge(t *testing.T) {
	opts := settings.Defaults().Generation
	opts.CardTypes = map[settings.CardType]int{settings.CardBasic: 1, settings.CardChallenge: 1}
	drafts := []llm.CardDraft{
		{Type: "challenge", Front: "Why expand/contract?", Back: "Zero downtime.", Rubric: []string{" old and new schema coexist ", "", "backfill before contract"}},
		{Type: "challenge", Front: "No rubric", Back: "x", Rubric: []string{"only one"}},
		{Type: "challenge", Front: "No reference", Back: "", Rubric: []string{"a", "b"}},
		{Type: "basic", Front: "Q", Back: "A", Rubric: []string{"leaked", "points"}},
	}
	got, rejected := Validate(drafts, opts, map[string]bool{})
	if rejected != 2 || len(got) != 2 {
		t.Fatalf("accepted=%d rejected=%d: %+v", len(got), rejected, got)
	}
	if !reflect.DeepEqual(got[0].Rubric, []string{"old and new schema coexist", "backfill before contract"}) {
		t.Fatalf("rubric not cleaned: %q", got[0].Rubric)
	}
	if len(got[1].Rubric) != 0 {
		t.Fatalf("basic card kept a rubric: %q", got[1].Rubric)
	}
	if d := draftData(got[0]); !reflect.DeepEqual(d.Rubric, got[0].Rubric) || d.AnswerIndex != nil {
		t.Fatalf("draftData: %+v", d)
	}

	// A disabled type is rejected even when well-formed.
	opts.CardTypes = map[settings.CardType]int{settings.CardBasic: 1}
	if got, _ := Validate(drafts[:1], opts, map[string]bool{}); len(got) != 0 {
		t.Fatalf("challenge accepted while disabled: %+v", got)
	}
}
