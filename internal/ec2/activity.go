package ec2

import (
	"context"
	"slices"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
)

const (
	// step is how often EC2 reports numbers without detailed monitoring.
	step = 5 * time.Minute
	// history is how far the numbers of an instance go back.
	history = 3 * time.Hour
	// recent is how old the CPU in the list may be. Numbers arrive some minutes
	// late.
	recent = 4 * step
)

// Series is how a number has changed. Values are percentages.
type Series struct {
	// Latest is nil if there is none in the whole time.
	Latest *float64   `json:"latest"`
	At     *time.Time `json:"at"`
	// History has nil for steps without a number, oldest first.
	History []*float64 `json:"history"`
}

// Activity is how busy an instance is.
type Activity struct {
	CPU Series `json:"cpu"`
	// Memory is nil if the CloudWatch Agent does not report it for this instance.
	Memory      *Series `json:"memory"`
	MemoryError string  `json:"memoryError"`
}

func cpuOf(id string) metrics.Query {
	return metrics.Query{Namespace: "AWS/EC2", Metric: "CPUUtilization", Statistic: "Average", Period: step, Dimensions: []types.Dimension{metrics.Dimension(idDimension, id)}}
}

// CPU returns the latest CPU load of instances by ID. It leaves out those that
// have not reported any for a while. AWS charges for every instance.
func (s *Service) CPU(ctx context.Context, stageID string, ids []string) (map[string]float64, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	queries := make([]metrics.Query, len(ids))
	for i, id := range ids {
		queries[i] = cpuOf(id)
	}
	now := time.Now()
	answers, err := metrics.Read(ctx, c.metrics, now.Add(-recent), now, queries)
	if err != nil {
		return nil, err
	}
	load := map[string]float64{}
	for i, id := range ids {
		if latest := newest(answers[i]); latest != nil {
			load[id] = latest.Value
		}
	}
	return load, nil
}

// Activity returns the CPU load and the memory of an instance for the last
// hours.
func (s *Service) Activity(ctx context.Context, stageID, id string) (Activity, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Activity{}, err
	}
	var a Activity
	memory, err := memoryOf(ctx, c.metrics, id)
	if err != nil {
		a.MemoryError = err.Error()
	}
	end := time.Now().Truncate(step)
	start := end.Add(-history)
	answers, err := metrics.Read(ctx, c.metrics, start, end, append([]metrics.Query{cpuOf(id)}, memory...))
	if err != nil {
		return Activity{}, err
	}
	a.CPU = newSeries(answers[0], start)
	for _, points := range answers[1:] {
		if series := newSeries(points, start); a.Memory == nil || series.isNewerThan(*a.Memory) {
			a.Memory = &series
		}
	}
	return a, nil
}

const (
	// agentNamespace is where the CloudWatch Agent reports, unless the user has
	// chosen another one.
	agentNamespace = "CWAgent"
	idDimension    = "InstanceId"
)

// memoryMetrics are the names on Linux and on Windows.
var memoryMetrics = []string{"mem_used_percent", "Memory % Committed Bytes In Use"}

// maxMemoryMetrics limits what a view costs. More are not to be expected for an
// instance.
const maxMemoryMetrics = 10

// memoryOf returns the queries for the memory of an instance, the simplest first.
// The dimensions depend on how the agent is set up, so they have to be looked up.
// There may be several, because the agent can report the same in more than one
// way, and AWS knows those from before a change for two weeks. Without the ID of
// the instance, it is not certain whose memory it is.
func memoryOf(ctx context.Context, client metricsAPI, id string) ([]metrics.Query, error) {
	var found []metrics.Query
	for _, name := range memoryMetrics {
		pages := cloudwatch.NewListMetricsPaginator(client, &cloudwatch.ListMetricsInput{
			Namespace: aws.String(agentNamespace), MetricName: &name,
			Dimensions: []types.DimensionFilter{{Name: aws.String(idDimension), Value: &id}},
		})
		for pages.HasMorePages() {
			page, err := pages.NextPage(ctx)
			if err != nil {
				return nil, err
			}
			for _, m := range page.Metrics {
				found = append(found, metrics.Query{Namespace: agentNamespace, Metric: name, Statistic: "Average", Period: step, Dimensions: m.Dimensions})
			}
		}
	}
	slices.SortStableFunc(found, func(a, b metrics.Query) int { return len(a.Dimensions) - len(b.Dimensions) })
	return found[:min(len(found), maxMemoryMetrics)], nil
}

func newest(points []metrics.Point) *metrics.Point {
	var latest *metrics.Point
	for i, p := range points {
		if latest == nil || p.At.After(latest.At) {
			latest = &points[i]
		}
	}
	return latest
}

func newSeries(points []metrics.Point, start time.Time) Series {
	s := Series{History: make([]*float64, history/step)}
	for _, p := range points {
		if i := int(p.At.Sub(start) / step); i >= 0 && i < len(s.History) {
			s.History[i] = &p.Value
		}
	}
	if latest := newest(points); latest != nil {
		s.Latest, s.At = &latest.Value, &latest.At
	}
	return s
}

func (s Series) isNewerThan(other Series) bool {
	return s.At != nil && (other.At == nil || s.At.After(*other.At))
}
