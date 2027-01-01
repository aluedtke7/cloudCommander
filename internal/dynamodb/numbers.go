package dynamodb

import (
	"context"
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

const (
	reads          = "ConsumedReadCapacityUnits"
	writes         = "ConsumedWriteCapacityUnits"
	readThrottles  = "ReadThrottleEvents"
	writeThrottles = "WriteThrottleEvents"
)

// Measured names a table with its global indexes, which CloudWatch counts on
// their own.
type Measured struct {
	Table   string   `json:"table"`
	Indexes []string `json:"indexes"`
}

// Numbers say how a table has been doing. The histories have nil for steps
// without a number, oldest first.
type Numbers struct {
	// Reads and Writes are the units that the table has used in each step, without
	// those of its indexes.
	Reads  []*float64 `json:"reads"`
	Writes []*float64 `json:"writes"`
	// Throttled is how often AWS has refused to read or write something, also in an
	// index.
	Throttled []*float64 `json:"throttled"`
}

// Part is the table itself or one of its global indexes, with sums about the whole
// time. They are nil if CloudWatch has none.
type Part struct {
	// Index is empty for the table.
	Index          string   `json:"index"`
	Reads          *float64 `json:"reads"`
	Writes         *float64 `json:"writes"`
	ReadThrottles  *float64 `json:"readThrottles"`
	WriteThrottles *float64 `json:"writeThrottles"`
}

// Activity is all numbers of a table.
type Activity struct {
	Numbers
	// Parts begin with the table.
	Parts []Part    `json:"parts"`
	Start time.Time `json:"start"`
	Step  int       `json:"step"` // seconds
}

// sumOf asks for a metric of a table, or of an index of it.
func sumOf(table, index, metric string) metrics.Query {
	about := []types.Dimension{metrics.Dimension("TableName", table)}
	if index != "" {
		about = append(about, metrics.Dimension("GlobalSecondaryIndexName", index))
	}
	return metrics.Query{Namespace: "AWS/DynamoDB", Metric: metric, Statistic: "Sum", Period: step, Dimensions: about}
}

// Numbers returns the numbers of tables in the same order. AWS charges for every
// number, so do not ask more often than needed.
func (s *Service) Numbers(ctx context.Context, stageID string, tables []Measured) ([]Numbers, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	var queries []metrics.Query
	for _, t := range tables {
		queries = append(queries, sumOf(t.Table, "", reads), sumOf(t.Table, "", writes))
		for _, part := range t.parts() {
			queries = append(queries, sumOf(t.Table, part, readThrottles), sumOf(t.Table, part, writeThrottles))
		}
	}
	start := latestStart()
	answers, err := metrics.Read(ctx, c.cloudWatch, start, start.Add(history), queries)
	if err != nil {
		return nil, err
	}
	numbers := make([]Numbers, len(tables))
	for i, t := range tables {
		count := 2 + 2*len(t.parts())
		numbers[i] = newNumbers(answers[0], answers[1], answers[2:count], start)
		answers = answers[count:]
	}
	return numbers, nil
}

// parts are the table, which has no name here, and its indexes.
func (m Measured) parts() []string { return append([]string{""}, m.Indexes...) }

func newNumbers(reads, writes []metrics.Point, throttles [][]metrics.Point, start time.Time) Numbers {
	n := Numbers{Reads: timeline(reads, start), Writes: timeline(writes, start), Throttled: timeline(nil, start)}
	for _, points := range throttles {
		n.Throttled = metrics.Add(n.Throttled, timeline(points, start))
	}
	return n
}

func timeline(points []metrics.Point, start time.Time) []*float64 {
	return metrics.History(points, start, step, int(history/step))
}

func latestStart() time.Time { return time.Now().Truncate(step).Add(-history) }

// Activity returns all numbers of a table.
func (s *Service) Activity(ctx context.Context, stageID string, table Measured) (Activity, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Activity{}, err
	}
	all := []string{reads, writes, readThrottles, writeThrottles}
	parts := table.parts()
	var queries []metrics.Query
	for _, part := range parts {
		for _, metric := range all {
			queries = append(queries, sumOf(table.Table, part, metric))
		}
	}
	start := latestStart()
	answers, err := metrics.Read(ctx, c.cloudWatch, start, start.Add(history), queries)
	if err != nil {
		return Activity{}, err
	}
	a := Activity{Start: start, Step: int(step.Seconds())}
	var throttles [][]metrics.Point
	for i, part := range parts {
		own := answers[i*len(all):]
		throttles = append(throttles, own[2], own[3])
		a.Parts = append(a.Parts, Part{Index: part, Reads: metrics.Total(own[0]), Writes: metrics.Total(own[1]), ReadThrottles: metrics.Total(own[2]), WriteThrottles: metrics.Total(own[3])})
	}
	a.Numbers = newNumbers(answers[0], answers[1], throttles, start)
	return a, nil
}
