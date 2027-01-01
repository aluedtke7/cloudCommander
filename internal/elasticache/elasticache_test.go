package elasticache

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
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	"github.com/aws/aws-sdk-go-v2/service/elasticache/types"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
	"github.com/aluedtke7/cloudCommander/internal/uses"
)

const arns = "arn:aws:elasticache:eu-central-1:111122223333:"

var errDenied = errors.New("denied")

// fakeAWS returns two entries per page.
type fakeAWS struct {
	groups     []types.ReplicationGroup
	clusters   []types.CacheCluster
	serverless []types.ServerlessCache
	parameters []types.Parameter
	points     map[string][]metrics.Point // by dimensions and metric
	denied     map[string]error           // by call
	asked      []string                   // for which metrics
	variables  map[string]string          // by name, each of a function of the same name
	failovers  []string
	kept       []string // of the variables
}

// page returns two of the entries with the wanted name, and the marker of those
// that follow.
func page[T any](all []T, wanted *string, name func(T) *string, marker *string) ([]T, *string) {
	all = slices.DeleteFunc(slices.Clone(all), func(entry T) bool { return wanted != nil && *name(entry) != *wanted })
	first, _ := strconv.Atoi(aws.ToString(marker))
	end := min(first+2, len(all))
	if end < len(all) {
		return all[first:end], aws.String(strconv.Itoa(end))
	}
	return all[first:end], nil
}

func (f *fakeAWS) DescribeReplicationGroups(_ context.Context, in *elasticache.DescribeReplicationGroupsInput, _ ...func(*elasticache.Options)) (*elasticache.DescribeReplicationGroupsOutput, error) {
	found, marker := page(f.groups, in.ReplicationGroupId, func(g types.ReplicationGroup) *string { return g.ReplicationGroupId }, in.Marker)
	return &elasticache.DescribeReplicationGroupsOutput{ReplicationGroups: found, Marker: marker}, f.denied["DescribeReplicationGroups"]
}

func (f *fakeAWS) DescribeCacheClusters(_ context.Context, in *elasticache.DescribeCacheClustersInput, _ ...func(*elasticache.Options)) (*elasticache.DescribeCacheClustersOutput, error) {
	found, marker := page(f.clusters, in.CacheClusterId, func(c types.CacheCluster) *string { return c.CacheClusterId }, in.Marker)
	if !aws.ToBool(in.ShowCacheNodeInfo) {
		return nil, errors.New("nobody has asked for the nodes")
	}
	return &elasticache.DescribeCacheClustersOutput{CacheClusters: found, Marker: marker}, f.denied["DescribeCacheClusters"]
}

func (f *fakeAWS) DescribeServerlessCaches(_ context.Context, in *elasticache.DescribeServerlessCachesInput, _ ...func(*elasticache.Options)) (*elasticache.DescribeServerlessCachesOutput, error) {
	found, next := page(f.serverless, in.ServerlessCacheName, func(c types.ServerlessCache) *string { return c.ServerlessCacheName }, in.NextToken)
	return &elasticache.DescribeServerlessCachesOutput{ServerlessCaches: found, NextToken: next}, f.denied["DescribeServerlessCaches"]
}

func (f *fakeAWS) DescribeCacheParameters(_ context.Context, in *elasticache.DescribeCacheParametersInput, _ ...func(*elasticache.Options)) (*elasticache.DescribeCacheParametersOutput, error) {
	if *in.CacheParameterGroupName != "own" {
		return nil, errors.New("unknown parameter group")
	}
	found, marker := page(f.parameters, nil, func(types.Parameter) *string { return nil }, in.Marker)
	return &elasticache.DescribeCacheParametersOutput{Parameters: found, Marker: marker}, f.denied["DescribeCacheParameters"]
}

func (f *fakeAWS) GetMetricData(_ context.Context, in *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	out := &cloudwatch.GetMetricDataOutput{}
	for _, q := range in.MetricDataQueries {
		m := q.MetricStat.Metric
		var key []string
		for _, d := range m.Dimensions {
			key = append(key, *d.Name+"="+*d.Value)
		}
		name := strings.Join(append(key, *m.MetricName), " ")
		f.asked = append(f.asked, name)
		r := cloudwatchtypes.MetricDataResult{Id: q.Id}
		for _, p := range f.points[name] {
			r.Timestamps, r.Values = append(r.Timestamps, p.At), append(r.Values, p.Value)
		}
		out.MetricDataResults = append(out.MetricDataResults, r)
	}
	return out, f.denied["GetMetricData"]
}

func newFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	f := &fakeAWS{denied: map[string]error{}, points: map[string][]metrics.Point{}}
	s, err := newService(func(stageID string) (clients, error) {
		if stageID != "dev" {
			return clients{}, errors.New("not signed in")
		}
		return clients{f, f}, nil
	}, allow, []uses.Source{f.references}, filepath.Join(t.TempDir(), "filters.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func member(cluster, role, zone string) types.NodeGroupMember {
	m := types.NodeGroupMember{CacheClusterId: &cluster, CacheNodeId: aws.String("0001"), PreferredAvailabilityZone: &zone}
	if role != "" {
		m.CurrentRole = &role
	}
	return m
}

func group(name string, shards ...types.NodeGroup) types.ReplicationGroup {
	return types.ReplicationGroup{ReplicationGroupId: &name, ARN: aws.String(arns + "replicationgroup:" + name), Engine: aws.String("valkey"), Status: aws.String("available"), NodeGroups: shards}
}

func shard(id string, members ...types.NodeGroupMember) types.NodeGroup {
	return types.NodeGroup{NodeGroupId: &id, NodeGroupMembers: members}
}

func cluster(name, engine, version, group string, nodes ...string) types.CacheCluster {
	c := types.CacheCluster{CacheClusterId: &name, ARN: aws.String(arns + "cluster:" + name), Engine: &engine, EngineVersion: &version, CacheClusterStatus: aws.String("available")}
	if group != "" {
		c.ReplicationGroupId = &group
	}
	for _, id := range nodes {
		c.CacheNodes = append(c.CacheNodes, types.CacheNode{CacheNodeId: &id, CustomerAvailabilityZone: aws.String("a")})
	}
	return c
}

func TestCaches(t *testing.T) {
	s, f := newFixture(t)
	f.groups = []types.ReplicationGroup{
		group("catalog", shard("0002", member("catalog-0002-001", "", "b")), shard("0001", member("catalog-0001-002", "", "b"), member("catalog-0001-001", "", "a"))),
		group("Cart", shard("0001", member("cart-001", "primary", "a"), member("cart-002", "replica", "b"))), group("new"),
	}
	f.clusters = []types.CacheCluster{
		cluster("cart-001", "valkey", "8.1", "Cart", "0001"), cluster("pages", "memcached", "1.6.22", "", "0002", "0001"), cluster("catalog-0001-001", "valkey", "8.0", "catalog", "0001"), cluster("alone", "redis", "7.1", "", "0001"),
	}
	f.serverless = []types.ServerlessCache{{ServerlessCacheName: aws.String("pricing"), ARN: aws.String(arns + "serverlesscache:pricing"), Engine: aws.String("valkey"), MajorEngineVersion: aws.String("8"), FullEngineVersion: aws.String("8.1"), Status: aws.String("AVAILABLE")}}

	node := func(cluster, id, shard string, role Role, zone string) Node {
		return Node{cluster, id, shard, role, zone}
	}
	want := []Cache{
		{arns + "cluster:alone", "alone", FormCluster, "redis", "7.1", "available", 0, []Node{node("alone", "0001", "", "", "a")}},
		{arns + "replicationgroup:Cart", "Cart", FormGroup, "valkey", "8.1", "available", 1, []Node{node("cart-001", "0001", "0001", RolePrimary, "a"), node("cart-002", "0001", "0001", RoleReplica, "b")}},
		{arns + "replicationgroup:catalog", "catalog", FormGroup, "valkey", "8.0", "available", 2, []Node{node("catalog-0001-001", "0001", "0001", "", "a"), node("catalog-0001-002", "0001", "0001", "", "b"), node("catalog-0002-001", "0001", "0002", RolePrimary, "b")}},
		{arns + "replicationgroup:new", "new", FormGroup, "valkey", "", "available", 0, []Node{}},
		{arns + "cluster:pages", "pages", FormCluster, "memcached", "1.6.22", "available", 0, []Node{node("pages", "0001", "", "", "a"), node("pages", "0002", "", "", "a")}},
		{arns + "serverlesscache:pricing", "pricing", FormServerless, "valkey", "8.1", "available", 0, []Node{}},
	}
	got, err := s.Caches(t.Context(), "dev")
	if err != nil || got.ClustersError != "" || got.ServerlessError != "" || !reflect.DeepEqual(got.Caches, want) {
		t.Errorf("Caches = %+v, %v, want\n%+v", got, err, want)
	}
	if names, err := s.Names(t.Context(), "dev"); err != nil || len(names) != len(want) {
		t.Errorf("Names = %+v, %v", names, err)
	}

	f.denied["DescribeCacheClusters"], f.denied["DescribeServerlessCaches"] = errDenied, errDenied
	got, err = s.Caches(t.Context(), "dev")
	if err != nil || got.ClustersError == "" || got.ServerlessError == "" || len(got.Caches) != 3 {
		t.Errorf("without clusters and serverless caches: %+v, %v", got, err)
	}
	f.denied["DescribeReplicationGroups"] = errDenied
	if _, err := s.Caches(t.Context(), "dev"); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
	if _, err := s.Caches(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestNoCaches(t *testing.T) {
	s, _ := newFixture(t)
	if got, err := s.Caches(t.Context(), "dev"); err != nil || got.Caches == nil {
		t.Errorf("Caches = %+v, %v", got, err)
	}
}

func TestGroupDetails(t *testing.T) {
	s, f := newFixture(t)
	created := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	first, second := shard("0001", member("catalog-0001-001", "", "a"), member("catalog-0001-002", "", "b")), shard("0002", member("catalog-0002-001", "", "b"))
	first.Slots, first.Status, second.Slots, second.Status = aws.String("0-8191"), aws.String("available"), aws.String("8192-16383"), aws.String("modifying")
	g := group("catalog", first, second)
	g.Description, g.ReplicationGroupCreateTime, g.CacheNodeType, g.MemberClusters = aws.String("Products"), &created, aws.String("cache.r7g.large"), []string{"catalog-0001-001"}
	g.ConfigurationEndpoint = &types.Endpoint{Address: aws.String("clustercfg.catalog.example.com"), Port: aws.Int32(6379)}
	g.AutomaticFailover, g.MultiAZ = types.AutomaticFailoverStatusEnabled, types.MultiAZStatusEnabled
	g.AtRestEncryptionEnabled, g.TransitEncryptionEnabled, g.KmsKeyId, g.UserGroupIds, g.AutoMinorVersionUpgrade = aws.Bool(true), aws.Bool(true), aws.String("key"), []string{"programs"}, aws.Bool(true)
	g.SnapshotRetentionLimit, g.SnapshotWindow = aws.Int32(7), aws.String("03:00-04:00")
	g.LogDeliveryConfigurations = []types.LogDeliveryConfiguration{
		{DestinationDetails: &types.DestinationDetails{CloudWatchLogsDetails: &types.CloudWatchLogsDestinationDetails{LogGroup: aws.String("/cache/slow")}}},
		{DestinationDetails: &types.DestinationDetails{CloudWatchLogsDetails: &types.CloudWatchLogsDestinationDetails{LogGroup: aws.String("/cache/slow")}}},
		{DestinationDetails: &types.DestinationDetails{KinesisFirehoseDetails: &types.KinesisFirehoseDestinationDetails{}}}, {},
	}
	single := group("cart", types.NodeGroup{NodeGroupId: aws.String("0001"), PrimaryEndpoint: &types.Endpoint{Address: aws.String("master.cart.example.com"), Port: aws.Int32(6380)}, ReaderEndpoint: &types.Endpoint{Address: aws.String("replica.cart.example.com")}, NodeGroupMembers: []types.NodeGroupMember{{ReadEndpoint: &types.Endpoint{Address: aws.String("Cart-001.example.com")}}, {}}})
	f.groups = []types.ReplicationGroup{g, single}
	c := cluster("catalog-0001-001", "valkey", "8.1", "catalog", "0001")
	c.PreferredMaintenanceWindow = aws.String("sun:05:00-sun:06:00")
	c.CacheParameterGroup = &types.CacheParameterGroupStatus{CacheParameterGroupName: aws.String("own"), ParameterApplyStatus: aws.String("pending-reboot")}
	f.clusters = []types.CacheCluster{c}
	f.parameters = []types.Parameter{{ParameterName: aws.String("a")}, {ParameterName: aws.String("b")}, {ParameterName: aws.String("maxmemory-policy"), ParameterValue: aws.String("allkeys-lru")}}

	cache := newGroup(g)
	cache.Version = "8.1"
	want := Details{
		Cache: cache, Description: "Products", Created: &created, Shards: []Shard{{"0001", "0-8191", "available"}, {"0002", "8192-16383", "modifying"}},
		Endpoint: "clustercfg.catalog.example.com", Hosts: []string{"clustercfg.catalog.example.com"}, Port: 6379, NodeType: "cache.r7g.large", Failover: true, Zones: true, Policy: "allkeys-lru",
		EncryptedStored: true, EncryptedMoving: true, KMSKey: "key", Login: true, AutoUpgrade: true, Backup: Backup{7, "03:00-04:00"},
		MaintenanceWindow: "sun:05:00-sun:06:00", LogGroups: []string{"/cache/slow"}, NeedsRestart: true,
	}
	got, err := s.Details(t.Context(), "dev", *g.ARN)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Details = %+v, %v, want\n%+v", got, err, want)
	}
	got, err = s.Details(t.Context(), "dev", *single.ARN)
	if err != nil || got.Endpoint != "master.cart.example.com" || got.ReaderEndpoint != "replica.cart.example.com" || got.Port != 6380 || !slices.Equal(got.Hosts, []string{"master.cart.example.com", "replica.cart.example.com", "cart-001.example.com"}) || got.LogGroups == nil || got.Login || got.Failover {
		t.Errorf("a single shard = %+v, %v", got, err)
	}

	f.denied["DescribeCacheParameters"] = errDenied
	if got, err := s.Details(t.Context(), "dev", *g.ARN); err != nil || got.PolicyError == "" || got.Policy != "" || got.Cache.Version != "8.1" {
		t.Errorf("without parameters = %+v, %v", got, err)
	}
	f.denied["DescribeCacheClusters"] = errDenied
	if got, err := s.Details(t.Context(), "dev", *g.ARN); err != nil || got.ClusterError == "" {
		t.Errorf("without clusters = %+v, %v", got, err)
	}
	var gone *types.ReplicationGroupNotFoundFault
	if _, err := s.Details(t.Context(), "dev", arns+"replicationgroup:gone"); !errors.As(err, &gone) {
		t.Errorf("a group that is gone: %v", err)
	}
	for _, arn := range []string{"", "catalog", arns + "snapshot:x", "arn:aws:rds:eu-central-1:111122223333:cluster:x"} {
		if _, err := s.Details(t.Context(), "dev", arn); err == nil {
			t.Errorf("%q: no error", arn)
		}
	}
}

func TestClusterDetails(t *testing.T) {
	s, f := newFixture(t)
	pages := cluster("pages", "memcached", "1.6.22", "", "0001", "0002")
	pages.ConfigurationEndpoint = &types.Endpoint{Address: aws.String("pages.cfg.example.com"), Port: aws.Int32(11211)}
	pages.CacheParameterGroup = &types.CacheParameterGroupStatus{CacheParameterGroupName: aws.String("default.memcached1.6")}
	alone := cluster("alone", "redis", "7.1", "", "0001")
	alone.CacheNodes[0].Endpoint = &types.Endpoint{Address: aws.String("alone.example.com"), Port: aws.Int32(6379)}
	alone.CacheParameterGroup = &types.CacheParameterGroupStatus{CacheParameterGroupName: aws.String("own")}
	pages.CacheNodes[1].Endpoint = &types.Endpoint{Address: aws.String("pages.0002.example.com")}
	creating := cluster("creating", "redis", "7.1", "")
	f.clusters = []types.CacheCluster{pages, alone, creating}

	if got, err := s.Details(t.Context(), "dev", *pages.ARN); err != nil || got.Endpoint != "pages.cfg.example.com" || got.Port != 11211 || !slices.Equal(got.Hosts, []string{"pages.cfg.example.com", "pages.0002.example.com"}) || got.PolicyError != "" || len(got.Cache.Nodes) != 2 || got.Shards == nil {
		t.Errorf("Memcached = %+v, %v", got, err)
	}
	if got, err := s.Details(t.Context(), "dev", *alone.ARN); err != nil || got.Endpoint != "alone.example.com" || got.Policy != "" || got.PolicyError != "" {
		t.Errorf("a single node = %+v, %v", got, err)
	}
	if got, err := s.Details(t.Context(), "dev", *creating.ARN); err != nil || got.Endpoint != "" || got.Hosts == nil {
		t.Errorf("without an endpoint = %+v, %v", got, err)
	}
	var gone *types.CacheClusterNotFoundFault
	if _, err := s.Details(t.Context(), "dev", arns+"cluster:gone"); !errors.As(err, &gone) {
		t.Errorf("a cluster that is gone: %v", err)
	}
}

func TestServerlessDetails(t *testing.T) {
	s, f := newFixture(t)
	name := func(name string) types.ServerlessCache {
		return types.ServerlessCache{ServerlessCacheName: &name, ARN: aws.String(arns + "serverlesscache:" + name), Engine: aws.String("valkey"), Status: aws.String("available")}
	}
	limited, free := name("pricing"), name("free")
	limited.CacheUsageLimits = &types.CacheUsageLimits{DataStorage: &types.DataStorage{Maximum: aws.Int32(10)}}
	limited.Endpoint, limited.ReaderEndpoint = &types.Endpoint{Address: aws.String("pricing.example.com"), Port: aws.Int32(6379)}, &types.Endpoint{Address: aws.String("pricing.example.com"), Port: aws.Int32(6380)}
	limited.UserGroupId, limited.DailySnapshotTime = aws.String("programs"), aws.String("03:00")
	free.CacheUsageLimits = &types.CacheUsageLimits{ECPUPerSecond: &types.ECPUPerSecond{Minimum: aws.Int32(1000)}}
	f.serverless = []types.ServerlessCache{limited, free}
	got, err := s.Details(t.Context(), "dev", *limited.ARN)
	if err != nil || got.Limits == nil || *got.Limits != (Limits{Storage: 10}) || got.Endpoint != "pricing.example.com" || got.Port != 6379 || got.ReaderEndpoint != "pricing.example.com" || got.ReaderPort != 6380 || len(got.Hosts) != 1 || !got.Login || got.Backup.Window != "03:00" || got.Shards == nil || got.LogGroups == nil {
		t.Errorf("Details = %+v, %v", got, err)
	}
	if got, err := s.Details(t.Context(), "dev", *free.ARN); err != nil || got.Limits != nil {
		t.Errorf("without a limit = %+v, %v", got, err)
	}
	var gone *types.ServerlessCacheNotFoundFault
	if _, err := s.Details(t.Context(), "dev", arns+"serverlesscache:gone"); !errors.As(err, &gone) {
		t.Errorf("a cache that is gone: %v", err)
	}
}

// each returns a point for the steps from first on.
func each(first int, values ...float64) []metrics.Point {
	var points []metrics.Point
	for i, v := range values {
		points = append(points, metrics.Point{At: latestStart().Add(time.Duration(first+i) * step), Value: v})
	}
	return points
}

func value(v *float64) float64 {
	if v == nil {
		return -1
	}
	return *v
}

func TestNumbers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		const a, b, pages, pricing = "CacheClusterId=c-001 CacheNodeId=0001 ", "CacheClusterId=c-002 CacheNodeId=0001 ", "CacheClusterId=pages CacheNodeId=0001 ", "clusterId=pricing "
		f.points = map[string][]metrics.Point{
			a + "CacheHits": each(0, 90, 30), a + "CacheMisses": each(0, 10, 60), b + "CacheHits": each(1, 10), b + "CacheMisses": each(0, 0),
			a + "DatabaseMemoryUsagePercentage": each(34, 97, 98), b + "DatabaseMemoryUsagePercentage": each(34, 99), a + "Evictions": each(34, 5, 7), b + "Evictions": each(35, 1),
			pages + "GetHits": each(35, 3), pages + "GetMisses": each(35, 1), pages + "BytesUsedForCacheItems": each(35, 60), pages + "UnusedMemory": each(35, 40),
			pricing + "BytesUsedForCache": each(35, 1.2e9), pricing + "CacheHits": each(35, 1),
		}
		group := Measured{Name: "c", Form: FormGroup, Engine: "valkey", Nodes: []Node{{Cluster: "c-001", ID: "0001", Role: RolePrimary}, {Cluster: "c-002", ID: "0001", Role: RoleReplica}}}
		got, err := s.Numbers(t.Context(), "dev", []Measured{group, {Name: "empty", Form: FormGroup}, {Name: "pages", Form: FormCluster, Engine: "memcached", Nodes: []Node{{Cluster: "pages", ID: "0001"}}}, {Name: "pricing", Form: FormServerless, Engine: "valkey"}})
		if err != nil || len(got) != 4 {
			t.Fatalf("Numbers = %+v, %v", got, err)
		}
		c := got[0]
		if len(c.Memory) != steps || value(c.Memory[34]) != 99 || value(c.Memory[35]) != 98 || c.Memory[0] != nil || value(c.HitRate[0]) != 90 || value(c.HitRate[1]) != 40 || c.HitRate[2] != nil || value(c.Evictions[35]) != 8 || c.Bytes[35] != nil {
			t.Errorf("a group = %+v", c)
		}
		if c.Pressure == nil || !c.Pressure.Since.Equal(latestStart().Add(34*step)) || c.Pressure.Earlier || value(c.Pressure.Before) != 65 || c.Pressure.After != nil {
			t.Errorf("pressure = %+v", c.Pressure)
		}
		if e := got[1]; len(e.Memory) != steps || e.Pressure != nil {
			t.Errorf("without nodes = %+v", e)
		}
		if p := got[2]; value(p.Memory[35]) != 60 || value(p.HitRate[35]) != 75 || p.Pressure != nil {
			t.Errorf("Memcached = %+v", p)
		}
		if p := got[3]; value(p.Bytes[35]) != 1.2e9 || p.Memory[35] != nil || value(p.HitRate[35]) != 100 {
			t.Errorf("serverless = %+v", p)
		}
		if len(f.asked) != 2*4+5+4 {
			t.Errorf("asked for %d metrics: %v", len(f.asked), f.asked)
		}
		f.denied["GetMetricData"] = errDenied
		if _, err := s.Numbers(t.Context(), "dev", nil); err != nil {
			t.Errorf("no caches: %v", err)
		}
		if _, err := s.Numbers(t.Context(), "dev", []Measured{group}); !errors.Is(err, errDenied) {
			t.Errorf("without permission: %v", err)
		}
	})
}

