package dashboards

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
	"github.com/aluedtke7/cloudCommander/internal/period"
)

// Point is a number at a time.
type Point struct {
	At    int64   `json:"at"` // milliseconds since 1970
	Value float64 `json:"value"`
}

// Series is a line of a chart.
type Series struct {
	Label string `json:"label"`
	Color string `json:"color"` // empty unless the author has chosen one
	Right bool   `json:"right"`
	Step  int    `json:"step"` // seconds
	// Points are in the order of time. Steps without a number are missing.
	Points []Point `json:"points"`
	// Note is what CloudWatch says about the result, for example that it has left
	// something out.
	Note   string `json:"note"`
	metric int    // its place among the metrics that were asked for
}

// Chart is the numbers of a widget.
type Chart struct {
	Start  int64    `json:"start"` // milliseconds since 1970
	End    int64    `json:"end"`
	Series []Series `json:"series"`
	// Lines are those of the widget, and the thresholds of its alarms.
	Lines []Line `json:"lines"`
}

// maxQueries is how many queries AWS answers at once.
const maxQueries = 500

var errTooMany = errors.New("the widget has more metrics than CloudWatch answers at once")

// Numbers reads the numbers of a widget. AWS charges for every metric, so do
// not ask more often than needed.
func (s *Service) Numbers(ctx context.Context, stageID string, widget Widget, r period.Range) (Chart, error) {
	now := time.Now()
	start, end := bounds(r, now)
	chart := Chart{Start: start.UnixMilli(), End: end.UnixMilli(), Series: []Series{}, Lines: append([]Line{}, widget.Lines...)}
	all := widget.Metrics
	if len(all) == 0 && len(widget.Alarms) > 0 {
		found, err := s.alarmMetrics(ctx, stageID, widget.Alarms)
		if err != nil {
			return Chart{}, err
		}
		all, chart.Lines = found.metrics, append(chart.Lines, found.lines...)
	}
	// Expressions can only use metrics of the same region.
	regions, groups := byRegion(all, func(m Metric) string { return cmp.Or(m.Region, widget.Region) })
	for _, region := range regions {
		c, err := s.client(stageID, region)
		if err != nil {
			return Chart{}, err
		}
		series, err := read(ctx, c.cloudWatch, groups[region], start, end, func(m Metric) time.Duration {
			if widget.Whole {
				return whole(start, end, now)
			}
			return stepFor(time.Duration(m.Period)*time.Second, start, end, now)
		})
		if err != nil {
			return Chart{}, err
		}
		if widget.Whole {
			combine(series, groups[region])
		}
		chart.Series = append(chart.Series, series...)
	}
	return chart, nil
}

// whole returns a step that covers everything, or an equal part of it.
func whole(start, end, now time.Time) time.Duration {
	unit := metrics.Resolution(start, now)
	if end.Before(now) {
		start = start.Truncate(unit) // as AWS does it
	}
	return metrics.Whole(end.Sub(start), unit)
}

// combine turns the numbers of several days into one for the whole period, as
// far as the statistic allows it. Of others, such as percentiles, the days stay.
func combine(series []Series, asked []Metric) {
	for i, s := range series {
		if len(s.Points) < 2 || asked[s.metric].Expression != "" {
			continue
		}
		values := make([]float64, len(s.Points))
		for k, p := range s.Points {
			values[k] = p.Value
		}
		var whole float64
		switch asked[s.metric].Stat {
		case "Sum", "SampleCount":
			for _, v := range values {
				whole += v
			}
		case "Maximum":
			whole = slices.Max(values)
		case "Minimum":
			whole = slices.Min(values)
		default:
			continue
		}
		series[i].Points = []Point{{s.Points[len(s.Points)-1].At, whole}}
	}
}

// read asks for the numbers of metrics in one region.
func read(ctx context.Context, client cloudWatchAPI, all []Metric, start, end time.Time, step func(Metric) time.Duration) ([]Series, error) {
	if len(all) > maxQueries {
		return nil, errTooMany
	}
	if !slices.ContainsFunc(all, func(m Metric) bool { return !m.Hidden }) {
		return nil, nil // AWS refuses to answer with nothing
	}
	ids := identify(all)
	queries := make([]types.MetricDataQuery, len(all))
	// order is where a metric stands in the widget, by ID.
	order := map[string]int{}
	for i, m := range all {
		order[ids[i]] = i
		seconds := int32(step(m).Seconds())
		q := types.MetricDataQuery{Id: &ids[i], ReturnData: aws.Bool(!m.Hidden)}
		if m.Label != "" {
			q.Label = &m.Label
		}
		if m.Account != "" {
			q.AccountId = &m.Account
		}
		if m.Expression != "" {
			q.Expression, q.Period = &m.Expression, &seconds
		} else {
			metric := &types.Metric{Namespace: &m.Namespace, MetricName: &m.Name}
			for _, d := range m.Dimensions {
				metric.Dimensions = append(metric.Dimensions, types.Dimension{Name: &d.Name, Value: &d.Value})
			}
			q.MetricStat = &types.MetricStat{Metric: metric, Period: &seconds, Stat: &m.Stat}
		}
		queries[i] = q
	}
	// A search has several results with the same ID, and maybe with the same label.
	type key struct {
		id, label string
		number    int // within an answer
	}
	found := map[key]*Series{}
	var keys []key
	pages := cloudwatch.NewGetMetricDataPaginator(client, &cloudwatch.GetMetricDataInput{
		StartTime: &start, EndTime: &end, MetricDataQueries: queries, ScanBy: types.ScanByTimestampAscending,
	})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		count := map[key]int{}
		for _, r := range page.MetricDataResults {
			// The request succeeds even if a single query does not.
			if r.StatusCode == types.StatusCodeInternalError || r.StatusCode == types.StatusCodeForbidden {
				return nil, fmt.Errorf("CloudWatch: %s: %s", aws.ToString(r.Label), r.StatusCode)
			}
			k := key{id: aws.ToString(r.Id), label: aws.ToString(r.Label)}
			count[k]++
			k.number = count[k]
			series := found[k]
			if series == nil {
				i, ok := order[k.id]
				if !ok {
					continue
				}
				series = &Series{Label: k.label, Color: all[i].Color, Right: all[i].Right, Step: int(step(all[i]).Seconds()), Points: []Point{}, metric: i}
				found[k], keys = series, append(keys, k)
			}
			for _, m := range r.Messages {
				series.Note = aws.ToString(m.Value)
			}
			for i, value := range r.Values {
				series.Points = append(series.Points, Point{r.Timestamps[i].UnixMilli(), value})
			}
		}
	}
	slices.SortStableFunc(keys, func(a, b key) int { return order[a.id] - order[b.id] })
	sorted := make([]Series, 0, len(keys))
	for _, k := range keys {
		slices.SortFunc(found[k].Points, func(a, b Point) int { return cmp.Compare(a.At, b.At) })
		sorted = append(sorted, *found[k])
	}
	return sorted, nil
}

// identify returns an ID for every metric. Those without one get a free one.
func identify(all []Metric) []string {
	used := map[string]bool{}
	for _, m := range all {
		used[m.ID] = true
	}
	ids := make([]string, len(all))
	next := 0
	for i, m := range all {
		ids[i] = m.ID
		for ids[i] == "" {
			next++
			if id := "auto" + strconv.Itoa(next); !used[id] {
				ids[i] = id
			}
		}
	}
	return ids
}
