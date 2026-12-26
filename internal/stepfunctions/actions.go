package stepfunctions

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn"
)

// stopCause tells others why an execution has ended.
const stopCause = "Stopped with cloudCommander"

var errNoJSON = errors.New("the input is no JSON")

// Start starts a state machine and returns the ARN of the execution. As with
// all changes, typed is what the user has typed to confirm it. That is the name
// of the state machine, because executions are named after a random ID.
func (s *Service) Start(ctx context.Context, stageID, stateMachine, input, typed string) (string, error) {
	if !json.Valid([]byte(input)) {
		return "", errNoJSON
	}
	client, err := s.changing(stageID, stateMachine, typed)
	if err != nil {
		return "", err
	}
	// With a name, AWS starts it only once, even if the SDK repeats the request.
	name := newID()
	out, err := client.StartExecution(ctx, &sfn.StartExecutionInput{StateMachineArn: &stateMachine, Input: &input, Name: &name})
	if err != nil {
		return "", err
	}
	return aws.ToString(out.ExecutionArn), nil
}

// Stop ends a running execution.
func (s *Service) Stop(ctx context.Context, stageID, execution, typed string) error {
	client, err := s.changing(stageID, stateMachineOf(execution), typed)
	if err != nil {
		return err
	}
	_, err = client.StopExecution(ctx, &sfn.StopExecutionInput{ExecutionArn: &execution, Cause: aws.String(stopCause)})
	return err
}

// Redrive continues an execution from the steps that failed.
func (s *Service) Redrive(ctx context.Context, stageID, execution, typed string) error {
	client, err := s.changing(stageID, stateMachineOf(execution), typed)
	if err != nil {
		return err
	}
	if _, err := client.RedriveExecution(ctx, &sfn.RedriveExecutionInput{ExecutionArn: &execution}); err != nil {
		return err
	}
	// It had ended, so its history counted as complete.
	s.mu.Lock()
	defer s.mu.Unlock()
	s.histories = slices.DeleteFunc(s.histories, func(c cachedHistory) bool { return c.of(stageID, execution) })
	return nil
}

// changing returns the client for a change, if the stage allows it.
func (s *Service) changing(stageID, stateMachine, typed string) (api, error) {
	name := stateMachine[strings.LastIndex(stateMachine, ":")+1:]
	if err := s.allow(stageID, name, typed); err != nil {
		return nil, err
	}
	return s.client(stageID)
}

// newID returns a random UUID, like those AWS names executions after.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
