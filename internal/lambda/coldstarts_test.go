package lambda

import (
	"errors"
	"testing"
	"time"

	logtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	"github.com/aluedtke7/cloudCommander/internal/period"
)

func TestColdStarts(t *testing.T) {
	s, f := newFixture(t)
	const own, other = "2026/12/27/orders[$LATEST]0a", "2026/12/27/stock[$LATEST]0b"
	f.logs = []logtypes.FilteredLogEvent{
		entry(-1000, own, report("too early", "Init Duration: 612.30 ms\t")),
		entry(1000, own, report("cold", "Init Duration: 612.30 ms\t")),
		entry(2000, own, report("warm", "")),
		entry(3000, other, report("other", "Init Duration: 612.30 ms\t")),
		entry(4000, own, "my own Init Duration: 5 ms"),
		entry(5000, own, report("restored", "Restore Duration: 300.10 ms\t")),
		entry(6000, own, `{"type":"platform.report","record":{"requestId":"json","metrics":{"durationMs":1,"initDurationMs":612.3}}}`),
	}
	end := start.Add(time.Minute)
	r := period.Range{From: &start, To: &end}
	count := func(want ColdStarts) {
		t.Helper()
		if got, err := s.ColdStarts(t.Context(), "dev", "orders", "group", r); err != nil || got != want {
			t.Errorf("ColdStarts = %+v, %v, want %+v", got, err, want)
		}
	}
	count(ColdStarts{Count: 3, Complete: true})
	s.coldPages = 1
	count(ColdStarts{Count: 2})

	f.denied["FilterLogEvents"] = &logtypes.ResourceNotFoundException{}
	count(ColdStarts{Complete: true})
	f.denied["FilterLogEvents"] = errNotAllowed
	if _, err := s.ColdStarts(t.Context(), "dev", "orders", "group", r); !errors.Is(err, errNotAllowed) {
		t.Errorf("error %v, want %v", err, errNotAllowed)
	}
}
