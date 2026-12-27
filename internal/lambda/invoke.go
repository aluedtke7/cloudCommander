package lambda

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsmiddleware "github.com/aws/aws-sdk-go-v2/aws/middleware"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

// answerWait is how long a call of Answer takes at most. A request of a window
// should not stay open for the 15 minutes a function may run.
const answerWait = 20 * time.Second

var (
	errNoJSON   = errors.New("the event is no JSON")
	errNoInvoke = errors.New("the answer of this invocation is not known any more")
)

// Answer is what a function has returned to the app.
type Answer struct {
	RequestID string `json:"requestId"`
	// Payload is JSON: the response, or a description of the error.
	Payload string `json:"payload"`
	// Failed is true if the function has ended with an error.
	Failed bool `json:"failed"`
	// Report is nil if Lambda has sent none.
	Report  *Report   `json:"report"`
	Started time.Time `json:"started"`
	Stopped time.Time `json:"stopped"`
}

// Report is what an invocation has needed. Durations are in milliseconds.
type Report struct {
	Duration   float64 `json:"duration"`
	Init       float64 `json:"init"`       // 0 without a cold start
	MemoryUsed int     `json:"memoryUsed"` // MB
}

// invoking is an invocation whose answer nobody has fetched yet.
type invoking struct {
	done   chan struct{} // closed once the fields below are set
	answer Answer
	err    error
}

// Invoke runs the current code of a function with an event and returns an ID
// for [Service.Answer]. The invocation goes on if the window that has asked for
// it is closed. As with all changes, typed is what the user has typed to
// confirm it.
func (s *Service) Invoke(ctx context.Context, stageID, function, event, typed string) (string, error) {
	if !json.Valid([]byte(event)) {
		return "", errNoJSON
	}
	if err := s.allow(stageID, function, typed); err != nil {
		return "", err
	}
	c, err := s.client(stageID)
	if err != nil {
		return "", err
	}
	run := &invoking{done: make(chan struct{})}
	id := rand.Text()
	s.mu.Lock()
	s.running[id] = run
	s.mu.Unlock()
	go func() {
		defer close(run.done)
		run.answer, run.err = invoke(context.WithoutCancel(ctx), c.lambda, function, event)
	}()
	return id, nil
}

// Answer returns the answer to an invocation once, or nil if the function is
// still running.
func (s *Service) Answer(ctx context.Context, id string) (*Answer, error) {
	s.mu.Lock()
	run := s.running[id]
	s.mu.Unlock()
	if run == nil {
		return nil, errNoInvoke
	}
	select {
	case <-run.done:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(answerWait):
		return nil, nil
	}
	s.mu.Lock()
	delete(s.running, id)
	s.mu.Unlock()
	if run.err != nil {
		return nil, run.err
	}
	return &run.answer, nil
}

// invoke waits for the answer of a function.
func invoke(ctx context.Context, client lambdaAPI, function, event string) (Answer, error) {
	started := time.Now()
	out, err := client.Invoke(ctx, &lambda.InvokeInput{
		FunctionName: &function, Payload: []byte(event), LogType: types.LogTypeTail,
	}, func(o *lambda.Options) {
		// Repeating a request whose answer got lost would run the function twice.
		o.Retryer = aws.NopRetryer{}
	})
	if err != nil {
		return Answer{}, err
	}
	id, _ := awsmiddleware.GetRequestIDMetadata(out.ResultMetadata)
	return Answer{
		RequestID: id, Payload: string(out.Payload), Failed: out.FunctionError != nil,
		Report: lastReport(aws.ToString(out.LogResult)), Started: started, Stopped: time.Now(),
	}, nil
}

// lastReport finds the report in the encoded end of a log.
func lastReport(encoded string) *Report {
	log, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	var report *Report
	for line := range strings.Lines(string(log)) {
		if i, ok := parseReport(strings.TrimSpace(line)); ok {
			report = &Report{Duration: i.Duration, Init: i.Init, MemoryUsed: i.MemoryUsed}
		}
	}
	return report
}
