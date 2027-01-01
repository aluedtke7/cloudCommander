package lambda

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/lambda/types"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

var paths = uses.Names{Key: "paths", Is: func(value string) bool { return strings.HasPrefix(value, "/") }}

func TestReferences(t *testing.T) {
	s, f := newFixture(t)
	with := func(variables map[string]string) func(*types.FunctionConfiguration) {
		return func(c *types.FunctionConfiguration) { c.Environment = &types.EnvironmentResponse{Variables: variables} }
	}
	f.functions = []types.FunctionConfiguration{
		function("validate", with(map[string]string{"POOL": "/orders/pool", "PASSWORD": "top secret", "FLAGS": "/orders/flags"})),
		function("plain", nil),
		function("Archive", with(map[string]string{"KEY": "/archive/key"})),
	}
	got, err := s.References(t.Context(), "dev", paths)
	want := []uses.Reference{
		{Kind: uses.Function, ARN: arnPrefix + "Archive", Name: "Archive", Variable: "KEY", Value: "/archive/key"},
		{Kind: uses.Function, ARN: arnPrefix + "validate", Name: "validate", Variable: "FLAGS", Value: "/orders/flags"},
		{Kind: uses.Function, ARN: arnPrefix + "validate", Name: "validate", Variable: "POOL", Value: "/orders/pool"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("References = %+v, %v, want %+v", got, err, want)
	}
	f.denied["ListFunctions"] = errors.New("denied")
	if _, err := s.References(t.Context(), "dev", paths); !errors.Is(err, f.denied["ListFunctions"]) {
		t.Errorf("error %v", err)
	}
	if _, err := s.References(t.Context(), "prod", paths); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestReferencesOnlyKeepThePart(t *testing.T) {
	s, f := newFixture(t)
	f.functions = []types.FunctionConfiguration{function("validate", func(c *types.FunctionConfiguration) {
		c.Environment = &types.EnvironmentResponse{Variables: map[string]string{"URL": "postgres://app:hunter2@db.example.com", "PASSWORD": "hunter2"}}
	})}
	host := uses.Names{Key: "host", Part: func(value string) string { _, host, _ := strings.Cut(value, "@"); return host }}
	got, err := s.References(t.Context(), "dev", host)
	if want := []uses.Reference{{Kind: uses.Function, ARN: arnPrefix + "validate", Name: "validate", Variable: "URL", Value: "db.example.com"}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("References = %+v, %v, want %+v", got, err, want)
	}
}
