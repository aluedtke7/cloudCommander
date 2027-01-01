package elasticache

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	"github.com/aws/aws-sdk-go-v2/service/elasticache/types"
)

// Details is a cache with how it is set up.
type Details struct {
	Cache       Cache      `json:"cache"`
	Description string     `json:"description"`
	Created     *time.Time `json:"created"`
	// Shards are empty for a cache that has none.
	Shards []Shard `json:"shards"`
	// Endpoint is the host name to connect to, or empty while there is none.
	Endpoint string `json:"endpoint"`
	// ReaderEndpoint leads to the nodes that can be read, if there is one.
	ReaderEndpoint string `json:"readerEndpoint"`
	Port           int    `json:"port"`
	// ReaderPort is another one than Port for a serverless cache, whose endpoints have
	// the same host.
	ReaderPort int `json:"readerPort"`
	// Hosts are all names that lead to the cache, also those of its nodes as far as AWS
	// tells them.
	Hosts []string `json:"hosts"`
	// NodeType is such as cache.r7g.large. It is empty for a serverless cache.
	NodeType string `json:"nodeType"`
	// Failover is true if a replica takes over when its primary fails.
	Failover bool `json:"failover"`
	// Zones is true if the nodes of a shard are in different zones.
	Zones bool `json:"zones"`
	// Policy says what the cache does when its memory is full, such as
	// allkeys-lru. It is empty if the engine has no choice or AWS does not tell.
	Policy string `json:"policy"`
	// EncryptedStored and EncryptedMoving tell about data on disks and in the network.
	EncryptedStored bool   `json:"encryptedStored"`
	EncryptedMoving bool   `json:"encryptedMoving"`
	KMSKey          string `json:"kmsKey"`
	// Login is true if a program needs a password or a user.
	Login bool `json:"login"`
	// AutoUpgrade is true if AWS installs minor versions.
	AutoUpgrade bool   `json:"autoUpgrade"`
	Backup      Backup `json:"backup"`
	// MaintenanceWindow is when AWS works on it, such as sun:05:00-sun:06:00 in UTC.
	MaintenanceWindow string `json:"maintenanceWindow"`
	// LogGroups are where the cache writes its logs in CloudWatch.
	LogGroups []string `json:"logGroups"`
	// NeedsRestart is true if changed parameters only apply after a restart.
	NeedsRestart bool `json:"needsRestart"`
	// Limits are those of a serverless cache, or nil if nobody has set any.
	Limits *Limits `json:"limits"`
	// The errors say why parts are missing. Each needs a permission of its own.
	// Without the cluster, these are the version, the policy and the maintenance.
	ClusterError string `json:"clusterError"`
	PolicyError  string `json:"policyError"`
}

// Shard is a part of the data.
type Shard struct {
	ID string `json:"id"`
	// Slots are the keys it has, such as 0-8191. It is empty if it has all.
	Slots  string `json:"slots"`
	Status string `json:"status"`
}

// Backup is how long AWS keeps the daily backups.
type Backup struct {
	// Days is 0 if there are none.
	Days int `json:"days"`
	// Window is when they are made in UTC, such as 03:00-04:00. Of a serverless
	// cache, only the begin is known.
	Window string `json:"window"`
}

// Limits are how much a serverless cache takes at most, or 0 without a limit.
type Limits struct {
	Storage int `json:"storage"` // GB
	// Units are ECPUs per second.
	Units int `json:"units"`
}

// The types in the ARNs.
const (
	groupType      = "replicationgroup"
	clusterType    = "cluster"
	serverlessType = "serverlesscache"
)

// Details returns a cache, given its ARN.
func (s *Service) Details(ctx context.Context, stageID, arn string) (Details, error) {
	parts := strings.SplitN(arn, ":", 7)
	if len(parts) < 7 || parts[2] != "elasticache" {
		return Details{}, fmt.Errorf("ElastiCache: %q is no ARN of a cache", arn)
	}
	c, err := s.client(stageID)
	if err != nil {
		return Details{}, err
	}
	switch kind, name := parts[5], parts[6]; kind {
	case groupType:
		return groupDetails(ctx, c.elastiCache, name)
	case clusterType:
		return clusterDetails(ctx, c.elastiCache, name)
	case serverlessType:
		return serverlessDetails(ctx, c.elastiCache, name)
	default:
		return Details{}, fmt.Errorf("ElastiCache: %q is no ARN of a cache", arn)
	}
}

