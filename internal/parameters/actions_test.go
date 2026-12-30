package parameters

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
)

var (
	errNotAllowed = errors.New("not allowed")
	errReadOnly   = errors.New("read-only")
)

// allow asks for the name, except in the stage "locked", which is read-only.
func allow(stageID, resource, typed string) error {
	switch {
	case stageID == "locked":
		return errReadOnly
	case typed != resource:
		return errNotAllowed
	}
	return nil
}

// mustBeOnce makes sure that the SDK does not repeat a request.
func mustBeOnce(options []func(*ssm.Options)) error {
	var o ssm.Options
	for _, set := range options {
		set(&o)
	}
	if o.Retryer == nil || o.Retryer.MaxAttempts() != 1 {
		return errors.New("the request may be repeated")
	}
	return nil
}

func (f *fakeAWS) PutParameter(_ context.Context, in *ssm.PutParameterInput, options ...func(*ssm.Options)) (*ssm.PutParameterOutput, error) {
	if err := errors.Join(mustBeOnce(options), f.denied["PutParameter"]); err != nil {
		return nil, err
	}
	if !aws.ToBool(in.Overwrite) {
		return nil, &types.ParameterAlreadyExists{}
	}
	f.set(*in.Name, in.Type, *in.Value)
	last := &f.parameters[*in.Name][len(f.parameters[*in.Name])-1]
	last.Description, last.AllowedPattern, last.DataType, last.Tier, last.KeyId = in.Description, in.AllowedPattern, in.DataType, in.Tier, in.KeyId
	return &ssm.PutParameterOutput{Version: last.Version}, nil
}

func (f *fakeAWS) DeleteParameter(_ context.Context, in *ssm.DeleteParameterInput, options ...func(*ssm.Options)) (*ssm.DeleteParameterOutput, error) {
	if err := errors.Join(mustBeOnce(options), f.denied["DeleteParameter"]); err != nil {
		return nil, err
	}
	delete(f.parameters, *in.Name)
	return &ssm.DeleteParameterOutput{}, nil
}

const secretName = "/orders/api-key"

// secretFixture has a secret parameter with two versions.
func secretFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	s, f := newFixture(t)
	for _, value := range []string{"old", "new"} {
		f.set(secretName, types.ParameterTypeSecureString, value)
	}
	last := &f.parameters[secretName][1]
	last.Description, last.AllowedPattern, last.DataType = aws.String("Key"), aws.String(".+"), aws.String("text")
	last.Tier, last.KeyId = types.ParameterTierAdvanced, aws.String("alias/orders")
	return s, f
}

func valuesOf(versions []types.ParameterHistory) []string {
	values := make([]string, len(versions))
	for i, v := range versions {
		values[i] = *v.Value
	}
	return values
}

func TestChangeKeepsEverythingButTheValue(t *testing.T) {
	for want, change := range map[string]func(*Service) error{
		"newer": func(s *Service) error { return s.SetValue(t.Context(), "dev", secretName, secretName, 2, "newer") },
		"old":   func(s *Service) error { return s.Restore(t.Context(), "dev", secretName, secretName, 2, 1) },
	} {
		s, f := secretFixture(t)
		if err := change(s); err != nil {
			t.Errorf("%s: %v", want, err)
		}
		versions := f.parameters[secretName]
		if got := valuesOf(versions); !slices.Equal(got, []string{"old", "new", want}) {
			t.Fatalf("values = %v, want %s at the end", got, want)
		}
		v := versions[2]
		if v.Type != types.ParameterTypeSecureString || *v.Description != "Key" || *v.AllowedPattern != ".+" || *v.DataType != "text" || v.Tier != types.ParameterTierAdvanced || *v.KeyId != "alias/orders" {
			t.Errorf("%s: something else has changed: %+v", want, v)
		}
	}
}

func TestChangeDoesNotOverwriteAnother(t *testing.T) {
	s, f := secretFixture(t)
	if err := s.SetValue(t.Context(), "dev", secretName, secretName, 1, "mine"); !errors.Is(err, errChanged) {
		t.Errorf("SetValue: error %v, want %v", err, errChanged)
	}
	if err := s.Restore(t.Context(), "dev", secretName, secretName, 1, 1); !errors.Is(err, errChanged) {
		t.Errorf("Restore: error %v, want %v", err, errChanged)
	}
	if err := s.SetValue(t.Context(), "dev", "/gone", "/gone", 1, "mine"); !errors.Is(err, errNotFound) {
		t.Errorf("SetValue of a deleted parameter: error %v, want %v", err, errNotFound)
	}
	if got := valuesOf(f.parameters[secretName]); !slices.Equal(got, []string{"old", "new"}) || len(f.parameters) != 1 {
		t.Errorf("values = %v, parameters = %v", got, f.parameters)
	}
}

func TestDelete(t *testing.T) {
	s, f := secretFixture(t)
	f.set("/other", types.ParameterTypeString, "x")
	if err := s.Delete(t.Context(), "dev", secretName, secretName); err != nil || f.parameters[secretName] != nil || f.parameters["/other"] == nil {
		t.Errorf("Delete: %v, parameters = %v", err, f.parameters)
	}
}

func TestChangesNeedPermission(t *testing.T) {
	denied := errors.New("denied")
	for name, change := range map[string]struct {
		call string
		act  func(s *Service, stageID, typed string) error
	}{
		"SetValue": {"PutParameter", func(s *Service, stageID, typed string) error {
			return s.SetValue(t.Context(), stageID, secretName, typed, 2, "x")
		}},
		"Restore": {"PutParameter", func(s *Service, stageID, typed string) error {
			return s.Restore(t.Context(), stageID, secretName, typed, 2, 1)
		}},
		"Restore, reading": {"GetParameter", func(s *Service, stageID, typed string) error {
			return s.Restore(t.Context(), stageID, secretName, typed, 2, 1)
		}},
		"Delete": {"DeleteParameter", func(s *Service, stageID, typed string) error {
			return s.Delete(t.Context(), stageID, secretName, typed)
		}},
	} {
		s, f := secretFixture(t)
		if err := change.act(s, "locked", secretName); !errors.Is(err, errReadOnly) {
			t.Errorf("%s in a read-only stage: %v", name, err)
		}
		if err := change.act(s, "dev", "/orders"); !errors.Is(err, errNotAllowed) {
			t.Errorf("%s without the name: %v", name, err)
		}
		if err := change.act(s, "prod", secretName); err == nil {
			t.Errorf("%s in a stage that is not signed in: no error", name)
		}
		f.denied[change.call] = denied
		if err := change.act(s, "dev", secretName); !errors.Is(err, denied) {
			t.Errorf("%s without permission: %v", name, err)
		}
		if got := valuesOf(f.parameters[secretName]); !slices.Equal(got, []string{"old", "new"}) {
			t.Errorf("%s has changed the values to %v", name, got)
		}
	}
}
