package rds

import (
	"context"
	"slices"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rds"
)

// Snapshot is all data of a database at some point in time.
type Snapshot struct {
	Name string `json:"name"`
	// Status is such as creating, available or failed.
	Status string `json:"status"`
	// Progress is how many percent are done.
	Progress int `json:"progress"`
	// Created is nil as long as AWS does not know it.
	Created *time.Time `json:"created"`
	Size    int        `json:"size"` // GiB of the database, or 0 if AWS does not tell
}

// manual are the snapshots that somebody has made. AWS makes others every day and
// deletes them by itself.
const manual = "manual"

// Snapshots returns the snapshots that somebody has made of an instance or a
// cluster, latest first. Those of an instance in a cluster are those of the cluster.
func (s *Service) Snapshots(ctx context.Context, stageID, arn string) ([]Snapshot, error) {
	isCluster, name, err := parseARN(arn)
	if err != nil {
		return nil, err
	}
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	read := instanceSnapshots
	if isCluster {
		read = clusterSnapshots
	}
	found, err := read(ctx, c.rds, name)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(found, func(a, b Snapshot) int {
		switch {
		case a.Created == nil && b.Created == nil:
			return 0
		case a.Created == nil:
			return -1 // it has just begun
		case b.Created == nil:
			return 1
		}
		return b.Created.Compare(*a.Created)
	})
	return found, nil
}

func instanceSnapshots(ctx context.Context, client rdsAPI, name string) ([]Snapshot, error) {
	found := []Snapshot{}
	pages := rds.NewDescribeDBSnapshotsPaginator(client, &rds.DescribeDBSnapshotsInput{DBInstanceIdentifier: &name, SnapshotType: aws.String(manual)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, s := range page.DBSnapshots {
			found = append(found, Snapshot{aws.ToString(s.DBSnapshotIdentifier), aws.ToString(s.Status), int(aws.ToInt32(s.PercentProgress)), s.SnapshotCreateTime, int(aws.ToInt32(s.AllocatedStorage))})
		}
	}
	return found, nil
}

func clusterSnapshots(ctx context.Context, client rdsAPI, name string) ([]Snapshot, error) {
	found := []Snapshot{}
	pages := rds.NewDescribeDBClusterSnapshotsPaginator(client, &rds.DescribeDBClusterSnapshotsInput{DBClusterIdentifier: &name, SnapshotType: aws.String(manual)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, s := range page.DBClusterSnapshots {
			found = append(found, Snapshot{aws.ToString(s.DBClusterSnapshotIdentifier), aws.ToString(s.Status), int(aws.ToInt32(s.PercentProgress)), s.SnapshotCreateTime, int(aws.ToInt32(s.AllocatedStorage))})
		}
	}
	return found, nil
}
