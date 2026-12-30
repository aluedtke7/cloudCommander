package parameters

import (
	"context"
	"testing"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

func TestUses(t *testing.T) {
	const name = "/orders/pool"
	s, f := newFixture(t)
	f.references = []uses.Reference{
		{Kind: uses.Service, Name: "api", Value: name}, {Kind: uses.Service, Name: "worker", Value: arns + name + ":5"},
		{Kind: uses.Service, Name: "registry", Value: name, AtStart: true, Registry: true},
		{Kind: uses.Service, Name: "other", Value: name + "-max"}, {Kind: uses.Service, Name: "elsewhere", Value: "arn:aws:ssm:us-east-1:111122223333:parameter" + name},
	}
	got, err := s.Uses(t.Context(), "dev", name, arns+name, false)
	if err != nil || len(got.Uses) != 2 || got.Uses[0].Name != "api" || got.Uses[1].Name != "worker" || got.Uses[1].Selector != "5" {
		t.Errorf("Uses = %+v, %v", got, err)
	}
	f.references = nil
	if got, err := s.Uses(t.Context(), "dev", name, "", false); err != nil || len(got.Uses) != 1 {
		t.Errorf("a moment later: Uses = %+v, %v", got, err)
	}
	s.Forget()
	if got, err := s.Uses(t.Context(), "dev", name, "", false); err != nil || len(got.Uses) != 0 {
		t.Errorf("after Forget: Uses = %+v, %v", got, err)
	}
}

// find returns what the test has put into the fake.
func (f *fakeAWS) find(context.Context, string, uses.Names) ([]uses.Reference, error) {
	return f.references, nil
}

func TestIsName(t *testing.T) {
	for value, want := range map[string]bool{
		"/orders/pool": true, arns + "/orders/pool": true, "arn:aws:s3:::bucket": false, "top secret": false, "": false,
	} {
		if isName(value) != want {
			t.Errorf("isName(%q) = %t", value, !want)
		}
	}
}
