package ec2

import (
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	metrictypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/smithy-go"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
)

var launched = time.Date(2026, 12, 2, 8, 14, 0, 0, time.UTC)

var errNotAllowed = errors.New("not allowed")

// fakeAWS returns two entries per page.
type fakeAWS struct {
	changed   []string // what has been done to which instance
	instances []types.Instance
	statuses  []types.InstanceStatus
	types     []types.InstanceTypeInfo
	volumes   []types.Volume
	images    []types.Image
	console   *ec2.GetConsoleOutputOutput
	latest    []bool                     // what GetConsoleOutput was asked for
	points    map[string][]metrics.Point // by metric and the values of its dimensions
	metrics   []metrictypes.Metric       // of the CloudWatch Agent
	denied    map[string]error           // by call
}

func page[T any](all []T, token *string) ([]T, *string) {
	first, _ := strconv.Atoi(aws.ToString(token))
	last := min(first+2, len(all))
	if last == len(all) {
		return all[first:], nil
	}
	return all[first:last], aws.String(strconv.Itoa(last))
}

// DescribeInstances puts every instance into a reservation of its own.
func (f *fakeAWS) DescribeInstances(_ context.Context, in *ec2.DescribeInstancesInput, _ ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error) {
	all := f.instances
	if in.InstanceIds != nil {
		all = slices.DeleteFunc(slices.Clone(all), func(i types.Instance) bool { return !slices.Contains(in.InstanceIds, *i.InstanceId) })
	}
	out := &ec2.DescribeInstancesOutput{}
	all, out.NextToken = page(all, in.NextToken)
	for _, i := range all {
		out.Reservations = append(out.Reservations, types.Reservation{Instances: []types.Instance{i}})
	}
	return out, f.denied["DescribeInstances"]
}

func (f *fakeAWS) DescribeInstanceStatus(_ context.Context, in *ec2.DescribeInstanceStatusInput, _ ...func(*ec2.Options)) (*ec2.DescribeInstanceStatusOutput, error) {
	all := f.statuses
	if in.InstanceIds != nil {
		all = slices.DeleteFunc(slices.Clone(all), func(s types.InstanceStatus) bool { return !slices.Contains(in.InstanceIds, *s.InstanceId) })
	}
	statuses, next := page(all, in.NextToken)
	return &ec2.DescribeInstanceStatusOutput{InstanceStatuses: statuses, NextToken: next}, f.denied["DescribeInstanceStatus"]
}

func (f *fakeAWS) DescribeInstanceTypes(context.Context, *ec2.DescribeInstanceTypesInput, ...func(*ec2.Options)) (*ec2.DescribeInstanceTypesOutput, error) {
	return &ec2.DescribeInstanceTypesOutput{InstanceTypes: f.types}, f.denied["DescribeInstanceTypes"]
}

func (f *fakeAWS) DescribeVolumes(_ context.Context, in *ec2.DescribeVolumesInput, _ ...func(*ec2.Options)) (*ec2.DescribeVolumesOutput, error) {
	volumes, next := page(f.volumes, in.NextToken)
	return &ec2.DescribeVolumesOutput{Volumes: volumes, NextToken: next}, f.denied["DescribeVolumes"]
}

func (f *fakeAWS) DescribeImages(context.Context, *ec2.DescribeImagesInput, ...func(*ec2.Options)) (*ec2.DescribeImagesOutput, error) {
	return &ec2.DescribeImagesOutput{Images: f.images}, f.denied["DescribeImages"]
}

func (f *fakeAWS) GetConsoleOutput(_ context.Context, in *ec2.GetConsoleOutputInput, _ ...func(*ec2.Options)) (*ec2.GetConsoleOutputOutput, error) {
	f.latest = append(f.latest, aws.ToBool(in.Latest))
	if aws.ToBool(in.Latest) && f.denied["Latest"] != nil {
		return nil, f.denied["Latest"]
	}
	return f.console, f.denied["GetConsoleOutput"]
}

func (f *fakeAWS) ListMetrics(_ context.Context, in *cloudwatch.ListMetricsInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.ListMetricsOutput, error) {
	var found []metrictypes.Metric
	for _, m := range f.metrics {
		id := in.Dimensions[0]
		if *m.MetricName == *in.MetricName && *in.Namespace == "CWAgent" && slices.ContainsFunc(m.Dimensions, func(d metrictypes.Dimension) bool { return *d.Name == *id.Name && *d.Value == *id.Value }) {
			found = append(found, m)
		}
	}
	// A page may be empty although there are more.
	if in.NextToken == nil {
		return &cloudwatch.ListMetricsOutput{NextToken: aws.String("1")}, f.denied["ListMetrics"]
	}
	return &cloudwatch.ListMetricsOutput{Metrics: found}, f.denied["ListMetrics"]
}

