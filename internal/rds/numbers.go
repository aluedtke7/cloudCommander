package rds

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
	// storageStep and storageHistory are about the free storage, which changes slowly.
	storageStep    = time.Hour
	storageHistory = 14 * 24 * time.Hour
)

const (
	cpu         = "CPUUtilization"
	connections = "DatabaseConnections"
	freeStorage = "FreeStorageSpace"
)

// Numbers say how busy an instance is. The histories have nil for steps without a
// number, oldest first.
type Numbers struct {
	CPU         []*float64 `json:"cpu"` // percent
	Connections []*float64 `json:"connections"`
}

// Activity is the numbers of an instance with their peaks.
type Activity struct {
	Numbers
	// The peaks are nil without any number.
	HighestCPU         *float64  `json:"highestCpu"`
	HighestConnections *float64  `json:"highestConnections"`
	Start              time.Time `json:"start"`
	Step               int       `json:"step"` // seconds
}

func metricOf(name, metric, statistic string, period time.Duration) metrics.Query {
	return metrics.Query{Namespace: "AWS/RDS", Metric: metric, Statistic: statistic, Period: period, Dimensions: []types.Dimension{metrics.Dimension("DBInstanceIdentifier", name)}}
}

func latestStart() time.Time { return time.Now().Truncate(step).Add(-history) }

func timeline(points []metrics.Point, start time.Time) []*float64 {
	return metrics.History(points, start, step, int(history/step))
}

// Numbers returns the numbers of instances in the same order. A cluster has none of
// its own. AWS charges for every number, so do not ask more often than needed.
func (s *Service) Numbers(ctx context.Context, stageID string, names []string) ([]Numbers, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	var queries []metrics.Query
	for _, name := range names {
		queries = append(queries, metricOf(name, cpu, "Average", step), metricOf(name, connections, "Average", step))
	}
	start := latestStart()
	answers, err := metrics.Read(ctx, c.cloudWatch, start, start.Add(history), queries)
	if err != nil {
		return nil, err
	}
	numbers := make([]Numbers, len(names))
	for i := range names {
		numbers[i] = Numbers{CPU: timeline(answers[2*i], start), Connections: timeline(answers[2*i+1], start)}
	}
	return numbers, nil
}

// Activity returns the numbers of an instance.
func (s *Service) Activity(ctx context.Context, stageID, name string) (Activity, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Activity{}, err
	}
	start := latestStart()
	answers, err := metrics.Read(ctx, c.cloudWatch, start, start.Add(history), []metrics.Query{
		metricOf(name, cpu, "Average", step), metricOf(name, connections, "Average", step), metricOf(name, cpu, "Maximum", step), metricOf(name, connections, "Maximum", step),
	})
	if err != nil {
		return Activity{}, err
	}
	return Activity{
		Numbers:    Numbers{CPU: timeline(answers[0], start), Connections: timeline(answers[1], start)},
		HighestCPU: metrics.Highest(answers[2]), HighestConnections: metrics.Highest(answers[3]), Start: start, Step: int(step.Seconds()),
	}, nil
}

// Storage is how much room is left for the data of an instance.
type Storage struct {
	// Free is the latest number of bytes, or nil if CloudWatch has none of late.
	Free *float64 `json:"free"`
	// History has nil for hours without a number, oldest first.
	History []*float64 `json:"history"` // bytes
	Start   time.Time  `json:"start"`
	Step    int        `json:"step"` // seconds
	// Full is an estimate of when nothing will be left, if it goes on like this. It
	// is nil if that is far away or unknown. It does not consider that RDS may
	// enlarge the storage.
	Full *time.Time `json:"full"`
}

// Storage returns the free storage of instances in the last 14 days, in the same
// order. Those of Aurora do not report it.
func (s *Service) Storage(ctx context.Context, stageID string, names []string) ([]Storage, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	queries := make([]metrics.Query, len(names))
	for i, name := range names {
		queries[i] = metricOf(name, freeStorage, "Average", storageStep)
	}
	// The hour that has just begun is the newest one.
	end := time.Now().Truncate(storageStep).Add(storageStep)
	start := end.Add(-storageHistory)
	histories, err := metrics.Histories(ctx, c.cloudWatch, start, storageStep, int(storageHistory/storageStep), queries)
	if err != nil {
		return nil, err
	}
	all := make([]Storage, len(names))
	for i, values := range histories {
		all[i] = Storage{History: values, Start: start, Step: int(storageStep.Seconds()), Full: fullAt(values, start, storageStep)}
		if latest := latestIndex(values); latest >= 0 {
			all[i].Free = values[latest]
		}
	}
	return all, nil
}

// latestIndex returns the place of the latest number, or -1 if there is none of late.
func latestIndex(values []*float64) int {
	for i := len(values) - 1; i >= max(0, len(values)-freshness); i-- {
		if values[i] != nil {
			return i
		}
	}
	return -1
}

const (
	// leastTrend is how long the storage has to shrink before the app says anything.
	leastTrend = 24 * time.Hour
	// farthest is up to when an estimate is worth anything.
	farthest = 365 * 24 * time.Hour
	// newRoom is the part of the most free storage by which it may rise above that of
	// the day before. If it is more, somebody has enlarged the storage or tidied up,
	// and the trend begins anew. A job that needs some storage for a while and frees it
	// again does not count.
	newRoom = 0.05
	// freshness is how many steps old the latest number may be. A database that has
	// been stopped does not report any.
	freshness = 3
)

// fullAt continues the line through the values until nothing is left.
func fullAt(values []*float64, start time.Time, step time.Duration) *time.Time {
	latest := latestIndex(values)
	if latest < 0 {
		return nil
	}
	room := mostOf(values) * newRoom
	day := int(leastTrend / step)
	first, before := latest, *values[latest]
	for i := latest - 1; i >= 0; i-- {
		if values[i] == nil {
			continue
		}
		if before-mostOf(values[max(0, i-day+1):i+1]) > room {
			break
		}
		first, before = i, *values[i]
	}
	if time.Duration(latest-first)*step < leastTrend {
		return nil
	}
	slope := slopeOf(values, first, latest)
	if slope >= 0 {
		return nil
	}
	left := -*values[latest] / slope // steps
	if left*float64(step) > float64(farthest) {
		return nil
	}
	at := start.Add(time.Duration(latest) * step).Add(time.Duration(left * float64(step)))
	return &at
}

// mostOf returns the highest value, or 0 if there is none.
func mostOf(values []*float64) float64 {
	most := 0.0
	for _, v := range values {
		if v != nil {
			most = max(most, *v)
		}
	}
	return most
}

// slopeOf returns how much the values change per step, by the method of least
// squares.
func slopeOf(values []*float64, first, last int) float64 {
	var n, sumX, sumY, sumXY, sumXX float64
	for i := first; i <= last; i++ {
		if values[i] == nil {
			continue
		}
		x, y := float64(i-first), *values[i]
		n, sumX, sumY, sumXY, sumXX = n+1, sumX+x, sumY+y, sumXY+x*y, sumXX+x*x
	}
	return (n*sumXY - sumX*sumY) / (n*sumXX - sumX*sumX)
}
