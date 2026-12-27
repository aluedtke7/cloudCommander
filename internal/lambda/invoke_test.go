package lambda

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsmiddleware "github.com/aws/aws-sdk-go-v2/aws/middleware"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

func (f *fakeAWS) Invoke(ctx context.Context, in *lambda.InvokeInput, options ...func(*lambda.Options)) (*lambda.InvokeOutput, error) {
	var o lambda.Options
	for _, set := range options {
		set(&o)
	}
	f.invoked, f.attempts = append(f.invoked, in), o.Retryer.MaxAttempts()
	if f.block != nil {
		<-f.block
	}
	return f.output, errors.Join(ctx.Err(), f.denied["Invoke"])
}

func output(payload, log string) *lambda.InvokeOutput {
	out := &lambda.InvokeOutput{Payload: []byte(payload), LogResult: aws.String(base64.StdEncoding.EncodeToString([]byte(log)))}
	awsmiddleware.SetRequestIDMetadata(&out.ResultMetadata, "id-1")
	return out
}

const textTail = "done\nEND RequestId: id-1\nREPORT RequestId: id-1\tDuration: 12.5 ms\tBilled Duration: 13 ms\tMemory Size: 512 MB\tMax Memory Used: 80 MB\tInit Duration: 200.5 ms\t\n"

func TestInvoke(t *testing.T) {
	jsonTail := `{"type":"platform.report","record":{"requestId":"id-1","status":"success","metrics":{"durationMs":3,"maxMemoryUsedMB":70}}}`
	for name, test := range map[string]struct {
		log    string
		report *Report
	}{
		"text":      {textTail, &Report{Duration: 12.5, Init: 200.5, MemoryUsed: 80}},
		"JSON":      {jsonTail, &Report{Duration: 3, MemoryUsed: 70}},
		"no report": {"done", nil},
	} {
		s, f := newFixture(t)
		f.output = output(`{"ok":true}`, test.log)
		id, err := s.Invoke(t.Context(), "dev", "orders", `{"order": 1}`, "orders")
		if err != nil {
			t.Fatal(err)
		}
		answer, err := s.Answer(t.Context(), id)
		if err != nil || answer == nil {
			t.Fatalf("%s: Answer = %v, %v", name, answer, err)
		}
		if answer.RequestID != "id-1" || answer.Payload != `{"ok":true}` || answer.Failed || answer.Started.IsZero() || answer.Stopped.Before(answer.Started) {
			t.Errorf("%s: Answer = %+v", name, answer)
		}
		if (answer.Report == nil) != (test.report == nil) || answer.Report != nil && *answer.Report != *test.report {
			t.Errorf("%s: report = %+v, want %+v", name, answer.Report, test.report)
		}
		in := f.invoked[0]
		if *in.FunctionName != "orders" || string(in.Payload) != `{"order": 1}` || in.LogType != types.LogTypeTail || f.attempts != 1 {
			t.Errorf("%s: Invoke(%+v) with %d attempts", name, in, f.attempts)
		}
		if _, err := s.Answer(t.Context(), id); !errors.Is(err, errNoInvoke) {
			t.Errorf("%s: the answer is kept, error %v", name, err)
		}
	}
}

func TestInvokeRefuses(t *testing.T) {
	s, f := newFixture(t)
	for name, call := range map[string]struct {
		stage, event, typed string
		want                error
	}{
		"no JSON":       {"dev", "{", "orders", errNoJSON},
		"empty event":   {"dev", "", "orders", errNoJSON},
		"not confirmed": {"dev", "{}", "order", errNotAllowed},
		"not signed in": {"prod", "{}", "orders", nil},
	} {
		if _, err := s.Invoke(t.Context(), call.stage, "orders", call.event, call.typed); err == nil || call.want != nil && !errors.Is(err, call.want) {
			t.Errorf("%s: error %v, want %v", name, err, call.want)
		}
	}
	if len(f.invoked) != 0 || len(s.running) != 0 {
		t.Errorf("%d functions invoked, %d running", len(f.invoked), len(s.running))
	}
}

func TestInvokeReportsErrors(t *testing.T) {
	s, f := newFixture(t)
	f.output = output(`{"errorMessage":"no stock"}`, "")
	f.output.FunctionError = aws.String("Unhandled")
	id, _ := s.Invoke(t.Context(), "dev", "orders", "{}", "orders")
	if answer, err := s.Answer(t.Context(), id); err != nil || !answer.Failed || answer.Payload != `{"errorMessage":"no stock"}` {
		t.Errorf("Answer = %+v, %v", answer, err)
	}
	f.denied["Invoke"] = errors.New("denied")
	id, _ = s.Invoke(t.Context(), "dev", "orders", "{}", "orders")
	if answer, err := s.Answer(t.Context(), id); !errors.Is(err, f.denied["Invoke"]) || answer != nil {
		t.Errorf("Answer = %+v, %v, want an error", answer, err)
	}
}

func TestInvokeGoesOnWithoutTheWindow(t *testing.T) {
	s, f := newFixture(t)
	synctest.Test(t, func(t *testing.T) {
		f.output, f.block = output("null", textTail), make(chan struct{})
		window, closeWindow := context.WithCancel(t.Context())
		id, err := s.Invoke(window, "dev", "orders", "{}", "orders")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := func() (*Answer, error) { closeWindow(); return s.Answer(window, id) }(); !errors.Is(err, context.Canceled) {
			t.Errorf("error %v, want that of the window", err)
		}
		// The function is still running after some time.
		begin := time.Now()
		if answer, err := s.Answer(t.Context(), id); answer != nil || err != nil || time.Since(begin) != answerWait {
			t.Errorf("Answer = %v, %v after %v", answer, err, time.Since(begin))
		}
		close(f.block)
		if answer, err := s.Answer(t.Context(), id); err != nil || answer == nil || answer.Payload != "null" {
			t.Errorf("Answer = %v, %v", answer, err)
		}
	})
}
