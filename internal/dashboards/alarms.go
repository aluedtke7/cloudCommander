package dashboards

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
)

// Alarm says how an alarm is doing.
type Alarm struct {
	ARN  string `json:"arn"`
	Name string `json:"name"`
	// State is empty if AWS does not know the alarm any more.
	State  types.StateValue `json:"state"`
	Since  *time.Time       `json:"since"`
	Reason string           `json:"reason"`
}

// alarmBatch is how many alarms AWS looks up by name at once.
const alarmBatch = 100

// Alarms returns the alarms with these ARNs in the same order.
func (s *Service) Alarms(ctx context.Context, stageID string, arns []string) ([]Alarm, error) {
	known := map[string]Alarm{}
	regions, groups := byRegion(arns, func(arn string) string { _, region := alarmName(arn); return region })
	for _, region := range regions {
		var names []string
		for _, arn := range groups[region] {
			name, _ := alarmName(arn)
			names = append(names, name)
		}
		c, err := s.client(stageID, region)
		if err != nil {
			return nil, err
		}
		for batch := range slices.Chunk(names, alarmBatch) {
			if err := describe(ctx, c.cloudWatch, &cloudwatch.DescribeAlarmsInput{AlarmNames: batch}, func(out *cloudwatch.DescribeAlarmsOutput) {
				for _, a := range alarms(out) {
					known[a.ARN] = a
				}
			}); err != nil {
				return nil, err
			}
		}
	}
	found := make([]Alarm, len(arns))
	for i, arn := range arns {
		name, _ := alarmName(arn)
		found[i] = Alarm{ARN: arn, Name: name}
		if a, ok := known[arn]; ok {
			found[i] = a
		}
	}
	return found, nil
}

// AllAlarms returns all alarms of a stage. Those that are ringing come first,
// the latest at the top.
func (s *Service) AllAlarms(ctx context.Context, stageID string) ([]Alarm, error) {
	c, err := s.client(stageID, "")
	if err != nil {
		return nil, err
	}
	found := []Alarm{}
	if err := describe(ctx, c.cloudWatch, &cloudwatch.DescribeAlarmsInput{MaxRecords: aws.Int32(alarmBatch)}, func(out *cloudwatch.DescribeAlarmsOutput) {
		found = append(found, alarms(out)...)
	}); err != nil {
		return nil, err
	}
	slices.SortStableFunc(found, func(a, b Alarm) int {
		if (a.State == types.StateValueAlarm) != (b.State == types.StateValueAlarm) {
			if a.State == types.StateValueAlarm {
				return -1
			}
			return 1
		}
		if a.State == types.StateValueAlarm {
			return aws.ToTime(b.Since).Compare(aws.ToTime(a.Since))
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return found, nil
}

// describe asks for alarms of every type. Without that, AWS only returns some.
func describe(ctx context.Context, client cloudWatchAPI, in *cloudwatch.DescribeAlarmsInput, add func(*cloudwatch.DescribeAlarmsOutput)) error {
	in.AlarmTypes = types.AlarmType("").Values()
	pages := cloudwatch.NewDescribeAlarmsPaginator(client, in)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return err
		}
		add(page)
	}
	return nil
}

func alarms(out *cloudwatch.DescribeAlarmsOutput) []Alarm {
	var found []Alarm
	// The update of a state also changes when only its reason does.
	since := func(transitioned, updated *time.Time) *time.Time {
		if transitioned != nil {
			return transitioned
		}
		return updated
	}
	for _, a := range out.MetricAlarms {
		found = append(found, Alarm{aws.ToString(a.AlarmArn), aws.ToString(a.AlarmName), a.StateValue, since(a.StateTransitionedTimestamp, a.StateUpdatedTimestamp), aws.ToString(a.StateReason)})
	}
	for _, a := range out.CompositeAlarms {
		found = append(found, Alarm{aws.ToString(a.AlarmArn), aws.ToString(a.AlarmName), a.StateValue, since(a.StateTransitionedTimestamp, a.StateUpdatedTimestamp), aws.ToString(a.StateReason)})
	}
	for _, a := range out.LogAlarms {
		found = append(found, Alarm{aws.ToString(a.AlarmArn), aws.ToString(a.AlarmName), a.StateValue, since(a.StateTransitionedTimestamp, a.StateUpdatedTimestamp), aws.ToString(a.StateReason)})
	}
	return found
}

type watched struct {
	metrics []Metric
	lines   []Line
}

// alarmMetrics returns what alarms watch, together with their thresholds.
func (s *Service) alarmMetrics(ctx context.Context, stageID string, arns []string) (watched, error) {
	var w watched
	regions, groups := byRegion(arns, func(arn string) string { _, region := alarmName(arn); return region })
	for _, region := range regions {
		c, err := s.client(stageID, region)
		if err != nil {
			return watched{}, err
		}
		var names []string
		for _, arn := range groups[region] {
			name, _ := alarmName(arn)
			names = append(names, name)
		}
		if err := describe(ctx, c.cloudWatch, &cloudwatch.DescribeAlarmsInput{AlarmNames: names}, func(out *cloudwatch.DescribeAlarmsOutput) {
			for _, a := range out.MetricAlarms {
				w.metrics = append(w.metrics, metricsOf(a, region)...)
				if a.Threshold != nil {
					w.lines = append(w.lines, Line{Value: *a.Threshold, Label: aws.ToString(a.AlarmName)})
				}
			}
		}); err != nil {
			return watched{}, err
		}
	}
	return w, nil
}

func metricsOf(a types.MetricAlarm, region string) []Metric {
	if a.MetricName != nil {
		stat := string(a.Statistic)
		if a.ExtendedStatistic != nil {
			stat = *a.ExtendedStatistic
		}
		return []Metric{{
			Namespace: aws.ToString(a.Namespace), Name: *a.MetricName, Dimensions: dimensions(a.Dimensions),
			Stat: stat, Period: int(aws.ToInt32(a.Period)), Region: region,
		}}
	}
	var found []Metric
	for _, q := range a.Metrics {
		m := Metric{
			ID: aws.ToString(q.Id), Expression: aws.ToString(q.Expression), Label: aws.ToString(q.Label), Period: int(aws.ToInt32(q.Period)),
			Account: aws.ToString(q.AccountId), Region: region, Hidden: q.ReturnData != nil && !*q.ReturnData, Dimensions: []Dimension{},
		}
		if q.MetricStat != nil && q.MetricStat.Metric != nil {
			m.Namespace, m.Name = aws.ToString(q.MetricStat.Metric.Namespace), aws.ToString(q.MetricStat.Metric.MetricName)
			m.Dimensions, m.Stat = dimensions(q.MetricStat.Metric.Dimensions), aws.ToString(q.MetricStat.Stat)
			m.Period = int(aws.ToInt32(q.MetricStat.Period))
		}
		found = append(found, m)
	}
	return found
}

func dimensions(all []types.Dimension) []Dimension {
	found := []Dimension{}
	for _, d := range all {
		found = append(found, Dimension{aws.ToString(d.Name), aws.ToString(d.Value)})
	}
	return found
}
