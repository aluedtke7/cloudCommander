package ecs

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/applicationautoscaling"
	scalingtypes "github.com/aws/aws-sdk-go-v2/service/applicationautoscaling/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	metrictypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	balancertypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
)

// ServiceDetail is a service with everything around it.
type ServiceDetail struct {
	Info        ServiceInfo   `json:"info"`
	Deployments []Deployment  `json:"deployments"`
	Events      []Event       `json:"events"`
	Tasks       TaskList      `json:"tasks"`
	Config      ServiceConfig `json:"config"`
	// HistoryError says why earlier deployments are missing.
	HistoryError string `json:"historyError"`
}

// Deployment is a change of a service.
type Deployment struct {
	ID         string                        `json:"id"`
	Status     types.ServiceDeploymentStatus `json:"status"`
	Definition string                        `json:"definition"`
	// Current is true for the deployment the tasks of the service belong to.
	Current  bool       `json:"current"`
	Started  time.Time  `json:"started"`
	Finished *time.Time `json:"finished"`
	Reason   string     `json:"reason"`
}

// Event is a message of ECS about a service.
type Event struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Message string    `json:"message"`
}

// ServiceConfig is how a service is set up.
type ServiceConfig struct {
	CPU            string   `json:"cpu"`
	Memory         string   `json:"memory"`
	MinimumPercent *int32   `json:"minimumPercent"`
	MaximumPercent *int32   `json:"maximumPercent"`
	CircuitBreaker bool     `json:"circuitBreaker"`
	Rollback       bool     `json:"rollback"`
	LogGroups      []string `json:"logGroups"`
	TargetGroups   []string `json:"targetGroups"` // ARNs
}

var errNoService = errors.New("the service does not exist")

// Details returns a service with its deployments, events and tasks.
func (s *Service) Details(ctx context.Context, stageID, cluster, arn string) (ServiceDetail, error) {
	c, err := s.client(stageID)
	if err != nil {
		return ServiceDetail{}, err
	}
	out, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{Cluster: &cluster, Services: []string{arn}})
	if err != nil {
		return ServiceDetail{}, err
	}
	if len(out.Services) == 0 {
		return ServiceDetail{}, errNoService
	}
	service := out.Services[0]
	detail := ServiceDetail{Info: newServiceInfo(service), Events: []Event{}, Config: newConfig(service)}
	for _, e := range service.Events {
		detail.Events = append(detail.Events, Event{aws.ToString(e.Id), aws.ToTime(e.CreatedAt), aws.ToString(e.Message)})
	}
	err = together(ctx,
		func(ctx context.Context) error {
			deployments, err := deployments(ctx, c.ecs, service)
			if ctx.Err() == nil && err != nil {
				// Useful without them, and the permission is a separate one.
				detail.HistoryError = err.Error()
			}
			detail.Deployments = deployments
			return ctx.Err()
		},
		func(ctx context.Context) (err error) {
			detail.Tasks, err = tasks(ctx, c.ecs, ecs.ListTasksInput{Cluster: &cluster, ServiceName: service.ServiceName})
			return err
		},
		func(ctx context.Context) error {
			definition, err := s.definition(ctx, c.ecs, stageID, aws.ToString(service.TaskDefinition))
			if err == nil {
				detail.Config.add(definition)
			}
			return err
		},
	)
	return detail, err
}

func newConfig(s types.Service) ServiceConfig {
	config := ServiceConfig{LogGroups: []string{}, TargetGroups: []string{}}
	if d := s.DeploymentConfiguration; d != nil {
		config.MinimumPercent, config.MaximumPercent = d.MinimumHealthyPercent, d.MaximumPercent
		if b := d.DeploymentCircuitBreaker; b != nil {
			config.CircuitBreaker, config.Rollback = b.Enable, b.Rollback
		}
	}
	for _, b := range s.LoadBalancers {
		if b.TargetGroupArn != nil {
			config.TargetGroups = append(config.TargetGroups, *b.TargetGroupArn)
		}
	}
	return config
}

func (c *ServiceConfig) add(d *types.TaskDefinition) {
	c.CPU, c.Memory = aws.ToString(d.Cpu), aws.ToString(d.Memory)
	for _, container := range d.ContainerDefinitions {
		if group := logSource("", container).Group; group != "" && !slices.Contains(c.LogGroups, group) {
			c.LogGroups = append(c.LogGroups, group)
		}
	}
}

// deployments returns the latest deployments. ECS only knows them for services
// whose deployments it controls itself.
func deployments(ctx context.Context, client ecsAPI, service types.Service) ([]Deployment, error) {
	found := []Deployment{}
	out, err := client.ListServiceDeployments(ctx, &ecs.ListServiceDeploymentsInput{
		Cluster: service.ClusterArn, Service: service.ServiceArn, MaxResults: aws.Int32(20),
	})
	if err != nil || len(out.ServiceDeployments) == 0 {
		return found, err
	}
	var revisions []string
	for _, d := range out.ServiceDeployments {
		if arn := aws.ToString(d.TargetServiceRevisionArn); arn != "" && !slices.Contains(revisions, arn) {
			revisions = append(revisions, arn)
		}
	}
	definitions := map[string]string{}
	if len(revisions) > 0 {
		described, err := client.DescribeServiceRevisions(ctx, &ecs.DescribeServiceRevisionsInput{ServiceRevisionArns: revisions})
		if err != nil {
			return found, err
		}
		for _, r := range described.ServiceRevisions {
			definitions[aws.ToString(r.ServiceRevisionArn)] = afterSlash(aws.ToString(r.TaskDefinition))
		}
	}
	for _, d := range out.ServiceDeployments {
		started := d.StartedAt
		if started == nil {
			started = d.CreatedAt
		}
		found = append(found, Deployment{
			ID: aws.ToString(d.ServiceDeploymentArn), Status: d.Status, Started: aws.ToTime(started), Finished: d.FinishedAt,
			Definition: definitions[aws.ToString(d.TargetServiceRevisionArn)], Reason: aws.ToString(d.StatusReason),
		})
	}
	slices.SortStableFunc(found, func(a, b Deployment) int { return b.Started.Compare(a.Started) })
	markCurrent(found)
	return found, nil
}

