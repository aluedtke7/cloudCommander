package rds

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"
)

var errForbidden = errors.New("forbidden")

func allow(stageID, resource, typed string) error {
	if stageID != "dev" || typed != resource {
		return errForbidden
	}
	return nil
}

// change notes what was done, and that the SDK does not repeat it.
func (f *fakeAWS) change(call, what string, options []func(*rds.Options)) error {
	var o rds.Options
	for _, option := range options {
		option(&o)
	}
	if o.Retryer == nil || o.Retryer.MaxAttempts() != 1 {
		what += " with retries"
	}
	f.changes = append(f.changes, call+" "+what)
	return f.denied[call]
}

func (f *fakeAWS) CreateDBSnapshot(_ context.Context, in *rds.CreateDBSnapshotInput, options ...func(*rds.Options)) (*rds.CreateDBSnapshotOutput, error) {
	return &rds.CreateDBSnapshotOutput{}, f.change("CreateDBSnapshot", *in.DBInstanceIdentifier+" "+*in.DBSnapshotIdentifier, options)
}

func (f *fakeAWS) CreateDBClusterSnapshot(_ context.Context, in *rds.CreateDBClusterSnapshotInput, options ...func(*rds.Options)) (*rds.CreateDBClusterSnapshotOutput, error) {
	return &rds.CreateDBClusterSnapshotOutput{}, f.change("CreateDBClusterSnapshot", *in.DBClusterIdentifier+" "+*in.DBClusterSnapshotIdentifier, options)
}

func (f *fakeAWS) RebootDBInstance(_ context.Context, in *rds.RebootDBInstanceInput, options ...func(*rds.Options)) (*rds.RebootDBInstanceOutput, error) {
	what := *in.DBInstanceIdentifier
	if aws.ToBool(in.ForceFailover) {
		what += " failover"
	}
	return &rds.RebootDBInstanceOutput{}, f.change("RebootDBInstance", what, options)
}

func TestActions(t *testing.T) {
	standby := instance("standby", "postgres", "")
	standby.MultiAZ = aws.Bool(true)
	for name, test := range map[string]struct {
		do      func(ctx context.Context, s *Service) error
		want    string
		problem error
	}{
		"snapshot": {func(ctx context.Context, s *Service) error {
			return s.CreateSnapshot(ctx, "dev", databaseARN+"single", "single", "before")
		}, "CreateDBSnapshot single before", nil},
		"snapshot of a cluster": {func(ctx context.Context, s *Service) error {
			return s.CreateSnapshot(ctx, "dev", clusterARN+"orders", "orders", "before")
		}, "CreateDBClusterSnapshot orders before", nil},
		"snapshot of its instance": {func(ctx context.Context, s *Service) error {
			return s.CreateSnapshot(ctx, "dev", databaseARN+"orders-1", "orders-1", "x")
		}, "", errSnapshotOfCluster},
		"snapshot not confirmed": {func(ctx context.Context, s *Service) error {
			return s.CreateSnapshot(ctx, "dev", databaseARN+"single", "", "x")
		}, "", errForbidden},
		"reboot": {func(ctx context.Context, s *Service) error {
			return s.Reboot(ctx, "dev", databaseARN+"standby", "standby", false)
		}, "RebootDBInstance standby", nil},
		"reboot with failover": {func(ctx context.Context, s *Service) error {
			return s.Reboot(ctx, "dev", databaseARN+"standby", "standby", true)
		}, "RebootDBInstance standby failover", nil},
		"failover without standby": {func(ctx context.Context, s *Service) error {
			return s.Reboot(ctx, "dev", databaseARN+"single", "single", true)
		}, "", errNoStandby},
		"reboot in Aurora": {func(ctx context.Context, s *Service) error {
			return s.Reboot(ctx, "dev", databaseARN+"orders-1", "orders-1", false)
		}, "RebootDBInstance orders-1", nil},
		"reboot in another cluster": {func(ctx context.Context, s *Service) error {
			return s.Reboot(ctx, "dev", databaseARN+"zone-a", "zone-a", false)
		}, "", errRebootCluster},
		"reboot of a cluster": {func(ctx context.Context, s *Service) error {
			return s.Reboot(ctx, "dev", clusterARN+"orders", "orders", false)
		}, "", errRebootCluster},
		"reboot not confirmed": {func(ctx context.Context, s *Service) error {
			return s.Reboot(ctx, "dev", databaseARN+"single", "orders", false)
		}, "", errForbidden},
	} {
		s, f := newFixture(t)
		f.instances = []types.DBInstance{instance("single", "mysql", ""), standby, instance("orders-1", "aurora-postgresql", "orders"), instance("zone-a", "mysql", "three-zones")}
		f.clusters = []types.DBCluster{cluster("orders", "aurora-postgresql", "orders-1")}
		err := test.do(t.Context(), s)
		if !errors.Is(err, test.problem) || test.want == "" && len(f.changes) != 0 || test.want != "" && (len(f.changes) != 1 || f.changes[0] != test.want) {
			t.Errorf("%s: %v, %v, want %q, %v", name, f.changes, err, test.want, test.problem)
		}
	}
	s, _ := newFixture(t)
	var noInstance *types.DBInstanceNotFoundFault
	if err := s.Reboot(t.Context(), "dev", databaseARN+"gone", "gone", false); !errors.As(err, &noInstance) {
		t.Errorf("an instance that is gone: %v", err)
	}
	var noCluster *types.DBClusterNotFoundFault
	if err := s.CreateSnapshot(t.Context(), "dev", clusterARN+"gone", "gone", "x"); !errors.As(err, &noCluster) {
		t.Errorf("a cluster that is gone: %v", err)
	}
}
