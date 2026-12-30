package parameters

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"testing/synctest"
	"time"
)

// use gives the service references that a source returns for the stage "dev".
func (f *fakeAWS) use(source func() ([]Reference, error)) {
	f.sources = append(f.sources, func(_ context.Context, stageID string) ([]Reference, error) {
		if stageID != "dev" {
			return nil, errors.New("not signed in")
		}
		return source()
	})
}

func usesFixture(t *testing.T, sources ...func() ([]Reference, error)) *Service {
	t.Helper()
	s, f := newFixture(t)
	for _, source := range sources {
		f.use(source)
	}
	s.sources = f.sources
	return s
}

func TestUses(t *testing.T) {
	const name = "/orders/pool"
	a, b := TaskStart{Created: changed}, TaskStart{Created: changed.Add(time.Hour)}
	service := Reference{Kind: UseService, ARN: "arn:service/api", Name: "api", Cluster: "arn:cluster/main", AtStart: true}
	reference := func(definition, variable, value string, tasks ...TaskStart) Reference {
		r := service
		r.Definition, r.Variable, r.Value, r.Tasks = definition, variable, value, tasks
		return r
	}
	denied := errors.New("denied")
	s := usesFixture(t, func() ([]Reference, error) {
		return []Reference{
			reference("api:8", "POOL", name, a),
			reference("api:8", "SIZE", arns+name, a),
			reference("api:7", "POOL", name, b),
			reference("api:8", "FIXED", name+":5", a),
			reference("api:8", "OTHER", name+"-max", a),
			reference("api:8", "", "arn:aws:ssm:us-east-1:111122223333:parameter"+name, a),
			{Kind: UseTask, Name: "export", Cluster: "arn:cluster/main", Definition: "export:3", Value: name, AtStart: true, Tasks: []TaskStart{b}},
		}, denied
	}, func() ([]Reference, error) {
		return []Reference{{Kind: UseFunction, ARN: "arn:function:validate", Name: "validate", Variable: "PARAM", Value: name}}, nil
	})

	got, err := s.Uses(t.Context(), "dev", name, arns+name, false)
	want := Uses{Error: "denied", Uses: []Use{
		{UseService, "arn:service/api", "api", "arn:cluster/main", []string{"POOL", "SIZE"}, true, "", []TaskStart{a, b}},
		{UseService, "arn:service/api", "api", "arn:cluster/main", []string{"FIXED"}, true, "5", []TaskStart{a}},
		{UseTask, "", "export", "arn:cluster/main", []string{}, true, "", []TaskStart{b}},
		{UseFunction, "arn:function:validate", "validate", "", []string{"PARAM"}, false, "", []TaskStart{}},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Uses =\n%+v, %v, want\n%+v", got, err, want)
	}
	if got, err := s.Uses(t.Context(), "dev", "/unused", "", false); err != nil || got.Uses == nil || len(got.Uses) != 0 {
		t.Errorf("of an unused parameter: Uses = %+v, %v", got, err)
	}
	if got, err := s.Uses(t.Context(), "prod", name, "", false); err != nil || got.Error == "" {
		t.Errorf("in a stage that is not signed in: Uses = %+v, %v", got, err)
	}
}

func TestUsesAreRememberedForAMoment(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reads := 0
		s := usesFixture(t, func() ([]Reference, error) { reads++; return nil, nil })
		read := func(name string, fresh bool, want int) {
			t.Helper()
			time.Sleep(time.Second)
			if _, err := s.Uses(t.Context(), "dev", name, "", fresh); err != nil || reads != want {
				t.Errorf("%d reads, %v, want %d", reads, err, want)
			}
		}
		read("/a", false, 1)
		read("/b", false, 1)
		read("/b", true, 2)
		time.Sleep(lifetime)
		read("/b", false, 3)
		s.Forget()
		read("/b", false, 4)
	})
}

func TestUsesOfOneSourceAreRememberedWithoutTheOther(t *testing.T) {
	reads := 0
	s := usesFixture(t,
		func() ([]Reference, error) { return nil, errors.New("denied") },
		func() ([]Reference, error) { reads++; return []Reference{{Kind: UseFunction, Value: "/a"}}, nil },
	)
	for range 2 {
		if got, err := s.Uses(t.Context(), "dev", "/a", "", false); err != nil || got.Error != "denied" || len(got.Uses) != 1 {
			t.Errorf("Uses = %+v, %v", got, err)
		}
	}
	if reads != 1 {
		t.Errorf("%d reads, want 1", reads)
	}
}

func TestIsName(t *testing.T) {
	for value, want := range map[string]bool{
		"/orders/pool": true, arns + "/orders/pool": true, "arn:aws:s3:::bucket": false, "top secret": false, "": false,
	} {
		if IsName(value) != want {
			t.Errorf("IsName(%q) = %t", value, !want)
		}
	}
}
