package sqs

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
	// recent is how many steps the age of the oldest message may be old. Numbers
	// arrive some minutes late, and SQS stops sending them for an idle queue.
	recent = 4
)

const (
	ready   = "ApproximateNumberOfMessagesVisible"
	age     = "ApproximateAgeOfOldestMessage"
	sent    = "NumberOfMessagesSent"
	deleted = "NumberOfMessagesDeleted"
)

// Numbers say how a queue has been doing. The histories have nil for steps
// without a number, oldest first.
type Numbers struct {
	// Age of the oldest message in seconds, nil if it is not known.
	Age   *float64   `json:"age"`
	Ready []*float64 `json:"ready"`
}

// Activity is all numbers of a queue.
type Activity struct {
	Numbers
	Ages    []*float64 `json:"ages"` // seconds
	Sent    []*float64 `json:"sent"`
	Deleted []*float64 `json:"deleted"`
	// DeadLetters are the messages in its dead-letter queue, if it has one.
	DeadLetters []*float64 `json:"deadLetters"`
	Start       time.Time  `json:"start"`
	Step        int        `json:"step"` // seconds
}

type query struct{ queue, metric, statistic string }

// Numbers returns the numbers of queues by name. AWS charges for every queue, so
// do not ask more often than needed.
func (s *Service) Numbers(ctx context.Context, stageID string, queues []string) (map[string]Numbers, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	var queries []query
	for _, queue := range queues {
		queries = append(queries, query{queue, ready, "Maximum"}, query{queue, age, "Maximum"})
	}
	answers, err := histories(ctx, c.metrics, latestStart(), queries)
	if err != nil {
		return nil, err
	}
	numbers := map[string]Numbers{}
	for i, queue := range queues {
		numbers[queue] = Numbers{Ready: answers[2*i], Age: latest(answers[2*i+1])}
	}
	return numbers, nil
}

// Activity returns all numbers of a queue. deadLetter is the name of its
// dead-letter queue, or empty.
func (s *Service) Activity(ctx context.Context, stageID, queue, deadLetter string) (Activity, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Activity{}, err
	}
	queries := []query{{queue, ready, "Maximum"}, {queue, age, "Maximum"}, {queue, sent, "Sum"}, {queue, deleted, "Sum"}}
	if deadLetter != "" {
		queries = append(queries, query{deadLetter, ready, "Maximum"})
	}
	start := latestStart()
	answers, err := histories(ctx, c.metrics, start, queries)
	if err != nil {
		return Activity{}, err
	}
	a := Activity{
		Numbers: Numbers{Ready: answers[0], Age: latest(answers[1])}, Ages: answers[1], Sent: answers[2], Deleted: answers[3],
		Start: start, Step: int(step.Seconds()),
	}
	if deadLetter != "" {
		a.DeadLetters = answers[4]
	}
	return a, nil
}

func latestStart() time.Time { return time.Now().Truncate(step).Add(-history) }

func histories(ctx context.Context, client metrics.API, start time.Time, queries []query) ([][]*float64, error) {
	all := make([]metrics.Query, len(queries))
	for i, q := range queries {
		all[i] = metrics.Query{
			Namespace: "AWS/SQS", Metric: q.metric, Statistic: q.statistic, Period: step,
			Dimensions: []types.Dimension{metrics.Dimension("QueueName", q.queue)},
		}
	}
	answers, err := metrics.Read(ctx, client, start, start.Add(history), all)
	if err != nil {
		return nil, err
	}
	found := make([][]*float64, len(queries))
	for i, points := range answers {
		found[i] = make([]*float64, history/step)
		for _, p := range points {
			if k := int(p.At.Sub(start) / step); k >= 0 && k < len(found[i]) {
				found[i][k] = &p.Value
			}
		}
	}
	return found, nil
}

// latest returns the last number of a history, unless it is too old.
func latest(history []*float64) *float64 {
	for i := len(history) - 1; i >= len(history)-recent; i-- {
		if history[i] != nil {
			return history[i]
		}
	}
	return nil
}
