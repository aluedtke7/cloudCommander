// Package releasenotes turns commits into release notes, and reads such notes
// back from the Markdown text of a release.
package releasenotes

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Category is a heading of the release notes.
type Category string

const (
	New      Category = "new"
	Improved Category = "improved"
	Fixed    Category = "fixed"
	Docs     Category = "docs"
)

// categories are in the order they appear in the notes.
var categories = []struct {
	category Category
	heading  string
	prefixes []string
}{
	{New, "New", []string{"feat"}},
	{Improved, "Improved", []string{"perf", "refactor"}},
	{Fixed, "Fixed", []string{"fix"}},
	{Docs, "Documentation", []string{"docs"}},
}

// Notes are the changes of one or more versions, by category.
type Notes map[Category][]string

// Section is one category with its changes.
type Section struct {
	Category Category `json:"category"`
	Changes  []string `json:"changes"`
}

var commit = regexp.MustCompile(`^([a-z]+)(?:\([^)]*\))?!?: *(.+)$`)

// FromCommits sorts commit subjects by their Conventional Commits prefix.
// Subjects with another prefix, or none, are not meant for users.
func FromCommits(subjects []string) Notes {
	notes := Notes{}
	for _, subject := range subjects {
		m := commit.FindStringSubmatch(strings.TrimSpace(subject))
		if m == nil {
			continue
		}
		for _, c := range categories {
			for _, prefix := range c.prefixes {
				if m[1] == prefix {
					notes[c.category] = append(notes[c.category], capitalised(m[2]))
				}
			}
		}
	}
	return notes
}

// Parse reads the text Markdown has written. It skips everything else.
func Parse(markdown string) Notes {
	notes := Notes{}
	var current Category
	for line := range strings.Lines(markdown) {
		line = strings.TrimSpace(line)
		if heading, ok := strings.CutPrefix(line, "## "); ok {
			current = ""
			for _, c := range categories {
				if strings.EqualFold(strings.TrimSpace(heading), c.heading) {
					current = c.category
				}
			}
			continue
		}
		change, ok := strings.CutPrefix(line, "- ")
		if !ok {
			change, ok = strings.CutPrefix(line, "* ")
		}
		if ok && current != "" {
			notes[current] = append(notes[current], strings.TrimSpace(change))
		}
	}
	return notes
}

// Add appends the changes of other.
func (n Notes) Add(other Notes) {
	for category, changes := range other {
		n[category] = append(n[category], changes...)
	}
}

// Sections returns the categories that have changes, in their fixed order.
func (n Notes) Sections() []Section {
	sections := []Section{}
	for _, c := range categories {
		if changes := n[c.category]; len(changes) > 0 {
			sections = append(sections, Section{Category: c.category, Changes: changes})
		}
	}
	return sections
}

// Markdown returns the notes as the text of a release.
func (n Notes) Markdown() string {
	var b strings.Builder
	for _, c := range categories {
		if len(n[c.category]) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("## " + c.heading + "\n\n")
		for _, change := range n[c.category] {
			b.WriteString("- " + change + "\n")
		}
	}
	if b.Len() == 0 {
		return "No changes that affect users.\n"
	}
	return b.String()
}

func capitalised(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	// Leave names like "macOS" or "cloudCommander" alone.
	if word, _, _ := strings.Cut(s, " "); word != strings.ToLower(word) {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}
