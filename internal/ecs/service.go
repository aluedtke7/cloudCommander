// Package ecs shows ECS clusters, services and tasks.
package ecs

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/applicationautoscaling"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/memo"
)

type ecsAPI interface {
	ListClusters(context.Context, *ecs.ListClustersInput, ...func(*ecs.Options)) (*ecs.ListClustersOutput, error)
	DescribeClusters(context.Context, *ecs.DescribeClustersInput, ...func(*ecs.Options)) (*ecs.DescribeClustersOutput, error)
	ListServices(context.Context, *ecs.ListServicesInput, ...func(*ecs.Options)) (*ecs.ListServicesOutput, error)
	DescribeServices(context.Context, *ecs.DescribeServicesInput, ...func(*ecs.Options)) (*ecs.DescribeServicesOutput, error)
	ListTasks(context.Context, *ecs.ListTasksInput, ...func(*ecs.Options)) (*ecs.ListTasksOutput, error)
	DescribeTasks(context.Context, *ecs.DescribeTasksInput, ...func(*ecs.Options)) (*ecs.DescribeTasksOutput, error)
	DescribeTaskDefinition(context.Context, *ecs.DescribeTaskDefinitionInput, ...func(*ecs.Options)) (*ecs.DescribeTaskDefinitionOutput, error)
	ListTaskDefinitionFamilies(context.Context, *ecs.ListTaskDefinitionFamiliesInput, ...func(*ecs.Options)) (*ecs.ListTaskDefinitionFamiliesOutput, error)
	ListTaskDefinitions(context.Context, *ecs.ListTaskDefinitionsInput, ...func(*ecs.Options)) (*ecs.ListTaskDefinitionsOutput, error)
	ListServiceDeployments(context.Context, *ecs.ListServiceDeploymentsInput, ...func(*ecs.Options)) (*ecs.ListServiceDeploymentsOutput, error)
	UpdateService(context.Context, *ecs.UpdateServiceInput, ...func(*ecs.Options)) (*ecs.UpdateServiceOutput, error)
	StopTask(context.Context, *ecs.StopTaskInput, ...func(*ecs.Options)) (*ecs.StopTaskOutput, error)
	DescribeServiceRevisions(context.Context, *ecs.DescribeServiceRevisionsInput, ...func(*ecs.Options)) (*ecs.DescribeServiceRevisionsOutput, error)
}

type metricsAPI interface {
	GetMetricData(context.Context, *cloudwatch.GetMetricDataInput, ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error)
}

type balancerAPI interface {
	DescribeTargetHealth(context.Context, *elasticloadbalancingv2.DescribeTargetHealthInput, ...func(*elasticloadbalancingv2.Options)) (*elasticloadbalancingv2.DescribeTargetHealthOutput, error)
}

type scalingAPI interface {
	DescribeScalableTargets(context.Context, *applicationautoscaling.DescribeScalableTargetsInput, ...func(*applicationautoscaling.Options)) (*applicationautoscaling.DescribeScalableTargetsOutput, error)
}

// clients are what a stage needs. Tests replace them.
type clients struct {
	ecs      ecsAPI
	metrics  metricsAPI
	balancer balancerAPI
	scaling  scalingAPI
}

const (
	// AWS describes this many at once.
	serviceBatch = 10
	taskBatch    = 100
	// maxTasks limits how many tasks a view loads per status.
	maxTasks = 1000
	// parallelCalls stays well below the 20 requests per second AWS allows.
	parallelCalls = 4
	maxCached     = 2000
)

// Service gives the frontend access to ECS. Every method names the stage it
// works with.
type Service struct {
	client  func(stageID string) (clients, error)
	allow   Allow
	filters *jsonfile.Store[Filter]
	uses    memo.Memo[[]DefinitionUse] // by stage

	mu          sync.Mutex
	definitions map[string]*types.TaskDefinition // a revision never changes
	settings    map[string][]setting             // by names, cluster and revision
}

