package rds

import (
	"context"
	"errors"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"
)

// Allow reports whether a database of a stage may be changed. typed is what the
// user has typed to confirm it.
type Allow func(stageID, resource, typed string) error

var (
	errSnapshotOfCluster = errors.New("a snapshot has all data of the cluster, so it can only be made of that")
	errRebootCluster     = errors.New("the app can only restart single instances, and none of a Multi-AZ cluster")
	errNoStandby         = errors.New("the database has no standby in another zone, so there is no failover")
)

// changing returns the client for a change of an instance or a cluster, if the
// stage allows it. As with all changes, typed is what the user has typed to confirm
// it: the name of the database. AWS says what that is, not the caller. Of the two
// databases, only the one that the ARN is about is set.
func (s *Service) changing(ctx context.Context, stageID, arn, typed string) (client rdsAPI, instance *types.DBInstance, cluster *types.DBCluster, err error) {
	isCluster, name, err := parseARN(arn)
	if err != nil {
		return nil, nil, nil, err
	}
	c, err := s.client(stageID)
	if err != nil {
		return nil, nil, nil, err
	}
	var actual *string
	if isCluster {
		found, err := readCluster(ctx, c.rds, name)
		if err != nil {
			return nil, nil, nil, err
		}
		cluster, actual = &found, found.DBClusterIdentifier
	} else {
		found, err := readInstance(ctx, c.rds, name)
		if err != nil {
			return nil, nil, nil, err
		}
		instance, actual = &found, found.DBInstanceIdentifier
	}
	if err := s.allow(stageID, aws.ToString(actual), typed); err != nil {
		return nil, nil, nil, err
	}
	return c.rds, instance, cluster, nil
}

// CreateSnapshot begins to save all data of an instance or a cluster under a new name. It
// goes on in the background.
func (s *Service) CreateSnapshot(ctx context.Context, stageID, arn, typed, name string) error {
	client, instance, cluster, err := s.changing(ctx, stageID, arn, typed)
	if err != nil {
		return err
	}
	if cluster != nil {
		_, err = client.CreateDBClusterSnapshot(ctx, &rds.CreateDBClusterSnapshotInput{DBClusterIdentifier: cluster.DBClusterIdentifier, DBClusterSnapshotIdentifier: &name}, once)
		return err
	}
	if aws.ToString(instance.DBClusterIdentifier) != "" {
		return errSnapshotOfCluster
	}
	_, err = client.CreateDBSnapshot(ctx, &rds.CreateDBSnapshotInput{DBInstanceIdentifier: instance.DBInstanceIdentifier, DBSnapshotIdentifier: &name}, once)
	return err
}

// Reboot restarts an instance, which ends all of its connections. With failover, it
// goes on in another zone, where the standby is.
func (s *Service) Reboot(ctx context.Context, stageID, arn, typed string, failover bool) error {
	client, instance, _, err := s.changing(ctx, stageID, arn, typed)
	if err != nil {
		return err
	}
	if instance == nil || aws.ToString(instance.DBClusterIdentifier) != "" && !isAurora(aws.ToString(instance.Engine)) {
		return errRebootCluster
	}
	input := &rds.RebootDBInstanceInput{DBInstanceIdentifier: instance.DBInstanceIdentifier}
	if failover {
		if !aws.ToBool(instance.MultiAZ) {
			return errNoStandby
		}
		input.ForceFailover = aws.Bool(true)
	}
	_, err = client.RebootDBInstance(ctx, input, once)
	return err
}

// once stops the SDK from repeating a request whose answer got lost. The user
// decides whether to try again.
func once(o *rds.Options) { o.Retryer = aws.NopRetryer{} }
