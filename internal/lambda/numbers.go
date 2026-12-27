package lambda

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
)

// Numbers says how a function was doing for some hours. Durations are in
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
	// metricBatch is how many queries AWS answers at once.
	metricBatch = 500
	day         = 24 * time.Hour
)

// window is the time that numbers are about, divided into steps.
type window struct {
	start, end time.Time
	period     time.Duration // of a step
	count      int
	// detail is the period to ask for. It is shorter than a step, so that the
	// numbers begin where the window does and not up to a step later.
	detail time.Duration
}

func newWindow(now time.Time, hours int) window {
	length := time.Duration(normalisedHours(hours)) * time.Hour
	period := max(shortestStep, (length/historySteps + shortestStep - 1).Truncate(shortestStep))
	detail := max(shortestStep, (period / 12).Truncate(shortestStep))
	return window{
		start: now.Truncate(detail).Add(-length), end: now, period: period,
		count: int((length + period - 1) / period), detail: detail,
	}
}

// step returns the index of the step a time is in. The last one also has the
// minutes since the latest full detail.
func (w window) step(at time.Time) (int, bool) {
	return min(int(at.Sub(w.start)/w.period), w.count-1), !at.Before(w.start)
}

// whole is a period for a number about the whole window. AWS allows a day at
// most, and may cut it in two anyway.
func (w window) whole() time.Duration { return min(time.Duration(w.count)*w.period, day) }

// query asks for a metric of a function.
type query struct {
	function, metric, statistic string
	period                      time.Duration
}

// point is a value of a metric.
type point struct {
	at    time.Time
	value float64
}

func highest(points []point) *float64 {
	if len(points) == 0 {
		return nil
	}
	top := slices.MaxFunc(points, func(a, b point) int {
		switch {
		case a.value < b.value:
			return -1
		case a.value > b.value:
			return 1
		}
		return 0
	})
	return &top.value
}

func (w window) history(points []point) (steps []int, sum int) {
	steps = make([]int, w.count)
	for _, p := range points {
		if i, ok := w.step(p.at); ok {
			steps[i] += int(p.value)
			sum += int(p.value)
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
		{function, "Duration", "p95", w.whole()},
	}
}

func (w window) newNumbers(answers [][]point) Numbers {
	var n Numbers
	n.CallHistory, n.Calls = w.history(answers[0])
	n.ErrorHistory, n.Errors = w.history(answers[1])
	_, n.Throttled = w.history(answers[2])
	n.P95 = highest(answers[3])
	return n
}

// Numbers returns the numbers of functions for the last hours, by name. AWS
// charges for every metric, so do not ask more often than needed.
func (s *Service) Numbers(ctx context.Context, stageID string, functions []string, hours int) (map[string]Numbers, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	w := newWindow(time.Now(), hours)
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

// Activity returns all numbers of a function for the last hours.
func (s *Service) Activity(ctx context.Context, stageID, function string, hours int) (Activity, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Activity{}, err
	}
	w := newWindow(time.Now(), hours)
	basic := w.queries(function)
	answers, err := read(ctx, c.metrics, w, append(basic,
		query{function, "Duration", "p50", w.whole()},
		query{function, "Duration", "p95", w.period},
		query{function, "ConcurrentExecutions", "Maximum", w.whole()},
	))
	if err != nil {
		return Activity{}, err
	}
	more := answers[len(basic):]
	a := Activity{Numbers: w.newNumbers(answers), Median: highest(more[0]), P95History: make([]*float64, w.count)}
	for _, p := range more[1] {
		if i, ok := w.step(p.at); ok && (a.P95History[i] == nil || *a.P95History[i] < p.value) {
			a.P95History[i] = &p.value
		}
	}
	a.Concurrent = int(aws.ToFloat64(highest(more[2])))
	return a, nil
}

// read returns the points for every query.
func read(ctx context.Context, client metricsAPI, w window, queries []query) ([][]point, error) {
	answers := make([][]point, len(queries))
	all := make([]types.MetricDataQuery, len(queries))
	for i, q := range queries {
		all[i] = types.MetricDataQuery{Id: aws.String("q" + strconv.Itoa(i)), MetricStat: &types.MetricStat{
			Metric: &types.Metric{
				Namespace: aws.String("AWS/Lambda"), MetricName: &q.metric,
				Dimensions: []types.Dimension{{Name: aws.String("FunctionName"), Value: &q.function}},
			},
			Period: aws.Int32(int32(q.period.Seconds())), Stat: &q.statistic,
		}}
	}
	for batch := range slices.Chunk(all, metricBatch) {
		pages := cloudwatch.NewGetMetricDataPaginator(client, &cloudwatch.GetMetricDataInput{StartTime: &w.start, EndTime: &w.end, MetricDataQueries: batch})
		for pages.HasMorePages() {
			page, err := pages.NextPage(ctx)
			if err != nil {
				return nil, err
			}
			for _, r := range page.MetricDataResults {
				i, err := strconv.Atoi(aws.ToString(r.Id)[1:])
				if err != nil {
					return nil, err
				}
				// The request succeeds even if a single query does not.
				if r.StatusCode == types.StatusCodeInternalError || r.StatusCode == types.StatusCodeForbidden {
					return nil, fmt.Errorf("CloudWatch: %s of %s: %s", queries[i].metric, queries[i].function, r.StatusCode)
				}
				for k, value := range r.Values {
					answers[i] = append(answers[i], point{r.Timestamps[k], value})
				}
			}
		}
	}
	return answers, nil
}