func (f *fakeAWS) GetMetricData(_ context.Context, in *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	out := &cloudwatch.GetMetricDataOutput{}
	for _, q := range in.MetricDataQueries {
		key := *q.MetricStat.Metric.Namespace + " " + *q.MetricStat.Metric.MetricName
		for _, d := range q.MetricStat.Metric.Dimensions {
			key += " " + *d.Value
		}
		r := metrictypes.MetricDataResult{Id: q.Id}
		for _, p := range f.points[key] {
			if !p.At.Before(*in.StartTime) && p.At.Before(*in.EndTime) {
				r.Timestamps, r.Values = append(r.Timestamps, p.At), append(r.Values, p.Value)
			}
		}
		out.MetricDataResults = append(out.MetricDataResults, r)
	}
	return out, f.denied["GetMetricData"]
}

func newFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	f := &fakeAWS{denied: map[string]error{}, points: map[string][]metrics.Point{}}
	s, err := newService(func(stageID string) (clients, error) {
		if stageID != "dev" {
			return clients{}, errors.New("not signed in")
		}
		return clients{f, f}, nil
	}, func(_, resource, typed string) error {
		if typed != resource {
			return errNotAllowed
		}
		return nil
	}, filepath.Join(t.TempDir(), "filters.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func instance(id string, state types.InstanceStateName, tags ...string) types.Instance {
	i := types.Instance{InstanceId: &id, State: &types.InstanceState{Name: state}, InstanceType: types.InstanceTypeM7gXlarge, LaunchTime: &launched}
	for pair := range slices.Chunk(tags, 2) {
		i.Tags = append(i.Tags, types.Tag{Key: &pair[0], Value: &pair[1]})
	}
	return i
}

func summary(status types.SummaryStatus, since *time.Time) *types.InstanceStatusSummary {
	return &types.InstanceStatusSummary{Status: status, Details: []types.InstanceStatusDetails{{ImpairedSince: since}}}
}

func TestInstances(t *testing.T) {
	s, f := newFixture(t)
	worker := instance("i-2", types.InstanceStateNameRunning, "Name", "Worker", "aws:autoscaling:groupName", "workers", "team", "orders")
	worker.PrivateIpAddress, worker.PublicIpAddress, worker.Architecture = aws.String("10.0.0.2"), aws.String("192.0.2.1"), types.ArchitectureValuesArm64
	f.instances = []types.Instance{instance("i-1", types.InstanceStateNameStopped), worker, instance("i-3", types.InstanceStateNameRunning, "Name", "api")}
	f.statuses = []types.InstanceStatus{{
		InstanceId: aws.String("i-2"), SystemStatus: summary(types.SummaryStatusOk, nil), InstanceStatus: summary(types.SummaryStatusImpaired, &launched),
		AttachedEbsStatus: &types.EbsStatusSummary{Status: types.SummaryStatusOk},
	}}
	got, err := s.Instances(t.Context(), "dev")
	want := InstanceList{Instances: []Instance{
		{ID: "i-3", Name: "api", Label: "api", State: "running", Type: "m7g.xlarge", Tags: []Tag{}, Launched: &launched, Checks: []Check{}},
		{
			ID: "i-2", Name: "Worker", Label: "Worker", State: "running", Type: "m7g.xlarge", Architecture: "arm64", PrivateIP: "10.0.0.2", PublicIP: "192.0.2.1",
			Group: "workers", Tags: []Tag{{"team", "orders"}}, Launched: &launched,
			Checks: []Check{{CheckInstance, CheckFailed, &launched}, {CheckSystem, CheckPassed, nil}, {CheckVolumes, CheckPassed, nil}},
		},
		{ID: "i-1", Label: "i-1", State: "stopped", Type: "m7g.xlarge", Tags: []Tag{}, Launched: &launched, Checks: []Check{}},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Instances =\n%+v, %v, want\n%+v", got, err, want)
	}

	f.denied["DescribeInstanceStatus"] = errors.New("denied")
	if got, err := s.Instances(t.Context(), "dev"); err != nil || len(got.Instances) != 3 || got.ChecksError != "denied" {
		t.Errorf("without checks: Instances = %+v, %v", got, err)
	}
	f.denied["DescribeInstances"] = errors.New("no")
	if _, err := s.Instances(t.Context(), "dev"); !errors.Is(err, f.denied["DescribeInstances"]) {
		t.Errorf("error %v", err)
	}
	if _, err := s.Instances(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestChecks(t *testing.T) {
	for status, want := range map[types.SummaryStatus]CheckState{
		types.SummaryStatusOk: CheckPassed, types.SummaryStatusImpaired: CheckFailed, types.SummaryStatusInitializing: CheckStarting,
		types.SummaryStatusInsufficientData: CheckUnknown, "something new": CheckUnknown,
	} {
		got := checksOf(types.InstanceStatus{SystemStatus: summary(status, nil)})
		if len(got) != 1 || got[0].State != want {
			t.Errorf("%s: %+v, want %s", status, got, want)
		}
	}
	if got := checksOf(types.InstanceStatus{SystemStatus: summary(types.SummaryStatusNotApplicable, nil)}); len(got) != 0 {
		t.Errorf("a check that does not apply: %+v", got)
	}
}

func TestDetails(t *testing.T) {
	s, f := newFixture(t)
	i := instance("i-1", types.InstanceStateNameRunning, "Name", "api")
	i.ImageId, i.VpcId, i.SubnetId, i.KeyName = aws.String("ami-1"), aws.String("vpc-1"), aws.String("subnet-1"), aws.String("key")
	i.Placement, i.InstanceLifecycle = &types.Placement{AvailabilityZone: aws.String("eu-central-1b")}, types.InstanceLifecycleTypeSpot
	i.IamInstanceProfile = &types.IamInstanceProfile{Arn: aws.String("arn:aws:iam::111122223333:instance-profile/team/api")}
	i.SecurityGroups = []types.GroupIdentifier{{GroupName: aws.String("web")}, {GroupName: aws.String("internal")}}
	i.PlatformDetails, i.StateTransitionReason = aws.String("Linux/UNIX"), aws.String("User initiated")
	f.instances = []types.Instance{instance("i-0", types.InstanceStateNameRunning), i}
	f.statuses = []types.InstanceStatus{{InstanceId: aws.String("i-1"), SystemStatus: summary(types.SummaryStatusOk, nil)}}
	f.types = []types.InstanceTypeInfo{{
		VCpuInfo: &types.VCpuInfo{DefaultVCpus: aws.Int32(4)}, MemoryInfo: &types.MemoryInfo{SizeInMiB: aws.Int64(16384)}, InstanceStorageSupported: aws.Bool(true),
	}}
	for n, device := range []string{"/dev/sdb", "/dev/xvda", "/dev/sdc"} {
		f.volumes = append(f.volumes, types.Volume{
			VolumeId: aws.String("vol-" + strconv.Itoa(n)), VolumeType: types.VolumeTypeGp3, Size: aws.Int32(100), Encrypted: aws.Bool(true),
			Attachments: []types.VolumeAttachment{{InstanceId: aws.String("i-1"), Device: &device, DeleteOnTermination: aws.Bool(n == 1)}},
		})
	}
	f.images = []types.Image{{Name: aws.String("al2023-arm64"), CreationDate: aws.String("2026-11-14T00:00:00.000Z")}}
	created := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)
	volume := func(id, device string, deleted bool) Volume {
		return Volume{ID: id, Device: device, Type: "gp3", Size: 100, Encrypted: true, DeletedWithInstance: deleted}
	}
	want := Details{
		Instance: Instance{
			ID: "i-1", Name: "api", State: "running", Type: "m7g.xlarge", Tags: []Tag{}, Launched: &launched, Checks: []Check{{CheckSystem, CheckPassed, nil}},
		},
		Reason: "User initiated", Platform: "Linux/UNIX", Spot: true, Zone: "eu-central-1b", VPC: "vpc-1", Subnet: "subnet-1", Key: "key", Profile: "api",
		SecurityGroups: []string{"internal", "web"}, Hardware: &Hardware{VCPU: 4, Memory: 16384, InstanceStore: true},
		ImageID: "ami-1", Image: &Image{Name: "al2023-arm64", Created: &created},
		Volumes: []Volume{volume("vol-0", "/dev/sdb", false), volume("vol-2", "/dev/sdc", false), volume("vol-1", "/dev/xvda", true)},
	}
	got, err := s.Details(t.Context(), "dev", "i-1")
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Details =\n%+v, %v, want\n%+v", got, err, want)
	}

	f.images = nil // deleted, or no longer shared
	if got, err := s.Details(t.Context(), "dev", "i-1"); err != nil || got.Image != nil || got.ImageError != "" || got.ImageID != "ami-1" {
		t.Errorf("without the image: Details = %+v, %v", got, err)
	}
	for _, call := range []string{"DescribeInstanceStatus", "DescribeInstanceTypes", "DescribeImages", "DescribeVolumes"} {
		f.denied[call] = errors.New(call)
	}
	got, err = s.Details(t.Context(), "dev", "i-1")
	errs := []string{got.ChecksError, got.HardwareError, got.ImageError, got.VolumesError}
	if err != nil || !slices.Equal(errs, []string{"DescribeInstanceStatus", "DescribeInstanceTypes", "DescribeImages", "DescribeVolumes"}) || got.Hardware != nil {
		t.Errorf("with little permission: Details = %+v, %v", got, err)
	}
	if _, err := s.Details(t.Context(), "dev", "gone"); !errors.Is(err, errNoInstance) {
		t.Errorf("error %v, want %v", err, errNoInstance)
	}
}

func TestCPU(t *testing.T) {
	s, f := newFixture(t)
	now := time.Now()
	f.points["AWS/EC2 CPUUtilization i-1"] = []metrics.Point{{At: now.Add(-6 * time.Minute), Value: 61}, {At: now.Add(-11 * time.Minute), Value: 40}, {At: now.Add(-time.Hour), Value: 1}}
	f.points["AWS/EC2 CPUUtilization i-2"] = []metrics.Point{{At: now.Add(-time.Hour), Value: 5}}
	got, err := s.CPU(t.Context(), "dev", []string{"i-1", "i-2"})
	if want := map[string]float64{"i-1": 61}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("CPU = %v, %v, want %v", got, err, want)
	}
}

func TestActivity(t *testing.T) {
	s, f := newFixture(t)
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(2 * time.Minute) // so that the time is not even
		full := time.Now().Truncate(step)
		f.points["AWS/EC2 CPUUtilization i-1"] = []metrics.Point{{At: full.Add(-step), Value: 100}, {At: full.Add(-history), Value: 30}, {At: full.Add(-2 * step), Value: 90}}
		got, err := s.Activity(t.Context(), "dev", "i-1")
		if err != nil || got.Memory != nil || got.MemoryError != "" {
			t.Fatalf("without the agent: Activity = %+v, %v", got, err)
		}
		cpu := got.CPU
		if len(cpu.History) != 36 || *cpu.History[0] != 30 || cpu.History[1] != nil || *cpu.History[34] != 90 || *cpu.History[35] != 100 || *cpu.Latest != 100 || !cpu.At.Equal(full.Add(-step)) {
			t.Errorf("CPU = %+v", cpu)
		}

		// The agent may report the same with more dimensions.
		metric := func(name string, dimensions ...string) metrictypes.Metric {
			m := metrictypes.Metric{MetricName: &name}
			for pair := range slices.Chunk(dimensions, 2) {
				m.Dimensions = append(m.Dimensions, metrics.Dimension(pair[0], pair[1]))
			}
			return m
		}
		f.metrics = []metrictypes.Metric{metric("mem_used_percent", "ImageId", "ami", "InstanceId", "i-1"), metric("mem_used_percent", "InstanceId", "i-1"), metric("mem_used_percent", "InstanceId", "i-2")}
		f.points["CWAgent mem_used_percent i-1"] = []metrics.Point{{At: full.Add(-3 * step), Value: 98}}
		got, err = s.Activity(t.Context(), "dev", "i-1")
		if err != nil || got.Memory == nil || *got.Memory.Latest != 98 || !got.Memory.At.Equal(full.Add(-3*step)) {
			t.Errorf("Activity = %+v, %v", got, err)
		}
		// The agent was set up anew. AWS still lists the old metric.
		f.points["CWAgent mem_used_percent ami i-1"] = []metrics.Point{{At: full.Add(-step), Value: 70}}
		if got, err := s.Activity(t.Context(), "dev", "i-1"); err != nil || got.Memory == nil || *got.Memory.Latest != 70 {
			t.Errorf("after a change: Activity = %+v, %v", got, err)
		}
		f.metrics = []metrictypes.Metric{metric("Memory % Committed Bytes In Use", "InstanceId", "i-1", "objectname", "Memory")}
		f.points["CWAgent Memory % Committed Bytes In Use i-1 Memory"] = []metrics.Point{{At: full.Add(-step), Value: 50}}
		if got, err := s.Activity(t.Context(), "dev", "i-1"); err != nil || got.Memory == nil || *got.Memory.Latest != 50 {
			t.Errorf("on Windows: Activity = %+v, %v", got, err)
		}
		// The agent was there, but has stopped.
		f.points = nil
		if got, err := s.Activity(t.Context(), "dev", "i-1"); err != nil || got.Memory == nil || got.Memory.Latest != nil || got.CPU.Latest != nil {
			t.Errorf("without data: Activity = %+v, %v", got, err)
		}
		f.denied["ListMetrics"] = errors.New("denied")
		if got, err := s.Activity(t.Context(), "dev", "i-1"); err != nil || got.MemoryError != "denied" {
			t.Errorf("without permission: Activity = %+v, %v", got, err)
		}
		f.denied["GetMetricData"] = errors.New("no")
		if _, err := s.Activity(t.Context(), "dev", "i-1"); !errors.Is(err, f.denied["GetMetricData"]) {
			t.Errorf("error %v", err)
		}
	})
}