func groupDetails(ctx context.Context, client elastiCacheAPI, name string) (Details, error) {
	g, err := readGroup(ctx, client, name)
	if err != nil {
		return Details{}, err
	}
	d := Details{
		Cache: newGroup(g), Description: aws.ToString(g.Description), Created: g.ReplicationGroupCreateTime, Shards: []Shard{}, NodeType: aws.ToString(g.CacheNodeType),
		Failover: g.AutomaticFailover == types.AutomaticFailoverStatusEnabled, Zones: g.MultiAZ == types.MultiAZStatusEnabled,
		EncryptedStored: aws.ToBool(g.AtRestEncryptionEnabled), EncryptedMoving: aws.ToBool(g.TransitEncryptionEnabled), KMSKey: aws.ToString(g.KmsKeyId),
		Login: aws.ToBool(g.AuthTokenEnabled) || len(g.UserGroupIds) > 0, AutoUpgrade: aws.ToBool(g.AutoMinorVersionUpgrade),
		Backup:    Backup{Days: int(aws.ToInt32(g.SnapshotRetentionLimit)), Window: aws.ToString(g.SnapshotWindow)},
		LogGroups: logGroups(g.LogDeliveryConfigurations),
	}
	for _, shard := range g.NodeGroups {
		d.Shards = append(d.Shards, Shard{ID: aws.ToString(shard.NodeGroupId), Slots: aws.ToString(shard.Slots), Status: aws.ToString(shard.Status)})
	}
	// Programs connect to all shards through a single endpoint. With only one, they
	// may have to connect to its primary.
	endpoint, reader := g.ConfigurationEndpoint, (*types.Endpoint)(nil)
	if endpoint == nil && len(g.NodeGroups) > 0 {
		endpoint, reader = g.NodeGroups[0].PrimaryEndpoint, g.NodeGroups[0].ReaderEndpoint
	}
	d.connect(endpoint, reader)
	for _, shard := range g.NodeGroups {
		d.addHosts(shard.PrimaryEndpoint, shard.ReaderEndpoint)
		for _, m := range shard.NodeGroupMembers {
			d.addHosts(m.ReadEndpoint)
		}
	}
	if len(g.MemberClusters) == 0 {
		return d, ctx.Err()
	}
	member, err := readCluster(ctx, client, g.MemberClusters[0])
	if err != nil {
		d.ClusterError = err.Error()
		return d, ctx.Err()
	}
	d.Cache.Version = aws.ToString(member.EngineVersion)
	d.addParameters(ctx, client, member)
	return d, ctx.Err()
}

func clusterDetails(ctx context.Context, client elastiCacheAPI, name string) (Details, error) {
	c, err := readCluster(ctx, client, name)
	if err != nil {
		return Details{}, err
	}
	d := Details{
		Cache: newCluster(c), Created: c.CacheClusterCreateTime, Shards: []Shard{}, NodeType: aws.ToString(c.CacheNodeType),
		EncryptedStored: aws.ToBool(c.AtRestEncryptionEnabled), EncryptedMoving: aws.ToBool(c.TransitEncryptionEnabled),
		Login: aws.ToBool(c.AuthTokenEnabled), AutoUpgrade: aws.ToBool(c.AutoMinorVersionUpgrade),
		Backup:    Backup{Days: int(aws.ToInt32(c.SnapshotRetentionLimit)), Window: aws.ToString(c.SnapshotWindow)},
		LogGroups: logGroups(c.LogDeliveryConfigurations),
	}
	// Only Memcached has one for all nodes.
	endpoint := c.ConfigurationEndpoint
	if endpoint == nil && len(c.CacheNodes) > 0 {
		endpoint = c.CacheNodes[0].Endpoint
	}
	d.connect(endpoint, nil)
	for _, n := range c.CacheNodes {
		d.addHosts(n.Endpoint)
	}
	d.addParameters(ctx, client, c)
	return d, ctx.Err()
}

