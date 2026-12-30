package sns

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
)

const (
	// step is how much time a number of the history is about.
	step = 5 * time.Minute
	// history is how far the numbers go back.
	history = 3 * time.Hour
)

const (
	published = "NumberOfMessagesPublished"
	delivered = "NumberOfNotificationsDelivered"
	filtered  = "NumberOfNotificationsFilteredOut"
	failed    = "NumberOfNotificationsFailed"
)

// Numbers say how a topic has been doing. The histories have nil for steps
// without a number, oldest first. AWS counts per topic, not per subscription.
type Numbers struct {
	Published []*float64 `json:"published"`
	// Failed are deliveries that were given up.
	Failed []*float64 `json:"failed"`
}

// Activity is all numbers of a topic.
type Activity struct {
	Numbers
	Delivered []*float64 `json:"delivered"`
	// Filtered are deliveries that the filter of a subscription did not want.
	Filtered []*float64 `json:"filtered"`
	Start    time.Time  `json:"start"`
	Step     int        `json:"step"` // seconds
}

// Numbers returns the numbers of topics by name. AWS charges for every topic, so
// do not ask more often than needed.
func (s *Service) Numbers(ctx context.Context, stageID string, topics []string) (map[string]Numbers, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	var queries []metrics.Query
	for _, topic := range topics {
		queries = append(queries, sumOf(topic, published), sumOf(topic, failed))
	}
	answers, err := metrics.Histories(ctx, c.cloudWatch, latestStart(), step, int(history/step), queries)
	if err != nil {
		return nil, err
	}
	numbers := map[string]Numbers{}
	for i, topic := range topics {
		numbers[topic] = Numbers{Published: answers[2*i], Failed: answers[2*i+1]}
	}
	return numbers, nil
}

// Activity returns all numbers of a topic, given its name.
func (s *Service) Activity(ctx context.Context, stageID, topic string) (Activity, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Activity{}, err
	}
	start := latestStart()
	answers, err := metrics.Histories(ctx, c.cloudWatch, start, step, int(history/step), []metrics.Query{
		sumOf(topic, published), sumOf(topic, failed), sumOf(topic, delivered), sumOf(topic, filtered),
	})
	if err != nil {
		return Activity{}, err
	}
	return Activity{
		Numbers: Numbers{Published: answers[0], Failed: answers[1]}, Delivered: answers[2], Filtered: answers[3],
		Start: start, Step: int(step.Seconds()),
	}, nil
}

func latestStart() time.Time { return time.Now().Truncate(step).Add(-history) }

func sumOf(topic, metric string) metrics.Query {
	return metrics.Query{
		Namespace: "AWS/SNS", Metric: metric, Statistic: "Sum", Period: step,
		Dimensions: []types.Dimension{metrics.Dimension("TopicName", topic)},
	}
}
