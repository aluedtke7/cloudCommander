package ecs

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
)

var errNoRevision = errors.New("the task definition needs a revision")

// Redeploy replaces all tasks of a service with new ones. They get the given
// task definition, named family:revision, or keep the current one if it is
// empty. typed is what the user has typed to confirm it.
func (s *Service) Redeploy(ctx context.Context, stageID, cluster, arn, definition, typed string) error {
	if err := s.allow(stageID, afterSlash(arn), typed); err != nil {
		return err
	}
	c, err := s.client(stageID)
	if err != nil {
		return err
	}
	input := &ecs.UpdateServiceInput{Cluster: &cluster, Service: &arn, ForceNewDeployment: true}
	if definition != "" {
		// AWS would take the latest one, which the user has not confirmed.
		if !strings.Contains(definition, ":") {
			return errNoRevision
		}
		input.TaskDefinition = &definition
	}
	_, err = c.ecs.UpdateService(ctx, input)
	return err
}

// Scale changes how many tasks of a service should run.
func (s *Service) Scale(ctx context.Context, stageID, cluster, arn string, count int32, typed string) error {
	if count < 0 {
		return fmt.Errorf("%d is not a number of tasks", count)
	}
	if err := s.allow(stageID, afterSlash(arn), typed); err != nil {
		return err
	}
	c, err := s.client(stageID)
	if err != nil {
		return err
	}
	_, err = c.ecs.UpdateService(ctx, &ecs.UpdateServiceInput{Cluster: &cluster, Service: &arn, DesiredCount: &count})
	return err
}

// stopReason tells others why a task has ended.
const stopReason = "Stopped with cloudCommander"

var errNoTask = errors.New("the task does not exist any more")

// StopTask ends a task. The user confirms it with the name of its service, or
// with the beginning of its ID if it belongs to none.
func (s *Service) StopTask(ctx context.Context, stageID, cluster, arn, typed string) error {
	c, err := s.client(stageID)
	if err != nil {
		return err
	}
	// The page may be wrong about the service.
	out, err := c.ecs.DescribeTasks(ctx, &ecs.DescribeTasksInput{Cluster: &cluster, Tasks: []string{arn}})
	if err != nil {
		return err
	}
	if len(out.Tasks) == 0 {
		return errNoTask
	}
	if err := s.allow(stageID, newTask(out.Tasks[0]).confirmation(), typed); err != nil {
		return err
	}
	_, err = c.ecs.StopTask(ctx, &ecs.StopTaskInput{Cluster: &cluster, Task: &arn, Reason: aws.String(stopReason)})
	return err
}

// confirmation is what the user types to stop a task. The page knows it too, as
// confirmationOf in tasks.ts.
func (t Task) confirmation() string {
	if t.Service != "" {
		return t.Service
	}
	id := afterSlash(t.ARN)
	return id[:min(8, len(id))]
}
