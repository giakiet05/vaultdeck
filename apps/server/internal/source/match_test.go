package source

import (
	"reflect"
	"testing"
)

func TestValidateNotePath(t *testing.T) {
	ok := []string{"a.md", "notes/go/Channels.MD", "Tiếng Việt/ghi chú.md"}
	bad := []string{"", "/abs.md", "a/../b.md", "a//b.md", `a\b.md`, "a.txt", "dir/", "./a.md"}
	for _, p := range ok {
		if err := ValidateNotePath(p); err != nil {
			t.Errorf("%q rejected: %v", p, err)
		}
	}
	for _, p := range bad {
		if err := ValidateNotePath(p); err == nil {
			t.Errorf("%q accepted", p)
		}
	}
	if err := ValidateSourcePath("", KindFolder); err != nil {
		t.Errorf("whole-vault folder rejected: %v", err)
	}
	if err := ValidateSourcePath("x", "zip"); err == nil {
		t.Error("unknown kind accepted")
	}
}

func TestExcluded(t *testing.T) {
	pats := []string{"templates/", "*.excalidraw.md", "daily/2024-*"}
	tests := map[string]bool{
		"templates/t.md":          true,
		"a/templates/t.md":        true,
		"mytemplates/t.md":        false,
		"x/drawing.excalidraw.md": true,
		"daily/2024-01-01.md":     true,
		"daily/2025-01-01.md":     false,
		"notes/go.md":             false,
	}
	for p, want := range tests {
		if got := Excluded(pats, p); got != want {
			t.Errorf("Excluded(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestMatches(t *testing.T) {
	global := []string{".trash/"}
	tests := []struct {
		name string
		rule Rule
		path string
		want bool
	}{
		{"file exact", Rule{Kind: KindFile, Path: "a/b.md"}, "a/b.md", true},
		{"file other", Rule{Kind: KindFile, Path: "a/b.md"}, "a/c.md", false},
		{"folder child", Rule{Kind: KindFolder, Path: "go"}, "go/x/y.md", true},
		{"folder prefix trick", Rule{Kind: KindFolder, Path: "go"}, "golang/y.md", false},
		{"folder non-md", Rule{Kind: KindFolder, Path: "go"}, "go/img.png", false},
		{"whole vault", Rule{Kind: KindFolder, Path: ""}, "any/where.md", true},
		{"global exclude", Rule{Kind: KindFolder, Path: ""}, ".trash/old.md", false},
		{"rule exclude relative", Rule{Kind: KindFolder, Path: "go", Exclude: []string{"drafts/"}}, "go/drafts/x.md", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Matches(tc.rule, tc.path, global); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMatchingDecks_Dedupes(t *testing.T) {
	rules := []Rule{
		{DeckID: "d1", Kind: KindFolder, Path: "go"},
		{DeckID: "d1", Kind: KindFile, Path: "go/a.md"},
		{DeckID: "d2", Kind: KindFolder, Path: ""},
		{DeckID: "d3", Kind: KindFolder, Path: "py"},
	}
	if got := MatchingDecks(rules, "go/a.md", nil); !reflect.DeepEqual(got, []string{"d1", "d2"}) {
		t.Fatalf("got %v", got)
	}
}

func TestPlanReconcile(t *testing.T) {
	stored := map[string]string{
		"same.md":      "h1",
		"edited.md":    "h2",
		"moved-old.md": "h3",
		"deleted.md":   "h4",
		"dup-a.md":     "h5",
		"dup-b.md":     "h5",
	}
	incoming := map[string]string{
		"same.md":      "h1",
		"edited.md":    "h2-new",
		"moved-new.md": "h3",
		"brand-new.md": "h9",
		"dup-c.md":     "h5",
	}
	got := PlanReconcile(stored, incoming)
	want := ReconcilePlan{
		Need:    []string{"brand-new.md", "edited.md"},
		Gone:    []string{"deleted.md", "dup-b.md"},
		Renames: []Rename{{From: "dup-a.md", To: "dup-c.md"}, {From: "moved-old.md", To: "moved-new.md"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestPlanReconcile_EditedAndMovedIsDeletePlusCreate(t *testing.T) {
	got := PlanReconcile(map[string]string{"old.md": "a"}, map[string]string{"new.md": "b"})
	if !reflect.DeepEqual(got.Need, []string{"new.md"}) || !reflect.DeepEqual(got.Gone, []string{"old.md"}) || len(got.Renames) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestAssignSources(t *testing.T) {
	sources := []Source{
		{ID: "go", VaultID: "v1", Path: "go", Kind: KindFolder, Exclude: []string{"drafts/"}},
		{ID: "ch", VaultID: "v1", Path: "go/concurrency/channels.md", Kind: KindFile},
		{ID: "other-vault", VaultID: "v2", Path: "go", Kind: KindFolder},
		{ID: "db", VaultID: "v1", Path: "db", Kind: KindFolder},
	}
	notes := []DeckNote{
		{Path: "go/concurrency/channels.md", VaultID: "v1"}, // folder and file source overlap
		{Path: "go/drafts/x.md", VaultID: "v1"},             // excluded by the folder rule
		{Path: "go/private.md", VaultID: "v1"},              // excluded globally
		{Path: "db/migrations.md", VaultID: "v1"},
		{Path: "dbx/other.md", VaultID: "v1"}, // prefix of "db" but not inside it
	}
	AssignSources(notes, sources, []string{"private.md"})

	want := [][]string{{"go", "ch"}, {}, {}, {"db"}, {}}
	for i, n := range notes {
		if !reflect.DeepEqual(n.SourceIDs, want[i]) {
			t.Errorf("%s: got %v, want %v", n.Path, n.SourceIDs, want[i])
		}
	}
}
