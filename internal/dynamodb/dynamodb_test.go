package dynamodb

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	cloudwatchtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"

	"github.com/aluedtke7/cloudCommander/internal/consumers"
	"github.com/aluedtke7/cloudCommander/internal/metrics"
	"github.com/aluedtke7/cloudCommander/internal/uses"
)

const (
	arns      = "arn:aws:dynamodb:eu-central-1:111122223333:table/"
	functions = "arn:aws:lambda:eu-central-1:111122223333:function:"
)

var errDenied = errors.New("denied")

// fakeAWS returns two entries per page.
type fakeAWS struct {
	tables   []*types.TableDescription
	mappings []lambdatypes.EventSourceMappingConfiguration
	expiry   *types.TimeToLiveDescription
	backups  map[string]*types.ContinuousBackupsDescription
	points   map[string][]metrics.Point // by metric and values of the dimensions
	denied   map[string]error           // by call, or by call and table
	items    []map[string]types.AttributeValue
	queried  []*dynamodb.QueryInput
	scanned  []*dynamodb.ScanInput
	found    []uses.Reference
	put      []*dynamodb.PutItemInput
	updated  []*dynamodb.UpdateItemInput
	deleted  []*dynamodb.DeleteItemInput
	retries  int // how often the SDK would try a change
}

func (f *fakeAWS) problem(call string, table *string) error {
	if err := f.denied[call]; err != nil {
		return err
	}
	return f.denied[call+" "+aws.ToString(table)]
}

func (f *fakeAWS) ListTables(_ context.Context, in *dynamodb.ListTablesInput, _ ...func(*dynamodb.Options)) (*dynamodb.ListTablesOutput, error) {
	first := 0
	if in.ExclusiveStartTableName != nil {
		first = 1 + slices.IndexFunc(f.tables, func(t *types.TableDescription) bool { return *t.TableName == *in.ExclusiveStartTableName })
	}
	out := &dynamodb.ListTablesOutput{}
	for _, t := range f.tables[first:min(first+2, len(f.tables))] {
		out.TableNames = append(out.TableNames, *t.TableName)
	}
	if first+2 < len(f.tables) {
		out.LastEvaluatedTableName = &out.TableNames[1]
	}
	return out, f.problem("ListTables", nil)
}

func (f *fakeAWS) DescribeTable(_ context.Context, in *dynamodb.DescribeTableInput, _ ...func(*dynamodb.Options)) (*dynamodb.DescribeTableOutput, error) {
	for _, t := range f.tables {
		if *t.TableName == *in.TableName {
			return &dynamodb.DescribeTableOutput{Table: t}, f.problem("DescribeTable", in.TableName)
		}
	}
	return nil, &types.ResourceNotFoundException{}
}

func (f *fakeAWS) DescribeTimeToLive(_ context.Context, in *dynamodb.DescribeTimeToLiveInput, _ ...func(*dynamodb.Options)) (*dynamodb.DescribeTimeToLiveOutput, error) {
	return &dynamodb.DescribeTimeToLiveOutput{TimeToLiveDescription: f.expiry}, f.problem("DescribeTimeToLive", in.TableName)
}

func (f *fakeAWS) DescribeContinuousBackups(_ context.Context, in *dynamodb.DescribeContinuousBackupsInput, _ ...func(*dynamodb.Options)) (*dynamodb.DescribeContinuousBackupsOutput, error) {
	return &dynamodb.DescribeContinuousBackupsOutput{ContinuousBackupsDescription: f.backups[*in.TableName]}, f.problem("DescribeContinuousBackups", in.TableName)
}

func (f *fakeAWS) ListEventSourceMappings(_ context.Context, in *lambda.ListEventSourceMappingsInput, _ ...func(*lambda.Options)) (*lambda.ListEventSourceMappingsOutput, error) {
	first, _ := strconv.Atoi(aws.ToString(in.Marker))
	out := &lambda.ListEventSourceMappingsOutput{EventSourceMappings: f.mappings[first:min(first+2, len(f.mappings))]}
	if first+2 < len(f.mappings) {
		out.NextMarker = aws.String(strconv.Itoa(first + 2))
	}
	return out, f.problem("ListEventSourceMappings", nil)
}

