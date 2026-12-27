package lambda

import (
	"time"

	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

// supportEnds has the day AWS stops supporting a runtime. Lambda does not tell,
// these are from its documentation as of 2026-12-27. AWS may postpone the days
// that are still to come.
// https://docs.aws.amazon.com/lambda/latest/dg/lambda-runtimes.html
var supportEnds = map[types.Runtime]string{
	types.RuntimeNodejs:         "2016-08-30",
	types.RuntimeNodejs43:       "2020-03-05",
	types.RuntimeNodejs43edge:   "2020-03-05",
	types.RuntimeNodejs610:      "2019-08-12",
	types.RuntimeNodejs810:      "2020-03-06",
	types.RuntimeNodejs10x:      "2021-07-30",
	types.RuntimeNodejs12x:      "2023-03-31",
	types.RuntimeNodejs14x:      "2023-12-04",
	types.RuntimeNodejs16x:      "2024-06-12",
	types.RuntimeNodejs18x:      "2025-09-01",
	types.RuntimeNodejs20x:      "2026-04-30",
	types.RuntimeNodejs22x:      "2027-05-30",
	types.RuntimeNodejs24x:      "2028-04-30",
	types.RuntimeNodejs26x:      "2029-04-30",
	types.RuntimePython27:       "2021-07-15",
	types.RuntimePython36:       "2022-07-18",
	types.RuntimePython37:       "2023-12-04",
	types.RuntimePython38:       "2024-10-14",
	types.RuntimePython39:       "2025-12-15",
	types.RuntimePython310:      "2026-10-31",
	types.RuntimePython311:      "2027-06-30",
	types.RuntimePython312:      "2028-10-31",
	types.RuntimePython313:      "2029-06-30",
	types.RuntimePython314:      "2029-06-30",
	types.RuntimePython315:      "2029-06-30",
	types.RuntimeJava8:          "2024-01-08",
	types.RuntimeJava8al2:       "2027-06-30",
	types.RuntimeJava8al2023:    "2029-06-30",
	types.RuntimeJava11:         "2027-06-30",
	types.RuntimeJava11al2023:   "2029-06-30",
	types.RuntimeJava17:         "2027-06-30",
	types.RuntimeJava17al2023:   "2029-06-30",
	types.RuntimeJava21:         "2029-06-30",
	types.RuntimeJava25:         "2029-06-30",
	types.RuntimeDotnetcore10:   "2019-06-27",
	types.RuntimeDotnetcore20:   "2019-05-30",
	types.RuntimeDotnetcore21:   "2022-01-05",
	types.RuntimeDotnetcore31:   "2023-04-03",
	types.RuntimeDotnet6:        "2024-12-20",
	types.RuntimeDotnet8:        "2026-11-10",
	types.RuntimeDotnet10:       "2028-11-14",
	types.RuntimeRuby25:         "2021-07-30",
	types.RuntimeRuby27:         "2023-12-07",
	types.RuntimeRuby32:         "2026-03-31",
	types.RuntimeRuby33:         "2027-03-31",
	types.RuntimeRuby34:         "2028-03-31",
	types.RuntimeRuby40:         "2029-03-31",
	types.RuntimeGo1x:           "2024-01-08",
	types.RuntimeProvided:       "2024-01-08",
	types.RuntimeProvidedal2:    "2026-07-31",
	types.RuntimeProvidedal2023: "2029-06-30",
}

func outdated(runtime types.Runtime, now time.Time) bool {
	end, ok := supportEnds[runtime]
	return ok && now.UTC().Format(time.DateOnly) >= end
}
