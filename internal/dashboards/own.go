package dashboards

import (
	"crypto/rand"
	"errors"
	"slices"
	"strings"

	"github.com/aluedtke7/cloudCommander/internal/catalog"
	"github.com/aluedtke7/cloudCommander/internal/period"
)

// TileKind says what a tile is about.
type TileKind string

const (
	TileQueue      TileKind = "queue"
	TileFunction   TileKind = "function"
	TileService    TileKind = "service"
	TileAlarms     TileKind = "alarms"
	TileExecutions TileKind = "executions"
	TileLogs       TileKind = "logs"
	// TileWidget is a widget of a dashboard in CloudWatch.
	TileWidget TileKind = "widget"
)

// TileView is how a tile shows its numbers.
type TileView string

const (
	ViewNumber TileView = "number"
	ViewChart  TileView = "chart"
	ViewList   TileView = "list"
)

// Tile is a part of a dashboard of the user.
type Tile struct {
	ID   string   `json:"id"`
	Kind TileKind `json:"kind"`
	// Stages are the IDs of those it shows.
	Stages []string `json:"stages"`
	// Resource is what it is about. Other stages have one of the same name. Alarms
	// and widgets have none.
	Resource *catalog.Resource `json:"resource"`
	Metric   string            `json:"metric"`
	View     TileView          `json:"view"`
	Width    int               `json:"width"` // columns, 1 to 4
	Widget   *Widget           `json:"widget"`
}

// Own is a dashboard of the user. It exists only on this computer.
type Own struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	period.Range
	Tiles []Tile `json:"tiles"`
}

const (
	// ownKey is the only one in the file.
	ownKey    = "dashboards"
	mostWidth = 4
)

var (
	errNoName      = errors.New("the dashboard needs a name")
	errNoDashboard = errors.New("the dashboard does not exist any more")
	errTile        = errors.New("the tile is incomplete")
)

// views are what each kind of tile can show, the default first.
var views = map[TileKind][]TileView{
	TileQueue: {ViewNumber, ViewChart}, TileFunction: {ViewNumber, ViewChart}, TileService: {ViewNumber, ViewChart},
	TileAlarms: {ViewList}, TileExecutions: {ViewList}, TileLogs: {ViewList}, TileWidget: {ViewChart},
}

// resources are the kinds of resources that a tile needs one of.
var resources = map[TileKind]catalog.Kind{
	TileQueue: catalog.Queue, TileFunction: catalog.Function, TileService: catalog.ECSService, TileExecutions: catalog.StateMachine, TileLogs: catalog.LogGroup,
}

func (t Tile) normalised() (Tile, bool) {
	possible, ok := views[t.Kind]
	if !ok || t.Kind == TileWidget && t.Widget == nil {
		return t, false
	}
	if kind, needed := resources[t.Kind]; needed && (t.Resource == nil || t.Resource.Kind != kind || t.Resource.Name == "") {
		return t, false
	}
	if t.ID == "" {
		t.ID = rand.Text()
	}
	if !slices.Contains(possible, t.View) {
		t.View = possible[0]
	}
	if of, needsMetric := tileMetrics[t.Kind]; needsMetric {
		if i := slices.IndexFunc(of, func(m tileMetric) bool { return m.id == t.Metric }); i < 0 {
			t.Metric = of[0].id
		}
		if t.Metric == tasksMetric {
			t.View = ViewNumber // AWS keeps no history of it
		}
	}
	stages := []string{}
	for _, id := range t.Stages {
		if !slices.Contains(stages, id) {
			stages = append(stages, id)
		}
	}
	t.Stages = stages
	t.Width = min(mostWidth, max(1, t.Width))
	return t, true
}

func (o Own) normalised() Own {
	o.Name = strings.TrimSpace(o.Name)
	o.Range = o.Normalised(defaultHours)
	tiles := []Tile{}
	for _, t := range o.Tiles {
		if t, ok := t.normalised(); ok {
			tiles = append(tiles, t)
		}
	}
	o.Tiles = tiles
	return o
}

// Own returns the dashboards of the user by name.
func (s *Service) Own() []Own {
	all := []Own{}
	for _, o := range s.own.Get(ownKey) {
		all = append(all, o.normalised())
	}
	slices.SortStableFunc(all, func(a, b Own) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return all
}

// SaveOwn changes a dashboard of the user, or adds one if it has no ID yet. It
// returns what it has saved.
func (s *Service) SaveOwn(dashboard Own) (Own, error) {
	dashboard = dashboard.normalised()
	if dashboard.Name == "" {
		return Own{}, errNoName
	}
	err := s.changeOwn(func(all []Own) ([]Own, error) {
		if dashboard.ID == "" {
			dashboard.ID = rand.Text()
			return append(all, dashboard), nil
		}
		i := slices.IndexFunc(all, func(o Own) bool { return o.ID == dashboard.ID })
		if i < 0 {
			// Another window has deleted it.
			return nil, errNoDashboard
		}
		all[i] = dashboard
		return all, nil
	})
	return dashboard, err
}

// AddTile puts a tile at the end of a dashboard of the user.
func (s *Service) AddTile(id string, tile Tile) error {
	tile, ok := tile.normalised()
	if !ok {
		return errTile
	}
	return s.changeOwn(func(all []Own) ([]Own, error) {
		i := slices.IndexFunc(all, func(o Own) bool { return o.ID == id })
		if i < 0 {
			return nil, errNoDashboard
		}
		all[i].Tiles = append(all[i].Tiles, tile)
		return all, nil
	})
}

// DeleteOwn deletes a dashboard of the user.
func (s *Service) DeleteOwn(id string) error {
	return s.changeOwn(func(all []Own) ([]Own, error) {
		return slices.DeleteFunc(all, func(o Own) bool { return o.ID == id }), nil
	})
}

// changeOwn saves what change makes of a copy of the dashboards.
func (s *Service) changeOwn(change func([]Own) ([]Own, error)) error {
	s.saving.Lock()
	defer s.saving.Unlock()
	next, err := change(s.Own())
	if err != nil {
		return err
	}
	if err := s.own.Set(ownKey, next); err != nil {
		return err
	}
	s.changed(s.Own())
	return nil
}
