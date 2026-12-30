package secretsmanager

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
	"github.com/aws/smithy-go"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

const (
	arns     = "arn:aws:secretsmanager:eu-central-1:111122223333:secret:"
	function = "arn:aws:lambda:eu-central-1:111122223333:function:rotate"
)

var (
	created = time.Date(2026, 10, 26, 3, 0, 0, 0, time.UTC)
	changed = created.AddDate(0, 1, 0)
	next    = created.AddDate(0, 2, 0)
)

// fakeAWS returns two entries per page.
type fakeAWS struct {
	references []uses.Reference
	changes    []string // the call, the secret and what else matters
	secrets    []types.SecretListEntry
	details    map[string]*secretsmanager.DescribeSecretOutput
	versions   map[string][]types.SecretVersionsListEntry
	values     map[string]*secretsmanager.GetSecretValueOutput // by ARN and version
	read       []string                                        // the keys of values
	denied     map[string]error                                // by call
}

func page[T any](all []T, token *string) ([]T, *string) {
	first, _ := strconv.Atoi(aws.ToString(token))
	last := min(first+2, len(all))
	if last == len(all) {
		return all[first:], nil
	}
	return all[first:last], aws.String(strconv.Itoa(last))
}

func (f *fakeAWS) ListSecrets(_ context.Context, in *secretsmanager.ListSecretsInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.ListSecretsOutput, error) {
	if err := f.denied["ListSecrets"]; err != nil {
		return nil, err
	}
	all := slices.Clone(f.secrets)
	if !aws.ToBool(in.IncludePlannedDeletion) {
		all = slices.DeleteFunc(all, func(s types.SecretListEntry) bool { return s.DeletedDate != nil })
	}
	found, token := page(all, in.NextToken)
	return &secretsmanager.ListSecretsOutput{SecretList: found, NextToken: token}, nil
}

func (f *fakeAWS) DescribeSecret(_ context.Context, in *secretsmanager.DescribeSecretInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.DescribeSecretOutput, error) {
	if err := f.denied["DescribeSecret"]; err != nil {
		return nil, err
	}
	if out := f.details[*in.SecretId]; out != nil {
		return out, nil
	}
	return nil, &types.ResourceNotFoundException{}
}

func (f *fakeAWS) ListSecretVersionIds(_ context.Context, in *secretsmanager.ListSecretVersionIdsInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.ListSecretVersionIdsOutput, error) {
	if err := f.denied["ListSecretVersionIds"]; err != nil {
		return nil, err
	}
	found, token := page(f.versions[*in.SecretId], in.NextToken)
	return &secretsmanager.ListSecretVersionIdsOutput{Versions: found, NextToken: token}, nil
}

func (f *fakeAWS) GetSecretValue(_ context.Context, in *secretsmanager.GetSecretValueInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error) {
	if in.VersionId != nil && *in.VersionId == "" {
		return nil, &types.InvalidParameterException{}
	}
	key := *in.SecretId + "|" + aws.ToString(in.VersionId)
	f.read = append(f.read, key)
	if err := f.denied["GetSecretValue"]; err != nil {
		return nil, err
	}
	if out := f.values[key]; out != nil {
		return out, nil
	}
	return nil, &types.ResourceNotFoundException{}
}

func newFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	f := &fakeAWS{
		details: map[string]*secretsmanager.DescribeSecretOutput{}, versions: map[string][]types.SecretVersionsListEntry{},
		values: map[string]*secretsmanager.GetSecretValueOutput{}, denied: map[string]error{},
	}
	s, err := newService(func(stageID string) (secretsAPI, error) {
		if stageID == "prod" {
			return nil, errors.New("not signed in")
		}
		return f, nil
	}, allow, []uses.Source{f.find}, filepath.Join(t.TempDir(), "filters.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func entry(name string) types.SecretListEntry {
	return types.SecretListEntry{ARN: aws.String(arns + name), Name: &name}
}

func TestSecrets(t *testing.T) {
	s, f := newFixture(t)
	rotated := entry("orders/db")
	rotated.Description, rotated.CreatedDate, rotated.LastChangedDate, rotated.LastAccessedDate = aws.String("Database"), &created, &changed, &next
	rotated.RotationEnabled, rotated.NextRotationDate, rotated.LastRotatedDate, rotated.RotationLambdaARN = aws.Bool(true), &next, &changed, aws.String(function)
	rotated.RotationRules = &types.RotationRulesType{AutomaticallyAfterDays: aws.Int64(30), ScheduleExpression: aws.String("rate(30 days)"), Duration: aws.String("2h")}
	rotated.OwningService, rotated.PrimaryRegion, rotated.KmsKeyId = aws.String("rds"), aws.String("eu-west-1"), aws.String("key")
	deleted := entry("legacy")
	deleted.DeletedDate = &next
	f.secrets = []types.SecretListEntry{rotated, deleted, entry("Billing")}

	name := func(n string) SecretName { return SecretName{arns + n, n} }
	want := []Secret{
		{SecretName: name("Billing")},
		{SecretName: name("legacy"), Deleted: &next},
		{
			SecretName: name("orders/db"), Description: "Database", Created: &created, Changed: &changed, Accessed: &next,
			Rotation: Rotation{Enabled: true, Next: &next, Last: &changed, Function: function, Days: aws.Int64(30), Schedule: "rate(30 days)", Window: "2h"},
			Owner:    "rds", PrimaryRegion: "eu-west-1", KMSKey: "key",
		},
	}
	if got, err := s.Secrets(t.Context(), "dev"); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Secrets =\n%+v, %v, want\n%+v", got, err, want)
	}
	if got, err := s.Names(t.Context(), "dev"); err != nil || !slices.Equal(got, []SecretName{name("Billing"), name("orders/db")}) {
		t.Errorf("Names = %v, %v", got, err)
	}
	if len(f.read) != 0 {
		t.Errorf("the list has read the values of %v", f.read)
	}
}

func TestSecretsWithoutAccess(t *testing.T) {
	s, f := newFixture(t)
	if got, err := s.Secrets(t.Context(), "dev"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("without secrets: Secrets = %v, %v", got, err)
	}
	for _, code := range []string{"ThrottlingException", "AccessDeniedException", "ExpiredTokenException"} {
		denied := &smithy.GenericAPIError{Code: code}
		f.denied["ListSecrets"], f.denied["DescribeSecret"], f.denied["GetSecretValue"] = denied, denied, denied
		if _, err := s.Secrets(t.Context(), "dev"); !errors.Is(err, denied) {
			t.Errorf("Secrets: error %v, want %v", err, denied)
		}
		if _, err := s.Names(t.Context(), "dev"); !errors.Is(err, denied) {
			t.Errorf("Names: error %v, want %v", err, denied)
		}
		if _, err := s.Details(t.Context(), "dev", arns+"a"); !errors.Is(err, denied) {
			t.Errorf("Details: error %v, want %v", err, denied)
		}
		if got, err := s.Reveal(t.Context(), "dev", arns+"a", "1"); !errors.Is(err, denied) || got != (Value{}) {
			t.Errorf("Reveal = %v, %v, want %v", got, err, denied)
		}
	}
	if _, err := s.Secrets(t.Context(), "prod"); err == nil {
		t.Error("Secrets: no error in a stage that is not signed in")
	}
	if _, err := s.Details(t.Context(), "prod", arns+"a"); err == nil {
		t.Error("Details: no error in a stage that is not signed in")
	}
	if _, err := s.Reveal(t.Context(), "prod", arns+"a", "1"); err == nil {
		t.Error("Reveal: no error in a stage that is not signed in")
	}
}