// Allow reports whether a resource of a stage may be changed. typed is what the
// user has typed to confirm it.
type Allow func(stageID, resource, typed string) error

// New returns a service that gets its credentials from config. It asks allow
// before it changes anything. It remembers the
// filters in the file at filterPath and returns an error if it cannot read them,
// together with a usable service.
func New(config func(stageID string) (aws.Config, error), allow Allow, filterPath string) (*Service, error) {
	return newService(func(stageID string) (clients, error) {
		cfg, err := config(stageID)
		if err != nil {
			return clients{}, err
		}
		return clients{
			ecs: awsclient.NewECS(cfg), metrics: awsclient.NewCloudWatch(cfg),
			balancer: awsclient.NewLoadBalancing(cfg), scaling: awsclient.NewAutoScaling(cfg),
		}, nil
	}, allow, filterPath)
}

func newService(client func(string) (clients, error), allow Allow, filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{client: client, allow: allow, filters: filters, definitions: map[string]*types.TaskDefinition{}, settings: map[string][]setting{}}, err
}

// ClusterInfo is a cluster with its numbers.
type ClusterInfo struct {
	ARN      string `json:"arn"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Services int    `json:"services"`
	Running  int    `json:"running"`
	Pending  int    `json:"pending"`
}

// Clusters lists the clusters of a stage by name.
func (s *Service) Clusters(ctx context.Context, stageID string) ([]ClusterInfo, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	var arns []string
	input := &ecs.ListClustersInput{MaxResults: aws.Int32(100)}
	for {
		out, err := c.ecs.ListClusters(ctx, input)
		if err != nil {
			return nil, err
		}
		arns = append(arns, out.ClusterArns...)
		if input.NextToken = out.NextToken; input.NextToken == nil {
			break
		}
	}
	clusters := []ClusterInfo{}
	for batch := range slices.Chunk(arns, 100) {
		found, err := describeClusters(ctx, c.ecs, batch)
		if err != nil {
			return nil, err
		}
		clusters = append(clusters, found...)
	}
	slices.SortFunc(clusters, func(a, b ClusterInfo) int { return compareNames(a.Name, b.Name) })
	return clusters, nil
}

func describeClusters(ctx context.Context, client ecsAPI, arns []string) ([]ClusterInfo, error) {
	out, err := client.DescribeClusters(ctx, &ecs.DescribeClustersInput{Clusters: arns})
	if err != nil {
		return nil, err
	}
	var clusters []ClusterInfo
	for _, c := range out.Clusters {
		clusters = append(clusters, ClusterInfo{
			ARN: aws.ToString(c.ClusterArn), Name: aws.ToString(c.ClusterName), Status: aws.ToString(c.Status),
			Services: int(c.ActiveServicesCount), Running: int(c.RunningTasksCount), Pending: int(c.PendingTasksCount),
		})
	}
	return clusters, nil
}

func compareNames(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }

func afterSlash(arn string) string { return arn[strings.LastIndex(arn, "/")+1:] }

// ServiceInfo is a service with its numbers.
type ServiceInfo struct {
	ARN        string `json:"arn"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Definition string `json:"definition"`
	LaunchType string `json:"launchType"`
	Desired    int    `json:"desired"`
	Running    int    `json:"running"`
	Pending    int    `json:"pending"`
	// Rollout says how the latest deployment is doing. It is empty if ECS does
	// not control the deployments.
	Rollout types.DeploymentRolloutState `json:"rollout"`
	// Deployed is when the latest deployment began.
	Deployed *time.Time `json:"deployed"`
}

func newServiceInfo(s types.Service) ServiceInfo {
	info := ServiceInfo{
		ARN: aws.ToString(s.ServiceArn), Name: aws.ToString(s.ServiceName), Status: aws.ToString(s.Status),
		Definition: afterSlash(aws.ToString(s.TaskDefinition)), LaunchType: launchType(s),
		Desired: int(s.DesiredCount), Running: int(s.RunningCount), Pending: int(s.PendingCount),
	}
	for _, d := range s.Deployments {
		if aws.ToString(d.Status) == "PRIMARY" {
			info.Rollout, info.Deployed = d.RolloutState, d.CreatedAt
		}
	}
	return info
}

