// Package dynamodb shows the tables of DynamoDB with their indexes and numbers.
package dynamodb

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/consumers"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/metrics"
	"github.com/aluedtke7/cloudCommander/internal/pace"
	"github.com/aluedtke7/cloudCommander/internal/uses"
)

type dynamoDBAPI interface {
	ListTables(context.Context, *dynamodb.ListTablesInput, ...func(*dynamodb.Options)) (*dynamodb.ListTablesOutput, error)
	DescribeTable(context.Context, *dynamodb.DescribeTableInput, ...func(*dynamodb.Options)) (*dynamodb.DescribeTableOutput, error)
	DescribeTimeToLive(context.Context, *dynamodb.DescribeTimeToLiveInput, ...func(*dynamodb.Options)) (*dynamodb.DescribeTimeToLiveOutput, error)
	Query(context.Context, *dynamodb.QueryInput, ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error)
	Scan(context.Context, *dynamodb.ScanInput, ...func(*dynamodb.Options)) (*dynamodb.ScanOutput, error)
	GetItem(context.Context, *dynamodb.GetItemInput, ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	PutItem(context.Context, *dynamodb.PutItemInput, ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	UpdateItem(context.Context, *dynamodb.UpdateItemInput, ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
	DeleteItem(context.Context, *dynamodb.DeleteItemInput, ...func(*dynamodb.Options)) (*dynamodb.DeleteItemOutput, error)
	DescribeContinuousBackups(context.Context, *dynamodb.DescribeContinuousBackupsInput, ...func(*dynamodb.Options)) (*dynamodb.DescribeContinuousBackupsOutput, error)
}

// clients are what a stage needs. Tests replace them.
type clients struct {
	dynamoDB   dynamoDBAPI
	lambda     consumers.API
	cloudWatch metrics.API
}

// Service gives the frontend access to DynamoDB. Every method names the stage it
// works with.
type Service struct {
	client  func(stageID string) (clients, error)
	allow   Allow
	filters *jsonfile.Store[Filter]
	queries *jsonfile.Store[[]Query]
	uses    *uses.Finder
}

// Paths are the files in which the service remembers what the user has chosen.
type Paths struct{ Filters, Queries string }

// New returns a service that gets its credentials from config. It asks
// allow before it changes anything. It looks
// into sources to find out what uses a table. It returns an error if it cannot read
// one of the files at paths, together with a usable service.
func New(config func(stageID string) (aws.Config, error), allow Allow, sources []uses.Source, paths Paths) (*Service, error) {
	return newService(func(stageID string) (clients, error) {
		cfg, err := config(stageID)
		if err != nil {
			return clients{}, err
		}
		return clients{dynamoDB: awsclient.NewDynamoDB(cfg), lambda: awsclient.NewLambda(cfg), cloudWatch: awsclient.NewCloudWatch(cfg)}, nil
	}, allow, sources, paths)
}

func newService(client func(string) (clients, error), allow Allow, sources []uses.Source, paths Paths) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](paths.Filters)
	queries, queriesErr := jsonfile.OpenStore[[]Query](paths.Queries)
	s := &Service{client: client, allow: allow, filters: filters, queries: queries}
	s.uses = uses.NewFinder(s.namesOf, sources)
	return s, errors.Join(err, queriesErr)
}

// Names lists the tables of a stage by name.
func (s *Service) Names(ctx context.Context, stageID string) ([]string, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	return names(ctx, c.dynamoDB)
}

func names(ctx context.Context, client dynamoDBAPI) ([]string, error) {
	found := []string{}
	pages := dynamodb.NewListTablesPaginator(client, &dynamodb.ListTablesInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		found = append(found, page.TableNames...)
	}
	slices.SortFunc(found, func(a, b string) int {
		if order := strings.Compare(strings.ToLower(a), strings.ToLower(b)); order != 0 {
			return order
		}
		return strings.Compare(a, b)
	})
	return found, nil
}

// Table is a table with what a list shows.
type Table struct {
	Name string `json:"name"`
	ARN  string `json:"arn"`
	// Status is such as ACTIVE, CREATING or UPDATING.
	Status string `json:"status"`
	// OnDemand is true if AWS charges for each access and not for a capacity.
	OnDemand bool `json:"onDemand"`
	// Capacity is how much the table takes at most, or nil if nobody has set that.
	Capacity *Capacity `json:"capacity"`
	// Items and Size are some hours old, AWS counts about every six hours.
	Items int64 `json:"items"`
	Size  int64 `json:"size"` // bytes
	Keys  Keys  `json:"keys"`
	// Indexes are the names of the global ones, which have numbers of their own.
	Indexes []string `json:"indexes"`
	// Stream is the ARN of the stream with all changes, or empty without one.
	Stream string `json:"stream"`
	// Consumers are the Lambda functions that read the stream.
	Consumers []consumers.Consumer `json:"consumers"`
	// Error says why only the name is known.
	Error string `json:"error"`
}

// Capacity is in units per second.
type Capacity struct {
	// Read and Write are 0 if only the other one has a limit.
	Read  int64 `json:"read"`
	Write int64 `json:"write"`
}

// Keys are the attributes that identify an item. Those of a global index may
// consist of several.
type Keys struct {
	Partition []Key `json:"partition"`
	Sort      []Key `json:"sort"`
}

// Key is an attribute with its type: S for text, N for numbers, B for bytes.
type Key struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

func newKeys(schema []types.KeySchemaElement, attributes []types.AttributeDefinition) Keys {
	keys := Keys{Partition: []Key{}, Sort: []Key{}}
	for _, k := range schema {
		key := Key{Name: aws.ToString(k.AttributeName)}
		for _, a := range attributes {
			if aws.ToString(a.AttributeName) == key.Name {
				key.Type = string(a.AttributeType)
			}
		}
		if k.KeyType == types.KeyTypeHash {
			keys.Partition = append(keys.Partition, key)
		} else {
			keys.Sort = append(keys.Sort, key)
		}
	}
	return keys
}

// newCapacity returns the limit that applies, or nil without one.
func newCapacity(onDemand bool, provisioned *types.ProvisionedThroughputDescription, limit *types.OnDemandThroughput) *Capacity {
	var c Capacity
	switch {
	case !onDemand && provisioned != nil:
		c = Capacity{Read: aws.ToInt64(provisioned.ReadCapacityUnits), Write: aws.ToInt64(provisioned.WriteCapacityUnits)}
	case onDemand && limit != nil:
		// AWS returns -1 for no limit.
		c = Capacity{Read: max(0, aws.ToInt64(limit.MaxReadRequestUnits)), Write: max(0, aws.ToInt64(limit.MaxWriteRequestUnits))}
	}
	if c == (Capacity{}) {
		return nil
	}
	return &c
}

func newTable(t *types.TableDescription) Table {
	table := Table{
		Name: aws.ToString(t.TableName), ARN: aws.ToString(t.TableArn), Status: string(t.TableStatus), OnDemand: isOnDemand(t),
		Items: aws.ToInt64(t.ItemCount), Size: aws.ToInt64(t.TableSizeBytes), Keys: newKeys(t.KeySchema, t.AttributeDefinitions),
		Indexes: []string{}, Consumers: []consumers.Consumer{},
	}
	table.Capacity = newCapacity(table.OnDemand, t.ProvisionedThroughput, t.OnDemandThroughput)
	for _, i := range t.GlobalSecondaryIndexes {
		table.Indexes = append(table.Indexes, aws.ToString(i.IndexName))
	}
	slices.Sort(table.Indexes)
	// The ARN may remain for some time after the stream was turned off.
	if t.StreamSpecification != nil && aws.ToBool(t.StreamSpecification.StreamEnabled) {
		table.Stream = aws.ToString(t.LatestStreamArn)
	}
	return table
}

// isOnDemand is false if AWS says nothing, as for tables that never were.
func isOnDemand(t *types.TableDescription) bool {
	return t.BillingModeSummary != nil && t.BillingModeSummary.BillingMode == types.BillingModePayPerRequest
}

// unread is a table of which only the name is known.
func unread(name string, err error) Table {
	return Table{Name: name, Keys: newKeys(nil, nil), Indexes: []string{}, Consumers: []consumers.Consumer{}, Error: err.Error()}
}

// TableList is the tables of a stage.
type TableList struct {
	Tables []Table `json:"tables"`
	// ConsumersError says why the consumers of the streams are missing.
	ConsumersError string `json:"consumersError"`
}

// Tables lists the tables of a stage by name.
func (s *Service) Tables(ctx context.Context, stageID string) (TableList, error) {
	c, err := s.client(stageID)
	if err != nil {
		return TableList{}, err
	}
	all, err := names(ctx, c.dynamoDB)
	if err != nil {
		return TableList{}, err
	}
	tables, errs := make([]Table, len(all)), make([]error, len(all))
	pace.Each(ctx, len(all), firstTables, tablePause, func(i int) {
		out, err := c.dynamoDB.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: &all[i]})
		if err != nil {
			tables[i], errs[i] = unread(all[i], err), err
			return
		}
		tables[i] = newTable(out.Table)
	})
	if err := ctx.Err(); err != nil {
		return TableList{}, err
	}
	list := TableList{Tables: []Table{}}
	var failed []error
	for i, t := range tables {
		if isGone(errs[i]) {
			continue // since the names were listed
		}
		list.Tables = append(list.Tables, t)
		if errs[i] != nil {
			failed = append(failed, errs[i])
		}
	}
	if len(failed) > 0 && len(failed) == len(list.Tables) {
		return TableList{}, failed[0]
	}
	list.ConsumersError = addConsumers(ctx, c.lambda, list.Tables)
	return list, ctx.Err()
}

func isGone(err error) bool {
	var gone *types.ResourceNotFoundException
	return errors.As(err, &gone)
}

// addConsumers asks Lambda which functions read from the streams. It returns why
// that did not work, if so.
func addConsumers(ctx context.Context, client consumers.API, tables []Table) string {
	if !slices.ContainsFunc(tables, func(t Table) bool { return t.Stream != "" }) {
		return ""
	}
	found, err := consumers.Read(ctx, client)
	if err != nil {
		return err.Error()
	}
	for i, t := range tables {
		if all := found[t.Stream]; t.Stream != "" && all != nil {
			tables[i].Consumers = all
		}
	}
	return ""
}

// The app starts a few calls at once, and then leaves room for other tools.
const (
	firstTables = 50
	tablePause  = 10 * time.Millisecond
	// AWS allows 10 questions about backups a second.
	firstBackups = 5
	backupPause  = 150 * time.Millisecond
)
