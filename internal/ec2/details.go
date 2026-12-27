package ec2

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

// Details is an instance with its configuration. Parts may be missing, then an
// error says why.
type Details struct {
	Instance    Instance `json:"instance"`
	ChecksError string   `json:"checksError"`
	// Reason says why the state has changed, if AWS knows.
	Reason   string `json:"reason"`
	Platform string `json:"platform"`
	Spot     bool   `json:"spot"`
	Zone     string `json:"zone"`
	VPC      string `json:"vpc"`
	Subnet   string `json:"subnet"`
	// Key is the name of the SSH key.
	Key string `json:"key"`
	// Profile is the name of the instance profile, which gives it a role.
	Profile        string   `json:"profile"`
	SecurityGroups []string `json:"securityGroups"`

	Hardware      *Hardware `json:"hardware"`
	HardwareError string    `json:"hardwareError"`

	// ImageID is that of the AMI. Image is nil if that does not exist any more.
	ImageID    string `json:"imageId"`
	Image      *Image `json:"image"`
	ImageError string `json:"imageError"`

	Volumes      []Volume `json:"volumes"`
	VolumesError string   `json:"volumesError"`
}

// Hardware is what an instance type offers.
type Hardware struct {
	VCPU   int `json:"vcpu"`
	Memory int `json:"memory"` // MiB
	// InstanceStore is true if it has disks that lose their data when it stops.
	InstanceStore bool `json:"instanceStore"`
}

// Image is an AMI.
type Image struct {
	Name    string     `json:"name"`
	Created *time.Time `json:"created"`
}

// Volume is an EBS volume.
type Volume struct {
	ID        string `json:"id"`
	Device    string `json:"device"`
	Type      string `json:"type"`
	Size      int    `json:"size"` // GiB
	Encrypted bool   `json:"encrypted"`
	// DeletedWithInstance is true if it goes when the instance is terminated.
	DeletedWithInstance bool `json:"deletedWithInstance"`
}

// Details returns an instance with everything around it.
func (s *Service) Details(ctx context.Context, stageID, id string) (Details, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Details{}, err
	}
	i, err := find(ctx, c.ec2, id)
	if err != nil {
		return Details{}, err
	}
	d := Details{
		Instance: newInstance(i), Reason: aws.ToString(i.StateTransitionReason), Platform: aws.ToString(i.PlatformDetails),
		Spot: i.InstanceLifecycle == types.InstanceLifecycleTypeSpot, VPC: aws.ToString(i.VpcId), Subnet: aws.ToString(i.SubnetId),
		Key: aws.ToString(i.KeyName), SecurityGroups: []string{}, ImageID: aws.ToString(i.ImageId), Volumes: []Volume{},
	}
	if i.Placement != nil {
		d.Zone = aws.ToString(i.Placement.AvailabilityZone)
	}
	if i.IamInstanceProfile != nil {
		arn := aws.ToString(i.IamInstanceProfile.Arn)
		d.Profile = arn[strings.LastIndex(arn, "/")+1:]
	}
	for _, g := range i.SecurityGroups {
		d.SecurityGroups = append(d.SecurityGroups, aws.ToString(g.GroupName))
	}
	slices.Sort(d.SecurityGroups)

	var wg sync.WaitGroup
	for failed, read := range map[*string]func() error{
		&d.ChecksError: func() error {
			checks, err := readChecks(ctx, c.ec2, &ec2.DescribeInstanceStatusInput{InstanceIds: []string{id}})
			if found := checks[id]; found != nil {
				d.Instance.Checks = found
			}
			return err
		},
		&d.HardwareError: func() (err error) { d.Hardware, err = hardware(ctx, c.ec2, i.InstanceType); return err },
		&d.ImageError:    func() (err error) { d.Image, err = image(ctx, c.ec2, d.ImageID); return err },
		&d.VolumesError:  func() (err error) { d.Volumes, err = volumes(ctx, c.ec2, id); return err },
	} {
		wg.Go(func() {
			if err := read(); err != nil {
				*failed = err.Error()
			}
		})
	}
	wg.Wait()
	return d, ctx.Err()
}

// find returns the instance with an ID.
func find(ctx context.Context, client ec2API, id string) (types.Instance, error) {
	out, err := client.DescribeInstances(ctx, &ec2.DescribeInstancesInput{InstanceIds: []string{id}})
	if err != nil {
		return types.Instance{}, err
	}
	for _, r := range out.Reservations {
		for _, i := range r.Instances {
			return i, nil
		}
	}
	return types.Instance{}, errNoInstance
}

func hardware(ctx context.Context, client ec2API, name types.InstanceType) (*Hardware, error) {
	out, err := client.DescribeInstanceTypes(ctx, &ec2.DescribeInstanceTypesInput{InstanceTypes: []types.InstanceType{name}})
	if err != nil || len(out.InstanceTypes) == 0 {
		return nil, err
	}
	info := out.InstanceTypes[0]
	h := &Hardware{InstanceStore: aws.ToBool(info.InstanceStorageSupported)}
	if info.VCpuInfo != nil {
		h.VCPU = int(aws.ToInt32(info.VCpuInfo.DefaultVCpus))
	}
	if info.MemoryInfo != nil {
		h.Memory = int(aws.ToInt64(info.MemoryInfo.SizeInMiB))
	}
	return h, nil
}

func image(ctx context.Context, client ec2API, id string) (*Image, error) {
	// With a filter in place of the ID, a deleted image is no error.
	out, err := client.DescribeImages(ctx, &ec2.DescribeImagesInput{
		Filters: []types.Filter{{Name: aws.String("image-id"), Values: []string{id}}}, IncludeDeprecated: aws.Bool(true),
	})
	if err != nil || len(out.Images) == 0 {
		return nil, err
	}
	found := &Image{Name: aws.ToString(out.Images[0].Name)}
	if created, err := time.Parse(time.RFC3339, aws.ToString(out.Images[0].CreationDate)); err == nil {
		found.Created = &created
	}
	return found, nil
}

func volumes(ctx context.Context, client ec2API, instance string) ([]Volume, error) {
	found := []Volume{}
	pages := ec2.NewDescribeVolumesPaginator(client, &ec2.DescribeVolumesInput{
		Filters: []types.Filter{{Name: aws.String("attachment.instance-id"), Values: []string{instance}}},
	})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return found, err
		}
		for _, v := range page.Volumes {
			volume := Volume{ID: aws.ToString(v.VolumeId), Type: string(v.VolumeType), Size: int(aws.ToInt32(v.Size)), Encrypted: aws.ToBool(v.Encrypted)}
			for _, a := range v.Attachments { // a volume may be attached to several instances
				if aws.ToString(a.InstanceId) == instance {
					volume.Device, volume.DeletedWithInstance = aws.ToString(a.Device), aws.ToBool(a.DeleteOnTermination)
				}
			}
			found = append(found, volume)
		}
	}
	slices.SortFunc(found, func(a, b Volume) int { return strings.Compare(a.Device, b.Device) })
	return found, nil
}
