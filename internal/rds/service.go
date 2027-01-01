// Package rds shows the databases and clusters of RDS with their numbers.
package rds

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/metrics"
	"github.com/aluedtke7/cloudCommander/internal/uses"
)

type rdsAPI interface {
	DescribeDBInstances(context.Context, *rds.DescribeDBInstancesInput, ...func(*rds.Options)) (*rds.DescribeDBInstancesOutput, error)
	DescribeDBClusters(context.Context, *rds.DescribeDBClustersInput, ...func(*rds.Options)) (*rds.DescribeDBClustersOutput, error)
	DescribePendingMaintenanceActions(context.Context, *rds.DescribePendingMaintenanceActionsInput, ...func(*rds.Options)) (*rds.DescribePendingMaintenanceActionsOutput, error)
	DescribeEvents(context.Context, *rds.DescribeEventsInput, ...func(*rds.Options)) (*rds.DescribeEventsOutput, error)
	CreateDBSnapshot(context.Context, *rds.CreateDBSnapshotInput, ...func(*rds.Options)) (*rds.CreateDBSnapshotOutput, error)
	CreateDBClusterSnapshot(context.Context, *rds.CreateDBClusterSnapshotInput, ...func(*rds.Options)) (*rds.CreateDBClusterSnapshotOutput, error)
	RebootDBInstance(context.Context, *rds.RebootDBInstanceInput, ...func(*rds.Options)) (*rds.RebootDBInstanceOutput, error)
	DescribeDBSnapshots(context.Context, *rds.DescribeDBSnapshotsInput, ...func(*rds.Options)) (*rds.DescribeDBSnapshotsOutput, error)
	DescribeDBClusterSnapshots(context.Context, *rds.DescribeDBClusterSnapshotsInput, ...func(*rds.Options)) (*rds.DescribeDBClusterSnapshotsOutput, error)
}

// clients are what a stage needs. Tests replace them.
type clients struct {
	rds        rdsAPI
	cloudWatch metrics.API
}

// Service gives the frontend access to RDS. Every method names the stage it works
// with.
type Service struct {
	client  func(stageID string) (clients, error)
	allow   Allow
	filters *jsonfile.Store[Filter]
	uses    *uses.Finder
}

// New returns a service that gets its credentials from config. It asks allow
// before it changes anything. It looks into
// sources to find out what uses a database. It remembers the filters in the file at
// filterPath and returns an error if it cannot read them, together with a usable
// service.
func New(config func(stageID string) (aws.Config, error), allow Allow, sources []uses.Source, filterPath string) (*Service, error) {
	return newService(func(stageID string) (clients, error) {
		cfg, err := config(stageID)
		if err != nil {
			return clients{}, err
		}
		return clients{rds: awsclient.NewRDS(cfg), cloudWatch: awsclient.NewCloudWatch(cfg)}, nil
	}, allow, sources, filterPath)
}

func newService(client func(string) (clients, error), allow Allow, sources []uses.Source, filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{client: client, allow: allow, filters: filters, uses: uses.NewFinder(namesOf, sources)}, err
}

// Database is an instance, or a cluster of several ones, with what a list shows.
type Database struct {
	ARN  string `json:"arn"`
	Name string `json:"name"`
	// IsCluster is true for a cluster, whose instances have entries of their own.
	IsCluster bool `json:"isCluster"`
	// Cluster is the name of the cluster that an instance belongs to, or empty.
	Cluster string `json:"cluster"`
	// Writer is true for the instance of a cluster that takes changes. The others
	// can only be read.
	Writer bool `json:"writer"`
	// Engine is such as postgres or aurora-mysql.
	Engine  string `json:"engine"`
	Version string `json:"version"`
	// Status is such as available, backing-up or stopped.
	Status string `json:"status"`
	// Restarts is when AWS starts a stopped database again, or nil.
	Restarts *time.Time `json:"restarts"`
	// Storage is the size in GiB. It is 0 if nobody has to care for it, as that of
	// Aurora grows and shrinks.
	Storage int `json:"storage"`
	// MostStorage is up to where RDS enlarges the storage by itself. It is 0 if it
	// does not.
	MostStorage int           `json:"mostStorage"`
	Maintenance []Maintenance `json:"maintenance"`
}

// Maintenance is something that AWS or the user has to do with a database.
type Maintenance struct {
	// Action is such as system-update or db-upgrade.
	Action      string `json:"action"`
	Description string `json:"description"`
	// Planned is when it happens, or nil if that is open.
	Planned *time.Time `json:"planned"`
	// Forced is when AWS does it in any case, or nil.
	Forced *time.Time `json:"forced"`
}

// List is the databases of a stage.
type List struct {
	// Databases has the instances of a cluster right after it, the writer first.
	Databases []Database `json:"databases"`
	// The errors say why parts are missing. Each needs a permission of its own.
	ClustersError    string `json:"clustersError"`
	MaintenanceError string `json:"maintenanceError"`
}

// Databases lists the databases of a stage by name.
func (s *Service) Databases(ctx context.Context, stageID string) (List, error) {
	c, err := s.client(stageID)
	if err != nil {
		return List{}, err
	}
	list, err := databases(ctx, c.rds)
	if err != nil {
		return List{}, err
	}
	due, err := maintenance(ctx, c.rds)
	if err != nil {
		list.MaintenanceError = err.Error()
	}
	for i := range list.Databases {
		list.Databases[i].addMaintenance(due)
	}
	return list, ctx.Err()
}

// Names lists the databases of a stage without their maintenance.
func (s *Service) Names(ctx context.Context, stageID string) ([]Database, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	list, err := databases(ctx, c.rds)
	return list.Databases, err
}

