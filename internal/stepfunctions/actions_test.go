package stepfunctions

import (
	"errors"
	"regexp"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
)

const (
	exportARN    = "arn:aws:states:eu-central-1:111122223333:stateMachine:export"
	exportRunARN = "arn:aws:states:eu-central-1:111122223333:execution:export:run-1"
	batchARN     = "arn:aws:states:eu-central-1:111122223333:execution:export/batches:run-2"
)

func TestStart(t *testing.T) {
	f := newFixture(t)
	for range 2 {
		if arn, err := f.Start(t.Context(), "dev", exportARN, `{"day":1}`, "export"); err != nil || arn != "started" {
			t.Fatalf("Start = %q, %v", arn, err)
		}
	}
	first, second := f.aws.started[0], f.aws.started[1]
	if aws.ToString(first.StateMachineArn) != exportARN || aws.ToString(first.Input) != `{"day":1}` {
		t.Errorf("StartExecution(%+v)", first)
	}
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuid.MatchString(aws.ToString(first.Name)) || *first.Name == aws.ToString(second.Name) {
		t.Errorf("names %q and %q", aws.ToString(first.Name), aws.ToString(second.Name))
	}
}

func TestStartRefuses(t *testing.T) {
	f := newFixture(t)
	for name, call := range map[string][2]string{"no JSON": {"{", "export"}, "empty input": {"", "export"}, "not confirmed": {"{}", "expor"}} {
		if _, err := f.Start(t.Context(), "dev", exportARN, call[0], call[1]); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(f.aws.started) != 0 {
		t.Errorf("%d executions started", len(f.aws.started))
	}
}

func TestStopAndRedrive(t *testing.T) {
	f := newFixture(t)
	for _, arn := range []string{exportRunARN, batchARN} {
		if f.Stop(t.Context(), "dev", arn, "") == nil || f.Redrive(t.Context(), "dev", arn, "") == nil {
			t.Error("a change without a confirmation")
		}
		// The child of a Map Run is confirmed with the name of the state machine too.
		if err := errors.Join(f.Stop(t.Context(), "dev", arn, "export"), f.Redrive(t.Context(), "dev", arn, "export")); err != nil {
			t.Error(err)
		}
	}
	if want := []string{exportRunARN, batchARN}; !slices.Equal(f.aws.stopped, want) || !slices.Equal(f.aws.redriven, want) {
		t.Errorf("stopped %v, redriven %v", f.aws.stopped, f.aws.redriven)
	}
	f.aws.err = errors.New("denied")
	if f.Stop(t.Context(), "dev", exportRunARN, "export") == nil || f.Redrive(t.Context(), "dev", exportRunARN, "export") == nil {
		t.Error("an error of AWS is lost")
	}
}

func TestRedriveForgetsTheHistory(t *testing.T) {
	f := newFixture(t)
	f.remember("dev", exportRunARN, []types.HistoryEvent{{Type: types.HistoryEventTypeExecutionFailed}})
	f.remember("prod", exportRunARN, []types.HistoryEvent{{Type: types.HistoryEventTypeExecutionFailed}})
	if err := f.Redrive(t.Context(), "dev", exportRunARN, "export"); err != nil {
		t.Fatal(err)
	}
	if len(f.histories) != 1 || f.histories[0].stageID != "prod" {
		t.Errorf("histories = %+v", f.histories)
	}
}
