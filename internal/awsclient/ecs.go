package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
)

// ECS has what the app uses of ECS.
type ECS struct {
	listClusters               call[ecs.ListClustersInput, ecs.ListClustersOutput, ecs.Options]
	describeClusters           call[ecs.DescribeClustersInput, ecs.DescribeClustersOutput, ecs.Options]
	listServices               call[ecs.ListServicesInput, ecs.ListServicesOutput, ecs.Options]
	describeServices           call[ecs.DescribeServicesInput, ecs.DescribeServicesOutput, ecs.Options]
	listTasks                  call[ecs.ListTasksInput, ecs.ListTasksOutput, ecs.Options]
	describeTasks              call[ecs.DescribeTasksInput, ecs.DescribeTasksOutput, ecs.Options]
	describeTaskDefinition     call[ecs.DescribeTaskDefinitionInput, ecs.DescribeTaskDefinitionOutput, ecs.Options]
	listTaskDefinitionFamilies call[ecs.ListTaskDefinitionFamiliesInput, ecs.ListTaskDefinitionFamiliesOutput, ecs.Options]
	listTaskDefinitions        call[ecs.ListTaskDefinitionsInput, ecs.ListTaskDefinitionsOutput, ecs.Options]
	listServiceDeployments     call[ecs.ListServiceDeploymentsInput, ecs.ListServiceDeploymentsOutput, ecs.Options]
	updateService              call[ecs.UpdateServiceInput, ecs.UpdateServiceOutput, ecs.Options]
	stopTask                   call[ecs.StopTaskInput, ecs.StopTaskOutput, ecs.Options]
	describeServiceRevisions   call[ecs.DescribeServiceRevisionsInput, ecs.DescribeServiceRevisionsOutput, ecs.Options]
}

// NewECS returns a client that gets its credentials from config.
func NewECS(config aws.Config) ECS {
	client := ecs.NewFromConfig(config)
	return ECS{
		listClusters:               client.ListClusters,
		describeClusters:           client.DescribeClusters,
		listServices:               client.ListServices,
		describeServices:           client.DescribeServices,
		listTasks:                  client.ListTasks,
		describeTasks:              client.DescribeTasks,
		describeTaskDefinition:     client.DescribeTaskDefinition,
		listTaskDefinitionFamilies: client.ListTaskDefinitionFamilies,
		listTaskDefinitions:        client.ListTaskDefinitions,
		listServiceDeployments:     client.ListServiceDeployments,
		updateService:              client.UpdateService,
		stopTask:                   client.StopTask,
		describeServiceRevisions:   client.DescribeServiceRevisions,
	}
}

func (c ECS) ListClusters(ctx context.Context, in *ecs.ListClustersInput, options ...func(*ecs.Options)) (*ecs.ListClustersOutput, error) {
	return c.listClusters(ctx, in, options...)
}

func (c ECS) DescribeClusters(ctx context.Context, in *ecs.DescribeClustersInput, options ...func(*ecs.Options)) (*ecs.DescribeClustersOutput, error) {
	return c.describeClusters(ctx, in, options...)
}

func (c ECS) ListServices(ctx context.Context, in *ecs.ListServicesInput, options ...func(*ecs.Options)) (*ecs.ListServicesOutput, error) {
	return c.listServices(ctx, in, options...)
}

func (c ECS) DescribeServices(ctx context.Context, in *ecs.DescribeServicesInput, options ...func(*ecs.Options)) (*ecs.DescribeServicesOutput, error) {
	return c.describeServices(ctx, in, options...)
}

func (c ECS) ListTasks(ctx context.Context, in *ecs.ListTasksInput, options ...func(*ecs.Options)) (*ecs.ListTasksOutput, error) {
	return c.listTasks(ctx, in, options...)
}

func (c ECS) DescribeTasks(ctx context.Context, in *ecs.DescribeTasksInput, options ...func(*ecs.Options)) (*ecs.DescribeTasksOutput, error) {
	return c.describeTasks(ctx, in, options...)
}

func (c ECS) DescribeTaskDefinition(ctx context.Context, in *ecs.DescribeTaskDefinitionInput, options ...func(*ecs.Options)) (*ecs.DescribeTaskDefinitionOutput, error) {
	return c.describeTaskDefinition(ctx, in, options...)
}

func (c ECS) ListTaskDefinitionFamilies(ctx context.Context, in *ecs.ListTaskDefinitionFamiliesInput, options ...func(*ecs.Options)) (*ecs.ListTaskDefinitionFamiliesOutput, error) {
	return c.listTaskDefinitionFamilies(ctx, in, options...)
}

func (c ECS) ListTaskDefinitions(ctx context.Context, in *ecs.ListTaskDefinitionsInput, options ...func(*ecs.Options)) (*ecs.ListTaskDefinitionsOutput, error) {
	return c.listTaskDefinitions(ctx, in, options...)
}

func (c ECS) ListServiceDeployments(ctx context.Context, in *ecs.ListServiceDeploymentsInput, options ...func(*ecs.Options)) (*ecs.ListServiceDeploymentsOutput, error) {
	return c.listServiceDeployments(ctx, in, options...)
}

func (c ECS) UpdateService(ctx context.Context, in *ecs.UpdateServiceInput, options ...func(*ecs.Options)) (*ecs.UpdateServiceOutput, error) {
	return c.updateService(ctx, in, options...)
}

func (c ECS) StopTask(ctx context.Context, in *ecs.StopTaskInput, options ...func(*ecs.Options)) (*ecs.StopTaskOutput, error) {
	return c.stopTask(ctx, in, options...)
}

func (c ECS) DescribeServiceRevisions(ctx context.Context, in *ecs.DescribeServiceRevisionsInput, options ...func(*ecs.Options)) (*ecs.DescribeServiceRevisionsOutput, error) {
	return c.describeServiceRevisions(ctx, in, options...)
}