func databases(ctx context.Context, client rdsAPI) (List, error) {
	instances, err := readInstances(ctx, client, "")
	if err != nil {
		return List{}, err
	}
	var list List
	clusters, err := readClusters(ctx, client)
	if err != nil {
		list.ClustersError = err.Error()
	}
	if ctx.Err() != nil {
		return List{}, ctx.Err()
	}
	list.Databases = arranged(instances, clusters)
	return list, nil
}

// readInstances returns the instances of a cluster, or all if it is empty.
func readInstances(ctx context.Context, client rdsAPI, cluster string) ([]types.DBInstance, error) {
	input := &rds.DescribeDBInstancesInput{}
	if cluster != "" {
		input.Filters = []types.Filter{{Name: aws.String("db-cluster-id"), Values: []string{cluster}}}
	}
	var found []types.DBInstance
	pages := rds.NewDescribeDBInstancesPaginator(client, input)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, i := range page.DBInstances {
			if isOfRDS(i.Engine) {
				found = append(found, i)
			}
		}
	}
	return found, nil
}

func readClusters(ctx context.Context, client rdsAPI) ([]types.DBCluster, error) {
	var found []types.DBCluster
	pages := rds.NewDescribeDBClustersPaginator(client, &rds.DescribeDBClustersInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, c := range page.DBClusters {
			if isOfRDS(c.Engine) {
				found = append(found, c)
			}
		}
	}
	return found, nil
}

// isOfRDS is false for DocumentDB and Neptune, which share the API but are services
// of their own.
func isOfRDS(engine *string) bool {
	return !slices.Contains([]string{"docdb", "neptune"}, aws.ToString(engine))
}

// arranged puts the instances of each cluster behind it. Those of an unknown
// cluster stand on their own.
func arranged(instances []types.DBInstance, clusters []types.DBCluster) []Database {
	members := map[string][]Database{} // by cluster
	all := []Database{}
	for _, c := range clusters {
		cluster := newCluster(c)
		members[cluster.Name] = []Database{}
		all = append(all, cluster)
	}
	writers := writersOf(clusters)
	for _, i := range instances {
		instance := newInstance(i)
		instance.Writer = writers[instance.Name]
		if _, known := members[instance.Cluster]; known {
			members[instance.Cluster] = append(members[instance.Cluster], instance)
		} else {
			all = append(all, instance)
		}
	}
	slices.SortFunc(all, byName)
	var found []Database
	for _, d := range all {
		found = append(found, d)
		if !d.IsCluster {
			continue
		}
		own := members[d.Name]
		slices.SortFunc(own, func(a, b Database) int {
			if a.Writer != b.Writer {
				if a.Writer {
					return -1
				}
				return 1
			}
			return byName(a, b)
		})
		found = append(found, own...)
	}
	return append([]Database{}, found...)
}

// byName also puts a cluster before an instance of the same name.
func byName(a, b Database) int {
	return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ARN, b.ARN))
}

func writersOf(clusters []types.DBCluster) map[string]bool {
	writers := map[string]bool{}
	for _, c := range clusters {
		for _, m := range c.DBClusterMembers {
			if aws.ToBool(m.IsClusterWriter) {
				writers[aws.ToString(m.DBInstanceIdentifier)] = true
			}
		}
	}
	return writers
}

func newInstance(i types.DBInstance) Database {
	d := Database{
		ARN: aws.ToString(i.DBInstanceArn), Name: aws.ToString(i.DBInstanceIdentifier), Cluster: aws.ToString(i.DBClusterIdentifier),
		Engine: aws.ToString(i.Engine), Version: aws.ToString(i.EngineVersion), Status: aws.ToString(i.DBInstanceStatus), Restarts: i.AutomaticRestartTime,
		Maintenance: []Maintenance{},
	}
	if !isAurora(d.Engine) {
		d.Storage = int(aws.ToInt32(i.AllocatedStorage))
		// AWS keeps the limit when it has been reached.
		if most := int(aws.ToInt32(i.MaxAllocatedStorage)); most > d.Storage {
			d.MostStorage = most
		}
	}
	return d
}

func newCluster(c types.DBCluster) Database {
	d := Database{
		ARN: aws.ToString(c.DBClusterArn), Name: aws.ToString(c.DBClusterIdentifier), IsCluster: true,
		Engine: aws.ToString(c.Engine), Version: aws.ToString(c.EngineVersion), Status: aws.ToString(c.Status), Restarts: c.AutomaticRestartTime,
		Maintenance: []Maintenance{},
	}
	if !isAurora(d.Engine) {
		d.Storage = int(aws.ToInt32(c.AllocatedStorage))
	}
	return d
}

func isAurora(engine string) bool { return strings.HasPrefix(engine, "aurora") }

func (d *Database) addMaintenance(due map[string][]Maintenance) {
	d.Maintenance = append(d.Maintenance, due[d.ARN]...)
}

// maintenance returns what is due, by the ARN of the database.
func maintenance(ctx context.Context, client rdsAPI) (map[string][]Maintenance, error) {
	found := map[string][]Maintenance{}
	pages := rds.NewDescribePendingMaintenanceActionsPaginator(client, &rds.DescribePendingMaintenanceActionsInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range page.PendingMaintenanceActions {
			for _, a := range r.PendingMaintenanceActionDetails {
				id := aws.ToString(r.ResourceIdentifier)
				found[id] = append(found[id], Maintenance{
					Action: aws.ToString(a.Action), Description: aws.ToString(a.Description), Planned: a.CurrentApplyDate, Forced: a.ForcedApplyDate,
				})
			}
		}
	}
	return found, nil
}
