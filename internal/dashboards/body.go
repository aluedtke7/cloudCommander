package dashboards

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// The kinds of widgets the app can show. Others keep the name CloudWatch uses.
const (
	metricWidget = "metric"
	textWidget   = "text"
	alarmWidget  = "alarm"
	logWidget    = "log"
)

// Widget is a part of a dashboard. Its place is on a grid with 24 columns.
type Widget struct {
	Kind   string `json:"kind"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Title  string `json:"title"`
	// Region is empty for that of the stage.
	Region string `json:"region"`
	// Problem says why the widget cannot be shown.
	Problem string `json:"problem"`

	// Markdown is for a text.
	Markdown string `json:"markdown"`

	// Metrics are for numbers and charts. View is how CloudWatch shows them, such
	// as "timeSeries" or "singleValue".
	Metrics []Metric `json:"metrics"`
	View    string   `json:"view"`
	Stacked bool     `json:"stacked"`
	// Whole is true if a number is about the whole period, not the latest one.
	Whole bool   `json:"whole"`
	Lines []Line `json:"lines"`
	Axes  Axes   `json:"axes"`

	// Alarms are ARNs. A chart may be about an alarm, whose metrics are then to be
	// looked up.
	Alarms []string `json:"alarms"`

	// Query is for logs. AWS charges for the data it scans.
	Query    string `json:"query"`
	Language string `json:"language"`
}

// Line marks a value in a chart, such as a threshold.
type Line struct {
	Value float64 `json:"value"`
	Label string  `json:"label"`
	Right bool    `json:"right"`
}

// Axes have what the author of a chart has set for its axes.
type Axes struct {
	Left  Axis `json:"left"`
	Right Axis `json:"right"`
}

// Axis has nil for what CloudWatch chooses.
type Axis struct {
	Min   *float64 `json:"min"`
	Max   *float64 `json:"max"`
	Label string   `json:"label"`
}

// Metric is a metric, or an expression that uses others.
type Metric struct {
	// ID is what expressions call it. It may be empty.
	ID         string      `json:"id"`
	Expression string      `json:"expression"`
	Namespace  string      `json:"namespace"`
	Name       string      `json:"name"`
	Dimensions []Dimension `json:"dimensions"`
	Stat       string      `json:"stat"`
	Period     int         `json:"period"` // seconds, 0 if not set
	Region     string      `json:"region"`
	Account    string      `json:"account"`
	Label      string      `json:"label"`
	Color      string      `json:"color"`
	Right      bool        `json:"right"` // belongs to the axis on the right
	Hidden     bool        `json:"hidden"`
}

// Dimension tells what a metric is about.
type Dimension struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

const (
	columns     = 24
	defaultSize = 6
	defaultStat = "Average"
)

// source is a widget as CloudWatch writes it.
type source struct {
	Type          string
	X, Y          *float64
	Width, Height *float64
	Properties    json.RawMessage
}

type properties struct {
	Title    string
	Region   string
	Markdown string

	Metrics              []json.RawMessage
	View                 string
	Stacked              bool
	Stat                 string
	Period               float64
	SetPeriodToTimeRange bool
	YAxis                Axes
	Annotations          struct {
		Horizontal []json.RawMessage
		Alarms     []string
	}

	Alarms []string

	Query         string
	QueryLanguage string
}

// parse reads the body of a dashboard. A widget that it does not understand
// gets a problem, and the others are not affected.
func parse(body string) (Dashboard, error) {
	var document struct {
		Widgets   []source
		Variables []json.RawMessage
	}
	if err := json.Unmarshal([]byte(body), &document); err != nil {
		return Dashboard{}, fmt.Errorf("read the dashboard: %w", err)
	}
	d := Dashboard{Widgets: []Widget{}, Variables: len(document.Variables) > 0}
	bottom := 0
	for _, s := range document.Widgets {
		w := newWidget(s, bottom)
		bottom = max(bottom, w.Y+w.Height)
		d.Widgets = append(d.Widgets, w)
	}
	return d, nil
}

// newWidget reads a widget. One without a place goes below all others.
func newWidget(s source, bottom int) Widget {
	number := func(value *float64, otherwise int) int {
		if value == nil {
			return otherwise
		}
		return int(*value)
	}
	w := Widget{Kind: s.Type, Metrics: []Metric{}, Lines: []Line{}, Alarms: []string{}}
	w.Width = min(columns, max(1, number(s.Width, defaultSize)))
	w.Height = max(1, number(s.Height, defaultSize))
	w.X = min(columns-w.Width, max(0, number(s.X, 0)))
	w.Y = max(0, number(s.Y, bottom))
	var p properties
	if len(s.Properties) > 0 {
		if err := json.Unmarshal(s.Properties, &p); err != nil {
			w.Problem = err.Error()
			return w
		}
	}
	w.Title, w.Region = p.Title, p.Region
	switch s.Type {
	case textWidget:
		w.Markdown = p.Markdown
	case alarmWidget:
		w.Alarms = distinct(p.Alarms)
	case logWidget:
		w.Query, w.Language, w.View = p.Query, p.QueryLanguage, p.View
	case metricWidget:
		w.View, w.Stacked, w.Whole, w.Axes = p.View, p.Stacked, p.SetPeriodToTimeRange, p.YAxis
		w.Alarms = distinct(p.Annotations.Alarms)
		w.Lines = lines(p.Annotations.Horizontal)
		var err error
		if w.Metrics, err = readMetrics(p); err != nil {
			w.Problem = err.Error()
		}
	}
	return w
}

// distinct leaves out what a list repeats.
func distinct(all []string) []string {
	found := []string{}
	for _, one := range all {
		if !slices.Contains(found, one) {
			found = append(found, one)
		}
	}
	return found
}

// lines reads the marks of a chart. A band is a list of two of them.
func lines(marks []json.RawMessage) []Line {
	type mark struct {
		Value   *float64
		Label   string
		YAxis   string
		Visible *bool
	}
	found := []Line{}
	for _, raw := range marks {
		var band []mark
		if json.Unmarshal(raw, &band) != nil {
			var single mark
			if json.Unmarshal(raw, &single) != nil {
				continue
			}
			band = []mark{single}
		}
		for _, m := range band {
			if m.Value != nil && (m.Visible == nil || *m.Visible) {
				found = append(found, Line{*m.Value, m.Label, m.YAxis == "right"})
			}
		}
	}
	return found
}

var errMetric = errors.New("a metric of the widget cannot be read")

// readMetrics expands the metrics of a widget. Each is a list of the namespace,
// the name, and pairs of dimensions. Within it, "." stands for the same as in the
// one before, and "..." for as many of these as needed.
func readMetrics(p properties) ([]Metric, error) {
	found := []Metric{}
	var before []string
	for _, raw := range p.Metrics {
		var parts []json.RawMessage
		if err := json.Unmarshal(raw, &parts); err != nil || len(parts) == 0 {
			return found, errMetric
		}
		var options struct {
			ID, Expression, Label, Color, Stat, Region, AccountID, YAxis string
			Period                                                       float64
			Visible                                                      *bool
		}
		var texts []string
		for i, part := range parts {
			var text string
			if json.Unmarshal(part, &text) == nil {
				texts = append(texts, text)
			} else if i != len(parts)-1 || json.Unmarshal(part, &options) != nil {
				return found, errMetric
			}
		}
		m := Metric{
			ID: options.ID, Expression: options.Expression, Label: options.Label, Color: options.Color,
			Stat: options.Stat, Period: int(options.Period), Region: options.Region, Account: options.AccountID,
			Right: options.YAxis == "right", Hidden: options.Visible != nil && !*options.Visible, Dimensions: []Dimension{},
		}
		if m.Period == 0 {
			m.Period = int(p.Period)
		}
		if m.Expression == "" {
			full, err := expand(texts, before)
			if err != nil {
				return found, err
			}
			before = full
			m.Namespace, m.Name = full[0], full[1]
			for pair := range slices.Chunk(full[2:], 2) {
				m.Dimensions = append(m.Dimensions, Dimension{pair[0], pair[1]})
			}
			if m.Stat == "" {
				m.Stat = p.Stat
			}
			if m.Stat == "" {
				m.Stat = defaultStat
			}
		}
		found = append(found, m)
	}
	return found, nil
}

func expand(texts, before []string) ([]string, error) {
	var full []string
	for i, text := range texts {
		switch text {
		case ".":
			if len(full) >= len(before) {
				return nil, errMetric
			}
			full = append(full, before[len(full)])
		case "...":
			end := len(before) - (len(texts) - i - 1)
			if end < len(full) {
				return nil, errMetric
			}
			full = append(full, before[len(full):end]...)
		default:
			full = append(full, text)
		}
	}
	if len(full) < 2 || len(full)%2 != 0 {
		return nil, errMetric
	}
	return full, nil
}

// alarmName returns the name in the ARN of an alarm, and its region.
func alarmName(arn string) (name, region string) {
	parts := strings.SplitN(arn, ":", 7)
	if len(parts) < 7 {
		return arn, ""
	}
	return parts[6], parts[3]
}

// byRegion groups things by their region, in a fixed order.
func byRegion[T any](all []T, region func(T) string) ([]string, map[string][]T) {
	groups := map[string][]T{}
	for _, one := range all {
		groups[region(one)] = append(groups[region(one)], one)
	}
	return slices.Sorted(maps.Keys(groups)), groups
}
