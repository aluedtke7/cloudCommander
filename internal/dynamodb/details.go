package dynamodb

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/aluedtke7/cloudCommander/internal/pace"
)

// Details is a table with how it is set up.
type Details struct {
	Table   Table     `json:"table"`
	Created time.Time `json:"created"`
	Indexes []Index   `json:"indexes"`
	// StreamView says what the stream has of an item, such as NEW_AND_OLD_IMAGES.
	StreamView string `json:"streamView"`
	// Expiry is the attribute with the time at which AWS deletes an item, or empty.
	Expiry string `json:"expiry"`
	Backup Backup `json:"backup"`
	// Protected is true if the table cannot be deleted.
	Protected bool `json:"protected"`
	// InfrequentAccess is true if storage is cheap and access expensive.
	InfrequentAccess bool `json:"infrequentAccess"`
	// KMSKey is empty if AWS encrypts the table with a key of its own.
	KMSKey string `json:"kmsKey"`
	// Replicas are the other regions of a global table.
	Replicas []Replica `json:"replicas"`
	// The errors say why parts are missing. Each needs a permission of its own.
	ConsumersError string `json:"consumersError"`
	ExpiryError    string `json:"expiryError"`
}

// IndexKind says what an index can do.
type IndexKind string

const (
	// IndexGlobal has its own keys, and its own capacity. If that is used up, AWS
	// refuses to write to the table as well.
	IndexGlobal IndexKind = "global"
	// IndexLocal sorts the items of a partition in another way.
	IndexLocal  IndexKind = "local"
	IndexVector IndexKind = "vector"
)

// Index is another way to find the items of a table.
type Index struct {
	Name string    `json:"name"`
	Kind IndexKind `json:"kind"`
	// Status is such as ACTIVE or CREATING. It is empty for a local index.
	Status string `json:"status"`
	Keys   Keys   `json:"keys"`
	// Projection is ALL, KEYS_ONLY or INCLUDE. The latter has Attributes as well.
	Projection string   `json:"projection"`
	Attributes []string `json:"attributes"`
	Items      int64    `json:"items"`
	Size       int64    `json:"size"` // bytes
	// Capacity is nil if nobody has set it, or if the index uses that of the table.
	Capacity *Capacity `json:"capacity"`
}

// Replica is a table in another region with the same items.
type Replica struct {
	Region string `json:"region"`
	Status string `json:"status"`
}

// Backup is how far back a table can be restored to any second.
type Backup struct {
	Enabled bool `json:"enabled"`
	// Earliest and Latest are nil if it is turned off.
	Earliest *time.Time `json:"earliest"`
	Latest   *time.Time `json:"latest"`
	// Error says why nothing is known.
	Error string `json:"error"`
}

// Details returns a table with its indexes.
func (s *Service) Details(ctx context.Context, stageID, table string) (Details, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Details{}, err
	}
	out, err := c.dynamoDB.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: &table})
	if err != nil {
		return Details{}, err
	}
	t := out.Table
	d := Details{
		Created: aws.ToTime(t.CreationDateTime), Indexes: indexesOf(t), Protected: aws.ToBool(t.DeletionProtectionEnabled),
		InfrequentAccess: t.TableClassSummary != nil && t.TableClassSummary.TableClass == types.TableClassStandardInfrequentAccess,
		Replicas:         []Replica{}, Backup: backupOf(ctx, c.dynamoDB, table),
	}
	if t.SSEDescription != nil {
		d.KMSKey = aws.ToString(t.SSEDescription.KMSMasterKeyArn)
	}
	for _, r := range t.Replicas {
		d.Replicas = append(d.Replicas, Replica{Region: aws.ToString(r.RegionName), Status: string(r.ReplicaStatus)})
	}
	slices.SortFunc(d.Replicas, func(a, b Replica) int { return strings.Compare(a.Region, b.Region) })
	tables := []Table{newTable(t)}
	d.ConsumersError = addConsumers(ctx, c.lambda, tables)
	d.Table = tables[0]
	if d.Table.Stream != "" {
		d.StreamView = string(t.StreamSpecification.StreamViewType)
	}
	expiry, err := c.dynamoDB.DescribeTimeToLive(ctx, &dynamodb.DescribeTimeToLiveInput{TableName: &table})
	if err != nil {
		d.ExpiryError = err.Error()
	} else if e := expiry.TimeToLiveDescription; e != nil && (e.TimeToLiveStatus == types.TimeToLiveStatusEnabled || e.TimeToLiveStatus == types.TimeToLiveStatusEnabling) {
		d.Expiry = aws.ToString(e.AttributeName)
	}
	return d, ctx.Err()
}

func indexesOf(t *types.TableDescription) []Index {
	all := []Index{}
	for _, i := range t.GlobalSecondaryIndexes {
		index := newIndex(IndexGlobal, i.IndexName, i.Projection, i.ItemCount, i.IndexSizeBytes)
		index.Status, index.Keys = string(i.IndexStatus), newKeys(i.KeySchema, t.AttributeDefinitions)
		index.Capacity = newCapacity(isOnDemand(t), i.ProvisionedThroughput, i.OnDemandThroughput)
		all = append(all, index)
	}
	for _, i := range t.LocalSecondaryIndexes {
		index := newIndex(IndexLocal, i.IndexName, i.Projection, i.ItemCount, i.IndexSizeBytes)
		index.Keys = newKeys(i.KeySchema, t.AttributeDefinitions)
		all = append(all, index)
	}
	for _, i := range t.VectorIndexes {
		index := newIndex(IndexVector, i.IndexName, i.Projection, i.ItemCount, i.IndexSizeBytes)
		index.Status = string(i.IndexStatus)
		all = append(all, index)
	}
	slices.SortFunc(all, func(a, b Index) int { return cmp.Compare(a.Name, b.Name) })
	return all
}

func newIndex(kind IndexKind, name *string, projection *types.Projection, items, size *int64) Index {
	index := Index{Name: aws.ToString(name), Kind: kind, Keys: newKeys(nil, nil), Attributes: []string{}, Items: aws.ToInt64(items), Size: aws.ToInt64(size)}
	if projection != nil {
		index.Projection = string(projection.ProjectionType)
		index.Attributes = append(index.Attributes, projection.NonKeyAttributes...)
	}
	return index
}

// Backups tells for tables whether they can be restored, by name. AWS allows few
// of these questions, so it takes some seconds for many tables.
func (s *Service) Backups(ctx context.Context, stageID string, tables []string) (map[string]Backup, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	found := make([]Backup, len(tables))
	pace.Each(ctx, len(tables), firstBackups, backupPause, func(i int) { found[i] = backupOf(ctx, c.dynamoDB, tables[i]) })
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	backups := map[string]Backup{}
	for i, table := range tables {
		backups[table] = found[i]
	}
	return backups, nil
}

func backupOf(ctx context.Context, client dynamoDBAPI, table string) Backup {
	out, err := client.DescribeContinuousBackups(ctx, &dynamodb.DescribeContinuousBackupsInput{TableName: &table})
	if err != nil {
		return Backup{Error: err.Error()}
	}
	if out.ContinuousBackupsDescription == nil {
		return Backup{}
	}
	recovery := out.ContinuousBackupsDescription.PointInTimeRecoveryDescription
	if recovery == nil || recovery.PointInTimeRecoveryStatus != types.PointInTimeRecoveryStatusEnabled {
		return Backup{}
	}
	return Backup{Enabled: true, Earliest: recovery.EarliestRestorableDateTime, Latest: recovery.LatestRestorableDateTime}
}
