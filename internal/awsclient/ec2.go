package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
)

// EC2 has what the app uses of EC2.
type EC2 struct {
	describeInstances      call[ec2.DescribeInstancesInput, ec2.DescribeInstancesOutput, ec2.Options]
	describeInstanceStatus call[ec2.DescribeInstanceStatusInput, ec2.DescribeInstanceStatusOutput, ec2.Options]
	describeInstanceTypes  call[ec2.DescribeInstanceTypesInput, ec2.DescribeInstanceTypesOutput, ec2.Options]
	describeVolumes        call[ec2.DescribeVolumesInput, ec2.DescribeVolumesOutput, ec2.Options]
	describeImages         call[ec2.DescribeImagesInput, ec2.DescribeImagesOutput, ec2.Options]
	startInstances         call[ec2.StartInstancesInput, ec2.StartInstancesOutput, ec2.Options]
	stopInstances          call[ec2.StopInstancesInput, ec2.StopInstancesOutput, ec2.Options]
	rebootInstances        call[ec2.RebootInstancesInput, ec2.RebootInstancesOutput, ec2.Options]
	getConsoleOutput       call[ec2.GetConsoleOutputInput, ec2.GetConsoleOutputOutput, ec2.Options]
}

// NewEC2 returns a client that gets its credentials from config.
func NewEC2(config aws.Config) EC2 {
	client := ec2.NewFromConfig(config)
	return EC2{
		describeInstances:      client.DescribeInstances,
		describeInstanceStatus: client.DescribeInstanceStatus,
		describeInstanceTypes:  client.DescribeInstanceTypes,
		describeVolumes:        client.DescribeVolumes,
		describeImages:         client.DescribeImages,
		startInstances:         client.StartInstances,
		stopInstances:          client.StopInstances,
		rebootInstances:        client.RebootInstances,
		getConsoleOutput:       client.GetConsoleOutput,
	}
}

func (c EC2) DescribeInstances(ctx context.Context, in *ec2.DescribeInstancesInput, options ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error) {
	return c.describeInstances(ctx, in, options...)
}

func (c EC2) DescribeInstanceStatus(ctx context.Context, in *ec2.DescribeInstanceStatusInput, options ...func(*ec2.Options)) (*ec2.DescribeInstanceStatusOutput, error) {
	return c.describeInstanceStatus(ctx, in, options...)
}

func (c EC2) DescribeInstanceTypes(ctx context.Context, in *ec2.DescribeInstanceTypesInput, options ...func(*ec2.Options)) (*ec2.DescribeInstanceTypesOutput, error) {
	return c.describeInstanceTypes(ctx, in, options...)
}

func (c EC2) DescribeVolumes(ctx context.Context, in *ec2.DescribeVolumesInput, options ...func(*ec2.Options)) (*ec2.DescribeVolumesOutput, error) {
	return c.describeVolumes(ctx, in, options...)
}

func (c EC2) DescribeImages(ctx context.Context, in *ec2.DescribeImagesInput, options ...func(*ec2.Options)) (*ec2.DescribeImagesOutput, error) {
	return c.describeImages(ctx, in, options...)
}

func (c EC2) GetConsoleOutput(ctx context.Context, in *ec2.GetConsoleOutputInput, options ...func(*ec2.Options)) (*ec2.GetConsoleOutputOutput, error) {
	return c.getConsoleOutput(ctx, in, options...)
}

func (c EC2) StartInstances(ctx context.Context, in *ec2.StartInstancesInput, options ...func(*ec2.Options)) (*ec2.StartInstancesOutput, error) {
	return c.startInstances(ctx, in, options...)
}

func (c EC2) StopInstances(ctx context.Context, in *ec2.StopInstancesInput, options ...func(*ec2.Options)) (*ec2.StopInstancesOutput, error) {
	return c.stopInstances(ctx, in, options...)
}

func (c EC2) RebootInstances(ctx context.Context, in *ec2.RebootInstancesInput, options ...func(*ec2.Options)) (*ec2.RebootInstancesOutput, error) {
	return c.rebootInstances(ctx, in, options...)
}
