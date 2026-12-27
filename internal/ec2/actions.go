package ec2

import (
	"cmp"
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
)

// Start starts a stopped instance. As with all changes, typed is what the user
// has typed to confirm it.
func (s *Service) Start(ctx context.Context, stageID, id, typed string) error {
	client, err := s.changing(ctx, stageID, id, typed)
	if err != nil {
		return err
	}
	_, err = client.StartInstances(ctx, &ec2.StartInstancesInput{InstanceIds: []string{id}})
	return err
}

// Stop shuts an instance down.
func (s *Service) Stop(ctx context.Context, stageID, id, typed string) error {
	client, err := s.changing(ctx, stageID, id, typed)
	if err != nil {
		return err
	}
	_, err = client.StopInstances(ctx, &ec2.StopInstancesInput{InstanceIds: []string{id}})
	return err
}

// Reboot restarts the operating system of a running instance.
func (s *Service) Reboot(ctx context.Context, stageID, id, typed string) error {
	client, err := s.changing(ctx, stageID, id, typed)
	if err != nil {
		return err
	}
	_, err = client.RebootInstances(ctx, &ec2.RebootInstancesInput{InstanceIds: []string{id}}, func(o *ec2.Options) {
		// Repeating a request whose answer got lost would reboot it twice.
		o.Retryer = aws.NopRetryer{}
	})
	return err
}

// changing returns the client for a change, if the stage allows it. It asks AWS
// for the name, because the page may be wrong about it.
func (s *Service) changing(ctx context.Context, stageID, id, typed string) (ec2API, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	i, err := find(ctx, c.ec2, id)
	if err != nil {
		return nil, err
	}
	if err := s.allow(stageID, newInstance(i).confirmation(), typed); err != nil {
		return nil, err
	}
	return c.ec2, nil
}

// confirmation is what the user types to change an instance. The page knows it
// too, as confirmationOf in instances.ts.
func (i Instance) confirmation() string { return cmp.Or(i.Name, i.ID[max(0, len(i.ID)-8):]) }
