package parameters

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/aws/smithy-go"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

const (
	deployRole = "arn:aws:sts::111122223333:assumed-role/deploy-pipeline/run-42"
	arns       = "arn:aws:ssm:eu-central-1:111122223333:parameter"
	encrypted  = "AQICAHh-encrypted"
)

var changed = time.Date(2026, 12, 27, 11, 48, 0, 0, time.UTC)

// fakeAWS returns two entries per page. The last version of a parameter is the
// current one.
type fakeAWS struct {
	parameters map[string][]types.ParameterHistory
	tags       map[string][]types.Tag
	denied     map[string]error // by call, or by call and name of the parameter
	other      *fakeAWS         // the stage "other"
	references []uses.Reference // what the only source finds

	// meanwhile happens after the parameters have been described.
	meanwhile func()

	mu        sync.Mutex
	decrypted []string // names that were read with decryption
	batches   []int    // number of names in each call of GetParameters
}

func page[T any](all []T, token *string) ([]T, *string) {
	first, _ := strconv.Atoi(aws.ToString(token))
	last := min(first+2, len(all))
	if last == len(all) {
		return all[first:], nil
	}
	return all[first:last], aws.String(strconv.Itoa(last))
}

// value returns what AWS does: a secret value is encrypted unless asked for.
func value(v types.ParameterHistory, decrypt *bool) *string {
	if v.Type == types.ParameterTypeSecureString && !aws.ToBool(decrypt) {
		return aws.String(encrypted)
	}
	return v.Value
}

func (f *fakeAWS) DescribeParameters(_ context.Context, in *ssm.DescribeParametersInput, _ ...func(*ssm.Options)) (*ssm.DescribeParametersOutput, error) {
	if err := f.denied["DescribeParameters"]; err != nil {
		return nil, err
	}
	all := []types.ParameterMetadata{}
	for name, versions := range f.parameters {
		if len(in.ParameterFilters) > 0 && !slices.Contains(in.ParameterFilters[0].Values, name) {
			continue
		}
		v := versions[len(versions)-1]
		all = append(all, types.ParameterMetadata{
			Name: &name, ARN: aws.String(arns + name), Type: v.Type, Version: v.Version, LastModifiedDate: v.LastModifiedDate, LastModifiedUser: v.LastModifiedUser,
			Description: v.Description, Tier: v.Tier, DataType: v.DataType, KeyId: v.KeyId, AllowedPattern: v.AllowedPattern,
		})
	}
	slices.SortFunc(all, func(a, b types.ParameterMetadata) int { return strings.Compare(*b.Name, *a.Name) })
	found, next := page(all, in.NextToken)
	return &ssm.DescribeParametersOutput{Parameters: found, NextToken: next}, nil
}

func (f *fakeAWS) GetParameters(_ context.Context, in *ssm.GetParametersInput, _ ...func(*ssm.Options)) (*ssm.GetParametersOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.meanwhile != nil {
		f.meanwhile()
		f.meanwhile = nil
	}
	f.batches = append(f.batches, len(in.Names))
	out := &ssm.GetParametersOutput{}
	for _, name := range in.Names {
		if err := f.denied["GetParameters "+name]; err != nil {
			return nil, err
		}
		if aws.ToBool(in.WithDecryption) {
			f.decrypted = append(f.decrypted, name)
		}
		versions := f.parameters[name]
		if versions == nil {
			out.InvalidParameters = append(out.InvalidParameters, name)
			continue
		}
		v := versions[len(versions)-1]
		out.Parameters = append(out.Parameters, types.Parameter{Name: &name, Type: v.Type, Version: v.Version, LastModifiedDate: v.LastModifiedDate, Value: value(v, in.WithDecryption)})
	}
	return out, nil
}

func (f *fakeAWS) GetParameter(_ context.Context, in *ssm.GetParameterInput, _ ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	if err := f.denied["GetParameter"]; err != nil {
		return nil, err
	}
	name, selector, chosen := strings.Cut(*in.Name, ":")
	versions := f.parameters[name]
	for i, v := range versions {
		if strconv.FormatInt(v.Version, 10) == selector || !chosen && i == len(versions)-1 {
			return &ssm.GetParameterOutput{Parameter: &types.Parameter{Value: value(v, in.WithDecryption), Type: v.Type, Version: v.Version}}, nil
		}
	}
	return nil, &types.ParameterVersionNotFound{}
}

