// Package dashboards shows the dashboards of CloudWatch, and those the user has
// put together from several stages.
package dashboards

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/metrics"
	"github.com/aluedtke7/cloudCommander/internal/period"
)

type cloudWatchAPI interface {
	metrics.API
	ListDashboards(context.Context, *cloudwatch.ListDashboardsInput, ...func(*cloudwatch.Options)) (*cloudwatch.ListDashboardsOutput, error)
	GetDashboard(context.Context, *cloudwatch.GetDashboardInput, ...func(*cloudwatch.Options)) (*cloudwatch.GetDashboardOutput, error)
	DescribeAlarms(context.Context, *cloudwatch.DescribeAlarmsInput, ...func(*cloudwatch.Options)) (*cloudwatch.DescribeAlarmsOutput, error)
}

type logsAPI interface {
	StartQuery(context.Context, *cloudwatchlogs.StartQueryInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.StartQueryOutput, error)
	GetQueryResults(context.Context, *cloudwatchlogs.GetQueryResultsInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.GetQueryResultsOutput, error)
	StopQuery(context.Context, *cloudwatchlogs.StopQueryInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.StopQueryOutput, error)
}

// clients are what a stage needs. Tests replace them.
type clients struct {
	cloudWatch cloudWatchAPI
	logs       logsAPI
}

// Service gives the frontend access to dashboards. Every method that asks AWS
// names the stage it works with.
type Service struct {
	// client returns the clients for a region, or for that of the stage if it is
	// empty. A dashboard may show several regions.
	client  func(stageID, region string) (clients, error)
	ranges  *jsonfile.Store[period.Range]
	own     *jsonfile.Store[[]Own]
	changed func([]Own)
	saving  sync.Mutex
}

// Paths are the files that Service keeps.
type Paths struct {
	// Ranges has the period the user last chose in every stage.
	Ranges string
	// Own has the dashboards of the user.
	Own string
}

// New returns a service that gets its credentials from config. It tells changed
// about the dashboards of the user, and returns an error if it cannot read its
// files, together with a usable service.
func New(config func(stageID string) (aws.Config, error), paths Paths, changed func([]Own)) (*Service, error) {
	return newService(func(stageID, region string) (clients, error) {
		cfg, err := config(stageID)
		if err != nil {
			return clients{}, err
		}
		cfg.Region = cmp.Or(region, cfg.Region)
		return clients{cloudWatch: awsclient.NewCloudWatch(cfg), logs: awsclient.NewLogs(cfg)}, nil
	}, paths, changed)
}

func newService(client func(stageID, region string) (clients, error), paths Paths, changed func([]Own)) (*Service, error) {
	ranges, err := jsonfile.OpenStore[period.Range](paths.Ranges)
	own, ownErr := jsonfile.OpenStore[[]Own](paths.Own)
	return &Service{client: client, ranges: ranges, own: own, changed: changed}, cmp.Or(err, ownErr)
}

// Entry is a dashboard in a list.
type Entry struct {
	Name     string     `json:"name"`
	Modified *time.Time `json:"modified"`
}

// List lists the dashboards of a stage by name. They belong to the account, not
// to a region.
func (s *Service) List(ctx context.Context, stageID string) ([]Entry, error) {
	c, err := s.client(stageID, "")
	if err != nil {
		return nil, err
	}
	entries := []Entry{}
	pages := cloudwatch.NewListDashboardsPaginator(c.cloudWatch, &cloudwatch.ListDashboardsInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, d := range page.DashboardEntries {
			entries = append(entries, Entry{Name: aws.ToString(d.DashboardName), Modified: d.LastModified})
		}
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Name, b.Name))
	})
	return entries, nil
}

// Dashboard is a dashboard of CloudWatch, ready to be drawn.
type Dashboard struct {
	Name    string   `json:"name"`
	Widgets []Widget `json:"widgets"`
	// Variables is true if CloudWatch lets the user choose values that the widgets
	// depend on. The widgets here have the saved ones.
	Variables bool `json:"variables"`
}

// Dashboard reads a dashboard of a stage.
func (s *Service) Dashboard(ctx context.Context, stageID, name string) (Dashboard, error) {
	c, err := s.client(stageID, "")
	if err != nil {
		return Dashboard{}, err
	}
	out, err := c.cloudWatch.GetDashboard(ctx, &cloudwatch.GetDashboardInput{DashboardName: &name})
	if err != nil {
		return Dashboard{}, err
	}
	d, err := parse(aws.ToString(out.DashboardBody))
	if err != nil {
		return Dashboard{}, err
	}
	d.Name = name
	return d, nil
}