func TestActivity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		const a, b = "CacheClusterId=c-001 CacheNodeId=0001 ", "CacheClusterId=c-002 CacheNodeId=0001 "
		f.points = map[string][]metrics.Point{
			a + "CurrConnections": each(35, 10), b + "CurrConnections": each(35, 5), a + "EngineCPUUtilization": each(35, 44), a + "DatabaseMemoryUsagePercentage": each(34, 98),
			a + "IsMaster": each(35, 0), a + "ReplicationLag": each(35, 0.3), b + "IsMaster": each(33, 1), b + "ReplicationLag": each(35, 0), b + "EngineCPUUtilization": each(0, 9),
		}
		nodes := []Node{{Cluster: "c-001", ID: "0001"}, {Cluster: "c-002", ID: "0001"}, {Cluster: "c-003", ID: "0001", Role: RoleReplica}}
		got, err := s.Activity(t.Context(), "dev", Measured{Name: "c", Form: FormGroup, Engine: "redis", Nodes: nodes})
		if err != nil || len(got.Nodes) != 3 || value(got.Connections[35]) != 15 || !got.Start.Equal(latestStart()) || got.Step != 300 {
			t.Fatalf("Activity = %+v, %v", got, err)
		}
		if n := got.Nodes[0]; n.Role != RoleReplica || value(n.Lag) != 0.3 || value(n.Memory) != 98 || value(n.CPU) != 44 {
			t.Errorf("first node = %+v", n)
		}
		if n := got.Nodes[1]; n.Role != RolePrimary || n.Lag != nil || n.CPU != nil {
			t.Errorf("second node = %+v", n)
		}
		if n := got.Nodes[2]; n.Role != RoleReplica || n.Lag != nil {
			t.Errorf("a node without numbers = %+v", n)
		}

		// The numbers are from before a failover.
		if got, err := s.Activity(t.Context(), "dev", Measured{Name: "c", Form: FormGroup, Engine: "redis", Nodes: []Node{{Cluster: "c-001", ID: "0001", Role: RolePrimary}, {Cluster: "c-002", ID: "0001", Role: RoleReplica}}}); err != nil || got.Nodes[0].Role != RolePrimary || got.Nodes[1].Role != RoleReplica {
			t.Errorf("roles that the group tells = %+v, %v", got.Nodes, err)
		}

		f.points["CacheClusterId=pages CacheNodeId=0001 CPUUtilization"] = each(35, 7)
		if got, err := s.Activity(t.Context(), "dev", Measured{Name: "pages", Form: FormCluster, Engine: "memcached", Nodes: []Node{{Cluster: "pages", ID: "0001"}}}); err != nil || len(got.Nodes) != 1 || value(got.Nodes[0].CPU) != 7 || got.Nodes[0].Role != "" {
			t.Errorf("Memcached = %+v, %v", got, err)
		}
		f.points["clusterId=pricing CurrConnections"], f.points["clusterId=pricing GetHits"], f.points["clusterId=pricing GetMisses"] = each(35, 3), each(35, 1), each(35, 1)
		if got, err := s.Activity(t.Context(), "dev", Measured{Name: "pricing", Form: FormServerless, Engine: "memcached"}); err != nil || got.Nodes == nil || len(got.Nodes) != 0 || value(got.Connections[35]) != 3 || value(got.HitRate[35]) != 50 {
			t.Errorf("serverless = %+v, %v", got, err)
		}
	})
}

