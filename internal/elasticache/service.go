// Package elasticache shows the caches of ElastiCache with their nodes and numbers.
package elasticache

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	"github.com/aws/aws-sdk-go-v2/service/elasticache/types"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/metrics"
	"github.com/aluedtke7/cloudCommander/internal/uses"
)

type elastiCacheAPI interface {
	DescribeReplicationGroups(context.Context, *elasticache.DescribeReplicationGroupsInput, ...func(*elasticache.Options)) (*elasticache.DescribeReplicationGroupsOutput, error)
	DescribeCacheClusters(context.Context, *elasticache.DescribeCacheClustersInput, ...func(*elasticache.Options)) (*elasticache.DescribeCacheClustersOutput, error)
	DescribeServerlessCaches(context.Context, *elasticache.DescribeServerlessCachesInput, ...func(*elasticache.Options)) (*elasticache.DescribeServerlessCachesOutput, error)
	DescribeCacheParameters(context.Context, *elasticache.DescribeCacheParametersInput, ...func(*elasticache.Options)) (*elasticache.DescribeCacheParametersOutput, error)
	TestFailover(context.Context, *elasticache.TestFailoverInput, ...func(*elasticache.Options)) (*elasticache.TestFailoverOutput, error)
}

// clients are what a stage needs. Tests replace them.
type clients struct {
	elastiCache elastiCacheAPI
	cloudWatch  metrics.API
}

// Service gives the frontend access to ElastiCache. Every method names the stage it
// works with.
type Service struct {
	client  func(stageID string) (clients, error)
	allow   Allow
	filters *jsonfile.Store[Filter]
	uses    *uses.Finder
}

// New returns a service that gets its credentials from config. It asks allow
// before it changes anything. It looks into
// sources to find out what uses a cache. It remembers the filters in the file at
// filterPath and returns an error if it cannot read them, together with a usable
// service.
func New(config func(stageID string) (aws.Config, error), allow Allow, sources []uses.Source, filterPath string) (*Service, error) {
	return newService(func(stageID string) (clients, error) {
		cfg, err := config(stageID)
		if err != nil {
			return clients{}, err
		}
		return clients{elastiCache: awsclient.NewElastiCache(cfg), cloudWatch: awsclient.NewCloudWatch(cfg)}, nil
	}, allow, sources, filterPath)
}

func newService(client func(string) (clients, error), allow Allow, sources []uses.Source, filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{client: client, allow: allow, filters: filters, uses: uses.NewFinder(namesOf, sources)}, err
}

// Form is how a cache is built.
type Form string

const (
	// FormGroup has shards with a primary and its replicas.
	FormGroup Form = "group"
	// FormCluster is Memcached, or a single node of its own.
	FormCluster Form = "cluster"
	// FormServerless has no nodes that anybody has to care for.
	FormServerless Form = "serverless"
)

// Cache is a cache with what a list shows.
type Cache struct {
	ARN  string `json:"arn"`
	Name string `json:"name"`
	Form Form   `json:"form"`
	// Engine is valkey, redis or memcached.
	Engine  string `json:"engine"`
	Version string `json:"version"`
	// Status is such as available, modifying or creating.
	Status string `json:"status"`
	// Shards is how many parts the data has, or 0 if it has none.
	Shards int `json:"shards"`
	// Nodes are sorted by their shard.
	Nodes []Node `json:"nodes"`
}

// Role is what a node does in its shard.
type Role string

const (
	RolePrimary Role = "primary"
	RoleReplica Role = "replica"
)

// Node is a server of a cache.
type Node struct {
	// Cluster and ID identify the node together. AWS calls each node of a group a
	// cluster, whose only node is 0001.
	Cluster string `json:"cluster"`
	ID      string `json:"id"`
	// Shard is such as 0001, or empty.
	Shard string `json:"shard"`
	// Role is empty if AWS does not tell it, as with several shards. The numbers of
	// the node do.
	Role Role   `json:"role"`
	Zone string `json:"zone"`
}

// List is the caches of a stage.
type List struct {
	Caches []Cache `json:"caches"`
	// The errors say why parts are missing. Each needs a permission of its own.
	// Without the clusters, the versions of the groups are missing as well.
	ClustersError   string `json:"clustersError"`
	ServerlessError string `json:"serverlessError"`
}

