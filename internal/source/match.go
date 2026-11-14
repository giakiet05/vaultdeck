// Package source owns everything that comes from Obsidian: vaults, deck sources
// (selected notes/folders), the server-side copies of notes and the ingest API the
// plugin pushes to.
package source

import (
	"errors"
	"path"
	"strings"
)

// Kind of a deck source.
const (
	KindFile   = "file"
	KindFolder = "folder"
)

// Rule is one tracking rule: a deck source as seen by the matcher.
type Rule struct {
	DeckID  string
	Path    string
	Kind    string
	Exclude []string
}

// ValidateNotePath checks a vault-relative note path.
//
// @param p path like "notes/go/channels.md".
// @returns an error when the path is empty, absolute, escapes the vault, uses
// backslashes or is not a Markdown file.
func ValidateNotePath(p string) error {
	if err := validateRelPath(p); err != nil {
		return err
	}
	if !strings.HasSuffix(strings.ToLower(p), ".md") {
		return errors.New("only .md notes are supported")
	}
	return nil
}

// ValidateSourcePath checks a source path; a folder may be "" (whole vault).
//
// @param p vault-relative path.
// @param kind KindFile or KindFolder.
func ValidateSourcePath(p, kind string) error {
	switch kind {
	case KindFile:
		return ValidateNotePath(p)
	case KindFolder:
		if p == "" {
			return nil
		}
		return validateRelPath(p)
	default:
		return errors.New("kind must be file or folder")
	}
}

// validateRelPath enforces the common shape of vault-relative paths.
func validateRelPath(p string) error {
	switch {
	case p == "":
		return errors.New("path must not be empty")
	case len(p) > 1024:
		return errors.New("path must be at most 1024 characters")
	case strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/"):
		return errors.New("path must be vault-relative without leading or trailing slash")
	case strings.Contains(p, `\`):
		return errors.New("path must use forward slashes")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return errors.New("path must not contain empty, . or .. segments")
		}
	}
	return nil
}

// Excluded reports whether notePath matches any pattern.
// A pattern ending in "/" names a directory excluded wherever it appears
// ("templates/" excludes "templates/x.md" and "a/templates/x.md"). Any other
// pattern is a path.Match glob tested against the full path and the base name.
//
// @param patterns exclude patterns.
// @param notePath vault-relative note path.
func Excluded(patterns []string, notePath string) bool {
	for _, p := range patterns {
		if dir, ok := strings.CutSuffix(p, "/"); ok {
			if strings.HasPrefix(notePath, dir+"/") || strings.Contains(notePath, "/"+dir+"/") {
				return true
			}
			continue
		}
		if ok, err := path.Match(p, notePath); err == nil && ok {
			return true
		}
		if ok, err := path.Match(p, path.Base(notePath)); err == nil && ok {
			return true
		}
	}
	return false
}

// Matches reports whether a note is selected by rule, honoring global and rule excludes.
//
// @param r the tracking rule.
// @param notePath vault-relative note path.
// @param globalExcludes excludes from the settings.
func Matches(r Rule, notePath string, globalExcludes []string) bool {
	switch r.Kind {
	case KindFile:
		if notePath != r.Path {
			return false
		}
		// An explicitly selected file ignores folder-style excludes except global ones.
		return !Excluded(globalExcludes, notePath)
	case KindFolder:
		if r.Path != "" && !strings.HasPrefix(notePath, r.Path+"/") {
			return false
		}
		if !strings.HasSuffix(strings.ToLower(notePath), ".md") {
			return false
		}
		rel := notePath
		if r.Path != "" {
			rel = strings.TrimPrefix(notePath, r.Path+"/")
		}
		return !Excluded(globalExcludes, notePath) && !Excluded(r.Exclude, rel)
	default:
		return false
	}
}

// MatchingDecks returns the IDs of decks with at least one rule selecting notePath.
//
// @param rules every rule of the vault.
// @param notePath vault-relative note path.
// @param globalExcludes excludes from the settings.
// @returns deck IDs in first-seen order, without duplicates.
func MatchingDecks(rules []Rule, notePath string, globalExcludes []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range rules {
		if !seen[r.DeckID] && Matches(r, notePath, globalExcludes) {
			seen[r.DeckID] = true
			out = append(out, r.DeckID)
		}
	}
	return out
}

// AssignSources sets SourceIDs on each note to the sources that select it, so the
// UI can group notes by source. Uses the same matching rules as ingest.
//
// @param notes deck notes; modified in place. SourceIDs is never nil afterwards.
// @param sources the deck's sources.
// @param globalExcludes excludes from the settings.
func AssignSources(notes []DeckNote, sources []Source, globalExcludes []string) {
	for i := range notes {
		ids := []string{}
		for _, s := range sources {
			rule := Rule{DeckID: s.DeckID, Path: s.Path, Kind: s.Kind, Exclude: s.Exclude}
			if s.VaultID == notes[i].VaultID && Matches(rule, notes[i].Path, globalExcludes) {
				ids = append(ids, s.ID)
			}
		}
		notes[i].SourceIDs = ids
	}
}