func (f *fakeAWS) GetParameterHistory(_ context.Context, in *ssm.GetParameterHistoryInput, _ ...func(*ssm.Options)) (*ssm.GetParameterHistoryOutput, error) {
	if err := f.denied["GetParameterHistory"]; err != nil {
		return nil, err
	}
	if aws.ToBool(in.WithDecryption) {
		f.decrypted = append(f.decrypted, *in.Name)
	}
	found, next := page(f.parameters[*in.Name], in.NextToken)
	out := &ssm.GetParameterHistoryOutput{NextToken: next}
	for _, v := range found {
		v.Value = value(v, in.WithDecryption)
		out.Parameters = append(out.Parameters, v)
	}
	return out, nil
}

func (f *fakeAWS) ListTagsForResource(_ context.Context, in *ssm.ListTagsForResourceInput, _ ...func(*ssm.Options)) (*ssm.ListTagsForResourceOutput, error) {
	if in.ResourceType != types.ResourceTypeForTaggingParameter {
		return nil, fmt.Errorf("resource type %q", in.ResourceType)
	}
	return &ssm.ListTagsForResourceOutput{TagList: f.tags[*in.ResourceId]}, f.denied["ListTagsForResource"]
}

// set adds a version to a parameter.
func (f *fakeAWS) set(name string, kind types.ParameterType, value string) {
	number := int64(len(f.parameters[name]) + 1)
	f.parameters[name] = append(f.parameters[name], types.ParameterHistory{
		Name: &name, Type: kind, Value: &value, Version: number, LastModifiedDate: &changed, LastModifiedUser: aws.String(deployRole),
	})
}

func newFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	f := &fakeAWS{parameters: map[string][]types.ParameterHistory{}, tags: map[string][]types.Tag{}, denied: map[string]error{}}
	s, err := newService(func(stageID string) (ssmAPI, error) {
		switch {
		case stageID == "prod":
			return nil, errors.New("not signed in")
		case stageID == "other" && f.other != nil:
			return f.other, nil
		}
		return f, nil
	}, allow, []uses.Source{f.find}, filepath.Join(t.TempDir(), "filters.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func version(number int64, value string) Version {
	return Version{Number: number, Value: &value, Changed: &changed, ChangedBy: deployRole}
}

func secretVersion(number int64) Version {
	v := version(number, "")
	v.Secret, v.Value = true, nil
	return v
}

func TestParameters(t *testing.T) {
	s, f := newFixture(t)
	f.set("/orders/db/pool-size", types.ParameterTypeString, "20")
	f.set("/orders/db/pool-size", types.ParameterTypeString, "40")
	f.set("/orders/api-key", types.ParameterTypeSecureString, "top secret")
	f.set("/Billing/countries", types.ParameterTypeStringList, "DE,AT")
	f.set("no-path", types.ParameterTypeString, "x")

	got, err := s.Parameters(t.Context(), "dev")
	want := List{Parameters: []Parameter{
		{"/Billing/countries", "StringList", version(1, "DE,AT")},
		{"/orders/api-key", "SecureString", secretVersion(1)},
		{"/orders/db/pool-size", "String", version(2, "40")},
		{"no-path", "String", version(1, "x")},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Parameters =\n%+v, %v, want\n%+v", got, err, want)
	}
	if len(f.decrypted) != 0 {
		t.Errorf("the list has decrypted %v", f.decrypted)
	}
	names, err := s.Names(t.Context(), "dev")
	if want := []string{"/Billing/countries", "/orders/api-key", "/orders/db/pool-size", "no-path"}; err != nil || !slices.Equal(names, want) {
		t.Errorf("Names = %v, %v, want %v", names, err, want)
	}
}

func TestValuesOfManyParameters(t *testing.T) {
	s, f := newFixture(t)
	for i := range 23 {
		f.set(fmt.Sprintf("/p%02d", i), types.ParameterTypeString, strconv.Itoa(i))
	}
	got, err := s.Parameters(t.Context(), "dev")
	if err != nil || got.ValuesError != "" || len(got.Parameters) != 23 {
		t.Fatalf("Parameters = %+v, %v", got, err)
	}
	for i, p := range got.Parameters {
		if aws.ToString(p.Value) != strconv.Itoa(i) {
			t.Errorf("%s = %q, want %d", p.Name, aws.ToString(p.Value), i)
		}
	}
	slices.Sort(f.batches)
	if !slices.Equal(f.batches, []int{3, 10, 10}) {
		t.Errorf("batches of %v, AWS allows 10 names at once", f.batches)
	}

	f.denied["GetParameters /p22"] = errors.New("denied")
	got, err = s.Parameters(t.Context(), "dev")
	if err != nil || got.ValuesError != "denied" || got.Parameters[22].Value != nil || aws.ToString(got.Parameters[0].Value) != "0" {
		t.Errorf("without permission for one: Parameters = %+v, %v", got, err)
	}
}

func TestParameterChangesWhileItIsRead(t *testing.T) {
	s, f := newFixture(t)
	f.set("/pool-size", types.ParameterTypeString, "20")
	f.meanwhile = func() { f.set("/pool-size", types.ParameterTypeString, "40") }
	got, err := s.Parameters(t.Context(), "dev")
	if err != nil || len(got.Parameters) != 1 {
		t.Fatalf("Parameters = %+v, %v", got, err)
	}
	// AWS does not say with the value who has changed it.
	want := version(2, "40")
	want.ChangedBy = ""
	if !reflect.DeepEqual(got.Parameters[0].Version, want) {
		t.Errorf("version = %+v, want %+v", got.Parameters[0].Version, want)
	}
}

func TestParametersWithoutAccess(t *testing.T) {
	s, f := newFixture(t)
	if got, err := s.Parameters(t.Context(), "dev"); err != nil || got.Parameters == nil || len(got.Parameters) != 0 {
		t.Errorf("without parameters: Parameters = %+v, %v", got, err)
	}
	for _, code := range []string{"ThrottlingException", "AccessDeniedException", "ExpiredTokenException"} {
		denied := &smithy.GenericAPIError{Code: code}
		f.denied["DescribeParameters"] = denied
		if _, err := s.Parameters(t.Context(), "dev"); !errors.Is(err, denied) {
			t.Errorf("Parameters: error %v, want %v", err, denied)
		}
		if _, err := s.Names(t.Context(), "dev"); !errors.Is(err, denied) {
			t.Errorf("Names: error %v, want %v", err, denied)
		}
		if _, err := s.Details(t.Context(), "dev", "/a"); !errors.Is(err, denied) {
			t.Errorf("Details: error %v, want %v", err, denied)
		}
	}
	if _, err := s.Parameters(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestDetails(t *testing.T) {
	s, f := newFixture(t)
	const name = "/orders/db/pool-size"
	for _, value := range []string{"20", "25", "40"} {
		f.set(name, types.ParameterTypeString, value)
	}
	f.set("/orders/db/pool-size-max", types.ParameterTypeString, "99")
	last := &f.parameters[name][2]
	last.Description, last.Tier, last.DataType = aws.String("Connections per task"), types.ParameterTierStandard, aws.String("text")
	f.tags[name] = []types.Tag{{Key: aws.String("team"), Value: aws.String("orders")}, {Key: aws.String("managed-by"), Value: aws.String("terraform")}}

	got, err := s.Details(t.Context(), "dev", name)
	want := Details{
		Parameter: Parameter{name, "String", version(3, "40")}, ARN: arns + name, Description: "Connections per task", Tier: "Standard", DataType: "text",
		Tags: []Tag{{"managed-by", "terraform"}, {"team", "orders"}}, Versions: []Version{version(3, "40"), version(2, "25"), version(1, "20")},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Details =\n%+v, %v, want\n%+v", got, err, want)
	}
	if _, err := s.Details(t.Context(), "dev", "/gone"); !errors.Is(err, errNotFound) {
		t.Errorf("error %v, want %v", err, errNotFound)
	}

	for _, call := range []string{"GetParameters " + name, "GetParameterHistory", "ListTagsForResource"} {
		f.denied[call] = errors.New(call)
	}
	got, err = s.Details(t.Context(), "dev", name)
	if err != nil || got.Parameter.Number != 3 || got.Parameter.Value != nil || got.ValueError != "GetParameters "+name ||
		got.VersionsError != "GetParameterHistory" || got.Versions == nil || got.TagsError != "ListTagsForResource" || got.Tags == nil {
		t.Errorf("without permissions: Details = %+v, %v", got, err)
	}
}

func TestSecrets(t *testing.T) {
	s, f := newFixture(t)
	const name = "/orders/api-key"
	f.set(name, types.ParameterTypeSecureString, "old")
	f.set(name, types.ParameterTypeSecureString, "new")
	f.parameters[name][1].KeyId = aws.String("alias/aws/ssm")

	got, err := s.Details(t.Context(), "dev", name)
	if err != nil || got.KMSKey != "alias/aws/ssm" || !reflect.DeepEqual(got.Parameter.Version, secretVersion(2)) ||
		!reflect.DeepEqual(got.Versions, []Version{secretVersion(2), secretVersion(1)}) {
		t.Errorf("Details = %+v, %v", got, err)
	}
	if len(f.decrypted) != 0 {
		t.Errorf("the details have decrypted %v", f.decrypted)
	}
	for number, want := range map[int64]string{1: "old", 2: "new"} {
		if got, err := s.Reveal(t.Context(), "dev", name, number); err != nil || got != want {
			t.Errorf("Reveal version %d = %q, %v, want %q", number, got, err, want)
		}
	}
	denied := errors.New("denied")
	f.denied["GetParameter"] = denied
	if got, err := s.Reveal(t.Context(), "dev", name, 2); !errors.Is(err, denied) || got != "" {
		t.Errorf("Reveal = %q, %v, want %v", got, err, denied)
	}
	if _, err := s.Reveal(t.Context(), "prod", name, 2); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestSameSecrets(t *testing.T) {
	s, f := newFixture(t)
	f.other = &fakeAWS{parameters: map[string][]types.ParameterHistory{}, denied: map[string]error{}}
	f.set("/dev/same", types.ParameterTypeSecureString, "a")
	f.set("/dev/changed", types.ParameterTypeSecureString, "b")
	f.set("/dev/gone", types.ParameterTypeSecureString, "c")
	f.other.set("/prod/same", types.ParameterTypeSecureString, "a")
	f.other.set("/prod/changed", types.ParameterTypeSecureString, "x")
	pairs := []Pair{{"/dev/same", "/prod/same"}, {"/dev/changed", "/prod/changed"}, {"/dev/gone", "/prod/gone"}}

	got, err := s.SameSecrets(t.Context(), "dev", "other", pairs)
	if want := map[string]bool{"/dev/same": true, "/dev/changed": false}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("SameSecrets = %v, %v, want %v", got, err, want)
	}
	denied := errors.New("denied")
	f.other.denied["GetParameters /prod/changed"] = denied
	if got, err := s.SameSecrets(t.Context(), "dev", "other", pairs); !errors.Is(err, denied) || got != nil {
		t.Errorf("without permission: SameSecrets = %v, %v, want %v", got, err, denied)
	}
	if _, err := s.SameSecrets(t.Context(), "dev", "prod", pairs); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestFilter(t *testing.T) {
	s, _ := newFixture(t)
	if got := s.Filter("dev"); got.Kinds == nil || len(got.Kinds) != 0 || got.Flat || got.Open == nil {
		t.Errorf("Filter = %+v", got)
	}
	if err := s.SaveFilter("dev", Filter{Kinds: []Kind{KindRecent, "unknown", KindSecret}, Search: "db", Flat: true, Open: []string{"/orders"}}); err != nil {
		t.Fatal(err)
	}
	if got := s.Filter("dev"); !slices.Equal(got.Kinds, []Kind{KindSecret, KindRecent}) || got.Search != "db" || !got.Flat || !slices.Equal(got.Open, []string{"/orders"}) {
		t.Errorf("Filter = %+v", got)
	}
	if got := s.Filter("prod"); got.Search != "" {
		t.Errorf("the filter of another stage is %+v", got)
	}
}

func TestContent(t *testing.T) {
	s, f := newFixture(t)
	f.set("/key", types.ParameterTypeSecureString, "old")
	f.set("/key", types.ParameterTypeSecureString, "new")
	f.set("/size", types.ParameterTypeString, "40")
	for _, test := range []struct {
		name   string
		number int64
		want   Content
	}{
		{"/key", 0, Content{"new", true, 2}}, {"/key", 1, Content{"old", true, 1}}, {"/size", 0, Content{"40", false, 1}},
	} {
		if got, err := s.Content(t.Context(), "dev", test.name, test.number); err != nil || got != test.want {
			t.Errorf("Content of %s:%d = %+v, %v, want %+v", test.name, test.number, got, err, test.want)
		}
	}
	if _, err := s.Content(t.Context(), "dev", "/gone", 0); err == nil {
		t.Error("no error for a parameter that does not exist")
	}
}
