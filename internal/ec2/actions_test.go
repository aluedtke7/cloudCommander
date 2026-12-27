package ec2

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

func (f *fakeAWS) StartInstances(_ context.Context, in *ec2.StartInstancesInput, _ ...func(*ec2.Options)) (*ec2.StartInstancesOutput, error) {
	f.changed = append(f.changed, "start "+in.InstanceIds[0])
	return &ec2.StartInstancesOutput{}, f.denied["change"]
}

func (f *fakeAWS) StopInstances(_ context.Context, in *ec2.StopInstancesInput, _ ...func(*ec2.Options)) (*ec2.StopInstancesOutput, error) {
	f.changed = append(f.changed, "stop "+in.InstanceIds[0])
	return &ec2.StopInstancesOutput{}, f.denied["change"]
}

func (f *fakeAWS) RebootInstances(_ context.Context, in *ec2.RebootInstancesInput, options ...func(*ec2.Options)) (*ec2.RebootInstancesOutput, error) {
	var o ec2.Options
	for _, set := range options {
		set(&o)
	}
	if o.Retryer == nil || o.Retryer.MaxAttempts() != 1 {
		return nil, errors.New("the instance may start again twice")
	}
	f.changed = append(f.changed, "reboot "+in.InstanceIds[0])
	return &ec2.RebootInstancesOutput{}, f.denied["change"]
}

func TestActions(t *testing.T) {
	for name, act := range map[string]func(*Service, context.Context, string, string, string) error{
		"start": (*Service).Start, "stop": (*Service).Stop, "reboot": (*Service).Reboot,
	} {
		s, f := newFixture(t)
		f.instances = []types.Instance{
			instance("i-0a1b2c3d4e5f63c01", types.InstanceStateNameRunning, "Name", "api"), instance("i-0a1b2c3d4e5f63c02", types.InstanceStateNameRunning),
		}
		for _, refused := range []struct{ id, typed string }{
			{"i-0a1b2c3d4e5f63c01", ""}, {"i-0a1b2c3d4e5f63c01", "ap"}, {"i-0a1b2c3d4e5f63c01", "4e5f63c01"}, {"i-0a1b2c3d4e5f63c02", ""}, {"i-0a1b2c3d4e5f63c02", "api"},
		} {
			if err := act(s, t.Context(), "dev", refused.id, refused.typed); !errors.Is(err, errNotAllowed) {
				t.Errorf("%s %s, typed %q: error %v, want %v", name, refused.id, refused.typed, err, errNotAllowed)
			}
		}
		if err := act(s, t.Context(), "dev", "gone", "gone"); !errors.Is(err, errNoInstance) {
			t.Errorf("%s: error %v, want %v", name, err, errNoInstance)
		}
		if len(f.changed) != 0 {
			t.Errorf("%s: changed %v without a confirmation", name, f.changed)
		}
		if err := errors.Join(act(s, t.Context(), "dev", "i-0a1b2c3d4e5f63c01", "api"), act(s, t.Context(), "dev", "i-0a1b2c3d4e5f63c02", "e5f63c02")); err != nil {
			t.Error(err)
		}
		if want := []string{name + " i-0a1b2c3d4e5f63c01", name + " i-0a1b2c3d4e5f63c02"}; !slices.Equal(f.changed, want) {
			t.Errorf("changed %v, want %v", f.changed, want)
		}
		f.denied["change"] = errors.New("denied")
		if err := act(s, t.Context(), "dev", "i-0a1b2c3d4e5f63c01", "api"); !errors.Is(err, f.denied["change"]) {
			t.Errorf("%s: error %v, want that of AWS", name, err)
		}
	}
}