func markCurrent(deployments []Deployment) {
	i := slices.IndexFunc(deployments, func(d Deployment) bool { return d.Status == types.ServiceDeploymentStatusSuccessful })
	if i >= 0 {
		deployments[i].Current = true
	}
}

// ServiceHealth are numbers from other AWS services. Each needs a permission of
// its own, so any of them may be missing.
type ServiceHealth struct {
	CPU       *float64 `json:"cpu"` // percent
	Memory    *float64 `json:"memory"`
	Minimum   *int32   `json:"minimum"` // of the auto scaling
	Maximum   *int32   `json:"maximum"`
	Healthy   int      `json:"healthy"` // targets of the load balancers
	Unhealthy int      `json:"unhealthy"`
	// The errors say why numbers are missing.
	MetricsError string `json:"metricsError"`
	ScalingError string `json:"scalingError"`
	TargetsError string `json:"targetsError"`
}

// metricsPeriod is what the numbers for CPU and memory are the average of.
const metricsPeriod = 5 * time.Minute

// Health returns how a service is doing.
func (s *Service) Health(ctx context.Context, stageID, cluster, service string, targetGroups []string) (ServiceHealth, error) {
	c, err := s.client(stageID)
	if err != nil {
		return ServiceHealth{}, err
	}
	var h ServiceHealth
	note := func(message *string, err error) {
		if err != nil {
			*message = err.Error()
		}
	}
	err = together(ctx,
		func(ctx context.Context) error {
			note(&h.MetricsError, h.readMetrics(ctx, c.metrics, afterSlash(cluster), service))
			return ctx.Err()
		},
		func(ctx context.Context) error {
			note(&h.ScalingError, h.readScaling(ctx, c.scaling, afterSlash(cluster), service))
			return ctx.Err()
		},
		func(ctx context.Context) error {
			note(&h.TargetsError, h.readTargets(ctx, c.balancer, targetGroups))
			return ctx.Err()
		},
	)
	return h, err
}

func (h *ServiceHealth) readMetrics(ctx context.Context, client metricsAPI, cluster, service string) error {
	query := func(id, metric string) metrictypes.MetricDataQuery {
		return metrictypes.MetricDataQuery{Id: &id, MetricStat: &metrictypes.MetricStat{
			Metric: &metrictypes.Metric{
				Namespace: aws.String("AWS/ECS"), MetricName: &metric,
				Dimensions: []metrictypes.Dimension{
					{Name: aws.String("ClusterName"), Value: &cluster}, {Name: aws.String("ServiceName"), Value: &service},
				},
			},
			Period: aws.Int32(int32(metricsPeriod.Seconds())), Stat: aws.String("Average"),
		}}
	}
	// The latest period may still be empty, the newest value comes first.
	now := time.Now()
	out, err := client.GetMetricData(ctx, &cloudwatch.GetMetricDataInput{
		StartTime: aws.Time(now.Add(-3 * metricsPeriod)), EndTime: &now, ScanBy: metrictypes.ScanByTimestampDescending,
		MetricDataQueries: []metrictypes.MetricDataQuery{query("cpu", "CPUUtilization"), query("memory", "MemoryUtilization")},
	})
	if err != nil {
		return err
	}
	for _, r := range out.MetricDataResults {
		if len(r.Values) == 0 {
			continue
		}
		if aws.ToString(r.Id) == "cpu" {
			h.CPU = &r.Values[0]
		} else {
			h.Memory = &r.Values[0]
		}
	}
	return nil
}

func (h *ServiceHealth) readScaling(ctx context.Context, client scalingAPI, cluster, service string) error {
	out, err := client.DescribeScalableTargets(ctx, &applicationautoscaling.DescribeScalableTargetsInput{
		ServiceNamespace: scalingtypes.ServiceNamespaceEcs, ResourceIds: []string{strings.Join([]string{"service", cluster, service}, "/")},
	})
	if err != nil || len(out.ScalableTargets) == 0 {
		return err
	}
	h.Minimum, h.Maximum = out.ScalableTargets[0].MinCapacity, out.ScalableTargets[0].MaxCapacity
	return nil
}

func (h *ServiceHealth) readTargets(ctx context.Context, client balancerAPI, groups []string) error {
	for _, group := range groups {
		out, err := client.DescribeTargetHealth(ctx, &elasticloadbalancingv2.DescribeTargetHealthInput{TargetGroupArn: &group})
		if err != nil {
			return err
		}
		for _, target := range out.TargetHealthDescriptions {
			if target.TargetHealth == nil {
				continue
			}
			switch target.TargetHealth.State {
			case balancertypes.TargetHealthStateEnumHealthy:
				h.Healthy++
			case balancertypes.TargetHealthStateEnumUnhealthy, balancertypes.TargetHealthStateEnumUnavailable:
				h.Unhealthy++
			}
		}
	}
	return nil
}
