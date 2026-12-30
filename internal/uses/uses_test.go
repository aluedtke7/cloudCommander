package uses

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

var (
	start   = time.Date(2026, 12, 27, 11, 48, 0, 0, time.UTC)
	allowed = Names{Key: "all", Is: func(string) bool { return true }}
)

// named returns a finder for settings with names that never change.
func named(sources ...func() ([]Reference, error)) *Finder {
	all := make([]Source, len(sources))
	for i, source := range sources {
		all[i] = func(context.Context, string, Names) ([]Reference, error) { return source() }
	}
	return NewFinder(func(context.Context, string) (Names, error) { return allowed, nil }, all)
}

// refersTo accepts a name, also with a version behind a colon.
func refersTo(name string) func(Reference) (string, bool) {
	return func(r Reference) (string, bool) {
		found, selector, _ := strings.Cut(r.Value, ":")
		return selector, found == name
	}
}

func TestFind(t *testing.T) {
	a, b := TaskStart{Created: start}, TaskStart{Created: start.Add(time.Hour)}
	reference := func(definition, variable, value string, tasks ...TaskStart) Reference {
		return Reference{Kind: Service, ARN: "arn:service/api", Name: "api", Cluster: "arn:cluster/main", AtStart: true, Definition: definition, Variable: variable, Value: value, Tasks: tasks}
	}
	denied := errors.New("denied")
	f := named(func() ([]Reference, error) {
		return []Reference{
			reference("api:8", "POOL", "pool", a), reference("api:8", "SIZE", "pool", a), reference("api:7", "POOL", "pool", b),
			reference("api:8", "FIXED", "pool:5", a), reference("api:8", "OTHER", "pool-max", a),
			{Kind: Task, Name: "export", Cluster: "arn:cluster/main", Definition: "export:3", Value: "pool", AtStart: true, Tasks: []TaskStart{b}},
		}, denied
	}, func() ([]Reference, error) {
		return []Reference{{Kind: Function, ARN: "arn:function:validate", Name: "validate", Variable: "PARAM", Value: "pool"}}, nil
	})
	got, err := f.Find(t.Context(), "dev", false, refersTo("pool"))
	want := Uses{Error: "denied", Uses: []Use{
		{Service, "arn:service/api", "api", "arn:cluster/main", []string{"POOL", "SIZE"}, true, "", []TaskStart{a, b}},
		{Service, "arn:service/api", "api", "arn:cluster/main", []string{"FIXED"}, true, "5", []TaskStart{a}},
		{Task, "", "export", "arn:cluster/main", []string{}, true, "", []TaskStart{b}},
		{Function, "arn:function:validate", "validate", "", []string{"PARAM"}, false, "", []TaskStart{}},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Find =\n%+v, %v, want\n%+v", got, err, want)
	}
	if got, err := f.Find(t.Context(), "dev", false, refersTo("unused")); err != nil || got.Uses == nil || len(got.Uses) != 0 {
		t.Errorf("of an unused setting: Find = %+v, %v", got, err)
	}
}

func TestReferencesAreRememberedForAMoment(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reads := 0
		f := named(func() ([]Reference, error) { reads++; return nil, nil })
		read := func(name string, fresh bool, want int) {
			t.Helper()
			time.Sleep(time.Second)
			if _, err := f.Find(t.Context(), "dev", fresh, refersTo(name)); err != nil || reads != want {
				t.Errorf("%d reads, %v, want %d", reads, err, want)
			}
		}
		read("a", false, 1)
		read("b", false, 1)
		read("b", true, 2)
		time.Sleep(lifetime)
		read("b", false, 3)
		f.Forget()
		read("b", false, 4)
	})
}

func TestOneSourceIsRememberedWithoutTheOther(t *testing.T) {
	reads := 0
	f := named(
		func() ([]Reference, error) { return nil, errors.New("denied") },
		func() ([]Reference, error) { reads++; return []Reference{{Kind: Function, Value: "a"}}, nil },
	)
	for range 2 {
		if got, err := f.Find(t.Context(), "dev", false, refersTo("a")); err != nil || got.Error != "denied" || len(got.Uses) != 1 {
			t.Errorf("Find = %+v, %v", got, err)
		}
	}
	if reads != 1 {
		t.Errorf("%d reads, want 1", reads)
	}
}

func TestNewNamesAreLookedFor(t *testing.T) {
	names := Names{Key: "a", Is: func(value string) bool { return value == "a" }}
	var failed error
	f := NewFinder(func(context.Context, string) (Names, error) { return names, failed }, []Source{
		func(_ context.Context, _ string, names Names) ([]Reference, error) {
			var found []Reference
			for _, value := range []string{"a", "b"} {
				if names.Is(value) {
					found = append(found, Reference{Kind: Function, Name: value, Value: value})
				}
			}
			return found, nil
		},
	})
	find := func(name string, fresh bool) Uses {
		t.Helper()
		got, err := f.Find(t.Context(), "dev", fresh, refersTo(name))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := find("b", false); len(got.Uses) != 0 {
		t.Errorf("before it exists: %+v", got)
	}
	names = Names{Key: "a,b", Is: func(string) bool { return true }}
	if got := find("b", true); len(got.Uses) != 1 {
		t.Errorf("a new name: %+v", got)
	}
	failed = errors.New("denied")
	if got := find("a", true); len(got.Uses) != 1 || got.Error != "denied" {
		t.Errorf("with an error for the names: %+v", got)
	}
}
