package secretsmanager

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

const (
	secretName = "orders/db"
	secretARN  = arns + "orders/db-AbC123"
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

// change records a change. The SDK must not repeat it.
func (f *fakeAWS) change(call, secret, what string, options []func(*secretsmanager.Options)) error {
	var o secretsmanager.Options
	for _, set := range options {
		set(&o)
	}
	if o.Retryer == nil || o.Retryer.MaxAttempts() != 1 {
		return errors.New("the request may be repeated")
	}
	if err := f.denied[call]; err != nil {
		return err
	}
	f.changes = append(f.changes, call+" "+secret+" "+what)
	return nil
}

func (f *fakeAWS) PutSecretValue(_ context.Context, in *secretsmanager.PutSecretValueInput, options ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error) {
	return &secretsmanager.PutSecretValueOutput{}, f.change("PutSecretValue", *in.SecretId, *in.SecretString, options)
}

func (f *fakeAWS) RotateSecret(_ context.Context, in *secretsmanager.RotateSecretInput, options ...func(*secretsmanager.Options)) (*secretsmanager.RotateSecretOutput, error) {
	if in.RotationLambdaARN != nil || in.RotationRules != nil {
		return nil, errors.New("the rotation itself must stay as it is")
	}
	return &secretsmanager.RotateSecretOutput{}, f.change("RotateSecret", *in.SecretId, "", options)
}

func (f *fakeAWS) DeleteSecret(_ context.Context, in *secretsmanager.DeleteSecretInput, options ...func(*secretsmanager.Options)) (*secretsmanager.DeleteSecretOutput, error) {
	if in.ForceDeleteWithoutRecovery != nil || in.RecoveryWindowInDays == nil {
		return nil, errors.New("the secret must be recoverable")
	}
	return &secretsmanager.DeleteSecretOutput{}, f.change("DeleteSecret", *in.SecretId, string(rune('0'+*in.RecoveryWindowInDays)), options)
}

func (f *fakeAWS) RestoreSecret(_ context.Context, in *secretsmanager.RestoreSecretInput, options ...func(*secretsmanager.Options)) (*secretsmanager.RestoreSecretOutput, error) {
	return &secretsmanager.RestoreSecretOutput{}, f.change("RestoreSecret", *in.SecretId, "", options)
}

// changeFixture has a secret whose current version is "v2".
func changeFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	s, f := newFixture(t)
	f.details[secretARN] = &secretsmanager.DescribeSecretOutput{
		ARN: aws.String(secretARN), Name: aws.String(secretName),
		VersionIdsToStages: map[string][]string{"v1": {StagePrevious}, "v2": {"custom", StageCurrent}, "v3": {StagePending}},
	}
	return s, f
}

func TestChanges(t *testing.T) {
	denied := errors.New("denied")
	for _, test := range []struct {
		call, want string
		act        func(s *Service, stageID, typed string) error
	}{
		{"PutSecretValue", "new", func(s *Service, stageID, typed string) error {
			return s.SetValue(t.Context(), stageID, secretARN, typed, "v2", "new")
		}},
		{"RotateSecret", "", func(s *Service, stageID, typed string) error { return s.Rotate(t.Context(), stageID, secretARN, typed) }},
		{"DeleteSecret", "7", func(s *Service, stageID, typed string) error {
			return s.Delete(t.Context(), stageID, secretARN, typed, 7)
		}},
		{"RestoreSecret", "", func(s *Service, stageID, typed string) error {
			return s.Restore(t.Context(), stageID, secretARN, typed)
		}},
	} {
		s, f := changeFixture(t)
		if err := test.act(s, "locked", secretName); !errors.Is(err, errReadOnly) {
			t.Errorf("%s in a read-only stage: %v", test.call, err)
		}
		if err := test.act(s, "dev", "orders"); !errors.Is(err, errNotAllowed) {
			t.Errorf("%s without the name: %v", test.call, err)
		}
		if err := test.act(s, "prod", secretName); err == nil {
			t.Errorf("%s in a stage that is not signed in: no error", test.call)
		}
		for _, call := range []string{test.call, "DescribeSecret"} {
			f.denied[call] = denied
			if err := test.act(s, "dev", secretName); !errors.Is(err, denied) {
				t.Errorf("%s without permission for %s: %v", test.call, call, err)
			}
			delete(f.denied, call)
		}
		if len(f.changes) != 0 {
			t.Errorf("%s has changed something: %v", test.call, f.changes)
		}
		if err := test.act(s, "dev", secretName); err != nil || !slices.Equal(f.changes, []string{test.call + " " + secretARN + " " + test.want}) {
			t.Errorf("%s: %v, changes = %v", test.call, err, f.changes)
		}
	}
}

func TestSetValueDoesNotOverwriteAnother(t *testing.T) {
	s, f := changeFixture(t)
	for _, seen := range []string{"v1", ""} {
		if err := s.SetValue(t.Context(), "dev", secretARN, secretName, seen, "mine"); !errors.Is(err, errChanged) || len(f.changes) != 0 {
			t.Errorf("seen %q: error %v, changes = %v", seen, err, f.changes)
		}
	}
	f.details[secretARN].VersionIdsToStages = nil
	if err := s.SetValue(t.Context(), "dev", secretARN, secretName, "", "first"); err != nil || len(f.changes) != 1 {
		t.Errorf("the first value: error %v, changes = %v", err, f.changes)
	}
}

func TestDeleteNeedsARecoveryWindow(t *testing.T) {
	s, f := changeFixture(t)
	for _, days := range []int64{-1, 0, 6, 31} {
		if err := s.Delete(t.Context(), "dev", secretARN, secretName, days); err == nil || len(f.changes) != 0 {
			t.Errorf("%d days: error %v, changes = %v", days, err, f.changes)
		}
	}
}