// launchType names the capacity providers if the service uses them instead.
func launchType(s types.Service) string {
	if s.LaunchType != "" || len(s.CapacityProviderStrategy) == 0 {
		return string(s.LaunchType)
	}
	var names []string
	for _, item := range s.CapacityProviderStrategy {
		names = append(names, aws.ToString(item.CapacityProvider))
	}
	return strings.Join(names, ", ")
}

// Cluster is everything in a cluster.
type Cluster struct {
	Info     ClusterInfo   `json:"info"`
	Services []ServiceInfo `json:"services"`
	Tasks    TaskList      `json:"tasks"`
}

var errNoCluster = errors.New("the cluster does not exist")

// Cluster returns a cluster with its services and tasks.
func (s *Service) Cluster(ctx context.Context, stageID, arn string) (Cluster, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Cluster{}, err
	}
	var result Cluster
	err = together(ctx,
		func(ctx context.Context) error {
			found, err := describeClusters(ctx, c.ecs, []string{arn})
			if err == nil && len(found) == 0 {
				return errNoCluster
			}
			if err == nil {
				result.Info = found[0]
			}
			return err
		},
		func(ctx context.Context) (err error) {
			result.Services, err = services(ctx, c.ecs, arn)
			return err
		},
		func(ctx context.Context) (err error) {
			result.Tasks, err = tasks(ctx, c.ecs, ecs.ListTasksInput{Cluster: &arn})
			return err
		},
	)
	return result, err
}

func services(ctx context.Context, client ecsAPI, cluster string) ([]ServiceInfo, error) {
	found := []ServiceInfo{}
	input := &ecs.ListServicesInput{Cluster: &cluster, MaxResults: aws.Int32(100)}
	for {
		out, err := client.ListServices(ctx, input)
		if err != nil {
			return nil, err
		}
		for batch := range slices.Chunk(out.ServiceArns, serviceBatch) {
			described, err := client.DescribeServices(ctx, &ecs.DescribeServicesInput{Cluster: &cluster, Services: batch})
			if err != nil {
				return nil, err
			}
			for _, s := range described.Services {
				found = append(found, newServiceInfo(s))
			}
		}
		if input.NextToken = out.NextToken; input.NextToken == nil {
			break
		}
	}
	slices.SortFunc(found, func(a, b ServiceInfo) int { return compareNames(a.Name, b.Name) })
	return found, nil
}

// ServiceName is a service without its numbers.
type ServiceName struct {
	ARN     string `json:"arn"`
	Name    string `json:"name"`
	Cluster string `json:"cluster"` // ARN
}

// ServiceNames lists the services of all clusters. It needs far fewer calls
// than describing them.
func (s *Service) ServiceNames(ctx context.Context, stageID string) ([]ServiceName, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	clusters, err := s.Clusters(ctx, stageID)
	if err != nil {
		return nil, err
	}
	names := []ServiceName{}
	for _, cluster := range clusters {
		pages := ecs.NewListServicesPaginator(c.ecs, &ecs.ListServicesInput{Cluster: &cluster.ARN, MaxResults: aws.Int32(100)})
		for pages.HasMorePages() {
			page, err := pages.NextPage(ctx)
			if err != nil {
				return nil, err
			}
			for _, arn := range page.ServiceArns {
				names = append(names, ServiceName{ARN: arn, Name: afterSlash(arn), Cluster: cluster.ARN})
			}
		}
	}
	return names, nil
}

// together runs the jobs at the same time, but not more than AWS likes. The
// first error cancels the others.
func together(ctx context.Context, jobs ...func(context.Context) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	slots := make(chan struct{}, parallelCalls)
	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			if err := job(ctx); err != nil {
				cancel(err)
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}
