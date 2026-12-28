package dashboards

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aluedtke7/cloudCommander/internal/catalog"
	"github.com/aluedtke7/cloudCommander/internal/period"
)

// sumUp says which number stands for a whole period.
type sumUp int

const (
	latest sumUp = iota
	total
	highest
)

// tileMetric is something a tile can show about a resource.
type tileMetric struct {
	id, namespace, name, stat string
	sumUp                     sumUp
}

// tasksMetric is how many tasks run. ECS knows it, but CloudWatch does not.
const tasksMetric = "tasks"

// tileMetrics are the metrics of each kind of tile, the default first.
var tileMetrics = map[TileKind][]tileMetric{
	TileQueue: {
		{"ready", "AWS/SQS", "ApproximateNumberOfMessagesVisible", "Maximum", latest},
		{"age", "AWS/SQS", "ApproximateAgeOfOldestMessage", "Maximum", latest},
		{"sent", "AWS/SQS", "NumberOfMessagesSent", "Sum", total},
	},
	TileFunction: {
		{"errors", "AWS/Lambda", "Errors", "Sum", total},
		{"calls", "AWS/Lambda", "Invocations", "Sum", total},
		{"throttles", "AWS/Lambda", "Throttles", "Sum", total},
		{"p95", "AWS/Lambda", "Duration", "p95", highest},
	},
	TileService: {
		{id: tasksMetric},
		{"cpu", "AWS/ECS", "CPUUtilization", "Average", latest},
		{"memory", "AWS/ECS", "MemoryUtilization", "Average", latest},
	},
}

// Trend is how a number of a resource has changed.
type Trend struct {
	Start  int64   `json:"start"` // milliseconds since 1970
	End    int64   `json:"end"`
	Step   int     `json:"step"` // seconds
	Points []Point `json:"points"`
	// Value stands for the whole period: the sum, the highest or the latest one,
	// depending on the metric. It is nil without any number.
	Value *float64 `json:"value"`
}

// Trend returns a number of a resource in a period. AWS charges for every
// metric.
func (s *Service) Trend(ctx context.Context, stageID string, kind TileKind, resource catalog.Resource, metric string, r period.Range) (Trend, error) {
	of := tileMetrics[kind]
	i := slices.IndexFunc(of, func(m tileMetric) bool { return m.id == metric && m.name != "" })
	if i < 0 {
		return Trend{}, fmt.Errorf("%s has no metric %q", kind, metric)
	}
	c, err := s.client(stageID, "")
	if err != nil {
		return Trend{}, err
	}
	now := time.Now()
	start, end := bounds(r, now)
	step := stepFor(0, start, end, now)
	start = start.Truncate(step)
	m := of[i]
	series, err := read(ctx, c.cloudWatch, []Metric{{Namespace: m.namespace, Name: m.name, Stat: m.stat, Dimensions: about(kind, resource)}}, start, end,
		func(Metric) time.Duration { return step })
	if err != nil {
		return Trend{}, err
	}
	trend := Trend{Start: start.UnixMilli(), End: end.UnixMilli(), Step: int(step.Seconds()), Points: []Point{}}
	if len(series) > 0 {
		trend.Points = series[0].Points
	}
	trend.Value = m.sumUp.of(trend.Points)
	return trend, nil
}

func (s sumUp) of(points []Point) *float64 {
	if len(points) == 0 {
		return nil
	}
	value := points[len(points)-1].Value
	switch s {
	case total:
		value = 0
		for _, p := range points {
			value += p.Value
		}
	case highest:
		value = slices.MaxFunc(points, func(a, b Point) int { return cmp.Compare(a.Value, b.Value) }).Value
	}
	return &value
}

// about returns the dimensions that CloudWatch knows a resource by.
func about(kind TileKind, resource catalog.Resource) []Dimension {
	switch kind {
	case TileQueue:
		return []Dimension{{"QueueName", resource.Name}}
	case TileFunction:
		return []Dimension{{"FunctionName", resource.Name}}
	default:
		cluster := resource.Parent[strings.LastIndex(resource.Parent, "/")+1:]
		return []Dimension{{"ClusterName", cluster}, {"ServiceName", resource.Name}}
	}
}
