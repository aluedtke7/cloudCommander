package lambda

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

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
	got, err := s.References(t.Context(), "dev", func(value string) bool { return strings.HasPrefix(value, "/") })
	want := []Reference{
		{arnPrefix + "Archive", "Archive", "KEY", "/archive/key"},
		{arnPrefix + "validate", "validate", "FLAGS", "/orders/flags"},
		{arnPrefix + "validate", "validate", "POOL", "/orders/pool"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("References = %+v, %v, want %+v", got, err, want)
	}
	f.denied["ListFunctions"] = errors.New("denied")
	if _, err := s.References(t.Context(), "dev", nil); !errors.Is(err, f.denied["ListFunctions"]) {
		t.Errorf("error %v", err)
	}
	if _, err := s.References(t.Context(), "prod", nil); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}
