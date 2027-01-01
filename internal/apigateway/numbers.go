package apigateway

import (
	"context"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
)

const (
	// step is how much time a number of a history is about.
	step = 5 * time.Minute
	// history is how far the numbers go back.
	history = 3 * time.Hour
)

// StageName is what identifies a stage in CloudWatch.
type StageName struct {
	API
	Stage string `json:"stage"`
}

// Numbers say how a stage has been doing. The histories have nil for steps
// without a number, oldest first.
type Numbers struct {
	// Calls are messages for a WebSocket API, in both directions.
	Calls []*float64 `json:"calls"`
	// ClientErrors are answers with 4xx, and ServerErrors those with 5xx. Errors of
	// the targets of a WebSocket API are all ServerErrors.
	ClientErrors []*float64 `json:"clientErrors"`
	ServerErrors []*float64 `json:"serverErrors"`
	// P95 is what 95 % of the calls stayed below, in milliseconds, or nil without
	// any. For a WebSocket API, it is the time the target takes.
	P95 *float64 `json:"p95"`
}

// Activity is all numbers of a stage.
type Activity struct {
	Numbers
	P95History []*float64 `json:"p95History"`
	Start      time.Time  `json:"start"`
	Step       int        `json:"step"` // seconds
}

// RouteName is what identifies a route in CloudWatch.
type RouteName struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

// RouteNumbers say how a route has been doing in the same time. They are nil if
// CloudWatch has none, as for a route that nobody has called.
type RouteNumbers struct {
	Calls        *float64 `json:"calls"`
	ServerErrors *float64 `json:"serverErrors"`
	P95          *float64 `json:"p95"`
}

// metricNames are how CloudWatch calls the numbers of a kind of API.
type metricNames struct {
	calls, callStatistic, clientErrors string
	serverErrors                       []string // to add up
	latency                            string
}

func (k Kind) metrics() metricNames {
	switch k {
	case REST:
		return metricNames{"Count", "SampleCount", "4XXError", []string{"5XXError"}, "Latency"}
	case WebSocket:
		return metricNames{"MessageCount", "Sum", "ClientError", []string{"IntegrationError", "ExecutionError"}, "IntegrationLatency"}
	default:
		return metricNames{"Count", "Sum", "4xx", []string{"5xx"}, "Latency"}
	}
}

// metricName is what CloudWatch calls a REST API. It leaves out what is not ASCII,
// and takes the ID if nothing remains.
func metricName(a API) string {
	name := strings.Map(func(r rune) rune {
		if r > 127 {
			return -1
		}
		return r
	}, a.Name)
	if name == "" {
		return a.ID
	}
	return name
}

func (s StageName) query(metric, statistic string, period time.Duration, more ...types.Dimension) metrics.Query {
	about := metrics.Dimension("ApiId", s.ID)
	if s.Kind == REST {
		about = metrics.Dimension("ApiName", metricName(s.API))
	}
	return metrics.Query{
		Namespace: "AWS/ApiGateway", Metric: metric, Statistic: statistic, Period: period,
		Dimensions: append([]types.Dimension{about, metrics.Dimension("Stage", s.Stage)}, more...),
	}
}

// queries are the ones for Numbers. newNumbers takes the answers in this order.
func (s StageName) queries() []metrics.Query {
	m := s.Kind.metrics()
	queries := []metrics.Query{s.query(m.calls, m.callStatistic, step), s.query(m.clientErrors, "Sum", step), s.query(m.latency, "p95", history)}
	for _, name := range m.serverErrors {
		queries = append(queries, s.query(name, "Sum", step))
	}
	return queries
}

func newNumbers(answers [][]metrics.Point, start time.Time) Numbers {
	n := Numbers{Calls: timeline(answers[0], start), ClientErrors: timeline(answers[1], start), P95: metrics.Highest(answers[2]), ServerErrors: timeline(nil, start)}
	for _, points := range answers[3:] {
		for i, value := range timeline(points, start) {
			n.ServerErrors[i] = plus(n.ServerErrors[i], value)
		}
	}
	return n
}

func timeline(points []metrics.Point, start time.Time) []*float64 {
	return metrics.History(points, start, step, int(history/step))
}

// plus adds numbers that may be missing.
func plus(a, b *float64) *float64 {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	sum := *a + *b
	return &sum
}

func total(points []metrics.Point) *float64 {
	var sum *float64
	for _, p := range points {
		sum = plus(sum, &p.Value)
	}
	return sum
}

func latestStart() time.Time { return time.Now().Truncate(step).Add(-history) }

// Numbers returns the numbers of stages in the same order. AWS charges for every
// number, so do not ask more often than needed.
func (s *Service) Numbers(ctx context.Context, stageID string, stages []StageName) ([]Numbers, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	var queries []metrics.Query
	for _, stage := range stages {
		queries = append(queries, stage.queries()...)
	}
	start := latestStart()
	answers, err := metrics.Read(ctx, c.cloudWatch, start, start.Add(history), queries)
	if err != nil {
		return nil, err
	}
	numbers := make([]Numbers, len(stages))
	for i, stage := range stages {
		count := len(stage.queries())
		numbers[i], answers = newNumbers(answers[:count], start), answers[count:]
	}
	return numbers, nil
}

// Activity returns all numbers of a stage.
func (s *Service) Activity(ctx context.Context, stageID string, stage StageName) (Activity, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Activity{}, err
	}
	start := latestStart()
	queries := append(stage.queries(), stage.query(stage.Kind.metrics().latency, "p95", step))
	answers, err := metrics.Read(ctx, c.cloudWatch, start, start.Add(history), queries)
	if err != nil {
		return Activity{}, err
	}
	last := len(answers) - 1
	return Activity{Numbers: newNumbers(answers[:last], start), P95History: timeline(answers[last], start), Start: start, Step: int(step.Seconds())}, nil
}

// RouteNumbers returns the numbers of routes in the same order. Ask only for
// routes with Metrics.
func (s *Service) RouteNumbers(ctx context.Context, stageID string, stage StageName, routes []RouteName) ([]RouteNumbers, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	m := stage.Kind.metrics()
	numbers := make([]RouteNumbers, len(routes))
	var queries []metrics.Query
	var asked []int
	for i, r := range routes {
		if r.Method == "" {
			continue // CloudWatch refuses all queries if one has an empty dimension
		}
		about := []types.Dimension{metrics.Dimension("Method", r.Method), metrics.Dimension("Resource", r.Path)}
		// Short periods begin where the window does, unlike one of 3 hours.
		queries = append(queries, stage.query(m.calls, m.callStatistic, step, about...), stage.query(m.serverErrors[0], "Sum", step, about...), stage.query(m.latency, "p95", history, about...))
		asked = append(asked, i)
	}
	start := latestStart()
	answers, err := metrics.Read(ctx, c.cloudWatch, start, start.Add(history), queries)
	if err != nil {
		return nil, err
	}
	for k, i := range asked {
		numbers[i] = RouteNumbers{Calls: total(answers[3*k]), ServerErrors: total(answers[3*k+1]), P95: metrics.Highest(answers[3*k+2])}
	}
	return numbers, nil
}
