package lambda

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	logtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

// Call is an invocation as seen by the caller.
type Call struct {
	Function string `json:"function"` // name or ARN
	// RequestID may be empty.
	RequestID string    `json:"requestId"`
	Started   time.Time `json:"started"`
	// Stopped is nil if the caller has got no answer.
	Stopped *time.Time `json:"stopped"`
	Failed  bool       `json:"failed"`
}

// FoundInvocation is the result of looking for the invocation behind a call.
type FoundInvocation struct {
	Function Function `json:"function"`
	// Invocation is nil if it was not found, or is not certain.
	Invocation *Invocation `json:"invocation"`
	// Candidates is how many invocations it may be.
	Candidates int `json:"candidates"`
	// Missing is true if the log group does not exist.
	Missing bool `json:"missing"`
}

const (
	// callTolerance is how far the times of the caller and of the log may differ.
	callTolerance = 2 * time.Second
	// logDelay is how long CloudWatch may take to deliver a log. Before that, an
	// invocation may only seem to be the only one.
	logDelay = 30 * time.Second
	// longestCall is how much later an invocation can end that nobody waits for.
	longestCall = time.Hour
)

// FindInvocation looks for the invocation that belongs to a call. Without its
// ID, it must be the only one at that time.
func (s *Service) FindInvocation(ctx context.Context, stageID string, call Call) (FoundInvocation, error) {
	c, err := s.client(stageID)
	if err != nil {
		return FoundInvocation{}, err
	}
	config, err := c.lambda.GetFunctionConfiguration(ctx, &lambda.GetFunctionConfigurationInput{FunctionName: &call.Function})
	if err != nil {
		return FoundInvocation{}, err
	}
	function := configured(config)
	found := FoundInvocation{Function: function}
	if call.RequestID != "" {
		asJSON := config.LoggingConfig != nil && config.LoggingConfig.LogFormat == types.LogFormatJson
		found.Invocation, err = findByID(ctx, c.logs, function.LogGroup, call, asJSON)
		var missing *logtypes.ResourceNotFoundException
		if errors.As(err, &missing) {
			found.Missing = true
			return found, nil
		}
		if err != nil {
			return FoundInvocation{}, err
		}
	}
	if call.RequestID == "" && call.Stopped != nil && time.Since(*call.Stopped) > logDelay {
		since, before := call.Started.Add(-callTolerance), call.Stopped.Add(callTolerance)
		page, err := s.findInvocations(ctx, c.logs, function.Name, function.LogGroup, since, before, s.eventPages)
		if err != nil {
			return FoundInvocation{}, err
		}
		found.Missing = page.Missing
		candidates := call.candidates(page.Invocations)
		if found.Candidates = len(candidates); len(candidates) == 1 && page.Before == nil {
			found.Invocation = &candidates[0]
		}
	}
	if found.Invocation != nil {
		found.Candidates = 1
		if call.Failed && found.Invocation.Outcome == OutcomeEnded {
			found.Invocation.Outcome = OutcomeFailed // the log does not always tell
		}
	}
	return found, nil
}

// findByID returns the first invocation with the ID, or nil. AWS repeats some
// that fail.
func findByID(ctx context.Context, client logsAPI, group string, call Call, asJSON bool) (*Invocation, error) {
	pattern := fmt.Sprintf("%q", "REPORT RequestId: "+call.RequestID)
	if asJSON {
		pattern = fmt.Sprintf(`{ $.type = "platform.report" && $.record.requestId = %q }`, call.RequestID)
	}
	until := call.Started.Add(longestCall)
	if call.Stopped != nil {
		until = call.Stopped.Add(time.Minute) // extensions may delay the report
	}
	pages := cloudwatchlogs.NewFilterLogEventsPaginator(client, &cloudwatchlogs.FilterLogEventsInput{
		LogGroupName: &group, FilterPattern: &pattern, StartFromHead: aws.Bool(true),
		StartTime: aws.Int64(call.Started.Add(-callTolerance).UnixMilli()), EndTime: aws.Int64(until.UnixMilli()),
	})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, i := range slices.Backward(invocations(page.Events, time.Time{}, until.Add(time.Second))) {
			if i.RequestID == call.RequestID {
				return &i, nil
			}
		}
	}
	return nil, nil
}

// candidates returns the invocations that fit into the time of the call. If it
// has failed and some of them have as well, it is one of those.
func (c Call) candidates(all []Invocation) []Invocation {
	fitting := slices.DeleteFunc(slices.Clone(all), func(i Invocation) bool {
		return i.Started.Before(c.Started.Add(-callTolerance)) || i.Ended.Sub(*c.Stopped).Abs() > callTolerance
	})
	failed := slices.DeleteFunc(slices.Clone(fitting), func(i Invocation) bool { return i.Outcome == OutcomeEnded })
	if c.Failed && len(failed) > 0 {
		return failed
	}
	return fitting
}
