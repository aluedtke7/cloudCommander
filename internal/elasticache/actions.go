package elasticache

import (
	"context"
	"errors"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	"github.com/aws/aws-sdk-go-v2/service/elasticache/types"
)

// Allow reports whether a cache of a stage may be changed. typed is what the user
// has typed to confirm it.
type Allow func(stageID, resource, typed string) error

var (
	errNoFailover = errors.New("the cache has no automatic failover")
	errNoReplica  = errors.New("the shard does not exist or has no replica that could take over")
)

// TestFailover makes the primary of a shard fail, so that a replica takes over. It
// goes on in the background. typed is what the user has typed to confirm it: the
// name of the cache. AWS says what that is, not the caller.
func (s *Service) TestFailover(ctx context.Context, stageID, name, shard, typed string) error {
	c, err := s.client(stageID)
	if err != nil {
		return err
	}
	group, err := readGroup(ctx, c.elastiCache, name)
	if err != nil {
		return err
	}
	if err := s.allow(stageID, aws.ToString(group.ReplicationGroupId), typed); err != nil {
		return err
	}
	if group.AutomaticFailover != types.AutomaticFailoverStatusEnabled {
		return errNoFailover
	}
	if !slices.ContainsFunc(group.NodeGroups, func(g types.NodeGroup) bool {
		return aws.ToString(g.NodeGroupId) == shard && len(g.NodeGroupMembers) > 1
	}) {
		return errNoReplica
	}
	_, err = c.elastiCache.TestFailover(ctx, &elasticache.TestFailoverInput{ReplicationGroupId: group.ReplicationGroupId, NodeGroupId: &shard}, once)
	return err
}

// once stops the SDK from repeating a request whose answer got lost, or the cache
// might fail over twice. The user decides whether to try again.
func once(o *elasticache.Options) { o.Retryer = aws.NopRetryer{} }
