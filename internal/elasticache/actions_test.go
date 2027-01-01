package elasticache

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/elasticache"
	"github.com/aws/aws-sdk-go-v2/service/elasticache/types"
)

var errForbidden = errors.New("forbidden")

func allow(stageID, resource, typed string) error {
	if stageID != "dev" || typed != resource {
		return errForbidden
	}
	return nil
}

func (f *fakeAWS) TestFailover(_ context.Context, in *elasticache.TestFailoverInput, options ...func(*elasticache.Options)) (*elasticache.TestFailoverOutput, error) {
	var o elasticache.Options
	for _, option := range options {
		option(&o)
	}
	what := *in.ReplicationGroupId + " " + *in.NodeGroupId
	if o.Retryer == nil || o.Retryer.MaxAttempts() != 1 {
		what += " with retries"
	}
	f.failovers = append(f.failovers, what)
	return &elasticache.TestFailoverOutput{}, f.denied["TestFailover"]
}

func TestTestFailover(t *testing.T) {
	s, f := newFixture(t)
	catalog := group("catalog", shard("0001", member("a", "", "a"), member("b", "", "b")), shard("0002", member("c", "", "a")))
	catalog.AutomaticFailover = types.AutomaticFailoverStatusEnabled
	f.groups = []types.ReplicationGroup{catalog, group("manual", shard("0001", member("d", "", "a"), member("e", "", "b")))}

	if err := s.TestFailover(t.Context(), "dev", "catalog", "0001", "catalog"); err != nil || !slices.Equal(f.failovers, []string{"catalog 0001"}) {
		t.Errorf("failovers %q, %v", f.failovers, err)
	}
	for _, test := range []struct {
		name, shard, typed string
		want               error
	}{
		{"catalog", "0001", "", errForbidden}, {"catalog", "0002", "catalog", errNoReplica}, {"catalog", "0003", "catalog", errNoReplica}, {"manual", "0001", "manual", errNoFailover},
	} {
		if err := s.TestFailover(t.Context(), "dev", test.name, test.shard, test.typed); !errors.Is(err, test.want) {
			t.Errorf("%s %s: %v, want %v", test.name, test.shard, err, test.want)
		}
	}
	var gone *types.ReplicationGroupNotFoundFault
	if err := s.TestFailover(t.Context(), "dev", "gone", "0001", "gone"); !errors.As(err, &gone) {
		t.Errorf("a cache that is gone: %v", err)
	}
	if len(f.failovers) != 1 {
		t.Errorf("failovers %q", f.failovers)
	}
	f.denied["TestFailover"] = errDenied
	if err := s.TestFailover(t.Context(), "dev", "catalog", "0001", "catalog"); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
}
