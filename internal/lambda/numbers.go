package lambda

import (
	"context"
	"slices"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
	"github.com/aluedtke7/cloudCommander/internal/period"
)

// Numbers says how a function was doing in a period. Durations are in
// milliseconds.
type Numbers struct {
	Calls     int `json:"calls"`
	Errors    int `json:"errors"`
	Throttled int `json:"throttled"`
	// P95 is what 95 % of the invocations stayed below, or nil without any.
	P95 *float64 `json:"p95"`
	// The histories have the same number of steps, oldest first.
	CallHistory  []int `json:"callHistory"`
	ErrorHistory []int `json:"errorHistory"`
}

// Activity has more numbers, for a single function.
type Activity struct {
	Numbers
	Median *float64 `json:"median"`
	// P95History has nil for steps without an invocation.
	P95History []*float64 `json:"p95History"`
	// Concurrent is how many invocations ran at the same time at most.
	Concurrent int `json:"concurrent"`
}

const (
	// historySteps is how many steps a history has at most.
	historySteps = 24
	// shortestStep is as detailed as a history gets.
	shortestStep = 5 * time.Minute
	day          = 24 * time.Hour
)

// window is the time that numbers are about, divided into steps.
type window struct {
	start, end time.Time
	step       time.Duration
	count      int
	// detail is the period to ask for. It is shorter than a step, so that the
	// numbers begin where the window does and not up to a step later.
	detail time.Duration
	// whole is a period for a number about the whole window, or about an equal
	// part of it, as AWS allows a day at most. AWS may cut it in two anyway.
	whole time.Duration
}

func newWindow(now time.Time, r period.Range) window {
	start, end := r.Normalised(defaultHours).Bounds(now)
	unit := max(shortestStep, metrics.Resolution(start, now))
	length := max(end.Sub(start), unit)
	step := metrics.RoundUp(length/historySteps, unit)
	detail := max(unit, (step / 12).Truncate(unit))
	rounded := start.Truncate(detail)
	covered := length
	if end.Before(now) {
		covered = end.Sub(rounded) // what comes after the end does not belong to it
	}
	return window{
		start: rounded, end: end, step: step, count: int(metrics.RoundUp(length, step) / step),
		detail: detail, whole: metrics.Whole(covered, unit),
	}
}

// index returns the step a time is in. The last one also has the
// minutes since the latest full detail.
func (w window) index(at time.Time) (int, bool) {
	return min(int(at.Sub(w.start)/w.step), w.count-1), !at.Before(w.start)
}

// query asks for a metric of a function.
type query struct {
	function, metric, statistic string
	period                      time.Duration
}

func highest(points []metrics.Point) *float64 {
	if len(points) == 0 {
		return nil
	}
	top := slices.MaxFunc(points, func(a, b metrics.Point) int {
		switch {
		case a.Value < b.Value:
			return -1
		case a.Value > b.Value:
			return 1
		}
		return 0
	})
	return &top.Value
}

func (w window) history(points []metrics.Point) (steps []int, sum int) {
	steps = make([]int, w.count)
	for _, p := range points {
		if i, ok := w.index(p.At); ok {
			steps[i] += int(p.Value)
			sum += int(p.Value)
		}
	}
	return steps, sum
}

// queries are the ones for Numbers. newNumbers takes the answers in this order.
func (w window) queries(function string) []query {
	return []query{
		{function, "Invocations", "Sum", w.detail},
		{function, "Errors", "Sum", w.detail},
		{function, "Throttles", "Sum", w.detail},
		{function, "Duration", "p95", w.whole},
	}
}

func (w window) newNumbers(answers [][]metrics.Point) Numbers {
	var n Numbers
	n.CallHistory, n.Calls = w.history(answers[0])
	n.ErrorHistory, n.Errors = w.history(answers[1])
	_, n.Throttled = w.history(answers[2])
	n.P95 = highest(answers[3])
	return n
}

// Numbers returns the numbers of functions in a period, by name. AWS
// charges for every metric, so do not ask more often than needed.
func (s *Service) Numbers(ctx context.Context, stageID string, functions []string, r period.Range) (map[string]Numbers, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	w := newWindow(time.Now(), r)
	var queries []query
	for _, function := range functions {
		queries = append(queries, w.queries(function)...)
	}
	answers, err := read(ctx, c.metrics, w, queries)
	if err != nil {
		return nil, err
	}
	numbers := map[string]Numbers{}
	each := len(w.queries(""))
	for i, function := range functions {
		numbers[function] = w.newNumbers(answers[i*each:])
	}
	return numbers, nil
}

// Activity returns all numbers of a function in a period.
func (s *Service) Activity(ctx context.Context, stageID, function string, r period.Range) (Activity, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Activity{}, err
	}
	w := newWindow(time.Now(), r)
	basic := w.queries(function)
	answers, err := read(ctx, c.metrics, w, append(basic,
		query{function, "Duration", "p50", w.whole},
		query{function, "Duration", "p95", min(w.step, day)},
		query{function, "ConcurrentExecutions", "Maximum", w.whole},
	))
	if err != nil {
		return Activity{}, err
	}
	more := answers[len(basic):]
	a := Activity{Numbers: w.newNumbers(answers), Median: highest(more[0]), P95History: make([]*float64, w.count)}
	for _, p := range more[1] {
		if i, ok := w.index(p.At); ok && (a.P95History[i] == nil || *a.P95History[i] < p.Value) {
			a.P95History[i] = &p.Value
		}
	}
	a.Concurrent = int(aws.ToFloat64(highest(more[2])))
	return a, nil
}

// read returns the points for every query.
func read(ctx context.Context, client metricsAPI, w window, queries []query) ([][]metrics.Point, error) {
	all := make([]metrics.Query, len(queries))
	for i, q := range queries {
		all[i] = metrics.Query{
			Namespace: "AWS/Lambda", Metric: q.metric, Statistic: q.statistic, Period: q.period,
			Dimensions: []types.Dimension{metrics.Dimension("FunctionName", q.function)},
		}
	}
	return metrics.Read(ctx, client, w.start, w.end, all)
}
