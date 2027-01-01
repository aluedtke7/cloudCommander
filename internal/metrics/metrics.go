// Package metrics reads numbers from CloudWatch.
package metrics

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
)

// batchSize is how many queries AWS answers at once.
const batchSize = 500

// API is what Read needs from CloudWatch.
type API interface {
	GetMetricData(context.Context, *cloudwatch.GetMetricDataInput, ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error)
}

// Query asks for a metric, such as an average per period.
type Query struct {
	Namespace, Metric, Statistic string
	Dimensions                   []types.Dimension
	Period                       time.Duration
}

// Dimension describes what a metric is about.
func Dimension(name, value string) types.Dimension {
	return types.Dimension{Name: &name, Value: &value}
}

// Point is a value of a metric.
type Point struct {
	At    time.Time
	Value float64
}

// Read returns the points for every query, in no particular order. AWS charges
// for every metric, so do not ask more often than needed.
func Read(ctx context.Context, client API, start, end time.Time, queries []Query) ([][]Point, error) {
	answers := make([][]Point, len(queries))
	all := make([]types.MetricDataQuery, len(queries))
	for i, q := range queries {
		all[i] = types.MetricDataQuery{Id: aws.String("q" + strconv.Itoa(i)), MetricStat: &types.MetricStat{
			Metric: &types.Metric{Namespace: &q.Namespace, MetricName: &q.Metric, Dimensions: q.Dimensions},
			Period: aws.Int32(int32(q.Period.Seconds())), Stat: &q.Statistic,
		}}
	}
	for batch := range slices.Chunk(all, batchSize) {
		pages := cloudwatch.NewGetMetricDataPaginator(client, &cloudwatch.GetMetricDataInput{StartTime: &start, EndTime: &end, MetricDataQueries: batch})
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
					return nil, fmt.Errorf("CloudWatch: %s of %s: %s", queries[i].Metric, about(queries[i]), r.StatusCode)
				}
				for k, value := range r.Values {
					answers[i] = append(answers[i], Point{r.Timestamps[k], value})
				}
			}
		}
	}
	return answers, nil
}

// Histories returns count numbers for every query, one per step from start on,
// oldest first. They are nil for steps without a number. The periods of the
// queries must be the step.
func Histories(ctx context.Context, client API, start time.Time, step time.Duration, count int, queries []Query) ([][]*float64, error) {
	answers, err := Read(ctx, client, start, start.Add(time.Duration(count)*step), queries)
	if err != nil {
		return nil, err
	}
	found := make([][]*float64, len(queries))
	for i, points := range answers {
		found[i] = History(points, start, step, count)
	}
	return found, nil
}

// History returns count numbers, one per step from start on, oldest first. They
// are nil for steps without a point.
func History(points []Point, start time.Time, step time.Duration, count int) []*float64 {
	found := make([]*float64, count)
	for _, p := range points {
		if k := int(p.At.Sub(start) / step); !p.At.Before(start) && k < count {
			found[k] = &p.Value
		}
	}
	return found
}

// Add adds two histories with the same steps. A step is nil if both have no number.
func Add(a, b []*float64) []*float64 {
	sum := make([]*float64, len(a))
	for i := range a {
		sum[i] = plus(a[i], b[i])
	}
	return sum
}

// Total adds all values. It is nil if there are no points.
func Total(points []Point) *float64 {
	var sum *float64
	for _, p := range points {
		sum = plus(sum, &p.Value)
	}
	return sum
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

// Highest returns the highest value, or nil if there are no points.
func Highest(points []Point) *float64 {
	if len(points) == 0 {
		return nil
	}
	top := slices.MaxFunc(points, func(a, b Point) int { return cmp.Compare(a.Value, b.Value) })
	return &top.Value
}

// about names what a query is about.
func about(q Query) string {
	if len(q.Dimensions) == 0 {
		return q.Namespace
	}
	return aws.ToString(q.Dimensions[0].Value)
}

const day = 24 * time.Hour

// Resolution is the shortest period AWS has numbers for in general. It forgets
// the details of older ones.
func Resolution(start, now time.Time) time.Duration {
	switch age := now.Sub(start); {
	case age > 63*day:
		return time.Hour
	case age > 15*day:
		return 5 * time.Minute
	default:
		return time.Minute
	}
}

// Whole returns a period for a number about a whole length of time, or about an
// equal part of it, as AWS allows a day at most. It is a multiple of unit and
// covers the end, because AWS would add another full period for a rest.
func Whole(length, unit time.Duration) time.Duration {
	parts := max(1, RoundUp(length, day)/day)
	return max(unit, RoundUp(length/parts, unit))
}

// RoundUp returns the next multiple of unit.
func RoundUp(d, unit time.Duration) time.Duration { return (d + unit - 1).Truncate(unit) }
