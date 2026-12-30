package secretsmanager

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

// find returns the references of the fake whose values are names, like the
// sources of the app.
func (f *fakeAWS) find(_ context.Context, _ string, names uses.Names) ([]uses.Reference, error) {
	var found []uses.Reference
	for _, r := range f.references {
		if names.Is(r.Value) {
			found = append(found, r)
		}
	}
	return found, nil
}

func TestUses(t *testing.T) {
	const name, arn = "orders/db", arns + "orders/db-AbC123"
	s, f := newFixture(t)
	f.secrets = []types.SecretListEntry{entry(name), entry("other")}
	f.references = []uses.Reference{
		{Kind: uses.Service, Name: "api", Value: arn + ":password::", AtStart: true}, {Kind: uses.Function, Name: "by-name", Value: name},
		{Kind: uses.Service, Name: "parameter", Value: name, AtStart: true},
		{Kind: uses.Task, Name: "registry", Value: name, AtStart: true, Registry: true},
		{Kind: uses.Function, Name: "other", Value: "other"}, {Kind: uses.Function, Name: "password", Value: "top secret"},
	}
	got, err := s.Uses(t.Context(), "dev", name, arn, false)
	if err != nil || got.Error != "" || len(got.Uses) != 3 || got.Uses[0].Name != "api" || got.Uses[1].Name != "registry" || got.Uses[2].Name != "by-name" {
		t.Errorf("Uses = %+v, %v", got, err)
	}
	s.Forget()
	f.denied["ListSecrets"] = errors.New("denied")
	if got, err := s.Uses(t.Context(), "dev", name, arn, false); err != nil || got.Error != "denied" || len(got.Uses) != 1 || got.Uses[0].Name != "api" {
		t.Errorf("without the names: Uses = %+v, %v", got, err)
	}
	if len(f.read) != 0 {
		t.Errorf("the values of %v were read", f.read)
	}
}

func TestSelectorIn(t *testing.T) {
	const name, arn = "orders/db", arns + "orders/db-AbC123"
	for value, want := range map[string]struct {
		selector string
		ok       bool
	}{
		name:                              {"", true},
		arn:                               {"", true},
		arns + name:                       {"", true}, // without what AWS adds
		arn + ":password::":               {"", true},
		arn + ":password:AWSCURRENT:":     {"", true},
		arn + ":password:AWSPREVIOUS:":    {"AWSPREVIOUS", true},
		arn + ":password::1234":           {"1234", true},
		arn + ":::1234":                   {"1234", true},
		name + "-replica":                 {"", false},
		arns + "orders/db-replica-AbC123": {"", false},
		arns + "orders/db-Xyz789":         {"", false},
		"":                                {"", false},
	} {
		if selector, ok := selectorIn(value, name, arn); selector != want.selector || ok != want.ok {
			t.Errorf("selectorIn(%q) = %q, %t, want %+v", value, selector, ok, want)
		}
	}
	if _, ok := selectorIn("", "", ""); ok {
		t.Error("nothing stands for a secret without a name")
	}
}