// Caches lists the caches of a stage by name.
func (s *Service) Caches(ctx context.Context, stageID string) (List, error) {
	c, err := s.client(stageID)
	if err != nil {
		return List{}, err
	}
	groups, err := readGroups(ctx, c.elastiCache)
	if err != nil {
		return List{}, err
	}
	list := List{Caches: []Cache{}}
	clusters, err := readClusters(ctx, c.elastiCache)
	if err != nil {
		list.ClustersError = err.Error()
	}
	serverless, err := readServerless(ctx, c.elastiCache)
	if err != nil {
		list.ServerlessError = err.Error()
	}
	versions := map[string]string{} // by group
	for _, cluster := range clusters {
		if group := aws.ToString(cluster.ReplicationGroupId); group != "" {
			versions[group] = aws.ToString(cluster.EngineVersion)
			continue
		}
		list.Caches = append(list.Caches, newCluster(cluster))
	}
	for _, group := range groups {
		cache := newGroup(group)
		cache.Version = versions[cache.Name]
		list.Caches = append(list.Caches, cache)
	}
	for _, cache := range serverless {
		list.Caches = append(list.Caches, newServerless(cache))
	}
	slices.SortFunc(list.Caches, func(a, b Cache) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ARN, b.ARN))
	})
	return list, ctx.Err()
}

// Names lists the caches of a stage by name.
func (s *Service) Names(ctx context.Context, stageID string) ([]Cache, error) {
	list, err := s.Caches(ctx, stageID)
	return list.Caches, err
}

func readGroups(ctx context.Context, client elastiCacheAPI) ([]types.ReplicationGroup, error) {
	var found []types.ReplicationGroup
	pages := elasticache.NewDescribeReplicationGroupsPaginator(client, &elasticache.DescribeReplicationGroupsInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		found = append(found, page.ReplicationGroups...)
	}
	return found, nil
}

// readClusters also returns the nodes of the groups, as each is a cluster for AWS.
func readClusters(ctx context.Context, client elastiCacheAPI) ([]types.CacheCluster, error) {
	var found []types.CacheCluster
	pages := elasticache.NewDescribeCacheClustersPaginator(client, &elasticache.DescribeCacheClustersInput{ShowCacheNodeInfo: aws.Bool(true)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		found = append(found, page.CacheClusters...)
	}
	return found, nil
}

func readServerless(ctx context.Context, client elastiCacheAPI) ([]types.ServerlessCache, error) {
	var found []types.ServerlessCache
	pages := elasticache.NewDescribeServerlessCachesPaginator(client, &elasticache.DescribeServerlessCachesInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		found = append(found, page.ServerlessCaches...)
	}
	return found, nil
}

func newGroup(g types.ReplicationGroup) Cache {
	cache := Cache{
		ARN: aws.ToString(g.ARN), Name: aws.ToString(g.ReplicationGroupId), Form: FormGroup, Engine: aws.ToString(g.Engine),
		Status: aws.ToString(g.Status), Shards: len(g.NodeGroups), Nodes: []Node{},
	}
	for _, shard := range g.NodeGroups {
		for _, m := range shard.NodeGroupMembers {
			node := Node{Cluster: aws.ToString(m.CacheClusterId), ID: aws.ToString(m.CacheNodeId), Shard: aws.ToString(shard.NodeGroupId), Role: Role(aws.ToString(m.CurrentRole)), Zone: aws.ToString(m.PreferredAvailabilityZone)}
			if len(shard.NodeGroupMembers) == 1 {
				node.Role = RolePrimary
			}
			cache.Nodes = append(cache.Nodes, node)
		}
	}
	slices.SortFunc(cache.Nodes, func(a, b Node) int {
		return cmp.Or(strings.Compare(a.Shard, b.Shard), strings.Compare(a.Cluster, b.Cluster))
	})
	return cache
}

func newCluster(c types.CacheCluster) Cache {
	cache := Cache{
		ARN: aws.ToString(c.ARN), Name: aws.ToString(c.CacheClusterId), Form: FormCluster, Engine: aws.ToString(c.Engine),
		Version: aws.ToString(c.EngineVersion), Status: aws.ToString(c.CacheClusterStatus), Nodes: []Node{},
	}
	for _, n := range c.CacheNodes {
		cache.Nodes = append(cache.Nodes, Node{Cluster: cache.Name, ID: aws.ToString(n.CacheNodeId), Zone: aws.ToString(n.CustomerAvailabilityZone)})
	}
	slices.SortFunc(cache.Nodes, func(a, b Node) int { return strings.Compare(a.ID, b.ID) })
	return cache
}

func newServerless(c types.ServerlessCache) Cache {
	return Cache{
		ARN: aws.ToString(c.ARN), Name: aws.ToString(c.ServerlessCacheName), Form: FormServerless, Engine: aws.ToString(c.Engine),
		Version: cmp.Or(aws.ToString(c.FullEngineVersion), aws.ToString(c.MajorEngineVersion)),
		// AWS documents it in capitals, unlike that of the others.
		Status: strings.ToLower(aws.ToString(c.Status)), Nodes: []Node{},
	}
}
