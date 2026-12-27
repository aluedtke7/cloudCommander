package ec2

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

// CheckKind says what a check looks at.
type CheckKind string

const (
	CheckInstance    CheckKind = "instance"    // the network and software of the instance
	CheckSystem      CheckKind = "system"      // the systems of AWS below it
	CheckVolumes     CheckKind = "volumes"     // the attached EBS volumes
	CheckApplication CheckKind = "application" // what the user has set up
)

// CheckState is the result of a check.
type CheckState string

const (
	CheckPassed   CheckState = "passed"
	CheckFailed   CheckState = "failed"
	CheckStarting CheckState = "starting"
	CheckUnknown  CheckState = "unknown" // AWS has too little data
)

// Check is something that AWS checks about a running instance.
type Check struct {
	Kind  CheckKind  `json:"kind"`
	State CheckState `json:"state"`
	// Since is when it has failed, if AWS tells.
	Since *time.Time `json:"since"`
}

// readChecks returns the checks of running instances by ID.
func readChecks(ctx context.Context, client ec2API, input *ec2.DescribeInstanceStatusInput) (map[string][]Check, error) {
	checks := map[string][]Check{}
	pages := ec2.NewDescribeInstanceStatusPaginator(client, input)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, status := range page.InstanceStatuses {
			checks[aws.ToString(status.InstanceId)] = checksOf(status)
		}
	}
	return checks, nil
}

func checksOf(s types.InstanceStatus) []Check {
	checks := []Check{}
	add := func(kind CheckKind, status types.SummaryStatus, since *time.Time) {
		if status != types.SummaryStatusNotApplicable {
			checks = append(checks, Check{Kind: kind, State: checkState(status), Since: since})
		}
	}
	for _, c := range []struct {
		kind    CheckKind
		summary *types.InstanceStatusSummary
	}{{CheckInstance, s.InstanceStatus}, {CheckSystem, s.SystemStatus}} {
		if c.summary == nil {
			continue
		}
		var since *time.Time
		for _, d := range c.summary.Details {
			since = earliest(since, d.ImpairedSince)
		}
		add(c.kind, c.summary.Status, since)
	}
	if s.AttachedEbsStatus != nil {
		var since *time.Time
		for _, d := range s.AttachedEbsStatus.Details {
			since = earliest(since, d.ImpairedSince)
		}
		add(CheckVolumes, s.AttachedEbsStatus.Status, since)
	}
	if s.ApplicationStatus != nil {
		add(CheckApplication, s.ApplicationStatus.Status, s.ApplicationStatus.ImpairedSince)
	}
	return checks
}

func earliest(a, b *time.Time) *time.Time {
	if a == nil || b != nil && b.Before(*a) {
		return b
	}
	return a
}

func checkState(status types.SummaryStatus) CheckState {
	switch status {
	case types.SummaryStatusOk:
		return CheckPassed
	case types.SummaryStatusImpaired:
		return CheckFailed
	case types.SummaryStatusInitializing:
		return CheckStarting
	default:
		return CheckUnknown
	}
}