func serverlessDetails(ctx context.Context, client elastiCacheAPI, name string) (Details, error) {
	out, err := client.DescribeServerlessCaches(ctx, &elasticache.DescribeServerlessCachesInput{ServerlessCacheName: &name})
	if err != nil {
		return Details{}, err
	}
	if len(out.ServerlessCaches) == 0 {
		return Details{}, &types.ServerlessCacheNotFoundFault{}
	}
	c := out.ServerlessCaches[0]
	d := Details{
		Cache: newServerless(c), Description: aws.ToString(c.Description), Created: c.CreateTime, Shards: []Shard{},
		// AWS does not let anybody turn these off.
		Failover: true, Zones: true, EncryptedStored: true, EncryptedMoving: true, AutoUpgrade: true,
		KMSKey: aws.ToString(c.KmsKeyId), Login: aws.ToString(c.UserGroupId) != "",
		Backup:    Backup{Days: int(aws.ToInt32(c.SnapshotRetentionLimit)), Window: aws.ToString(c.DailySnapshotTime)},
		LogGroups: []string{},
	}
	d.connect(c.Endpoint, c.ReaderEndpoint)
	if limits := c.CacheUsageLimits; limits != nil {
		var l Limits
		if limits.DataStorage != nil {
			l.Storage = int(aws.ToInt32(limits.DataStorage.Maximum))
		}
		if limits.ECPUPerSecond != nil {
			l.Units = int(aws.ToInt32(limits.ECPUPerSecond.Maximum))
		}
		if l != (Limits{}) {
			d.Limits = &l
		}
	}
	return d, ctx.Err()
}

func readGroup(ctx context.Context, client elastiCacheAPI, name string) (types.ReplicationGroup, error) {
	out, err := client.DescribeReplicationGroups(ctx, &elasticache.DescribeReplicationGroupsInput{ReplicationGroupId: &name})
	if err != nil {
		return types.ReplicationGroup{}, err
	}
	if len(out.ReplicationGroups) == 0 {
		return types.ReplicationGroup{}, &types.ReplicationGroupNotFoundFault{}
	}
	return out.ReplicationGroups[0], nil
}

func readCluster(ctx context.Context, client elastiCacheAPI, name string) (types.CacheCluster, error) {
	out, err := client.DescribeCacheClusters(ctx, &elasticache.DescribeCacheClustersInput{CacheClusterId: &name, ShowCacheNodeInfo: aws.Bool(true)})
	if err != nil {
		return types.CacheCluster{}, err
	}
	if len(out.CacheClusters) == 0 {
		return types.CacheCluster{}, &types.CacheClusterNotFoundFault{}
	}
	return out.CacheClusters[0], nil
}

// connect sets the endpoints, which are missing while AWS creates the cache.
func (d *Details) connect(endpoint, reader *types.Endpoint) {
	if endpoint != nil {
		d.Endpoint, d.Port = aws.ToString(endpoint.Address), int(aws.ToInt32(endpoint.Port))
	}
	if reader != nil {
		d.ReaderEndpoint, d.ReaderPort = aws.ToString(reader.Address), int(aws.ToInt32(reader.Port))
	}
	d.Hosts = []string{}
	d.addHosts(endpoint, reader)
}

// addHosts adds the hosts of endpoints, each only once.
func (d *Details) addHosts(endpoints ...*types.Endpoint) {
	for _, e := range endpoints {
		if e == nil {
			continue
		}
		if host := strings.ToLower(aws.ToString(e.Address)); host != "" && !slices.Contains(d.Hosts, host) {
			d.Hosts = append(d.Hosts, host)
		}
	}
}

// addParameters adds what only a cluster knows. All nodes of a group have the same.
func (d *Details) addParameters(ctx context.Context, client elastiCacheAPI, c types.CacheCluster) {
	d.MaintenanceWindow = aws.ToString(c.PreferredMaintenanceWindow)
	group := c.CacheParameterGroup
	if group == nil {
		return
	}
	d.NeedsRestart = aws.ToString(group.ParameterApplyStatus) == "pending-reboot"
	if isMemcached(d.Cache.Engine) {
		return // it always deletes what was not used for the longest time
	}
	policy, err := readPolicy(ctx, client, aws.ToString(group.CacheParameterGroupName))
	if err != nil {
		d.PolicyError = err.Error()
	}
	d.Policy = policy
}

func readPolicy(ctx context.Context, client elastiCacheAPI, group string) (string, error) {
	pages := elasticache.NewDescribeCacheParametersPaginator(client, &elasticache.DescribeCacheParametersInput{CacheParameterGroupName: &group})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return "", err
		}
		for _, p := range page.Parameters {
			if aws.ToString(p.ParameterName) == "maxmemory-policy" {
				return aws.ToString(p.ParameterValue), nil
			}
		}
	}
	return "", nil
}

func isMemcached(engine string) bool { return engine == "memcached" }

func logGroups(logs []types.LogDeliveryConfiguration) []string {
	groups := []string{}
	for _, log := range logs {
		if log.DestinationDetails != nil && log.DestinationDetails.CloudWatchLogsDetails != nil {
			groups = append(groups, aws.ToString(log.DestinationDetails.CloudWatchLogsDetails.LogGroup))
		}
	}
	slices.Sort(groups)
	return slices.Compact(groups) // the logs may share one
}