func TestConsole(t *testing.T) {
	s, f := newFixture(t)
	f.console = &ec2.GetConsoleOutputOutput{Output: aws.String(base64.StdEncoding.EncodeToString([]byte("kernel: Out of memory\xff\n"))), Timestamp: &launched}
	got, err := s.Console(t.Context(), "dev", "i-1")
	if want := (Console{Text: "kernel: Out of memory\uFFFD\n", Updated: &launched}); err != nil || got != want || !slices.Equal(f.latest, []bool{true}) {
		t.Errorf("Console = %+v, %v, want %+v, asked for the latest: %v", got, err, want, f.latest)
	}
	// Only newer types can tell the latest output.
	f.denied["Latest"], f.latest = &smithy.GenericAPIError{Code: "UnsupportedOperation"}, nil
	if got, err := s.Console(t.Context(), "dev", "i-1"); err != nil || got.Text == "" || !slices.Equal(f.latest, []bool{true, false}) {
		t.Errorf("an old type: Console = %+v, %v, asked for the latest: %v", got, err, f.latest)
	}
	f.denied["Latest"], f.latest = &smithy.GenericAPIError{Code: "UnauthorizedOperation"}, nil
	if _, err := s.Console(t.Context(), "dev", "i-1"); !errors.Is(err, f.denied["Latest"]) || len(f.latest) != 1 {
		t.Errorf("without permission: error %v after %d calls", err, len(f.latest))
	}
	delete(f.denied, "Latest")
	f.console = &ec2.GetConsoleOutputOutput{}
	if got, err := s.Console(t.Context(), "dev", "i-1"); err != nil || got.Text != "" {
		t.Errorf("without output: Console = %+v, %v", got, err)
	}
}