func TestDetails(t *testing.T) {
	s, f := newFixture(t)
	const arn = arns + "orders/db"
	f.details[arn] = &secretsmanager.DescribeSecretOutput{
		ARN: aws.String(arn), Name: aws.String("orders/db"), LastChangedDate: &changed, RotationEnabled: aws.Bool(true), NextRotationDate: &next,
		Tags:               []types.Tag{{Key: aws.String("team"), Value: aws.String("orders")}, {Key: aws.String("managed-by"), Value: aws.String("terraform")}},
		ReplicationStatus:  []types.ReplicationStatusType{{Region: aws.String("us-east-1"), Status: types.StatusTypeFailed, StatusMessage: aws.String("exists")}, {Region: aws.String("eu-west-1"), Status: types.StatusTypeInSync}},
		VersionIdsToStages: map[string][]string{"1": {StagePrevious}, "2": {StageCurrent}, "3": {StagePending}},
	}
	version := func(id string, at time.Time, stages ...string) types.SecretVersionsListEntry {
		return types.SecretVersionsListEntry{VersionId: &id, CreatedDate: &at, VersionStages: stages}
	}
	f.versions[arn] = []types.SecretVersionsListEntry{version("1", created, StagePrevious), version("3", next, StagePending), version("2", changed, "blue", StageCurrent)}

	got, err := s.Details(t.Context(), "dev", arn)
	want := Details{
		Secret:   Secret{SecretName: SecretName{arn, "orders/db"}, Changed: &changed, Rotation: Rotation{Enabled: true, Next: &next}},
		Tags:     []Tag{{"managed-by", "terraform"}, {"team", "orders"}},
		Replicas: []Replica{{"eu-west-1", "InSync", ""}, {"us-east-1", "Failed", "exists"}},
		Versions: []Version{
			{ID: "3", Stages: []string{StagePending}, Unfinished: true, Created: &next},
			{ID: "2", Stages: []string{StageCurrent, "blue"}, Created: &changed},
			{ID: "1", Stages: []string{StagePrevious}, Created: &created},
		},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Details =\n%+v, %v, want\n%+v", got, err, want)
	}
	if len(f.read) != 0 {
		t.Errorf("the details have read the values of %v", f.read)
	}

	f.denied["ListSecretVersionIds"] = errors.New("denied")
	got, err = s.Details(t.Context(), "dev", arn)
	ids := []string{}
	for _, v := range got.Versions {
		ids = append(ids, v.ID)
	}
	if err != nil || got.VersionsError != "denied" || !slices.Equal(ids, []string{"3", "2", "1"}) || got.Versions[0].Created != nil {
		t.Errorf("without permission for the versions: Details = %+v, %v", got, err)
	}
	var gone *types.ResourceNotFoundException
	if _, err := s.Details(t.Context(), "dev", arns+"gone"); !errors.As(err, &gone) {
		t.Errorf("of a missing secret: error %v", err)
	}
}

func TestUnfinishedRotation(t *testing.T) {
	for _, test := range []struct {
		stages []string
		want   bool
	}{
		{[]string{StagePending}, true},
		{[]string{StageCurrent, StagePending}, false}, // the label stays after a rotation
		{[]string{StagePending, StagePrevious}, false},
		{[]string{StageCurrent}, false},
		{nil, false},
	} {
		if got := newVersion("1", test.stages, nil, nil); got.Unfinished != test.want || got.Stages == nil {
			t.Errorf("version with %v = %+v", test.stages, got)
		}
	}
}

func TestReveal(t *testing.T) {
	s, f := newFixture(t)
	const arn = arns + "orders/db"
	f.values[arn+"|1"] = &secretsmanager.GetSecretValueOutput{SecretString: aws.String(`{"password":"old"}`)}
	f.values[arn+"|2"] = &secretsmanager.GetSecretValueOutput{SecretBinary: []byte{0, 255}}
	f.values[arn+"|3"] = &secretsmanager.GetSecretValueOutput{SecretString: aws.String("")}
	f.values[arn+"|"] = &secretsmanager.GetSecretValueOutput{SecretString: aws.String("current")}
	for id, want := range map[string]Value{"": {Text: "current"}, "1": {Text: `{"password":"old"}`}, "2": {Text: "AP8=", Binary: true}, "3": {}} {
		if got, err := s.Reveal(t.Context(), "dev", arn, id); err != nil || got != want {
			t.Errorf("Reveal version %s = %+v, %v, want %+v", id, got, err, want)
		}
	}
	// A rotation has begun, but the function has not written a value yet.
	if _, err := s.Reveal(t.Context(), "dev", arn, "4"); err == nil {
		t.Error("no error for a version without a value")
	}
}

func TestFilter(t *testing.T) {
	s, _ := newFixture(t)
	if got := s.Filter("dev"); got.Kinds == nil || len(got.Kinds) != 0 {
		t.Errorf("Filter = %+v", got)
	}
	if err := s.SaveFilter("dev", Filter{Kinds: []Kind{KindDeleted, "unknown", KindOverdue}, Search: "db"}); err != nil {
		t.Fatal(err)
	}
	if got := s.Filter("dev"); !slices.Equal(got.Kinds, []Kind{KindOverdue, KindDeleted}) || got.Search != "db" {
		t.Errorf("Filter = %+v", got)
	}
	if got := s.Filter("prod"); got.Search != "" {
		t.Errorf("the filter of another stage is %+v", got)
	}
}
