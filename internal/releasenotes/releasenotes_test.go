package releasenotes

import (
	"reflect"
	"testing"
)

func TestFromCommits(t *testing.T) {
	got := FromCommits([]string{
		"feat: add live logs",
		"fix(ecs): keep filters after login",
		"perf: load long lists in steps",
		"refactor!: read settings once",
		"docs: explain the login",
		"chore: update tools",
		"ci: build on ARM",
		"Merge branch 'main'",
		"feature: not a known prefix",
		"fix: macOS window size",
	}).Sections()
	want := []Section{
		{New, []string{"Add live logs"}},
		{Improved, []string{"Load long lists in steps", "Read settings once"}},
		{Fixed, []string{"Keep filters after login", "macOS window size"}},
		{Docs, []string{"Explain the login"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Sections = %+v, want %+v", got, want)
	}
}

func TestMarkdownSurvivesParsing(t *testing.T) {
	want := FromCommits([]string{"feat: one", "feat: two", "fix: three"})
	if got := Parse(want.Markdown()); !reflect.DeepEqual(got, want) {
		t.Errorf("Parse = %+v, want %+v", got, want)
	}
	if got := Parse(Notes{}.Markdown()); len(got) != 0 {
		t.Errorf("empty notes became %+v", got)
	}
}

func TestParseEditedText(t *testing.T) {
	got := Parse("Hello!\r\n- not in a category\r\n\r\n## new\r\n* **bold** change \r\n\r\n## Thanks\r\n- to everyone\r\n")
	if want := (Notes{New: {"**bold** change"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("Parse = %+v, want %+v", got, want)
	}
}

func TestAddKeepsOrder(t *testing.T) {
	notes := Notes{Fixed: {"newer"}}
	notes.Add(Notes{Fixed: {"older"}, New: {"feature"}})
	want := []Section{{New, []string{"feature"}}, {Fixed, []string{"newer", "older"}}}
	if got := notes.Sections(); !reflect.DeepEqual(got, want) {
		t.Errorf("Sections = %+v, want %+v", got, want)
	}
}
