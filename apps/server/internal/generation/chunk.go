// Package generation turns stored notes into draft cards: Markdown chunking,
// target sizing, validation of model output and the background job workers.
package generation

import (
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Note is a parsed Markdown note.
type Note struct {
	// Title is the first H1, or the file name without extension.
	Title string
	// Tags come from the frontmatter "tags" field.
	Tags []string
	// Skip is true when the frontmatter says "vaultdeck: false".
	Skip bool
	// Body is the Markdown without frontmatter.
	Body string
}

// Chunk is a slice of a note sent to the model in one request.
type Chunk struct {
	// Section is the heading trail of the first section in the chunk.
	Section string
	// Text is the Markdown content.
	Text string
	// Words is the approximate word count.
	Words int
}

var (
	headingRe = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	fenceRe   = regexp.MustCompile("^\\s*(```|~~~)")
)

// ParseNote splits frontmatter from the body and extracts title, tags and the skip flag.
// Only the simple YAML shapes Obsidian writes are understood:
// "tags: [a, b]", "tags: a, b" and a "tags:" block list of "- a" lines.
//
// @param notePath vault-relative path, used for the fallback title.
// @param content full note text.
func ParseNote(notePath, content string) Note {
	n := Note{Title: strings.TrimSuffix(path.Base(notePath), path.Ext(notePath)), Body: content}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if strings.HasPrefix(content, "---\n---") {
		n.Body = strings.TrimPrefix(strings.TrimPrefix(content, "---\n---"), "\n")
	} else if strings.HasPrefix(content, "---\n") {
		if end := strings.Index(content[4:], "\n---"); end >= 0 {
			front := content[4 : 4+end]
			rest := content[4+end+4:]
			n.Body = strings.TrimPrefix(rest, "\n")
			parseFrontmatter(front, &n)
		}
	} else {
		n.Body = content
	}
	for _, line := range strings.Split(n.Body, "\n") {
		if m := headingRe.FindStringSubmatch(line); m != nil && m[1] == "#" {
			n.Title = m[2]
			break
		}
	}
	return n
}

// parseFrontmatter reads tags and the vaultdeck flag from frontmatter lines.
func parseFrontmatter(front string, n *Note) {
	lines := strings.Split(front, "\n")
	for i := 0; i < len(lines); i++ {
		key, val, ok := strings.Cut(lines[i], ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "vaultdeck":
			n.Skip = strings.EqualFold(val, "false") || strings.EqualFold(val, "no")
		case "tags", "tag":
			if val != "" {
				for _, t := range strings.Split(strings.Trim(val, "[]"), ",") {
					addTag(n, t)
				}
				continue
			}
			for i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "-") {
				i++
				addTag(n, strings.TrimPrefix(strings.TrimSpace(lines[i]), "-"))
			}
		}
	}
}

// addTag normalizes and appends a tag.
func addTag(n *Note, t string) {
	t = strings.Trim(strings.TrimSpace(t), `"'#`)
	if t != "" {
		n.Tags = append(n.Tags, t)
	}
}

// section is one heading-delimited part of the body.
type section struct {
	trail string
	text  string
}

// splitSections cuts the body at headings that are not inside code fences.
func splitSections(body string) []section {
	var out []section
	var trail []string
	var cur strings.Builder
	curTrail := ""
	inFence := false
	flush := func() {
		if strings.TrimSpace(cur.String()) != "" {
			out = append(out, section{trail: curTrail, text: strings.TrimSpace(cur.String())})
		}
		cur.Reset()
	}
	for _, line := range strings.Split(body, "\n") {
		if fenceRe.MatchString(line) {
			inFence = !inFence
		}
		if m := headingRe.FindStringSubmatch(line); m != nil && !inFence {
			flush()
			level := len(m[1])
			if level <= len(trail) {
				trail = trail[:level-1]
			}
			for len(trail) < level-1 {
				trail = append(trail, "")
			}
			trail = append(trail, m[2])
			curTrail = joinTrail(trail)
		}
		cur.WriteString(line)
		cur.WriteByte('\n')
	}
	flush()
	return out
}

// joinTrail renders non-empty heading names as "A > B".
func joinTrail(trail []string) string {
	var parts []string
	for _, t := range trail {
		if t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " > ")
}

// ChunkNote packs sections into chunks of at most maxChars characters. A single
// section larger than maxChars is split at paragraph boundaries (and, as a last
// resort, hard-cut at maxChars).
//
// @param body note body without frontmatter.
// @param maxChars chunk size limit in characters (runes).
func ChunkNote(body string, maxChars int) []Chunk {
	var out []Chunk
	var cur strings.Builder
	curSection := ""
	emit := func() {
		if t := strings.TrimSpace(cur.String()); t != "" {
			out = append(out, Chunk{Section: curSection, Text: t, Words: len(strings.Fields(t))})
		}
		cur.Reset()
		curSection = ""
	}
	add := func(trail, text string) {
		if utf8.RuneCountInString(cur.String())+utf8.RuneCountInString(text)+2 > maxChars {
			emit()
		}
		if cur.Len() == 0 {
			curSection = trail
		} else {
			cur.WriteString("\n\n")
		}
		cur.WriteString(text)
	}
	for _, s := range splitSections(body) {
		if utf8.RuneCountInString(s.text) <= maxChars {
			add(s.trail, s.text)
			continue
		}
		for _, para := range strings.Split(s.text, "\n\n") {
			for _, piece := range hardSplit(para, maxChars) {
				add(s.trail, piece)
			}
		}
	}
	emit()
	return out
}

// hardSplit cuts s into pieces of at most n runes.
func hardSplit(s string, n int) []string {
	r := []rune(s)
	var out []string
	for len(r) > n {
		out = append(out, string(r[:n]))
		r = r[n:]
	}
	return append(out, string(r))
}

// densityPer500 is the number of cards per 500 words for each density.
var densityPer500 = map[string]float64{"low": 2, "medium": 4, "high": 7}

// TargetCards decides how many cards to request from each chunk so the note's
// total respects density and maxPerNote. Every non-trivial chunk gets at least one.
//
// @param chunks the note's chunks.
// @param density low | medium | high.
// @param maxPerNote hard cap for the whole note.
// @returns one target per chunk (0 for chunks with fewer than 15 words).
func TargetCards(chunks []Chunk, density string, maxPerNote int) []int {
	per := densityPer500[density]
	if per == 0 {
		per = densityPer500["medium"]
	}
	totalWords := 0
	for _, c := range chunks {
		totalWords += c.Words
	}
	want := int(float64(totalWords)/500*per + 0.5)
	want = max(1, min(want, maxPerNote))

	out := make([]int, len(chunks))
	assigned := 0
	for i, c := range chunks {
		if c.Words < 15 || totalWords == 0 {
			continue
		}
		out[i] = max(1, int(float64(want)*float64(c.Words)/float64(totalWords)+0.5))
		assigned += out[i]
	}
	// Trim from the largest targets until the note cap holds.
	for assigned > maxPerNote {
		big := 0
		for i := range out {
			if out[i] > out[big] {
				big = i
			}
		}
		if out[big] == 0 {
			break
		}
		out[big]--
		assigned--
	}
	return out
}
