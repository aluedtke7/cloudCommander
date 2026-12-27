package stepfunctions

import (
	"slices"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
)

const (
	functionARN = "arn:aws:lambda:eu-central-1:111122223333:function:orders"
	requestID   = "5d02a1b0-7a13-4c5e-9f00-0123456789ab"
	lambdaState = `"Type":"Task","Resource":"arn:aws:states:::lambda:invoke","Parameters":{"FunctionName":"` + functionARN + `:live"}`
)

func (l *log) invoke(previous int64, action, parameters string) int64 {
	id := l.schedule(previous, "lambda", action)
	l.events[id-1].TaskScheduledEventDetails.Parameters = &parameters
	return id
}

func at(event int64) time.Time { return start.Add(time.Duration(event) * time.Second) }

func TestInvocations(t *testing.T) {
	const (
		sync     = `{"FunctionName":"` + functionARN + `:live","Payload":{}}`
		response = `{"ExecutedVersion":"42","Payload":{},"SdkResponseMetadata":{"RequestId":"` + requestID + `"}}`
	)
	tests := map[string]struct {
		history func(l *log, entered int64)
		status  types.ExecutionStatus
		want    []Invocation
	}{
		"succeeded": {
			func(l *log, id int64) { l.exit(l.succeed(l.invoke(id, "invoke", sync), response), "Task", "Work") },
			types.ExecutionStatusSucceeded,
			[]Invocation{{Function: functionARN, RequestID: requestID, State: TaskSucceeded, Started: at(2), Stopped: aws.Time(at(3))}},
		},
		"asynchronous": {
			func(l *log, id int64) {
				l.succeed(l.invoke(id, "invoke", `{"FunctionName":"orders","InvocationType":"Event"}`), response)
			},
			types.ExecutionStatusSucceeded,
			[]Invocation{{Function: "orders", RequestID: requestID, State: TaskStarted, Started: at(2)}},
		},
		"refused": {
			func(l *log, id int64) {
				l.fail(l.invoke(id, "invoke", `{"FunctionName":"orders","InvocationType":"Event"}`), "Rate Exceeded")
			},
			types.ExecutionStatusFailed,
			[]Invocation{{Function: "orders", State: TaskFailed, Started: at(2), Stopped: aws.Time(at(3))}},
		},
		"waits for a token": { // the invocation ends long before the step
			func(l *log, id int64) {
				l.fail(l.submit(l.invoke(id, "invoke.waitForTaskToken", sync), response), "the token was not used")
			},
			types.ExecutionStatusFailed,
			[]Invocation{{Function: functionARN, RequestID: requestID, State: TaskSucceeded, Started: at(2), Stopped: aws.Time(at(3))}},
		},
		"failed twice": {
			func(l *log, id int64) {
				id = l.fail(l.invoke(id, "invoke", sync), `{"errorMessage":"no address","errorType":"ValueError","requestId":"`+requestID+`"}`)
				l.fail(l.invoke(id, "invoke", sync), `{"errorMessage":"no address","errorType":"Error","trace":[]}`)
			},
			types.ExecutionStatusFailed,
			[]Invocation{
				{Function: functionARN, RequestID: requestID, State: TaskFailed, Started: at(2), Stopped: aws.Time(at(3))},
				{Function: functionARN, State: TaskFailed, Started: at(4), Stopped: aws.Time(at(5))},
			},
		},
		"aborted": {
			func(l *log, id int64) { l.invoke(id, "invoke", sync) },
			types.ExecutionStatusAborted,
			[]Invocation{{Function: functionARN, State: TaskAborted, Started: at(2)}},
		},
		"running": {
			func(l *log, id int64) { l.invoke(id, "invoke", sync) },
			types.ExecutionStatusRunning,
			[]Invocation{{Function: functionARN, State: TaskRunning, Started: at(2)}},
		},
		"by its ARN": {
			func(l *log, id int64) {
				id = l.add(id, types.HistoryEventTypeLambdaFunctionScheduled, func(e *types.HistoryEvent) {
					e.LambdaFunctionScheduledEventDetails = &types.LambdaFunctionScheduledEventDetails{Resource: aws.String(functionARN)}
				})
				l.add(id, types.HistoryEventTypeLambdaFunctionSucceeded, nil)
			},
			types.ExecutionStatusSucceeded,
			[]Invocation{{Function: functionARN, State: TaskSucceeded, Started: at(2), Stopped: aws.Time(at(3))}},
		},
		"another action": {
			func(l *log, id int64) { l.succeed(l.invoke(id, "getFunction", sync), response) },
			types.ExecutionStatusSucceeded, []Invocation{},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.aws.definitions[machineARN] = `{"StartAt":"Work","States":{"Work":{` + lambdaState + `,"End":true}}}`
			l := &log{}
			tt.history(l, l.enter(0, "Task", "Work"))
			_, steps := f.detail(t, f.run(runARN+"1", tt.status, l))
			same := func(a, b Invocation) bool {
				sameEnd := (a.Stopped == nil) == (b.Stopped == nil) && (a.Stopped == nil || a.Stopped.Equal(*b.Stopped))
				a.Stopped, b.Stopped = nil, nil
				return sameEnd && a == b
			}
			if got := steps["Work"].Invocations; got == nil || !slices.EqualFunc(got, tt.want, same) {
				t.Errorf("invocations %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestRequestIDOfAnError(t *testing.T) {
	for cause, want := range map[string]string{
		`{"errorMessage":"2026-12-27T14:30:45.123Z ` + requestID + ` Task timed out after 30.00 seconds"}`:      requestID,
		`{"errorMessage":"RequestId: ` + requestID + ` Error: Runtime exited","errorType":"Runtime.ExitError"}`: requestID,
		// This one belongs to another service that the function has called.
		`{"errorMessage":"DynamoDB said no (RequestId: ` + requestID + `)","errorType":"Error"}`: "",
		"not JSON": "",
	} {
		if got := failedRequestID(cause); got != want {
			t.Errorf("failedRequestID(%s) = %q, want %q", cause, got, want)
		}
	}
}

func TestFunctionName(t *testing.T) {
	for from, want := range map[string]string{
		functionARN: functionARN, functionARN + ":live": functionARN, functionARN + ":$LATEST": functionARN,
		"orders": "orders", "orders:42": "orders", "111122223333:function:orders:live": "111122223333:function:orders", "": "",
	} {
		if got := unqualified(from); got != want {
			t.Errorf("unqualified(%q) = %q, want %q", from, got, want)
		}
	}
}

func TestOriginOfAnInvocation(t *testing.T) {
	f := newFixture(t)
	f.aws.definitions["a"] = `{"StartAt":"P","States":{"P":{"Type":"Pass","End":true}}}`
	f.aws.definitions["z"] = `{"StartAt":"Work","States":{"Work":{` + lambdaState + `,"End":true}}}`
	l := &log{}
	l.succeed(l.invoke(l.enter(0, "Task", "Work"), "invoke", `{"FunctionName":"orders"}`), `{"SdkResponseMetadata":{"RequestId":"`+requestID+`"}}`)
	arn := runARN + "1"
	f.aws.histories[arn] = l
	f.aws.list = []types.ExecutionListItem{{ExecutionArn: &arn, Status: types.ExecutionStatusSucceeded, StartDate: &start, StopDate: aws.Time(start.Add(time.Hour))}}

	got, err := f.FindOrigin(t.Context(), "dev", requestID, at(2))
	want := Origin{arn, "Work"}
	if err != nil || got.Origin != want {
		t.Errorf("found %+v, %v, want %+v", got, err, want)
	}
	if known := f.Origins("dev", []string{requestID}); known[requestID] != want {
		t.Errorf("origins %v, want %v", known, want)
	}
}

func TestCallers(t *testing.T) {
	f := newFixture(t)
	f.aws.definitions["a"] = `{"StartAt":"Each","States":{"Each":{"Type":"Map","End":true,"ItemProcessor":{"StartAt":"Work","States":{
		"Work":{` + lambdaState + `,"Next":"Again"},"Again":{` + lambdaState + `,"Next":"Old"},"Old":{"Type":"Task","Resource":"arn:aws:lambda:eu-central-1:111122223333:function:old","End":true}}}}}}`
	f.aws.definitions["z"] = `{"StartAt":"New","States":{
		"New":{"Type":"Task","Resource":"arn:aws:states:::lambda:invoke","Arguments":{"FunctionName":"orders"},"Next":"Any"},
		"Any":{"Type":"Task","Resource":"arn:aws:states:::lambda:invoke","Parameters":{"FunctionName.$":"$.name"},"End":true}}}`
	got, err := f.Callers(t.Context(), "dev")
	if err != nil || !got.Complete {
		t.Fatalf("Callers = %+v, %v", got, err)
	}
	want := []Caller{{functionARN, "a"}, {"arn:aws:lambda:eu-central-1:111122223333:function:old", "a"}, {"orders", "z"}}
	if !slices.Equal(got.Callers, want) {
		t.Errorf("callers %+v, want %+v", got.Callers, want)
	}
	delete(f.aws.definitions, "a")
	delete(f.flows, "a")
	if got, err = f.Callers(t.Context(), "dev"); err != nil || got.Complete || len(got.Callers) != 1 {
		t.Errorf("Callers = %+v, %v next to an unreadable state machine", got, err)
	}
}