func TestPressureOf(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	full := func(from, to int) []*float64 {
		values := make([]*float64, steps)
		for i := from; i < to; i++ {
			values[i] = aws.Float64(1)
		}
		return values
	}
	for name, test := range map[string]struct {
		evictions []*float64
		first     int // or -1
		earlier   bool
	}{
		"never":         {make([]*float64, steps), -1, false},
		"goes on":       {full(20, steps), 20, false},
		"late numbers":  {full(20, steps-2), 20, false},
		"has ended":     {full(10, steps-calm), -1, false},
		"with a pause":  {append(full(10, 20)[:25], full(25, steps)[25:]...), 10, false},
		"another time":  {append(full(10, 15)[:25], full(25, steps)[25:]...), 25, false},
		"all the time":  {full(0, steps), 0, true},
		"no numbers":    {nil, -1, false},
		"only zeros":    {[]*float64{aws.Float64(0)}, -1, false},
		"since a while": {full(calm-1, steps), calm - 1, true},
	} {
		hits := make([]*float64, len(test.evictions))
		got := pressureOf(test.evictions, hits, hits, start)
		if (got == nil) != (test.first < 0) || got != nil && (!got.Since.Equal(start.Add(time.Duration(test.first)*step)) || got.Earlier != test.earlier) {
			t.Errorf("%s: %+v, want step %d", name, got, test.first)
		}
	}
}

func TestFilter(t *testing.T) {
	s, _ := newFixture(t)
	if err := s.SaveFilter("dev", Filter{Kinds: []Kind{KindServerless, "unknown", KindFull}, Search: "cart"}); err != nil {
		t.Fatal(err)
	}
	if got, want := s.Filter("dev"), (Filter{[]Kind{KindFull, KindServerless}, "cart"}); !reflect.DeepEqual(got, want) {
		t.Errorf("filter = %+v, want %+v", got, want)
	}
	if got := s.Filter("prod"); got.Kinds == nil {
		t.Errorf("another stage = %+v", got)
	}
}
