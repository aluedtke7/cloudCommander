package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rds"
)

// RDS has what the app uses of RDS.
type RDS struct {
	describeDBInstances               call[rds.DescribeDBInstancesInput, rds.DescribeDBInstancesOutput, rds.Options]
	describeDBClusters                call[rds.DescribeDBClustersInput, rds.DescribeDBClustersOutput, rds.Options]
	describePendingMaintenanceActions call[rds.DescribePendingMaintenanceActionsInput, rds.DescribePendingMaintenanceActionsOutput, rds.Options]
	describeEvents                    call[rds.DescribeEventsInput, rds.DescribeEventsOutput, rds.Options]
	createDBSnapshot                  call[rds.CreateDBSnapshotInput, rds.CreateDBSnapshotOutput, rds.Options]
	createDBClusterSnapshot           call[rds.CreateDBClusterSnapshotInput, rds.CreateDBClusterSnapshotOutput, rds.Options]
	rebootDBInstance                  call[rds.RebootDBInstanceInput, rds.RebootDBInstanceOutput, rds.Options]
	describeDBSnapshots               call[rds.DescribeDBSnapshotsInput, rds.DescribeDBSnapshotsOutput, rds.Options]
	describeDBClusterSnapshots        call[rds.DescribeDBClusterSnapshotsInput, rds.DescribeDBClusterSnapshotsOutput, rds.Options]
}

// NewRDS returns a client that gets its credentials from config.
func NewRDS(config aws.Config) RDS {
	client := rds.NewFromConfig(config)
	return RDS{
		describeDBInstances:               client.DescribeDBInstances,
		describeDBClusters:                client.DescribeDBClusters,
		describePendingMaintenanceActions: client.DescribePendingMaintenanceActions,
		describeEvents:                    client.DescribeEvents,
		createDBSnapshot:                  client.CreateDBSnapshot,
		createDBClusterSnapshot:           client.CreateDBClusterSnapshot,
		rebootDBInstance:                  client.RebootDBInstance,
		describeDBSnapshots:               client.DescribeDBSnapshots,
		describeDBClusterSnapshots:        client.DescribeDBClusterSnapshots,
	}
}

func (c RDS) DescribeDBInstances(ctx context.Context, in *rds.DescribeDBInstancesInput, options ...func(*rds.Options)) (*rds.DescribeDBInstancesOutput, error) {
	return c.describeDBInstances(ctx, in, options...)
}

func (c RDS) DescribeDBClusters(ctx context.Context, in *rds.DescribeDBClustersInput, options ...func(*rds.Options)) (*rds.DescribeDBClustersOutput, error) {
	return c.describeDBClusters(ctx, in, options...)
}

func (c RDS) DescribePendingMaintenanceActions(ctx context.Context, in *rds.DescribePendingMaintenanceActionsInput, options ...func(*rds.Options)) (*rds.DescribePendingMaintenanceActionsOutput, error) {
	return c.describePendingMaintenanceActions(ctx, in, options...)
}

func (c RDS) DescribeEvents(ctx context.Context, in *rds.DescribeEventsInput, options ...func(*rds.Options)) (*rds.DescribeEventsOutput, error) {
	return c.describeEvents(ctx, in, options...)
}

func (c RDS) CreateDBSnapshot(ctx context.Context, in *rds.CreateDBSnapshotInput, options ...func(*rds.Options)) (*rds.CreateDBSnapshotOutput, error) {
	return c.createDBSnapshot(ctx, in, options...)
}

func (c RDS) CreateDBClusterSnapshot(ctx context.Context, in *rds.CreateDBClusterSnapshotInput, options ...func(*rds.Options)) (*rds.CreateDBClusterSnapshotOutput, error) {
	return c.createDBClusterSnapshot(ctx, in, options...)
}

func (c RDS) RebootDBInstance(ctx context.Context, in *rds.RebootDBInstanceInput, options ...func(*rds.Options)) (*rds.RebootDBInstanceOutput, error) {
	return c.rebootDBInstance(ctx, in, options...)
}

func (c RDS) DescribeDBSnapshots(ctx context.Context, in *rds.DescribeDBSnapshotsInput, options ...func(*rds.Options)) (*rds.DescribeDBSnapshotsOutput, error) {
	return c.describeDBSnapshots(ctx, in, options...)
}

func (c RDS) DescribeDBClusterSnapshots(ctx context.Context, in *rds.DescribeDBClusterSnapshotsInput, options ...func(*rds.Options)) (*rds.DescribeDBClusterSnapshotsOutput, error) {
	return c.describeDBClusterSnapshots(ctx, in, options...)
}