func (f *fakeAWS) GetMetricData(_ context.Context, in *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	out := &cloudwatch.GetMetricDataOutput{}
	for _, q := range in.MetricDataQueries {
		m := q.MetricStat.Metric
		key := []string{*m.MetricName}
		for _, d := range m.Dimensions {
			key = append(key, *d.Name+"="+*d.Value)
		}
		r := cloudwatchtypes.MetricDataResult{Id: q.Id}
		if *m.Namespace == "AWS/DynamoDB" && *q.MetricStat.Stat == "Sum" && *q.MetricStat.Period == 300 {
			for _, p := range f.points[strings.Join(key, " ")] {
				r.Timestamps, r.Values = append(r.Timestamps, p.At), append(r.Values, p.Value)
			}
		}
		out.MetricDataResults = append(out.MetricDataResults, r)
	}
	return out, f.problem("GetMetricData", nil)
}

func newFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	f := &fakeAWS{denied: map[string]error{}, backups: map[string]*types.ContinuousBackupsDescription{}, points: map[string][]metrics.Point{}}
	s, err := newService(func(stageID string) (clients, error) {
		if stageID != "dev" {
			return clients{}, errors.New("not signed in")
		}
		return clients{f, f, f}, nil
	}, allow, []uses.Source{f.references}, Paths{filepath.Join(t.TempDir(), "filters.json"), filepath.Join(t.TempDir(), "queries.json")})
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func named(name string) *types.TableDescription {
	return &types.TableDescription{TableName: &name, TableArn: aws.String(arns + name), TableStatus: types.TableStatusActive}
}

func hash(name string) types.KeySchemaElement {
	return types.KeySchemaElement{AttributeName: &name, KeyType: types.KeyTypeHash}
}

func sorted(name string) types.KeySchemaElement {
	return types.KeySchemaElement{AttributeName: &name, KeyType: types.KeyTypeRange}
}

func attribute(name string, kind types.ScalarAttributeType) types.AttributeDefinition {
	return types.AttributeDefinition{AttributeName: &name, AttributeType: kind}
}

func provisioned(read, write int64) *types.ProvisionedThroughputDescription {
	return &types.ProvisionedThroughputDescription{ReadCapacityUnits: &read, WriteCapacityUnits: &write}
}

// ordersTable has everything that a table can have.
func ordersTable() *types.TableDescription {
	t := named("orders")
	t.CreationDateTime = aws.Time(time.Unix(1000, 0))
	t.ItemCount, t.TableSizeBytes = aws.Int64(3870452), aws.Int64(6100)
	t.KeySchema = []types.KeySchemaElement{hash("orderId")}
	t.AttributeDefinitions = []types.AttributeDefinition{attribute("orderId", "S"), attribute("customerId", "S"), attribute("createdAt", "N"), attribute("region", "S")}
	t.ProvisionedThroughput = provisioned(100, 50)
	t.StreamSpecification = &types.StreamSpecification{StreamEnabled: aws.Bool(true), StreamViewType: types.StreamViewTypeNewAndOldImages}
	t.LatestStreamArn = aws.String(arns + "orders/stream/2")
	t.DeletionProtectionEnabled = aws.Bool(true)
	t.TableClassSummary = &types.TableClassSummary{TableClass: types.TableClassStandardInfrequentAccess}
	t.SSEDescription = &types.SSEDescription{KMSMasterKeyArn: aws.String("key")}
	t.Replicas = []types.ReplicaDescription{{RegionName: aws.String("us-east-1"), ReplicaStatus: types.ReplicaStatusActive}, {RegionName: aws.String("eu-west-1"), ReplicaStatus: types.ReplicaStatusCreating}}
	t.GlobalSecondaryIndexes = []types.GlobalSecondaryIndexDescription{
		{IndexName: aws.String("by-region"), IndexStatus: types.IndexStatusCreating, KeySchema: []types.KeySchemaElement{hash("region"), hash("customerId"), sorted("createdAt")}, Projection: &types.Projection{ProjectionType: types.ProjectionTypeInclude, NonKeyAttributes: []string{"total"}}},
		{IndexName: aws.String("by-customer"), IndexStatus: types.IndexStatusActive, KeySchema: []types.KeySchemaElement{hash("customerId")}, ProvisionedThroughput: provisioned(10, 5), ItemCount: aws.Int64(7), IndexSizeBytes: aws.Int64(70), Projection: &types.Projection{ProjectionType: types.ProjectionTypeAll}},
	}
	t.LocalSecondaryIndexes = []types.LocalSecondaryIndexDescription{{IndexName: aws.String("z-local"), KeySchema: []types.KeySchemaElement{hash("orderId"), sorted("createdAt")}}}
	return t
}

