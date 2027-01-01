package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
)

// ElastiCache has what the app uses of ElastiCache.
type ElastiCache struct {
	describeReplicationGroups call[elasticache.DescribeReplicationGroupsInput, elasticache.DescribeReplicationGroupsOutput, elasticache.Options]
	describeCacheClusters     call[elasticache.DescribeCacheClustersInput, elasticache.DescribeCacheClustersOutput, elasticache.Options]
	describeServerlessCaches  call[elasticache.DescribeServerlessCachesInput, elasticache.DescribeServerlessCachesOutput, elasticache.Options]
	describeCacheParameters   call[elasticache.DescribeCacheParametersInput, elasticache.DescribeCacheParametersOutput, elasticache.Options]
	testFailover              call[elasticache.TestFailoverInput, elasticache.TestFailoverOutput, elasticache.Options]
}

// NewElastiCache returns a client that gets its credentials from config.
func NewElastiCache(config aws.Config) ElastiCache {
	client := elasticache.NewFromConfig(config)
	return ElastiCache{
		describeReplicationGroups: client.DescribeReplicationGroups,
		describeCacheClusters:     client.DescribeCacheClusters,
		describeServerlessCaches:  client.DescribeServerlessCaches,
		describeCacheParameters:   client.DescribeCacheParameters,
		testFailover:              client.TestFailover,
	}
}

func (c ElastiCache) DescribeReplicationGroups(ctx context.Context, in *elasticache.DescribeReplicationGroupsInput, options ...func(*elasticache.Options)) (*elasticache.DescribeReplicationGroupsOutput, error) {
	return c.describeReplicationGroups(ctx, in, options...)
}

func (c ElastiCache) DescribeCacheClusters(ctx context.Context, in *elasticache.DescribeCacheClustersInput, options ...func(*elasticache.Options)) (*elasticache.DescribeCacheClustersOutput, error) {
	return c.describeCacheClusters(ctx, in, options...)
}

func (c ElastiCache) DescribeServerlessCaches(ctx context.Context, in *elasticache.DescribeServerlessCachesInput, options ...func(*elasticache.Options)) (*elasticache.DescribeServerlessCachesOutput, error) {
	return c.describeServerlessCaches(ctx, in, options...)
}

func (c ElastiCache) DescribeCacheParameters(ctx context.Context, in *elasticache.DescribeCacheParametersInput, options ...func(*elasticache.Options)) (*elasticache.DescribeCacheParametersOutput, error) {
	return c.describeCacheParameters(ctx, in, options...)
}

func (c ElastiCache) TestFailover(ctx context.Context, in *elasticache.TestFailoverInput, options ...func(*elasticache.Options)) (*elasticache.TestFailoverOutput, error) {
	return c.testFailover(ctx, in, options...)
}
