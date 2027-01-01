package rds

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"
)

func (f *fakeAWS) DescribeDBSnapshots(_ context.Context, in *rds.DescribeDBSnapshotsInput, _ ...func(*rds.Options)) (*rds.DescribeDBSnapshotsOutput, error) {
	found := slices.DeleteFunc(slices.Clone(f.snapshots), func(s types.DBSnapshot) bool {
		return *s.DBInstanceIdentifier != *in.DBInstanceIdentifier || *s.SnapshotType != *in.SnapshotType
	})
	entries, marker := page(found, in.Marker)
	return &rds.DescribeDBSnapshotsOutput{DBSnapshots: entries, Marker: marker}, f.denied["DescribeDBSnapshots"]
}

func (f *fakeAWS) DescribeDBClusterSnapshots(_ context.Context, in *rds.DescribeDBClusterSnapshotsInput, _ ...func(*rds.Options)) (*rds.DescribeDBClusterSnapshotsOutput, error) {
	found := slices.DeleteFunc(slices.Clone(f.ofClusters), func(s types.DBClusterSnapshot) bool {
		return *s.DBClusterIdentifier != *in.DBClusterIdentifier || *s.SnapshotType != *in.SnapshotType
	})
	entries, marker := page(found, in.Marker)
	return &rds.DescribeDBClusterSnapshotsOutput{DBClusterSnapshots: entries, Marker: marker}, f.denied["DescribeDBClusterSnapshots"]
}

func TestSnapshots(t *testing.T) {
	s, f := newFixture(t)
	day := func(n int) *time.Time { return aws.Time(time.Date(2027, 1, n, 12, 0, 0, 0, time.UTC)) }
	snapshot := func(database, name, kind, status string, progress int32, created *time.Time) types.DBSnapshot {
		return types.DBSnapshot{DBInstanceIdentifier: &database, DBSnapshotIdentifier: &name, SnapshotType: &kind, Status: &status, PercentProgress: &progress, SnapshotCreateTime: created, AllocatedStorage: aws.Int32(200)}
	}
	f.snapshots = []types.DBSnapshot{
		snapshot("inventory", "old", "manual", "available", 100, day(1)), snapshot("inventory", "rds:daily", "automated", "available", 100, day(4)), snapshot("other", "x", "manual", "available", 100, day(1)),
		snapshot("inventory", "new", "manual", "creating", 45, nil), snapshot("inventory", "recent", "manual", "failed", 10, day(3)),
	}
	got, err := s.Snapshots(t.Context(), "dev", databaseARN+"inventory")
	want := []Snapshot{{"new", "creating", 45, nil, 200}, {"recent", "failed", 10, day(3), 200}, {"old", "available", 100, day(1), 200}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Snapshots = %+v, %v, want %+v", got, err, want)
	}

	f.ofClusters = []types.DBClusterSnapshot{{DBClusterIdentifier: aws.String("orders"), DBClusterSnapshotIdentifier: aws.String("before"), SnapshotType: aws.String("manual"), Status: aws.String("available"), PercentProgress: aws.Int32(100), SnapshotCreateTime: day(2)}}
	got, err = s.Snapshots(t.Context(), "dev", clusterARN+"orders")
	if want := []Snapshot{{"before", "available", 100, day(2), 0}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Snapshots of a cluster = %+v, %v, want %+v", got, err, want)
	}
	if got, err := s.Snapshots(t.Context(), "dev", databaseARN+"without"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("without any: %+v, %v", got, err)
	}
	f.denied["DescribeDBSnapshots"], f.denied["DescribeDBClusterSnapshots"] = errDenied, errDenied
	for _, arn := range []string{databaseARN + "inventory", clusterARN + "orders"} {
		if _, err := s.Snapshots(t.Context(), "dev", arn); !errors.Is(err, errDenied) {
			t.Errorf("without permission: %v", err)
		}
	}
}