func TestTables(t *testing.T) {
	s, f := newFixture(t)
	onDemand := named("Carts")
	onDemand.BillingModeSummary = &types.BillingModeSummary{BillingMode: types.BillingModePayPerRequest}
	onDemand.ProvisionedThroughput = provisioned(0, 0)
	onDemand.StreamSpecification, onDemand.LatestStreamArn = &types.StreamSpecification{StreamEnabled: aws.Bool(false)}, aws.String(arns+"Carts/stream/1")
	limited := named("limited")
	limited.BillingModeSummary, limited.OnDemandThroughput = onDemand.BillingModeSummary, &types.OnDemandThroughput{MaxReadRequestUnits: aws.Int64(-1), MaxWriteRequestUnits: aws.Int64(20)}
	f.tables = []*types.TableDescription{ordersTable(), onDemand, limited, named("gone"), named("denied")}
	f.denied["DescribeTable gone"], f.denied["DescribeTable denied"] = &types.ResourceNotFoundException{}, errDenied
	mapping := func(source, function, state string) lambdatypes.EventSourceMappingConfiguration {
		return lambdatypes.EventSourceMappingConfiguration{EventSourceArn: aws.String(arns + source), FunctionArn: aws.String(functions + function), State: &state, BatchSize: aws.Int32(100)}
	}
	f.mappings = []lambdatypes.EventSourceMappingConfiguration{mapping("orders/stream/2", "project:live", "Enabled"), mapping("orders/stream/1", "old", "Enabled"), mapping("orders/stream/2", "audit", "Disabled"), mapping("Carts/stream/1", "late", "Enabled")}

	got, err := s.Tables(t.Context(), "dev")
	none, nobody := Keys{[]Key{}, []Key{}}, []consumers.Consumer{}
	want := []Table{
		{Name: "Carts", ARN: arns + "Carts", Status: "ACTIVE", OnDemand: true, Keys: none, Indexes: []string{}, Consumers: nobody},
		{Name: "denied", Keys: none, Indexes: []string{}, Consumers: nobody, Error: "denied"},
		{Name: "limited", ARN: arns + "limited", Status: "ACTIVE", OnDemand: true, Capacity: &Capacity{0, 20}, Keys: none, Indexes: []string{}, Consumers: nobody},
		{
			Name: "orders", ARN: arns + "orders", Status: "ACTIVE", Capacity: &Capacity{100, 50}, Items: 3870452, Size: 6100, Keys: Keys{[]Key{{"orderId", "S"}}, []Key{}},
			Indexes: []string{"by-customer", "by-region"}, Stream: arns + "orders/stream/2",
			Consumers: []consumers.Consumer{{ARN: functions + "audit", Name: "audit", BatchSize: 100, Disabled: true}, {ARN: functions + "project", Name: "project", BatchSize: 100}},
		},
	}
	if err != nil || got.ConsumersError != "" || !reflect.DeepEqual(got.Tables, want) {
		t.Errorf("Tables =\n%+v, %v, want\n%+v", got, err, want)
	}

	f.denied["ListEventSourceMappings"] = errDenied
	if got, err := s.Tables(t.Context(), "dev"); err != nil || got.ConsumersError != "denied" || len(got.Tables) != 4 {
		t.Errorf("without the consumers: %+v, %v", got, err)
	}
	f.denied["DescribeTable"] = errDenied
	if _, err := s.Tables(t.Context(), "dev"); !errors.Is(err, errDenied) {
		t.Errorf("without permission for any table: %v", err)
	}
	f.denied["ListTables"] = errDenied
	if _, err := s.Tables(t.Context(), "dev"); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
	if _, err := s.Tables(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestNames(t *testing.T) {
	s, f := newFixture(t)
	if got, err := s.Names(t.Context(), "dev"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("without tables: %v, %v", got, err)
	}
	if got, err := s.Tables(t.Context(), "dev"); err != nil || got.Tables == nil || len(got.Tables) != 0 {
		t.Errorf("without tables: %+v, %v", got, err)
	}
	f.tables = []*types.TableDescription{named("b"), named("C"), named("a")}
	if got, err := s.Names(t.Context(), "dev"); err != nil || !slices.Equal(got, []string{"a", "b", "C"}) {
		t.Errorf("Names = %v, %v", got, err)
	}
}

func TestTablesThatAreGone(t *testing.T) {
	s, f := newFixture(t)
	f.tables = []*types.TableDescription{named("gone"), named("denied")}
	f.denied["DescribeTable gone"] = &types.ResourceNotFoundException{}
	f.denied["DescribeTable denied"] = errDenied
	if _, err := s.Tables(t.Context(), "dev"); !errors.Is(err, errDenied) {
		t.Errorf("no table can be read: %v", err)
	}
	f.tables = f.tables[:1]
	if got, err := s.Tables(t.Context(), "dev"); err != nil || got.Tables == nil || len(got.Tables) != 0 {
		t.Errorf("the only table is gone: %+v, %v", got, err)
	}
}

func TestDetails(t *testing.T) {
	s, f := newFixture(t)
	f.tables = []*types.TableDescription{ordersTable(), named("plain")}
	f.expiry = &types.TimeToLiveDescription{AttributeName: aws.String("expiresAt"), TimeToLiveStatus: types.TimeToLiveStatusEnabled}
	early, late := time.Unix(1, 0), time.Unix(2, 0)
	f.backups["orders"] = &types.ContinuousBackupsDescription{PointInTimeRecoveryDescription: &types.PointInTimeRecoveryDescription{PointInTimeRecoveryStatus: types.PointInTimeRecoveryStatusEnabled, EarliestRestorableDateTime: &early, LatestRestorableDateTime: &late}}

	got, err := s.Details(t.Context(), "dev", "orders")
	want := Details{
		Table: newTable(f.tables[0]), Created: time.Unix(1000, 0), StreamView: "NEW_AND_OLD_IMAGES", Expiry: "expiresAt", Backup: Backup{Enabled: true, Earliest: &early, Latest: &late},
		Protected: true, InfrequentAccess: true, KMSKey: "key", Replicas: []Replica{{"eu-west-1", "CREATING"}, {"us-east-1", "ACTIVE"}},
		Indexes: []Index{
			{Name: "by-customer", Kind: IndexGlobal, Status: "ACTIVE", Keys: Keys{[]Key{{"customerId", "S"}}, []Key{}}, Projection: "ALL", Attributes: []string{}, Items: 7, Size: 70, Capacity: &Capacity{10, 5}},
			{Name: "by-region", Kind: IndexGlobal, Status: "CREATING", Keys: Keys{[]Key{{"region", "S"}, {"customerId", "S"}}, []Key{{"createdAt", "N"}}}, Projection: "INCLUDE", Attributes: []string{"total"}},
			{Name: "z-local", Kind: IndexLocal, Keys: Keys{[]Key{{"orderId", "S"}}, []Key{{"createdAt", "N"}}}, Attributes: []string{}},
		},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Details =\n%+v, %v, want\n%+v", got, err, want)
	}

	f.expiry.TimeToLiveStatus = types.TimeToLiveStatusDisabled
	if got, err := s.Details(t.Context(), "dev", "plain"); err != nil || got.Expiry != "" || got.Backup.Enabled || got.Backup.Error != "" || got.Indexes == nil || got.Replicas == nil || got.Table.Capacity != nil {
		t.Errorf("a plain table: %+v, %v", got, err)
	}
	for _, call := range []string{"ListEventSourceMappings", "DescribeTimeToLive", "DescribeContinuousBackups"} {
		f.denied[call] = errDenied
	}
	if got, err := s.Details(t.Context(), "dev", "orders"); err != nil || got.ConsumersError != "denied" || got.ExpiryError != "denied" || got.Backup.Error != "denied" {
		t.Errorf("without the parts: %+v, %v", got, err)
	}
	if _, err := s.Details(t.Context(), "dev", "gone"); !isGone(err) {
		t.Errorf("a table that is gone: %v", err)
	}
	if _, err := s.Details(t.Context(), "prod", "orders"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestBackupsStayBelowTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		var tables []string
		for i := range 45 {
			tables = append(tables, strconv.Itoa(i))
		}
		f.backups["1"] = &types.ContinuousBackupsDescription{PointInTimeRecoveryDescription: &types.PointInTimeRecoveryDescription{PointInTimeRecoveryStatus: types.PointInTimeRecoveryStatusEnabled}}
		f.denied["DescribeContinuousBackups 2"] = errDenied
		begin := time.Now()
		got, err := s.Backups(t.Context(), "dev", tables)
		if took := time.Since(begin); err != nil || len(got) != 45 || !got["1"].Enabled || got["2"].Error != "denied" || got["3"] != (Backup{}) || took < 4*time.Second {
			t.Errorf("%d backups after %v, %v", len(got), took, err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := s.Backups(ctx, "dev", tables); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("after the end of the context: %v", err)
		}
	})
}

// timelineOf has a value for some steps and nil for the others.
func timelineOf(values map[int]float64) []*float64 {
	all := make([]*float64, history/step)
	for i, v := range values {
		all[i] = &v
	}
	return all
}

func TestNumbers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		time.Sleep(3*time.Hour + 7*time.Minute)
		start := time.Now().Truncate(5 * time.Minute).Add(-3 * time.Hour)
		points := func(values ...float64) (all []metrics.Point) {
			for i, v := range values {
				all = append(all, metrics.Point{At: start.Add(time.Duration(i) * 5 * time.Minute), Value: v})
			}
			return all
		}
		f.points = map[string][]metrics.Point{
			"ConsumedReadCapacityUnits TableName=orders":                                       points(10, 20),
			"ConsumedWriteCapacityUnits TableName=orders":                                      points(5),
			"ReadThrottleEvents TableName=orders":                                              points(1),
			"ConsumedWriteCapacityUnits TableName=orders GlobalSecondaryIndexName=by-customer": points(3, 4),
			"WriteThrottleEvents TableName=orders GlobalSecondaryIndexName=by-customer":        points(2, 36),
			"ConsumedReadCapacityUnits TableName=carts":                                        points(7),
		}
		orders := Measured{"orders", []string{"by-customer"}}
		want := Numbers{timelineOf(map[int]float64{0: 10, 1: 20}), timelineOf(map[int]float64{0: 5}), timelineOf(map[int]float64{0: 3, 1: 36})}
		got, err := s.Numbers(t.Context(), "dev", []Measured{orders, {Table: "carts"}})
		if wanted := []Numbers{want, {timelineOf(map[int]float64{0: 7}), timelineOf(nil), timelineOf(nil)}}; err != nil || !reflect.DeepEqual(got, wanted) {
			t.Errorf("Numbers = %+v, %v, want %+v", got, err, wanted)
		}
		activity, err := s.Activity(t.Context(), "dev", orders)
		if wanted := (Activity{want, []Part{
			{"", aws.Float64(30), aws.Float64(5), aws.Float64(1), nil}, {"by-customer", nil, aws.Float64(7), nil, aws.Float64(38)},
		}, start, 300}); err != nil || !reflect.DeepEqual(activity, wanted) {
			t.Errorf("Activity = %+v, %v, want %+v", activity, err, wanted)
		}
		f.denied["GetMetricData"] = errDenied
		if _, err := s.Numbers(t.Context(), "dev", []Measured{orders}); !errors.Is(err, errDenied) {
			t.Errorf("Numbers without permission: %v", err)
		}
		if _, err := s.Activity(t.Context(), "dev", orders); !errors.Is(err, errDenied) {
			t.Errorf("Activity without permission: %v", err)
		}
	})
}

func TestFilter(t *testing.T) {
	s, _ := newFixture(t)
	if got := s.Filter("dev"); got.Kinds == nil || len(got.Kinds) != 0 || got.Search != "" {
		t.Errorf("at first: %+v", got)
	}
	if err := s.SaveFilter("dev", Filter{Kinds: []Kind{"unknown", KindUnprotected, KindThrottled}, Search: "orders"}); err != nil {
		t.Fatal(err)
	}
	if got := s.Filter("dev"); !slices.Equal(got.Kinds, []Kind{KindThrottled, KindUnprotected}) || got.Search != "orders" {
		t.Errorf("saved: %+v", got)
	}
}
