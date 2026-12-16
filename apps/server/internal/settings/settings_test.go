package settings

import (
	"strings"
	"testing"
	"time"
)

// ptr returns a pointer to v.
func ptr[T any](v T) *T { return &v }

func TestDefaultsAreValid(t *testing.T) {
	if err := Defaults().Validate(); err != nil {
		t.Fatalf("defaults invalid: %v", err)
	}
}

func TestValidate_ReportsBadFields(t *testing.T) {
	s := Defaults()
	s.Generation.CardTypes = map[CardType]int{"essay": 10}
	s.Generation.Language = "fr"
	s.DesiredRetention = 2
	s.Timezone = "Mars/Base"
	err := s.Validate()
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"essay", "language", "desired_retention", "Mars/Base"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
}

func TestMerge(t *testing.T) {
	global := Defaults()
	got := Merge(global, DeckOverrides{
		CardTypes: map[CardType]int{CardCloze: 100},
		Language:  ptr("en"),
		NewPerDay: ptr(5),
	})
	if len(got.Generation.CardTypes) != 1 || got.Generation.CardTypes[CardCloze] != 100 {
		t.Fatalf("card types not overridden: %v", got.Generation.CardTypes)
	}
	if got.Generation.Language != "en" || got.Review.NewPerDay != 5 {
		t.Fatalf("scalar overrides not applied: %+v", got)
	}
	if got.Generation.Difficulty != global.Generation.Difficulty || got.Review.ReviewsPerDay != 200 {
		t.Fatalf("unset fields must inherit: %+v", got)
	}

	// The merged map must not alias the global one.
	inherited := Merge(global, DeckOverrides{})
	inherited.Generation.CardTypes[CardBasic] = 0
	if global.Generation.CardTypes[CardBasic] != 50 {
		t.Fatal("Merge aliased the global card_types map")
	}
}

func TestDeckOverridesValidate(t *testing.T) {
	if err := (DeckOverrides{Density: ptr("extreme")}).Validate(); err == nil {
		t.Fatal("expected density error")
	}
	if err := (DeckOverrides{Density: ptr("high")}).Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDayStart(t *testing.T) {
	s := Defaults() // Asia/Ho_Chi_Minh (UTC+7), rollover 04:00
	loc := s.Location()
	tests := []struct {
		now, want time.Time
	}{
		{time.Date(2026, 11, 13, 10, 0, 0, 0, loc), time.Date(2026, 11, 13, 4, 0, 0, 0, loc)},
		{time.Date(2026, 11, 13, 3, 59, 0, 0, loc), time.Date(2026, 11, 12, 4, 0, 0, 0, loc)},
		{time.Date(2026, 11, 13, 4, 0, 0, 0, loc), time.Date(2026, 11, 13, 4, 0, 0, 0, loc)},
	}
	for _, tc := range tests {
		if got := s.DayStart(tc.now.UTC()); !got.Equal(tc.want) {
			t.Errorf("DayStart(%v) = %v, want %v", tc.now, got, tc.want)
		}
	}
}