func TestFilter(t *testing.T) {
	s, _ := newFixture(t)
	if got, want := s.Filter("dev"), (Filter{Kinds: []Kind{}}); !reflect.DeepEqual(got, want) {
		t.Errorf("Filter = %+v, want %+v", got, want)
	}
	if err := s.SaveFilter("dev", Filter{Kinds: []Kind{KindImpaired, "unknown", KindRunning}, Search: "api"}); err != nil {
		t.Fatal(err)
	}
	if got, want := s.Filter("dev"), (Filter{Kinds: []Kind{KindRunning, KindImpaired}, Search: "api"}); !reflect.DeepEqual(got, want) {
		t.Errorf("Filter = %+v, want %+v", got, want)
	}
}

func TestLabelsAreUnique(t *testing.T) {
	s, f := newFixture(t)
	for _, i := range []struct {
		id, name string
		state    types.InstanceStateName
	}{
		{"i-0aaaaaaa1111", "worker", "running"}, {"i-0aaaaaaa2222", "worker", "running"}, {"i-0aaaaaaa3333", "worker", "terminated"},
		{"i-0aaaaaaa4444", "api", "terminated"}, {"i-0aaaaaaa5555", "api", "pending"}, {"i-0aaaaaaa6666", "", "running"}, {"i-0aaaaaaa7777", "", "running"},
	} {
		f.instances = append(f.instances, instance(i.id, i.state, "Name", i.name))
	}
	list, err := s.Instances(t.Context(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, i := range list.Instances {
		labels = append(labels, i.Label)
	}
	want := []string{"api (aaaa4444)", "api", "worker (aaaa1111)", "worker (aaaa2222)", "worker (aaaa3333)", "i-0aaaaaaa6666", "i-0aaaaaaa7777"}
	if !slices.Equal(labels, want) {
		t.Errorf("labels %q, want %q", labels, want)
	}
}
