package stepfunctions

import (
	"strconv"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
)

const taskPrefix = "arn:aws:ecs:eu-central-1:111122223333:task/main/"

func TestOriginIsLearned(t *testing.T) {
	f := newFixture(t)
	l := &log{}
	l.ecs(0, "Work", "t1")
	e := f.run(runARN+"1", types.ExecutionStatusRunning, l)
	if got := f.Origins("dev", []string{taskPrefix + "t1"}); len(got) != 0 {
		t.Errorf("origins = %v before reading anything", got)
	}
	f.tasks(t, e)
	want := Origin{Execution: e.ARN, Step: "Work"}
	if got := f.Origins("dev", []string{taskPrefix + "t1", taskPrefix + "t2"}); len(got) != 1 || got[taskPrefix+"t1"] != want {
		t.Errorf("origins = %v, want %v", got, want)
	}
	if got := f.Origins("prod", []string{taskPrefix + "t1"}); len(got) != 0 {
		t.Error("another stage got the origin")
	}
}

func TestFindOrigin(t *testing.T) {
	f := newFixture(t)
	// The fake lists the state machines "a" and "z", both with the same executions.
	f.aws.definitions["a"] = `{"StartAt":"P","States":{"P":{"Type":"Pass","End":true}}}`
	f.aws.definitions["z"] = `{"StartAt":"Batches","States":{"Batches":{"Type":"Map","End":true,"ItemProcessor":{
		"ProcessorConfig":{"Mode":"DISTRIBUTED"},"StartAt":"Work","States":{"Work":{` + ecsTaskState + `,"End":true}}}}}}`
	list := func(id string, mapRun *string, begin, end time.Duration, history *log) {
		arn := runARN + id
		from, to := start.Add(begin), start.Add(end)
		f.aws.histories[arn] = history
		f.aws.list = append(f.aws.list, types.ExecutionListItem{
			ExecutionArn: &arn, Status: types.ExecutionStatusSucceeded, StartDate: &from, StopDate: &to, MapRunArn: mapRun,
		})
	}
	mapRun := aws.String("arn:aws:states:eu-central-1:111122223333:mapRun:x/Batches:1")
	parent := &log{}
	parent.add(parent.enter(0, "Map", "Batches"), types.HistoryEventTypeMapRunStarted, func(e *types.HistoryEvent) {
		e.MapRunStartedEventDetails = &types.MapRunStartedEventDetails{MapRunArn: mapRun}
	})
	child := &log{}
	child.ecs(0, "Work", "t1")
	for i := range 30 { // more than the pages that may be searched
		list("later"+strconv.Itoa(i), nil, 2*time.Hour, 3*time.Hour, nil)
	}
	list("parent", nil, 0, time.Hour, parent)
	list("earlier", nil, -2*time.Hour, -time.Hour, nil)
	list("child", mapRun, time.Minute, 10*time.Minute, child)

	got, err := f.FindOrigin(t.Context(), "dev", taskPrefix+"t1", start.Add(2*time.Minute))
	if want := (OriginSearch{Origin{runARN + "child", "Work"}, true}); err != nil || got != want {
		t.Errorf("found %+v, %v, want %+v", got, err, want)
	}
	if got, err = f.FindOrigin(t.Context(), "dev", taskPrefix+"other", start.Add(2*time.Minute)); err != nil || got != (OriginSearch{Complete: true}) {
		t.Errorf("found %+v, %v, want nothing", got, err)
	}
	delete(f.aws.definitions, "a") // comes first, and AWS now answers with an error
	delete(f.flows, "a")
	clear(f.origins)
	if got, err = f.FindOrigin(t.Context(), "dev", taskPrefix+"t1", start.Add(2*time.Minute)); err != nil || got.Origin.Execution != runARN+"child" {
		t.Errorf("found %+v, %v next to an unreadable state machine", got, err)
	}
	if got, err = f.FindOrigin(t.Context(), "dev", taskPrefix+"other", start.Add(2*time.Minute)); err != nil || got.Complete {
		t.Errorf("found %+v, %v, want an incomplete search", got, err)
	}
	if got := f.Origins("dev", []string{taskPrefix + "t1"}); len(got) != 1 {
		t.Error("the search did not remember what it found")
	}
}
