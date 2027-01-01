package apigateway

import (
	"errors"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
)

// timelineOf has a value for some steps and nil for the others.
func timelineOf(values map[int]float64) []*float64 {
	all := make([]*float64, history/step)
	for i, v := range values {
		all[i] = &v
	}
	return all
}

func TestNumbers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _, _, f := newFixture(t)
		time.Sleep(3*time.Hour + 7*time.Minute)
		start := time.Now().Truncate(5 * time.Minute).Add(-3 * time.Hour)
		points := func(values ...float64) (all []metrics.Point) {
			for i, v := range values {
				all = append(all, metrics.Point{At: start.Add(time.Duration(i) * 5 * time.Minute), Value: v})
			}
			return all
		}
		const space = "AWS/ApiGateway "
		f.points = map[string][]metrics.Point{
			space + "Count SampleCount 5m0s ApiName=shp Stage=live":                              points(10, 20),
			space + "4XXError Sum 5m0s ApiName=shp Stage=live":                                   points(1),
			space + "5XXError Sum 5m0s ApiName=shp Stage=live":                                   points(0, 3),
			space + "Latency p95 3h0m0s ApiName=shp Stage=live":                                  points(200, 240),
			space + "Latency p95 5m0s ApiName=shp Stage=live":                                    points(90, 240),
			space + "Count Sum 5m0s ApiId=h1 Stage=$default":                                     points(7),
			space + "5xx Sum 5m0s ApiId=h1 Stage=$default":                                       points(2),
			space + "MessageCount Sum 5m0s ApiId=w1 Stage=live":                                  points(5),
			space + "IntegrationError Sum 5m0s ApiId=w1 Stage=live":                              points(1, 1),
			space + "ExecutionError Sum 5m0s ApiId=w1 Stage=live":                                points(2),
			space + "IntegrationLatency p95 3h0m0s ApiId=w1 Stage=live":                          points(41),
			space + "Count SampleCount 5m0s ApiName=shp Stage=live Method=POST Resource=/orders": points(6, 1),
			space + "5XXError Sum 5m0s ApiName=shp Stage=live Method=POST Resource=/orders":      points(4),
			space + "Latency p95 3h0m0s ApiName=shp Stage=live Method=POST Resource=/orders":     points(3000),
		}
		rest := StageName{API{"r1", "shöp", REST}, "live"}
		none := timelineOf(nil)
		want := []Numbers{
			{timelineOf(map[int]float64{0: 10, 1: 20}), timelineOf(map[int]float64{0: 1}), timelineOf(map[int]float64{0: 0, 1: 3}), aws.Float64(240)},
			{timelineOf(map[int]float64{0: 7}), none, timelineOf(map[int]float64{0: 2}), nil},
			{timelineOf(map[int]float64{0: 5}), none, timelineOf(map[int]float64{0: 3, 1: 1}), aws.Float64(41)},
		}
		got, err := s.Numbers(t.Context(), "dev", []StageName{rest, {API{"h1", "admin", HTTP}, "$default"}, {API{"w1", "tracking", WebSocket}, "live"}})
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Numbers = %+v, %v, want %+v", got, err, want)
		}

		activity, err := s.Activity(t.Context(), "dev", rest)
		if wanted := (Activity{want[0], timelineOf(map[int]float64{0: 90, 1: 240}), start, 300}); err != nil || !reflect.DeepEqual(activity, wanted) {
			t.Errorf("Activity = %+v, %v, want %+v", activity, err, wanted)
		}

		routes, err := s.RouteNumbers(t.Context(), "dev", rest, []RouteName{{"", "$default"}, {"POST", "/orders"}, {"GET", "/orders"}})
		if wanted := []RouteNumbers{{}, {aws.Float64(7), aws.Float64(4), aws.Float64(3000)}, {}}; err != nil || !reflect.DeepEqual(routes, wanted) {
			t.Errorf("RouteNumbers = %+v, %v, want %+v", routes, err, wanted)
		}

		f.denied["GetMetricData"] = errDenied
		if _, err := s.Numbers(t.Context(), "dev", []StageName{rest}); !errors.Is(err, errDenied) {
			t.Errorf("Numbers without permission: %v", err)
		}
		if _, err := s.Activity(t.Context(), "dev", rest); !errors.Is(err, errDenied) {
			t.Errorf("Activity without permission: %v", err)
		}
		if _, err := s.RouteNumbers(t.Context(), "dev", rest, []RouteName{{"GET", "/"}}); !errors.Is(err, errDenied) {
			t.Errorf("RouteNumbers without permission: %v", err)
		}
	})
}

func TestNameInCloudWatch(t *testing.T) {
	for name, want := range map[string]string{"shop": "shop", "shöp": "shp", "商店": "r1"} {
		if got := metricName(API{"r1", name, REST}); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
