// Package ec2 shows EC2 instances and how they are doing.
package ec2

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/metrics"
)

type ec2API interface {
	DescribeInstances(context.Context, *ec2.DescribeInstancesInput, ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error)
	DescribeInstanceStatus(context.Context, *ec2.DescribeInstanceStatusInput, ...func(*ec2.Options)) (*ec2.DescribeInstanceStatusOutput, error)
	DescribeInstanceTypes(context.Context, *ec2.DescribeInstanceTypesInput, ...func(*ec2.Options)) (*ec2.DescribeInstanceTypesOutput, error)
	DescribeVolumes(context.Context, *ec2.DescribeVolumesInput, ...func(*ec2.Options)) (*ec2.DescribeVolumesOutput, error)
	DescribeImages(context.Context, *ec2.DescribeImagesInput, ...func(*ec2.Options)) (*ec2.DescribeImagesOutput, error)
	StartInstances(context.Context, *ec2.StartInstancesInput, ...func(*ec2.Options)) (*ec2.StartInstancesOutput, error)
	StopInstances(context.Context, *ec2.StopInstancesInput, ...func(*ec2.Options)) (*ec2.StopInstancesOutput, error)
	RebootInstances(context.Context, *ec2.RebootInstancesInput, ...func(*ec2.Options)) (*ec2.RebootInstancesOutput, error)
	GetConsoleOutput(context.Context, *ec2.GetConsoleOutputInput, ...func(*ec2.Options)) (*ec2.GetConsoleOutputOutput, error)
}

type metricsAPI interface {
	metrics.API
	ListMetrics(context.Context, *cloudwatch.ListMetricsInput, ...func(*cloudwatch.Options)) (*cloudwatch.ListMetricsOutput, error)
}

// clients are what a stage needs. Tests replace them.
type clients struct {
	ec2     ec2API
	metrics metricsAPI
}

// pageSize is the most that EC2 returns at once.
const pageSize = 1000

var errNoInstance = errors.New("the instance does not exist any more")

// Allow reports whether a resource of a stage may be changed. typed is what the
// user has typed to confirm it.
type Allow func(stageID, resource, typed string) error

// Service gives the frontend access to EC2. Every method names the stage it
// works with.
type Service struct {
	client  func(stageID string) (clients, error)
	allow   Allow
	filters *jsonfile.Store[Filter]
}

// New returns a service that gets its credentials from config. It asks allow
// before it changes anything. It remembers the
// filters in the file at filterPath and returns an error if it cannot read them,
// together with a usable service.
func New(config func(stageID string) (aws.Config, error), allow Allow, filterPath string) (*Service, error) {
	return newService(func(stageID string) (clients, error) {
		cfg, err := config(stageID)
		if err != nil {
			return clients{}, err
		}
		return clients{ec2: awsclient.NewEC2(cfg), metrics: awsclient.NewCloudWatch(cfg)}, nil
	}, allow, filterPath)
}

func newService(client func(string) (clients, error), allow Allow, filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{client: client, allow: allow, filters: filters}, err
}

// Instance is a virtual server.
type Instance struct {
	ID string `json:"id"`
	// Name is from the tag of that name, and often empty.
	Name string `json:"name"`
	// Label is different for every instance. Those of an Auto Scaling group often
	// share a name. It is empty outside of a list.
	Label        string                  `json:"label"`
	State        types.InstanceStateName `json:"state"`
	Type         string                  `json:"type"`
	Architecture string                  `json:"architecture"`
	PrivateIP    string                  `json:"privateIp"`
	PublicIP     string                  `json:"publicIp"`
	// Group is the Auto Scaling group that manages it, if any.
	Group string `json:"group"`
	// Tags are those the user has set, besides the name.
	Tags     []Tag      `json:"tags"`
	Launched *time.Time `json:"launched"`
	// Checks are empty unless it is running.
	Checks []Check `json:"checks"`
}

// Tag is a remark on an instance.
type Tag struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

const (
	nameTag  = "Name"
	groupTag = "aws:autoscaling:groupName"
	// awsTags begin like this. Users cannot set them.
	awsTags = "aws:"
)

func newInstance(i types.Instance) Instance {
	instance := Instance{
		ID: aws.ToString(i.InstanceId), Type: string(i.InstanceType), Architecture: string(i.Architecture),
		PrivateIP: aws.ToString(i.PrivateIpAddress), PublicIP: aws.ToString(i.PublicIpAddress), Launched: i.LaunchTime,
		Tags: []Tag{}, Checks: []Check{},
	}
	if i.State != nil {
		instance.State = i.State.Name
	}
	for _, t := range i.Tags {
		switch key, value := aws.ToString(t.Key), aws.ToString(t.Value); {
		case key == nameTag:
			instance.Name = value
		case key == groupTag:
			instance.Group = value
		case !strings.HasPrefix(key, awsTags):
			instance.Tags = append(instance.Tags, Tag{key, value})
		}
	}
	slices.SortFunc(instance.Tags, func(a, b Tag) int { return strings.Compare(a.Key, b.Key) })
	return instance
}

// InstanceList is the instances of a stage.
type InstanceList struct {
	Instances []Instance `json:"instances"`
	// ChecksError says why the checks are missing.
	ChecksError string `json:"checksError"`
}

// Instances lists the instances of a stage by name. Those without one come last.
// Terminated ones stay for about an hour.
func (s *Service) Instances(ctx context.Context, stageID string) (InstanceList, error) {
	c, err := s.client(stageID)
	if err != nil {
		return InstanceList{}, err
	}
	list := InstanceList{Instances: []Instance{}}
	pages := ec2.NewDescribeInstancesPaginator(c.ec2, &ec2.DescribeInstancesInput{MaxResults: aws.Int32(pageSize)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return InstanceList{}, err
		}
		for _, r := range page.Reservations {
			for _, i := range r.Instances {
				list.Instances = append(list.Instances, newInstance(i))
			}
		}
	}
	checks, err := readChecks(ctx, c.ec2, &ec2.DescribeInstanceStatusInput{MaxResults: aws.Int32(pageSize)})
	if err != nil {
		list.ChecksError = err.Error()
	}
	for i, instance := range list.Instances {
		if found := checks[instance.ID]; found != nil {
			list.Instances[i].Checks = found
		}
	}
	slices.SortFunc(list.Instances, func(a, b Instance) int {
		if (a.Name == "") != (b.Name == "") {
			return cmp.Compare(len(b.Name), len(a.Name)) // one of them is 0
		}
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	label(list.Instances)
	return list, ctx.Err()
}

// label gives every instance a label: its name if no other one has it, its ID
// if it has none, or both. A terminated one does not take the name from its
// successor.
func label(instances []Instance) {
	count := map[string]int{}
	for _, i := range instances {
		if !i.IsTerminated() {
			count[i.Name]++
		}
	}
	for n, i := range instances {
		switch {
		case i.Name == "":
			instances[n].Label = i.ID
		case count[i.Name] == 1 && !i.IsTerminated():
			instances[n].Label = i.Name
		default:
			instances[n].Label = i.Name + " (" + i.ID[max(0, len(i.ID)-8):] + ")"
		}
	}
}

// IsTerminated reports whether an instance is gone for good.
func (i Instance) IsTerminated() bool { return i.State == types.InstanceStateNameTerminated }
